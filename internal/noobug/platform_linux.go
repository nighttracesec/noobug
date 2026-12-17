//go:build linux

package noobug

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type ProcessIdentity struct {
	PID       int
	ParentPID int
	StartedID string
	BootID    string
	Name      string
}

func ensureSQLitePath(path string) error {
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("database path is not a regular file")
		}
		return os.Chmod(path, 0600)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func securePrivateDirectory(string) error { return nil }

func secureExportFile(path string) error { return os.Chmod(path, 0600) }

func secureDatabaseFiles(path string) error {
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		if info, err := os.Lstat(p); err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
				return fmt.Errorf("refusing non-regular SQLite file")
			}
			if err := os.Chmod(p, 0600); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func currentProcessIdentity(pid int) (ProcessIdentity, error) {
	bootBytes, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ProcessIdentity{}, err
	}
	boot := strings.TrimSpace(string(bootBytes))
	info, err := readProcInfo(pid)
	if err != nil {
		return ProcessIdentity{}, err
	}
	return ProcessIdentity{PID: pid, ParentPID: info.parent, StartedID: info.started, BootID: boot, Name: info.name}, nil
}

func ProcessIdentityAlive(want ProcessIdentity) (bool, bool) {
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return false, false
	}
	if want.BootID != "" && strings.TrimSpace(string(boot)) != want.BootID {
		return false, true
	}
	got, err := readProcInfo(want.PID)
	if errors.Is(err, os.ErrNotExist) {
		return false, true
	}
	if err != nil {
		return false, false
	}
	return got.started == want.StartedID, true
}

type procInfo struct {
	parent        int
	started, name string
}

func readProcInfo(pid int) (procInfo, error) {
	base := filepath.Join("/proc", strconv.Itoa(pid))
	stat, err := os.ReadFile(filepath.Join(base, "stat"))
	if err != nil {
		return procInfo{}, err
	}
	text := string(stat)
	close := strings.LastIndexByte(text, ')')
	if close < 0 {
		return procInfo{}, fmt.Errorf("invalid proc stat")
	}
	fields := strings.Fields(text[close+1:])
	if len(fields) <= 19 {
		return procInfo{}, fmt.Errorf("short proc stat")
	}
	parent, err := strconv.Atoi(fields[1])
	if err != nil {
		return procInfo{}, err
	}
	nameBytes, _ := os.ReadFile(filepath.Join(base, "comm"))
	return procInfo{parent: parent, started: fields[19], name: safeName(strings.TrimSpace(string(nameBytes)))}, nil
}

func SnapshotProcessTree(root ProcessIdentity) ([]ProcessIdentity, bool) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, false
	}
	bootBytes, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return nil, false
	}
	bootID := strings.TrimSpace(string(bootBytes))
	all := make(map[int]ProcessIdentity, len(entries))
	complete := true
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		info, err := readProcInfo(pid)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			complete = false
			continue
		}
		all[pid] = ProcessIdentity{PID: pid, ParentPID: info.parent, StartedID: info.started, BootID: bootID, Name: info.name}
	}
	if _, ok := all[root.PID]; !ok {
		return nil, complete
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
	result := make([]ProcessIdentity, 0, len(selected))
	for pid := range selected {
		result = append(result, all[pid])
	}
	return result, complete
}

func ConfigureChild(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
func AttachChildTree(int) error    { return nil }
func ReleaseChildTree(int)         {}

func SignalChildTree(pid int, sig os.Signal) error {
	if s, ok := sig.(syscall.Signal); ok {
		return syscall.Kill(-pid, s)
	}
	return syscall.Kill(-pid, syscall.SIGTERM)
}

func TerminateChildTree(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil // The group exited during the grace period.
	}
	return err
}
func interruptSignals() []os.Signal   { return []os.Signal{os.Interrupt, syscall.SIGTERM} }
func terminationGrace() time.Duration { return 2 * time.Second }
func observedExitCode(err *exec.ExitError) int {
	if status, ok := err.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	code := err.ExitCode()
	if code < 0 {
		return 1
	}
	return code
}
