//go:build windows

package noobug

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsDefaultStoreUsesProtectedPrivateACL(t *testing.T) {
	localAppData := filepath.Join(t.TempDir(), "Local AppData ñ")
	if err := os.MkdirAll(localAppData, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", localAppData)
	t.Setenv("NOOBUG_DB", "")
	store, err := OpenStore("")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.db.Exec(`INSERT OR REPLACE INTO store_meta(key,value) VALUES('acl_test',x'01')`); err != nil {
		t.Fatal(err)
	}

	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		t.Fatal(err)
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	exportPath := filepath.Join(t.TempDir(), "export evidence.json")
	if err := os.WriteFile(exportPath, []byte("temporary"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := secureExportFile(exportPath); err != nil {
		t.Fatal(err)
	}
	paths := []string{filepath.Dir(store.Path()), store.Path(), store.Path() + "-wal", store.Path() + "-shm", exportPath}
	for _, path := range paths[2:4] {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("SQLite sidecar was not created for ACL verification: %q: %v", path, err)
		}
	}
	for _, path := range paths {
		sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatalf("read ACL for %q: %v", path, err)
		}
		sddl := sd.String()
		for _, broadSID := range []string{";;;WD)", ";;;AU)", ";;;BU)", ";;;IU)"} {
			if strings.Contains(sddl, broadSID) {
				t.Fatalf("broad principal %q in ACL for %q: %s", broadSID, path, sddl)
			}
		}
		dacl, _, err := sd.DACL()
		if err != nil {
			t.Fatalf("read DACL for %q: %v", path, err)
		}
		if !strings.Contains(sddl, ";;;SY)") || !strings.Contains(sddl, ";;;BA)") || !aclAllowsSID(dacl, user.User.Sid) {
			t.Fatalf("private ACL is missing an expected trustee for %q: %s", path, sddl)
		}
	}
}

// Windows may abbreviate well-known SIDs (for example, the built-in
// Administrator account) when rendering SDDL. Compare the ACE SID itself so
// the test checks the current user identity rather than its textual spelling.
func aclAllowsSID(acl *windows.ACL, want *windows.SID) bool {
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil || ace == nil {
			return false
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			continue
		}
		got := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if got.Equals(want) {
			return true
		}
	}
	return false
}

func TestWindowsDefaultStoreFallbackUsesLocalAppDataPath(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "profile with spaces")
	t.Setenv("USERPROFILE", profile)
	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("NOOBUG_DB", "")
	path, err := DefaultStorePath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(profile, "AppData", "Local", "NOOBUG", "evidence.sqlite3")
	if path != want {
		t.Fatalf("fallback database path=%q want=%q", path, want)
	}
	info, err := os.Stat(filepath.Dir(path))
	if err != nil || !info.IsDir() {
		t.Fatalf("fallback private directory was not created: info=%v err=%v", info, err)
	}
}

func TestWindowsTimeoutTerminatesContainedDescendants(t *testing.T) {
	store, _ := testStore(t)
	pidPath := filepath.Join(t.TempDir(), "descendant.pid")
	t.Setenv("NOOBUG_WINDOWS_DESCENDANT_FIXTURE", "1")
	t.Setenv("NOOBUG_WINDOWS_DESCENDANT_PID_FILE", pidPath)
	testBinary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code, err := CaptureCommand(store, []string{testBinary, "-test.run=^TestWindowsDescendantFixture$"}, CaptureOptions{
		Timeout: 3 * time.Second, Stdout: &stdout, Stderr: &stderr,
	})
	if err != nil {
		t.Fatalf("capture timed-out process tree: %v; stderr=%s", err, stderr.String())
	}
	if code != 130 {
		t.Fatalf("timeout exit=%d; stderr=%s", code, stderr.String())
	}
	deadline := time.Now().Add(3 * time.Second)
	var childPID uint32
	for time.Now().Before(deadline) {
		data, readErr := os.ReadFile(pidPath)
		if readErr == nil {
			value, parseErr := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 32)
			if parseErr != nil {
				t.Fatalf("invalid child pid %q: %v", data, parseErr)
			}
			childPID = uint32(value)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if childPID == 0 {
		t.Fatal("descendant fixture did not report its PID")
	}
	process, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, childPID)
	if err != nil {
		if errno, ok := err.(windows.Errno); ok && (errno == 87 || errno == 6) {
			return // Windows has already removed the terminated process object.
		}
		t.Fatalf("open descendant PID %d after timeout: %v", childPID, err)
	}
	defer windows.CloseHandle(process)
	state, err := windows.WaitForSingleObject(process, 0)
	if err != nil {
		t.Fatal(err)
	}
	if state != windows.WAIT_OBJECT_0 {
		t.Fatalf("descendant PID %d survived NOOBUG timeout (wait state %#x): %s", childPID, state, fmt.Sprint(stderr.String()))
	}
}

func TestWindowsDescendantFixture(t *testing.T) {
	if os.Getenv("NOOBUG_WINDOWS_DESCENDANT_FIXTURE") != "1" {
		return
	}
	pidPath := os.Getenv("NOOBUG_WINDOWS_DESCENDANT_PID_FILE")
	if pidPath == "" {
		t.Fatal("descendant fixture PID path is missing")
	}
	child := exec.Command("cmd.exe", "/d", "/c", "ping -n 60 127.0.0.1 >NUL")
	if err := child.Start(); err != nil {
		t.Fatalf("start descendant fixture: %v", err)
	}
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(child.Process.Pid)), 0600); err != nil {
		t.Fatalf("write descendant fixture PID: %v", err)
	}
	time.Sleep(time.Minute)
}
