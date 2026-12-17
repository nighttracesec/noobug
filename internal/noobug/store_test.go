package noobug

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func testStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "unicode path ñ")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "evidence.sqlite3")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func baseRun(t *testing.T, status string) Run {
	t.Helper()
	id, err := newID()
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte(t.Name()))
	now := time.Now().UTC()
	controller, err := currentProcessIdentity(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	controllerPID := controller.PID
	return Run{ID: id, SchemaVersion: SchemaVersion, Status: status, CreatedAt: now, StartedAt: now, Platform: runtime.GOOS, Architecture: runtime.GOARCH, Executable: "fixture", ArgumentCount: 0, WorkspaceIdentity: hex.EncodeToString(h[:]), ProcessCoverage: "test fixture", ResultCertainty: "observed", ControllerPID: &controllerPID, ControllerStartedID: controller.StartedID, ControllerBootID: controller.BootID}
}

func commandOK() []string {
	if runtime.GOOS == "windows" {
		return []string{"cmd.exe", "/d", "/c", "exit 0"}
	}
	return []string{"/bin/sh", "-c", "exit 0"}
}
func commandExit(code int) []string {
	if runtime.GOOS == "windows" {
		return []string{"cmd.exe", "/d", "/c", fmt.Sprintf("exit /b %d", code)}
	}
	return []string{"/bin/sh", "-c", fmt.Sprintf("exit %d", code)}
}

