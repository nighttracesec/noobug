//go:build windows

package noobug

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type ProcessIdentity struct {
	PID       int
	ParentPID int
	StartedID string
	BootID    string
	Name      string
}

var kernel32 = syscall.NewLazyDLL("kernel32.dll")
var procOpenProcess = kernel32.NewProc("OpenProcess")
var procGetProcessTimes = kernel32.NewProc("GetProcessTimes")
var procCreateToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
var procProcess32FirstW = kernel32.NewProc("Process32FirstW")
var procProcess32NextW = kernel32.NewProc("Process32NextW")
var procCloseHandle = kernel32.NewProc("CloseHandle")

const processQueryLimitedInformation = 0x1000
const th32csSnapProcess = 0x00000002

type processEntry32 struct {
	Size              uint32
	Usage             uint32
	ProcessID         uint32
	DefaultHeapID     uintptr
	ModuleID          uint32
	Threads           uint32
	ParentProcessID   uint32
	PriorityClassBase int32
	Flags             uint32
	ExeFile           [260]uint16
}

func ensureSQLitePath(path string) error {
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("database path is not a regular file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// securePrivateDirectory replaces inherited permissions only on NOOBUG's
// dedicated default data directory. Custom --db paths remain user-managed.
func securePrivateDirectory(path string) error {
	return applyPrivateACL(path, true)
}

func secureExportFile(path string) error {
	return applyPrivateACL(path, false)
}

func applyPrivateACL(path string, inherit bool) error {
	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return fmt.Errorf("open current Windows token: %w", err)
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return fmt.Errorf("resolve current Windows user SID: %w", err)
	}
	flags := ""
	if inherit {
		flags = "OICI"
	}
	sddl := "D:P(A;" + flags + ";FA;;;SY)(A;" + flags + ";FA;;;BA)(A;" + flags + ";FA;;;" + user.User.Sid.String() + ")"
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return fmt.Errorf("build private NOOBUG ACL: %w", err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("read private NOOBUG ACL: %w", err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, dacl, nil); err != nil {
		return fmt.Errorf("apply private ACL: %w", err)
	}
	return nil
}

func secureDatabaseFiles(path string) error {
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		if info, err := os.Lstat(p); err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
				return fmt.Errorf("refusing non-regular SQLite file")
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil // Default-store files inherit the protected NOOBUG directory ACL.
}

func currentProcessIdentity(pid int) (ProcessIdentity, error) {
	name := "unknown"
	if entries, ok := SnapshotProcessTree(ProcessIdentity{PID: pid}); ok {
		for _, entry := range entries {
			if entry.PID == pid {
				name = entry.Name
				break
			}
		}
	}
	started, err := processCreationTime(uint32(pid))
	if err != nil {
		return ProcessIdentity{}, err
	}
	return ProcessIdentity{PID: pid, StartedID: started, Name: name}, nil
}

func processCreationTime(pid uint32) (string, error) {
	h, _, callErr := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if h == 0 {
		return "", callErr
	}
	defer procCloseHandle.Call(h)
	return processCreationTimeFromHandle(h)
}

func processCreationTimeFromHandle(h uintptr) (string, error) {
	var creation, exit, kernel, user syscall.Filetime
	r, _, callErr := procGetProcessTimes.Call(h, uintptr(unsafe.Pointer(&creation)), uintptr(unsafe.Pointer(&exit)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if r == 0 {
		return "", callErr
	}
	return fmt.Sprintf("%08x%08x", creation.HighDateTime, creation.LowDateTime), nil
}

func ProcessIdentityAlive(want ProcessIdentity) (bool, bool) {
	if want.PID <= 0 {
		return false, true
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(want.PID))
	if err != nil {
		if errno, ok := err.(syscall.Errno); ok && (errno == 6 || errno == 87) {
			return false, true
		}
		return false, false
	}
	defer windows.CloseHandle(h)
	got, err := processCreationTimeFromHandle(uintptr(h))
	if err != nil {
		return false, false
	}
	state, err := windows.WaitForSingleObject(h, 0)
	if err != nil {
		return false, false
	}
	if state == windows.WAIT_OBJECT_0 {
		return false, true
	}
	if state != 258 { // WAIT_TIMEOUT means the process is still running.
		return false, false
	}
	return got == want.StartedID, true
}

func SnapshotProcessTree(root ProcessIdentity) ([]ProcessIdentity, bool) {
	h, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if h == uintptr(syscall.InvalidHandle) || h == 0 {
		return nil, false
	}
	defer procCloseHandle.Call(h)
	var e processEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	r, _, _ := procProcess32FirstW.Call(h, uintptr(unsafe.Pointer(&e)))
	if r == 0 {
		return nil, false
	}
	all := make(map[int]ProcessIdentity)
	for {
		id := int(e.ProcessID)
		all[id] = ProcessIdentity{PID: id, ParentPID: int(e.ParentProcessID), Name: safeName(syscall.UTF16ToString(e.ExeFile[:]))}
		e.Size = uint32(unsafe.Sizeof(e))
		r, _, _ = procProcess32NextW.Call(h, uintptr(unsafe.Pointer(&e)))
		if r == 0 {
			break
		}
	}
	if _, ok := all[root.PID]; !ok {
		return nil, true
	}
	if root.StartedID != "" {
		if t, err := processCreationTime(uint32(root.PID)); err != nil || t != root.StartedID {
			return nil, true
		} else {
			p := all[root.PID]
			p.StartedID = t
			all[root.PID] = p
		}
	}
	selected := map[int]bool{root.PID: true}
	changed := true
	for changed {
		changed = false
		for pid, p := range all {
			if !selected[pid] && selected[p.ParentPID] {
				selected[pid] = true
				changed = true
			}
		}
	}
	out := make([]ProcessIdentity, 0, len(selected))
	complete := true
	for pid := range selected {
		p := all[pid]
		if p.StartedID == "" {
			if t, err := processCreationTime(uint32(pid)); err == nil {
				p.StartedID = t
				all[pid] = p
			} else {
				complete = false
			}
		}
		out = append(out, p)
	}
	return out, complete
}

var childJobs = struct {
	sync.Mutex
	byPID map[int]windows.Handle
}{byPID: make(map[int]windows.Handle)}

func ConfigureChild(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED | windows.CREATE_NEW_PROCESS_GROUP}
}

// AttachChildTree assigns the still-suspended child to a kill-on-close job,
// then resumes its primary thread. This closes the race where a grandchild
// could escape before job assignment.
func AttachChildTree(pid int) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("create Windows Job Object: %w", err)
	}
	keepJob := false
	defer func() {
		if !keepJob {
			_ = windows.CloseHandle(job)
		}
	}()
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return fmt.Errorf("configure Windows Job Object: %w", err)
	}
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("open suspended child process: %w", err)
	}
	defer windows.CloseHandle(process)
	if err := windows.AssignProcessToJobObject(job, process); err != nil {
		return fmt.Errorf("assign child process to Windows Job Object: %w", err)
	}
	if err := resumePrimaryThread(uint32(pid)); err != nil {
		_ = windows.TerminateJobObject(job, 1)
		return err
	}
	childJobs.Lock()
	childJobs.byPID[pid] = job
	childJobs.Unlock()
	keepJob = true
	return nil
}

