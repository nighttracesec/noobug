package noobug

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type CaptureOptions struct {
	Timeout       time.Duration
	Stdout        io.Writer
	Stderr        io.Writer
	beforeStart   func(string) error
	phaseObserver func(string, time.Duration)
}

func observePhase(observer func(string, time.Duration), name string, started time.Time) {
	if observer != nil {
		observer(name, time.Since(started))
	}
}

func CaptureCommand(store *Store, argv []string, opts CaptureOptions) (int, error) {
	if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
		return 2, fmt.Errorf("capture requires a command after --")
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	started := time.Now().UTC()
	contextStarted := time.Now()
	id, err := newID()
	if err != nil {
		return 1, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return 1, err
	}
	workspace, err := store.WorkspaceIdentity(cwd)
	if err != nil {
		return 1, fmt.Errorf("derive local workspace identity: %w", err)
	}
	name := safeName(filepath.Base(argv[0]))
	if name == "" {
		name = "unknown"
	}
	controllerIdentity, controllerErr := currentProcessIdentity(os.Getpid())
	if controllerErr != nil {
		return 1, fmt.Errorf("identify NOOBUG controller process: %w", controllerErr)
	}
	controllerPID := controllerIdentity.PID
	r := Run{ID: id, SchemaVersion: SchemaVersion, Status: "running", CreatedAt: started, StartedAt: started, Platform: runtime.GOOS, Architecture: runtime.GOARCH, Executable: name, ArgumentCount: len(argv) - 1, WorkspaceIdentity: workspace, ProcessCoverage: "root process only; process-tree sampling pending", ResultCertainty: "observed", ControllerPID: &controllerPID, ControllerStartedID: controllerIdentity.StartedID, ControllerBootID: controllerIdentity.BootID}
	if commit, dirty, known := repositoryContext(cwd); known {
		r.RepositoryCommit = commit
		r.RepositoryDirty = &dirty
	}
	observePhase(opts.phaseObserver, "workspace_context", contextStarted)
	persistStarted := time.Now()
	if err := store.BeginRun(r); err != nil {
		return 1, fmt.Errorf("persist running record: %w", err)
	}
	observePhase(opts.phaseObserver, "sqlite_begin", persistStarted)
	if opts.beforeStart != nil {
		if err := opts.beforeStart(id); err != nil {
			_ = store.FinishRun(id, "spawn_failed", "prelaunch_check_failed", started, time.Now().UTC(), nil, nil, "process did not start")
			return 1, err
		}
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, interruptSignals()...)
	defer signal.Stop(sigCh)
	cmd := exec.Command(argv[0], argv[1:]...) // Deliberately no implicit shell.
	ConfigureChild(cmd)
	cmd.Stdout = opts.Stdout
	cmd.Stderr = opts.Stderr
	cmd.Stdin = os.Stdin
	launchStarted := time.Now()
	if err := cmd.Start(); err != nil {
		ended := time.Now().UTC()
		code := 127
		if dbErr := store.FinishRun(id, "spawn_failed", "exec_start_failed", started, ended, nil, nil, "process did not start"); dbErr != nil {
			return 1, fmt.Errorf("record spawn failure: %w", dbErr)
		}
		return code, fmt.Errorf("could not start command %q: %w", name, err)
	}
	if err := AttachChildTree(cmd.Process.Pid); err != nil {
		// A Windows child is created suspended. If it cannot be placed in the
		// containment job, terminate it before it can execute unobserved.
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		ended := time.Now().UTC()
		if dbErr := store.FinishRun(id, "spawn_failed", "process_containment_failed", started, ended, nil, nil, "process did not run because containment setup failed"); dbErr != nil {
			return 1, fmt.Errorf("record process containment failure: %w (original: %v)", dbErr, err)
		}
		return 1, fmt.Errorf("could not establish child process lifecycle controls: %w", err)
	}
	defer ReleaseChildTree(cmd.Process.Pid)
	observePhase(opts.phaseObserver, "spawn_and_attach", launchStarted)
	processStarted := time.Now().UTC()
	identity, identityErr := currentProcessIdentity(cmd.Process.Pid)
	if identityErr != nil {
		identity = ProcessIdentity{PID: cmd.Process.Pid}
	}
	if err := store.SetProcessIdentity(id, identity, processStarted); err != nil {
		// Keep observing the command. The durable row remains running if the final update also fails.
		fmt.Fprintf(opts.Stderr, "noobug: process identity could not be saved: %v\n", err)
	}

	observations, coverage, stopSampler := startProcessSampler(identity)
	defer stopSampler()
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
	var timeout <-chan time.Time
	var timer *time.Timer
	if opts.Timeout > 0 {
		timer = time.NewTimer(opts.Timeout)
		timeout = timer.C
		defer timer.Stop()
	}
	finalStatus := "failure"
	errorCode := ""
	var waitErr error
	interrupted := false
	var containmentErr error
	supervisionStarted := time.Now()
	select {
	case waitErr = <-wait:
	case sig := <-sigCh:
		select {
		case waitErr = <-wait: // Prefer the already observed child result if both became ready together.
		default:
			interrupted = true
			errorCode = "signal_forwarded"
			_ = SignalChildTree(cmd.Process.Pid, sig)
			rootWaited := false
			select {
			case waitErr = <-wait:
				rootWaited = true
			case <-time.After(terminationGrace()):
			}
			// The root may exit after the forwarded signal while descendants remain.
			// Terminate the owned job after the grace period in either case.
			if err := TerminateChildTree(cmd.Process.Pid); err != nil {
				containmentErr = err
				_ = cmd.Process.Kill()
			}
			if !rootWaited {
				waitErr = <-wait
			}
		}
	case <-timeout:
		select {
		case waitErr = <-wait:
		default:
			interrupted = true
			errorCode = "timeout"
			_ = SignalChildTree(cmd.Process.Pid, interruptSignals()[0])
			rootWaited := false
			select {
			case waitErr = <-wait:
				rootWaited = true
			case <-time.After(terminationGrace()):
			}
			// Do not infer that the process tree ended just because its root did.
			if err := TerminateChildTree(cmd.Process.Pid); err != nil {
				containmentErr = err
				_ = cmd.Process.Kill()
			}
			if !rootWaited {
				waitErr = <-wait
			}
		}
	}
	stopSampler()
	obs := observations()
	observePhase(opts.phaseObserver, "process_supervision", supervisionStarted)
	ended := time.Now().UTC()
	var exitCode *int
	if interrupted {
		finalStatus = "interrupted"
	} else if waitErr == nil {
		finalStatus = "success"
		code := 0
		exitCode = &code
	} else {
		finalStatus = "failure"
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			code := observedExitCode(ee)
			exitCode = &code
		} else {
			finalStatus = "unknown"
			errorCode = "wait_failed"
		}
	}
	finishStarted := time.Now()
	if err := store.FinishRun(id, finalStatus, errorCode, processStarted, ended, exitCode, obs, coverage()); err != nil {
		return 1, fmt.Errorf("persist execution result (run id %s): %w", id, err)
	}
	if err := secureDatabaseFiles(store.Path()); err != nil {
		return 1, fmt.Errorf("secure local database files after capture: %w", err)
	}
	observePhase(opts.phaseObserver, "sqlite_finish_and_secure", finishStarted)
	if interrupted {
		if errorCode == "timeout" {
			fmt.Fprintf(opts.Stderr, "noobug: command exceeded timeout %s\n", opts.Timeout)
		}
		if containmentErr != nil {
			return 1, fmt.Errorf("could not terminate the owned process tree: %w", containmentErr)
		}
		return 130, nil
	}
	if waitErr != nil && exitCode == nil {
		return 1, fmt.Errorf("command wait failed: %w", waitErr)
	}
	if exitCode != nil {
		return *exitCode, nil
	}
	return 0, nil
}