func TestRunningRecordIsCommittedBeforeSpawnAndPrivacyIsMinimized(t *testing.T) {
	const argSecret = "NOOBUG_ARGUMENT_SECRET_82B2"
	const envSecret = "NOOBUG_ENV_SECRET_19C7"
	const pathSecret = "NOOBUG_PATH_SECRET_54F1"
	s, dbPath := testStore(t)
	secretDir := filepath.Join(filepath.Dir(dbPath), pathSecret)
	if err := os.Mkdir(secretDir, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath = filepath.Join(secretDir, "evidence.sqlite3")
	_ = s.Close()
	var err error
	s, err = OpenStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	t.Setenv("NOOBUG_TEST_SECRET", envSecret)
	var stdout, stderr bytes.Buffer
	var command []string
	if runtime.GOOS == "windows" {
		command = []string{"cmd.exe", "/d", "/c", "echo " + argSecret + " %NOOBUG_TEST_SECRET% & echo STDERR_SECRET 1>&2"}
	} else {
		command = []string{"/bin/sh", "-c", "printf '%s %s\\n' \"$1\" \"$NOOBUG_TEST_SECRET\"; printf '%s\\n' STDERR_SECRET >&2", "noobug-test", argSecret}
	}
	code, err := CaptureCommand(s, command, CaptureOptions{Stdout: &stdout, Stderr: &stderr, beforeStart: func(id string) error {
		// A second SQLite connection must see the committed row before the child can start.
		observer, e := OpenStore(dbPath)
		if e != nil {
			return e
		}
		defer observer.Close()
		r, _, e := observer.GetRun(id)
		if e != nil {
			return e
		}
		if r.Status != "running" {
			return fmt.Errorf("prelaunch status is %q", r.Status)
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("capture exit=%d", code)
	}
	combined := stdout.String() + stderr.String()
	for _, marker := range []string{argSecret, envSecret, "STDERR_SECRET"} {
		if !strings.Contains(combined, marker) {
			t.Fatalf("expected child output to include %q; output=%q", marker, combined)
		}
	}
	runs, e := s.ListRuns("", 10)
	if e != nil {
		t.Fatal(e)
	}
	if len(runs) != 1 {
		t.Fatalf("want one run, got %d", len(runs))
	}
	if runs[0].ExitCode == nil || *runs[0].ExitCode != 0 || runs[0].DurationMS == nil {
		t.Fatalf("list omitted observed completion fields: %+v", runs[0])
	}
	r, _, e := s.GetRun(runs[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	if r.Status != "success" || r.ExitCode == nil || *r.ExitCode != 0 {
		t.Fatalf("unexpected result: %+v", r)
	}
	env, e := s.Export(r.ID)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := jsonMarshal(env)
	if e != nil {
		t.Fatal(e)
	}
	_ = s.Close()
	for _, file := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		data, readErr := os.ReadFile(file)
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			t.Fatal(readErr)
		}
		for _, marker := range []string{argSecret, envSecret, pathSecret, "STDERR_SECRET"} {
			if bytes.Contains(data, []byte(marker)) {
				t.Fatalf("privacy marker %q persisted in %s", marker, file)
			}
		}
	}
	for _, marker := range []string{argSecret, envSecret, pathSecret, "STDERR_SECRET"} {
		if bytes.Contains(raw, []byte(marker)) {
			t.Fatalf("privacy marker %q present in export", marker)
		}
	}
}

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

func TestExitFailureAndSpawnFailureAreDistinct(t *testing.T) {
	s, _ := testStore(t)
	code, err := CaptureCommand(s, commandExit(7), CaptureOptions{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}})
	if err != nil {
		t.Fatal(err)
	}
	if code != 7 {
		t.Fatalf("want child code 7, got %d", code)
	}
	missing := filepath.Join(t.TempDir(), "no-such-noobug-executable")
	code, err = CaptureCommand(s, []string{missing}, CaptureOptions{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}})
	if err == nil {
		t.Fatal("expected spawn error")
	}
	if code != 127 {
		t.Fatalf("want 127, got %d", code)
	}
	runs, e := s.ListRuns("", 10)
	if e != nil {
		t.Fatal(e)
	}
	if len(runs) != 2 {
		t.Fatalf("want 2 rows, got %d", len(runs))
	}
	if runs[0].Status != "spawn_failed" || runs[1].Status != "failure" {
		t.Fatalf("unexpected statuses: %s, %s", runs[0].Status, runs[1].Status)
	}
}

func TestArgumentVectorAndUnicodeWorkingDirectory(t *testing.T) {
	s, dbPath := testStore(t)
	work := filepath.Join(filepath.Dir(dbPath), "space and unicode ñ project")
	if err := os.MkdirAll(work, 0700); err != nil {
		t.Fatal(err)
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(work); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	marker := "ARGUMENT_VALUE_SECRET ñ ' quoted"
	var command []string
	if runtime.GOOS == "windows" {
		script := filepath.Join(t.TempDir(), "argv fixture ñ.ps1")
		if err := os.WriteFile(script, []byte("if ($args.Count -ne 2 -or $args[0] -cne $args[1]) { exit 9 }; [Console]::WriteLine($args[1])\n"), 0600); err != nil {
			t.Fatal(err)
		}
		command = []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-File", script, marker, marker}
	} else {
		command = []string{"/bin/sh", "-c", "test \"$1\" = \"$2\" && printf '%s' \"$2\"", "fixture", marker, marker}
	}
	var stdout, stderr bytes.Buffer
	code, err := CaptureCommand(s, command, CaptureOptions{Stdout: &stdout, Stderr: &stderr})
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("command argv did not survive: code=%d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), marker) {
		t.Fatalf("expected output marker, got %q", stdout.String())
	}
	runs, err := s.ListRuns("", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected one run, got %d", len(runs))
	}
	if runs[0].ArgumentCount != len(command)-1 {
		t.Fatalf("argument count=%d; want %d", runs[0].ArgumentCount, len(command)-1)
	}
	env, err := s.Export(runs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(marker)) {
		t.Fatal("argument values leaked into export")
	}
	if bytes.Contains(raw, []byte(work)) {
		t.Fatal("working path leaked into export")
	}
}

func TestProcessDescendantIsObservedWhenItLivesAcrossSamplingInterval(t *testing.T) {
	s, _ := testStore(t)
	var command []string
	if runtime.GOOS == "windows" {
		command = []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "Start-Sleep -Seconds 1"}
	} else {
		command = []string{"/bin/sh", "-c", "sleep 1"}
	}
	code, err := CaptureCommand(s, command, CaptureOptions{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}})
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("fixture exit=%d", code)
	}
	runs, err := s.ListRuns("", 2)
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := s.GetRun(runs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.ProcessObservations) < 1 {
		t.Fatal("direct process identity was not observed")
	}
}

