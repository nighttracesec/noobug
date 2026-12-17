//go:build !linux && !windows

package noobug

import (
	"fmt"
	"os"
	"os/exec"
	"time"
)

type ProcessIdentity struct {
	PID, ParentPID          int
	StartedID, BootID, Name string
}

func ensureSQLitePath(string) error       { return nil }
func secureDatabaseFiles(string) error    { return nil }
func securePrivateDirectory(string) error { return nil }
func secureExportFile(string) error       { return nil }
func currentProcessIdentity(pid int) (ProcessIdentity, error) {
	return ProcessIdentity{PID: pid}, fmt.Errorf("process identity is not implemented on this platform")
}
func ProcessIdentityAlive(ProcessIdentity) (bool, bool)             { return false, false }
func SnapshotProcessTree(ProcessIdentity) ([]ProcessIdentity, bool) { return nil, false }
func ConfigureChild(*exec.Cmd)                                      {}
func AttachChildTree(int) error                                     { return nil }
func ReleaseChildTree(int)                                          {}
func SignalChildTree(pid int, _ os.Signal) error                    { return os.Process.Kill(&os.Process{Pid: pid}) }
func TerminateChildTree(pid int) error                              { return os.Process.Kill(&os.Process{Pid: pid}) }
func interruptSignals() []os.Signal                                 { return []os.Signal{os.Interrupt} }
func terminationGrace() time.Duration                               { return time.Second }
func observedExitCode(err *exec.ExitError) int {
	code := err.ExitCode()
	if code < 0 {
		return 1
	}
	return code
}
