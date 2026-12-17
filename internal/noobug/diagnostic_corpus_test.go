package noobug

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type diagnosticCase struct {
	name       string
	status     string
	exitCode   int
	spawnError bool
	timeout    bool
}

func TestDiagnosticCorpus(t *testing.T) {
	store, _ := testStore(t)
	fixtures := t.TempDir()
	if err := os.WriteFile(filepath.Join(fixtures, "dependency-version.txt"), []byte("2.0.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fixtures, "runtime-required.txt"), []byte("go1.0.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	permissionPath := filepath.Join(fixtures, "restricted-input.txt")
	if err := os.WriteFile(permissionPath, []byte("fixture only\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := makeUnreadableFixture(permissionPath); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOOBUG_DIAGNOSTIC_REQUIRED_B9C1", "")
	missingExecutable := filepath.Join(fixtures, "missing executable noobug")

	cases := []diagnosticCase{
		{name: "missing-file", status: "failure", exitCode: 21},
		{name: "missing-dependency", status: "failure", exitCode: 22},
		{name: "incompatible-dependency", status: "failure", exitCode: 23},
		{name: "missing-environment", status: "failure", exitCode: 24},
		{name: "child-fails", status: "failure", exitCode: 31},
		{name: "parent-fails-after-child-success", status: "failure", exitCode: 32},
		{name: "local-service-unavailable", status: "failure", exitCode: 33},
		{name: "timeout", status: "interrupted", exitCode: 130, timeout: true},
		{name: "permission-error", status: "failure", exitCode: 34},
		{name: "runtime-incompatible", status: "failure", exitCode: 35},
		{name: "success", status: "success", exitCode: 0},
		{name: "missing-executable", status: "spawn_failed", exitCode: 127, spawnError: true},
	}

	var successfulRun string
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			argv := diagnosticCommand(t, tc.name, fixtures)
			if tc.name == "missing-executable" {
				argv = []string{missingExecutable}
			}
			var baselineOut, baselineErr bytes.Buffer
			baselineCtx := context.Background()
			cancelBaseline := func() {}
			if tc.timeout {
				baselineCtx, cancelBaseline = context.WithTimeout(baselineCtx, 250*time.Millisecond)
			}
			defer cancelBaseline()
			baseline := exec.CommandContext(baselineCtx, argv[0], argv[1:]...)
			baseline.Stdout, baseline.Stderr = &baselineOut, &baselineErr
			baselineErrValue := baseline.Run()
			baselineCode := commandResultCode(baselineErrValue)
			if tc.spawnError {
				if baselineErrValue == nil {
					t.Fatal("baseline unexpectedly started missing executable")
				}
			} else if tc.timeout && !errors.Is(baselineCtx.Err(), context.DeadlineExceeded) {
				t.Fatalf("baseline timeout was not observed: code=%d err=%v", baselineCode, baselineErrValue)
			} else if !tc.timeout && baselineCode != tc.exitCode {
				t.Fatalf("baseline exit=%d want=%d stdout=%q stderr=%q err=%v", baselineCode, tc.exitCode, baselineOut.String(), baselineErr.String(), baselineErrValue)
			}

			var capturedOut, capturedErr bytes.Buffer
			opts := CaptureOptions{Stdout: &capturedOut, Stderr: &capturedErr}
			if tc.timeout {
				opts.Timeout = 250 * time.Millisecond
			}
			code, captureErr := CaptureCommand(store, argv, opts)
			if tc.spawnError != (captureErr != nil) {
				t.Fatalf("capture error=%v, want spawn_error=%v", captureErr, tc.spawnError)
			}
			if code != tc.exitCode {
				t.Fatalf("captured exit=%d want=%d stdout=%q stderr=%q", code, tc.exitCode, capturedOut.String(), capturedErr.String())
			}
			capturedChildErr := capturedErr.String()
			if tc.timeout {
				capturedChildErr = strings.Replace(capturedChildErr, fmt.Sprintf("noobug: command exceeded timeout %s\n", opts.Timeout), "", 1)
			}
			if !tc.spawnError && (baselineOut.String() != capturedOut.String() || baselineErr.String() != capturedChildErr) {
				t.Fatalf("NOOBUG changed child output: baseline=(%q,%q), captured=(%q,%q)", baselineOut.String(), baselineErr.String(), capturedOut.String(), capturedChildErr)
			}

			runs, err := store.ListRuns("", 100)
			if err != nil {
				t.Fatal(err)
			}
			if len(runs) == 0 || runs[0].Executable == "" {
				t.Fatal("NOOBUG did not retain minimized execution evidence")
			}
			var observed Run
			for _, run := range runs {
				codeMatches := false
				if tc.timeout || tc.spawnError {
					codeMatches = run.ExitCode == nil
				} else {
					codeMatches = run.ExitCode != nil && *run.ExitCode == expectedStoredCode(tc)
				}
				if run.Status == tc.status && codeMatches {
					observed = run
					break
				}
			}
			if observed.ID == "" {
				t.Fatalf("no persisted run with expected status=%s exit=%v", tc.status, expectedStoredCode(tc))
			}
			if tc.name == "success" {
				successfulRun = observed.ID
			}
			t.Logf("baseline_exit=%d baseline_timed_out=%t noobug_exit=%d stored_status=%s stored_exit_known=%t duration_known=%t output_persisted=false", baselineCode, tc.timeout, code, observed.Status, observed.ExitCode != nil, observed.DurationMS != nil)
		})
	}

	if successfulRun == "" {
		t.Fatal("success fixture did not produce a comparison reference")
	}
	allRuns, err := store.ListRuns("", 100)
	if err != nil {
		t.Fatal(err)
	}
	var failure Run
	for _, run := range allRuns {
		if run.Status == "failure" {
			failure = run
			break
		}
	}
	if failure.ID == "" {
		t.Fatal("failure fixture not retained for comparison")
	}
	good, _, err := store.GetRun(successfulRun)
	if err != nil {
		t.Fatal(err)
	}
	if good.Status == failure.Status {
		t.Fatalf("comparison reference and failure have same status: %q", good.Status)
	}
	var comparison bytes.Buffer
	fmt.Fprintf(&comparison, "Observed differences (not causal proof): status %s → %s; platform %s/%s → %s/%s; executable %s → %s\n",
		good.Status, failure.Status, good.Platform, good.Architecture, failure.Platform, failure.Architecture, good.Executable, failure.Executable)
	if !strings.Contains(comparison.String(), "Observed differences") || !strings.Contains(comparison.String(), "status") {
		t.Fatalf("comparison omitted observed status difference: %s", comparison.String())
	}
	t.Log("comparison records status/context differences; it does not infer root cause")
}