func resumePrimaryThread(pid uint32) error {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return fmt.Errorf("snapshot child threads: %w", err)
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	if err := windows.Thread32First(snapshot, &entry); err != nil {
		return fmt.Errorf("enumerate child threads: %w", err)
	}
	for {
		if entry.OwnerProcessID == pid {
			thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
			if err != nil {
				return fmt.Errorf("open suspended primary thread: %w", err)
			}
			defer windows.CloseHandle(thread)
			for attempts := 0; attempts < 16; attempts++ {
				previous, err := windows.ResumeThread(thread)
				if err != nil || previous == ^uint32(0) {
					if err == nil {
						err = syscall.EINVAL
					}
					return fmt.Errorf("resume child primary thread: %w", err)
				}
				if previous <= 1 {
					return nil
				}
			}
			return fmt.Errorf("child primary thread remained suspended after bounded resume attempts")
		}
		entry = windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
		if err := windows.Thread32Next(snapshot, &entry); err != nil {
			return fmt.Errorf("child primary thread was not found: %w", err)
		}
	}
}

func SignalChildTree(pid int, _ os.Signal) error {
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(pid))
}

func TerminateChildTree(pid int) error {
	childJobs.Lock()
	job := childJobs.byPID[pid]
	childJobs.Unlock()
	if job == 0 {
		return fmt.Errorf("no owned process job for PID %d", pid)
	}
	return windows.TerminateJobObject(job, 1)
}

func ReleaseChildTree(pid int) {
	childJobs.Lock()
	job := childJobs.byPID[pid]
	delete(childJobs.byPID, pid)
	childJobs.Unlock()
	if job != 0 {
		// KILL_ON_JOB_CLOSE also cleans up descendants that outlive the root.
		_ = windows.CloseHandle(job)
	}
}

func interruptSignals() []os.Signal   { return []os.Signal{os.Interrupt} }
func terminationGrace() time.Duration { return 500 * time.Millisecond }
func observedExitCode(err *exec.ExitError) int {
	code := err.ExitCode()
	if code < 0 {
		return 1
	}
	return code
}