func TestReconcileUsesProcessIdentityAndDoesNotGuessExitResult(t *testing.T) {
	s, _ := testStore(t)
	process, err := currentProcessIdentity(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	live := baseRun(t, "running")
	liveControllerPID := process.PID
	live.ControllerPID = &liveControllerPID
	live.ControllerStartedID = process.StartedID
	live.ControllerBootID = process.BootID
	if err := s.BeginRun(live); err != nil {
		t.Fatal(err)
	}
	if err := s.SetProcessIdentity(live.ID, process, live.StartedAt); err != nil {
		t.Fatal(err)
	}
	orphanLive := baseRun(t, "running")
	orphanControllerPID := int(^uint(0) >> 1)
	orphanLive.ControllerPID = &orphanControllerPID
	orphanLive.ControllerStartedID = "controller-not-running"
	orphanLive.ControllerBootID = process.BootID
	if err := s.BeginRun(orphanLive); err != nil {
		t.Fatal(err)
	}
	if err := s.SetProcessIdentity(orphanLive.ID, process, orphanLive.StartedAt); err != nil {
		t.Fatal(err)
	}
	dead := baseRun(t, "running")
	deadPID := int(^uint(0) >> 1)
	dead.ControllerPID = &deadPID
	dead.ControllerStartedID = "controller-not-running"
	dead.ControllerBootID = process.BootID
	if err := s.BeginRun(dead); err != nil {
		t.Fatal(err)
	}
	if err := s.SetProcessIdentity(dead.ID, ProcessIdentity{PID: deadPID, StartedID: "impossible-start-token", BootID: process.BootID}, dead.StartedAt); err != nil {
		t.Fatal(err)
	}
	unknown := baseRun(t, "running")
	unknown.ControllerPID = &deadPID
	unknown.ControllerStartedID = "controller-not-running"
	unknown.ControllerBootID = process.BootID
	if err := s.BeginRun(unknown); err != nil {
		t.Fatal(err)
	}
	if err := s.Reconcile(); err != nil {
		t.Fatal(err)
	}
	r, _, err := s.GetRun(live.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "running" || r.ControllerMissing {
		t.Fatalf("an active controller must not be misclassified as missing: %+v", r)
	}
	r, _, err = s.GetRun(orphanLive.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "running" || !r.ControllerMissing || r.ResultCertainty != "unknown" {
		t.Fatalf("live child with absent controller should remain running and unknown: %+v", r)
	}
	r, _, err = s.GetRun(dead.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "abandoned" || r.ResultCertainty != "unknown" || r.ExitCode != nil || !r.ControllerMissing {
		t.Fatalf("dead process must be abandoned with unknown outcome: %+v", r)
	}
	r, _, err = s.GetRun(unknown.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "unknown" || r.ExitCode != nil || !r.ControllerMissing {
		t.Fatalf("missing process identity must remain unknown: %+v", r)
	}
}

func TestExportImportDigestAndNoOverwrite(t *testing.T) {
	s, _ := testStore(t)
	r := baseRun(t, "running")
	if err := s.BeginRun(r); err != nil {
		t.Fatal(err)
	}
	end := time.Now().UTC()
	code := int(4)
	if err := s.FinishRun(r.ID, "failure", "", r.StartedAt, end, &code, nil, "root process only"); err != nil {
		t.Fatal(err)
	}
	e, err := s.Export(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	target, _ := testStore(t)
	if err := target.Import(e); err != nil {
		t.Fatal(err)
	}
	if err := target.Import(e); err == nil {
		t.Fatal("duplicate imported ID should fail")
	}
	mutated := e
	mutated.Payload.Run.Status = "success"
	if err := target.Import(mutated); err == nil {
		t.Fatal("tampered payload should fail digest verification")
	}
	got, _, err := target.GetRun(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "failure" {
		t.Fatalf("unexpected imported status %q", got.Status)
	}
}

func TestPruneDefaultsToPreviewAndRetainsRunning(t *testing.T) {
	s, _ := testStore(t)
	old := baseRun(t, "running")
	old.StartedAt = time.Now().UTC().Add(-48 * time.Hour)
	old.CreatedAt = old.StartedAt
	if err := s.BeginRun(old); err != nil {
		t.Fatal(err)
	}
	ended := time.Now().UTC()
	successCode := 0
	if err := s.FinishRun(old.ID, "success", "", old.StartedAt, ended, &successCode, nil, "root process only"); err != nil {
		t.Fatal(err)
	}
	running := baseRun(t, "running")
	running.StartedAt = old.StartedAt
	running.CreatedAt = old.StartedAt
	if err := s.BeginRun(running); err != nil {
		t.Fatal(err)
	}
	count, err := s.Prune(time.Now().UTC().Add(-24*time.Hour), false)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("dry run count=%d", count)
	}
	count, err = s.Prune(time.Now().UTC().Add(-24*time.Hour), true)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("applied count=%d", count)
	}
	if _, _, err := s.GetRun(running.ID); err != nil {
		t.Fatalf("running row should be retained: %v", err)
	}
}

func TestConcurrentCaptures(t *testing.T) {
	s, _ := testStore(t)
	const n = 6
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, err := CaptureCommand(s, commandOK(), CaptureOptions{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}})
			if err != nil {
				errs <- err
				return
			}
			if code != 0 {
				errs <- fmt.Errorf("exit %d", code)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	runs, err := s.ListRuns("", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != n {
		t.Fatalf("want %d records, got %d", n, len(runs))
	}
	for _, r := range runs {
		if r.Status != "success" {
			t.Errorf("run %s status=%s", r.ID, r.Status)
		}
	}
}

func TestTimeoutIsRecordedAsInterrupted(t *testing.T) {
	s, _ := testStore(t)
	var command []string
	if runtime.GOOS == "windows" {
		command = []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "Start-Sleep -Seconds 5"}
	} else {
		command = []string{"/bin/sh", "-c", "sleep 5"}
	}
	started := time.Now()
	code, err := CaptureCommand(s, command, CaptureOptions{Timeout: 100 * time.Millisecond, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}})
	if err != nil {
		t.Fatal(err)
	}
	if code != 130 {
		t.Fatalf("timeout exit=%d", code)
	}
	if time.Since(started) > 4*time.Second {
		t.Fatal("timeout did not stop the direct command promptly")
	}
	runs, err := s.ListRuns("", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "interrupted" {
		t.Fatalf("expected interrupted record, got %+v", runs)
	}
}

func TestWorkspaceIdentityIsStableLocallyAndDifferentAcrossStores(t *testing.T) {
	first, _ := testStore(t)
	path, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	a, err := first.WorkspaceIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	again, err := first.WorkspaceIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	if a != again {
		t.Fatal("workspace identity changed within one database")
	}
	second, _ := testStore(t)
	b, err := second.WorkspaceIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("independent stores must use independent HMAC keys")
	}
}

func TestDefaultLinuxStoreUsesPrivateDirectoryAndDatabaseModes(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("POSIX mode check is Linux-specific")
	}
	base := filepath.Join(t.TempDir(), "xdg-data")
	t.Setenv("NOOBUG_DB", "")
	t.Setenv("XDG_DATA_HOME", base)
	s, err := OpenStore("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	dirInfo, err := os.Stat(filepath.Dir(s.Path()))
	if err != nil {
		t.Fatal(err)
	}
	if got := dirInfo.Mode().Perm(); got != 0700 {
		t.Fatalf("private data directory mode=%04o; want 0700", got)
	}
	dbInfo, err := os.Stat(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	if got := dbInfo.Mode().Perm(); got != 0600 {
		t.Fatalf("database mode=%04o; want 0600", got)
	}
	if _, err := s.db.Exec(`INSERT OR REPLACE INTO store_meta(key,value) VALUES('mode_test',x'01')`); err != nil {
		t.Fatal(err)
	}
	if err := secureDatabaseFiles(s.Path()); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{s.Path() + "-wal", s.Path() + "-shm"} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("SQLite sidecar missing during mode check %q: %v", path, err)
		}
		if got := info.Mode().Perm(); got != 0600 {
			t.Fatalf("SQLite sidecar mode for %s is %04o; want 0600", path, got)
		}
	}
}

func TestCorruptDatabaseAndSymlinkAreRejected(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "corrupt.sqlite3")
	if err := os.WriteFile(bad, []byte("not a sqlite database"), 0600); err != nil {
		t.Fatal(err)
	}
	if s, err := OpenStore(bad); err == nil {
		_ = s.Close()
		t.Fatal("corrupt database was accepted")
	}
	if runtime.GOOS != "windows" {
		target := filepath.Join(dir, "target.sqlite3")
		if err := os.WriteFile(target, []byte(""), 0600); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dir, "link.sqlite3")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if s, err := OpenStore(link); err == nil {
			_ = s.Close()
			t.Fatal("symlink database path was accepted")
		}
	}
}