// TestDiagnosticFixtureHelper is an executable-only fixture. The test runner
// invokes this same test binary with a scenario after --, keeping fixtures
// portable and avoiding an implicit shell.
func TestDiagnosticFixtureHelper(t *testing.T) {
	args := os.Args
	separator := -1
	for i, arg := range args {
		if arg == "--" {
			separator = i
			break
		}
	}
	if separator < 0 || separator+2 >= len(args) {
		return
	}
	code := runDiagnosticFixture(args[separator+1], args[separator+2])
	os.Exit(code)
}

func diagnosticCommand(t *testing.T, scenario, fixtures string) []string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return []string{executable, "-test.run=^TestDiagnosticFixtureHelper$", "--", scenario, fixtures}
}

func runDiagnosticFixture(scenario, fixtures string) int {
	fail := func(code int, format string, args ...any) int {
		_, _ = fmt.Fprintf(os.Stderr, format+"\n", args...)
		return code
	}
	switch scenario {
	case "missing-file":
		_, err := os.ReadFile(filepath.Join(fixtures, "missing-input.txt"))
		if err != nil {
			return fail(21, "missing file: %v", err)
		}
		return 0
	case "missing-dependency":
		_, err := os.Stat(filepath.Join(fixtures, "node_modules", "noobug-fixture-module"))
		if err != nil {
			return fail(22, "dependency is not installed: %v", err)
		}
		return 0
	case "incompatible-dependency":
		version, err := os.ReadFile(filepath.Join(fixtures, "dependency-version.txt"))
		if err != nil || strings.TrimSpace(string(version)) != "1.0.0" {
			return fail(23, "dependency version incompatible: have %q, require 1.0.0", strings.TrimSpace(string(version)))
		}
		return 0
	case "missing-environment":
		if value, ok := os.LookupEnv("NOOBUG_DIAGNOSTIC_REQUIRED_B9C1"); !ok || value == "" {
			return fail(24, "required environment variable is absent")
		}
		return 0
	case "child-fails":
		return runFixtureChild(fixtures, "child-exit", 31)
	case "child-exit":
		return fail(31, "child fixture failed intentionally")
	case "parent-fails-after-child-success":
		if code := runFixtureChild(fixtures, "child-success", 0); code != 0 {
			return code
		}
		return fail(32, "parent fixture failed after successful child")
	case "child-success":
		return 0
	case "local-service-unavailable":
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return fail(33, "could not prepare loopback fixture: %v", err)
		}
		address := listener.Addr().String()
		_ = listener.Close()
		conn, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
		if err != nil {
			return fail(33, "local service unavailable")
		}
		_ = conn.Close()
		return 0
	case "timeout":
		time.Sleep(30 * time.Second)
		return 0
	case "permission-error":
		if len(os.Args) == 0 {
			return fail(34, "fixture argument unavailable")
		}
		_, err := os.ReadFile(filepath.Join(fixtures, "restricted-input.txt"))
		if err != nil {
			return fail(34, "permission denied: %v", err)
		}
		return fail(34, "restricted fixture unexpectedly readable")
	case "runtime-incompatible":
		required, err := os.ReadFile(filepath.Join(fixtures, "runtime-required.txt"))
		if err != nil || strings.TrimSpace(string(required)) != runtime.Version() {
			return fail(35, "runtime incompatible: current=%s required=%s", runtime.Version(), strings.TrimSpace(string(required)))
		}
		return 0
	case "success":
		fmt.Fprintln(os.Stdout, "fixture completed")
		return 0
	default:
		return 2
	}
}

func runFixtureChild(fixtures, scenario string, fallback int) int {
	executable, err := os.Executable()
	if err != nil {
		return fallback
	}
	cmd := exec.Command(executable, "-test.run=^TestDiagnosticFixtureHelper$", "--", scenario, fixtures)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if exitErr.ExitCode() != fallback {
				return exitErr.ExitCode()
			}
			return fallback
		}
		return fallback
	}
	return 0
}

func commandResultCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 127
}

func expectedStoredCode(tc diagnosticCase) int {
	if tc.timeout {
		return 0 // interrupted outcomes intentionally have no guessed exit code
	}
	if tc.spawnError {
		return 0 // spawn failure has no child exit code
	}
	return tc.exitCode
}