func startProcessSampler(root ProcessIdentity) (func() []ProcessObservation, func() string, func()) {
	var mu sync.Mutex
	items := map[string]ProcessObservation{}
	complete := true
	if root.PID <= 0 || root.StartedID == "" {
		get := func() []ProcessObservation { return nil }
		coverage := func() string { return "process identity unavailable; process tree not sampled" }
		stop := func() {}
		return get, coverage, stop
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	collect := func() {
		snapshot, ok := SnapshotProcessTree(root)
		mu.Lock()
		defer mu.Unlock()
		if !ok {
			complete = false
		}
		now := time.Now().UTC()
		for _, p := range snapshot {
			if p.PID <= 0 || p.StartedID == "" {
				complete = false
				continue
			}
			key := fmt.Sprintf("%d:%s", p.PID, p.StartedID)
			if _, exists := items[key]; exists {
				continue
			}
			items[key] = ProcessObservation{PID: p.PID, ParentPID: p.ParentPID, StartedID: p.StartedID, Name: safeName(p.Name), ObservedAt: now, Certainty: "observed"}
		}
	}
	collect()
	go func() {
		defer close(done)
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				collect()
			case <-stop:
				return
			}
		}
	}()
	var once sync.Once
	stopFn := func() { once.Do(func() { close(stop) }); <-done }
	get := func() []ProcessObservation {
		mu.Lock()
		defer mu.Unlock()
		out := make([]ProcessObservation, 0, len(items))
		for _, p := range items {
			out = append(out, p)
		}
		return out
	}
	coverageFn := func() string {
		mu.Lock()
		defer mu.Unlock()
		if !complete {
			return "sampled /proc or process snapshot; incomplete visibility; short-lived descendants may be missed"
		}
		return "sampled process tree; descendants shorter than 250ms may be missed; not a complete trace"
	}
	return get, coverageFn, stopFn
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

func safeName(s string) string {
	s = filepath.Base(strings.TrimSpace(s))
	if s == "." || s == string(filepath.Separator) {
		return ""
	}
	if len(s) > 255 {
		s = s[:255]
	}
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
	return s
}

func repositoryContext(cwd string) (string, bool, bool) {
	git, err := exec.LookPath("git")
	if err != nil {
		return "", false, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 750*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, git, "-c", "core.fsmonitor=false", "-C", cwd, "rev-parse", "--verify", "HEAD")
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil {
		return "", false, false
	}
	commit := strings.TrimSpace(string(out))
	if len(commit) < 40 || len(commit) > 64 {
		return "", false, false
	}
	for _, r := range commit {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return "", false, false
		}
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 750*time.Millisecond)
	defer cancel2()
	status := exec.CommandContext(ctx2, git, "-c", "core.fsmonitor=false", "-C", cwd, "status", "--porcelain", "--untracked-files=no")
	status.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	var limited cappedBuffer
	limited.limit = 64 * 1024
	status.Stdout = &limited
	if err := status.Run(); err != nil || limited.overflow {
		return commit, false, false
	}
	return strings.ToLower(commit), limited.Len() > 0, true
}

type cappedBuffer struct {
	b        []byte
	limit    int
	overflow bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if len(c.b)+len(p) > c.limit {
		c.overflow = true
		remain := c.limit - len(c.b)
		if remain > 0 {
			c.b = append(c.b, p[:remain]...)
		}
		return len(p), nil
	}
	c.b = append(c.b, p...)
	return len(p), nil
}
func (c *cappedBuffer) Len() int { return len(c.b) }
