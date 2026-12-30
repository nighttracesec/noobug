package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/nighttracesec/noobug/internal/noobug"
)

var version = "0.1.0-dev"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, stderr io.Writer) int {
	if len(args) == 0 {
		printHelp(out)
		return 0
	}
	if args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		if len(args) > 1 {
			printCommandHelp(args[1], out)
		} else {
			printHelp(out)
		}
		return 0
	}
	if args[0] == "version" || args[0] == "--version" || args[0] == "-V" {
		fmt.Fprintf(out, "NOOBUG %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return 0
	}
	command := args[0]
	args = args[1:]
	if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
		printCommandHelp(command, out)
		return 0
	}
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(stderr)
	var dbPath string
	fs.StringVar(&dbPath, "db", "", "SQLite evidence path (defaults to the per-user local data directory)")
	var timeout time.Duration
	var statusFilter string
	var sinceText string
	var limit int
	var outPath string
	var apply bool
	var older string
	var tracePath string
	var eventsPath string
	var stderrPath string
	switch command {
	case "capture":
		fs.DurationVar(&timeout, "timeout", 0, "interrupt the command after this duration (for example 2m)")
		fs.StringVar(&stderrPath, "stderr-file", "", "also save child stderr to a new local file")
	case "runs":
		fs.StringVar(&statusFilter, "status", "", "filter by status")
		fs.StringVar(&sinceText, "since", "", "include runs started in this duration (for example 24h or 7d)")
		fs.IntVar(&limit, "limit", 100, "maximum records (1-1000)")
	case "export":
		fs.StringVar(&outPath, "out", "", "write a portable JSON evidence file (stdout if omitted)")
	case "diagnose":
		fs.StringVar(&tracePath, "trace", "", "read a supplied stack trace file")
	case "trace":
		fs.StringVar(&eventsPath, "events", "", "read supplied newline-delimited span events")
	case "import": // positional evidence file
	case "prune":
		fs.StringVar(&older, "older-than", "30d", "retention age (for example 30d or 720h)")
		fs.BoolVar(&apply, "apply", false, "delete the listed records; without this flag only preview")
	case "inspect", "compare", "doctor":
	default:
		fmt.Fprintf(stderr, "noobug: unknown command %q\n", command)
		printHelp(stderr)
		return 2
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	args = fs.Args()
	if command == "capture" {
		if len(args) > 0 && args[0] == "--" {
			args = args[1:]
		}
		store, err := noobug.OpenStore(dbPath)
		if err != nil {
			fmt.Fprintf(stderr, "noobug: open local evidence store: %v\n", err)
			return 1
		}
		defer store.Close()
		if err := store.Reconcile(); err != nil {
			fmt.Fprintf(stderr, "noobug: reconcile prior runs: %v\n", err)
			return 1
		}
		childStderr := stderr
		var saved *os.File
		if stderrPath != "" {
			saved, err = os.OpenFile(stderrPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return reportError(stderr, err)
			}
			if err = noobug.SecureExportFile(stderrPath); err != nil {
				saved.Close()
				return reportError(stderr, err)
			}
			childStderr = io.MultiWriter(stderr, saved)
		}
		code, err := noobug.CaptureCommand(store, args, noobug.CaptureOptions{Stdout: out, Stderr: childStderr, Timeout: timeout})
		if saved != nil {
			if closeErr := saved.Close(); closeErr != nil {
				return reportError(stderr, closeErr)
			}
		}
		if err != nil {
			fmt.Fprintf(stderr, "noobug: %v\n", err)
		}
		return code
	}
	store, err := noobug.OpenStore(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "noobug: open local evidence store: %v\n", err)
		return 1
	}
	defer store.Close()
	if err := store.Reconcile(); err != nil {
		fmt.Fprintf(stderr, "noobug: recover local records: %v\n", err)
		return 1
	}
	switch command {
	case "trace":
		if len(args) != 1 || eventsPath == "" {
			return usageError(stderr, "trace [--db PATH] --events FILE <run-id>")
		}
		r, _, err := store.GetRun(args[0])
		if err != nil {
			return reportError(stderr, err)
		}
		f, err := os.Open(eventsPath)
		if err != nil {
			return reportError(stderr, err)
		}
		defer f.Close()
		report, err := noobug.ReadTraceEvents(r.ID, f)
		if err != nil {
			return reportError(stderr, err)
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return reportError(stderr, err)
		}
	case "diagnose":
		if len(args) != 1 {
			return usageError(stderr, "diagnose [--db PATH] [--trace FILE] <run-id>")
		}
		r, _, err := store.GetRun(args[0])
		if err != nil {
			return reportError(stderr, err)
		}
		var trace []byte
		if tracePath != "" {
			f, err := os.Open(tracePath)
			if err != nil {
				return reportError(stderr, err)
			}
			defer f.Close()
			trace, err = io.ReadAll(io.LimitReader(f, (4<<20)+1))
			if err != nil {
				return reportError(stderr, err)
			}
			if len(trace) > 4<<20 {
				return reportError(stderr, fmt.Errorf("trace exceeds 4 MiB limit"))
			}
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(noobug.DiagnoseTrace(r, string(trace))); err != nil {
			return reportError(stderr, err)
		}
	case "runs":
		var since time.Time
		if sinceText != "" {
			d, e := parseHumanDuration(sinceText)
			if e != nil || d <= 0 {
				return usageError(stderr, "runs [--status STATUS] [--since 7d] [--limit N]")
			}
			since = time.Now().UTC().Add(-d)
		}
		runs, err := store.ListRunsSince(statusFilter, limit, since)
		if err != nil {
			return reportError(stderr, err)
		}
		if len(runs) == 0 {
			fmt.Fprintln(out, "No local execution records.")
			return 0
		}
		fmt.Fprintln(out, "ID\tSTATUS\tSTARTED (UTC)\tCOMMAND\tEXIT\tDURATION\tCOVERAGE")
		for _, r := range runs {
			exit := "unknown"
			if r.ExitCode != nil {
				exit = fmt.Sprint(*r.ExitCode)
			}
			duration := "unknown"
			if r.DurationMS != nil {
				duration = fmt.Sprintf("%d ms", *r.DurationMS)
			}
			fmt.Fprintf(out, "%s\t%s\t%s\t%s (%d args)\t%s\t%s\t%s\n", r.ID, r.Status, r.StartedAt.Format(time.RFC3339), r.Executable, r.ArgumentCount, exit, duration, r.ProcessCoverage)
		}
	case "inspect":
		if len(args) != 1 {
			return usageError(stderr, "inspect <run-id>")
		}
		r, rels, err := store.GetRun(args[0])
		if err != nil {
			return reportError(stderr, err)
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(struct {
			Run       noobug.Run        `json:"run"`
			Relations []noobug.Relation `json:"relations"`
		}{r, rels}); err != nil {
			return reportError(stderr, err)
		}
	case "compare":
		if len(args) != 2 {
			return usageError(stderr, "compare <run-id-a> <run-id-b>")
		}
		a, _, err := store.GetRun(args[0])
		if err != nil {
			return reportError(stderr, err)
		}
		b, _, err := store.GetRun(args[1])
		if err != nil {
			return reportError(stderr, err)
		}
		printComparison(out, a, b)
	case "export":
		if len(args) != 1 {
			return usageError(stderr, "export [--out path] <run-id>")
		}
		envelope, err := store.Export(args[0])
		if err != nil {
			return reportError(stderr, err)
		}
		raw, err := json.MarshalIndent(envelope, "", "  ")
		if err != nil {
			return reportError(stderr, err)
		}
		raw = append(raw, '\n')
		if outPath == "" {
			if _, err := out.Write(raw); err != nil {
				return reportError(stderr, err)
			}
		} else if err := atomicWrite(outPath, raw); err != nil {
			return reportError(stderr, err)
		}
	case "import":
		if len(args) != 1 {
			return usageError(stderr, "import <evidence.json>")
		}
		file, err := os.Open(args[0])
		if err != nil {
			return reportError(stderr, err)
		}
		defer file.Close()
		if info, err := file.Stat(); err != nil {
			return reportError(stderr, err)
		} else if info.Size() > 64<<20 {
			return reportError(stderr, fmt.Errorf("evidence file exceeds 64 MiB limit"))
		}
		raw, err := io.ReadAll(io.LimitReader(file, (64<<20)+1))
		if err != nil {
			return reportError(stderr, err)
		}
		if len(raw) > 64<<20 {
			return reportError(stderr, fmt.Errorf("evidence file exceeds 64 MiB limit"))
		}
		if err := rejectDuplicateJSONKeys(raw); err != nil {
			return reportError(stderr, fmt.Errorf("invalid evidence document: %w", err))
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		var envelope noobug.ExportEnvelope
		if err := dec.Decode(&envelope); err != nil {
			return reportError(stderr, fmt.Errorf("invalid evidence document: %w", err))
		}
		if err := ensureEOF(dec); err != nil {
			return reportError(stderr, err)
		}
		if err := store.Import(envelope); err != nil {
			return reportError(stderr, err)
		}
		fmt.Fprintf(out, "Imported execution %s.\n", envelope.Payload.Run.ID)
	case "prune":
		duration, err := parseHumanDuration(older)
		if err != nil || duration <= 0 {
			return usageError(stderr, "prune --older-than 30d [--apply] (Go duration units such as 720h are accepted)")
		}
		cutoff := time.Now().UTC().Add(-duration)
		count, err := store.Prune(cutoff, apply)
		if err != nil {
			return reportError(stderr, err)
		}
		if apply {
			fmt.Fprintf(out, "Deleted %d completed/unknown records older than %s.\n", count, cutoff.Format(time.RFC3339))
		} else {
			fmt.Fprintf(out, "Dry run: %d completed/unknown records would be deleted before %s. Use --apply to remove them.\n", count, cutoff.Format(time.RFC3339))
		}
	case "doctor":
		integrity, err := store.IntegrityCheck()
		if err != nil {
			return reportError(stderr, err)
		}
		sqlite, err := store.SQLiteVersion()
		if err != nil {
			return reportError(stderr, err)
		}
		if integrity != "ok" {
			fmt.Fprintf(out, "SQLite integrity: %s\n", integrity)
			return 1
		}
		fmt.Fprintf(out, "NOOBUG %s\nPlatform: %s/%s\nSQLite: %s\nDatabase: %s\nIntegrity: %s\nCapture: explicit command wrapper; no args/env/stdout/stderr or file contents persisted\nProcess tree: sampled and partial\nNetwork: no telemetry or remote upload\n", version, runtime.GOOS, runtime.GOARCH, sqlite, store.Path(), integrity)
	default:
		return usageError(stderr, command)
	}
	return 0
}

func rejectDuplicateJSONKeys(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	nodes := 0
	var parseValue func(int) error
	parseValue = func(depth int) error {
		if depth > 128 {
			return fmt.Errorf("JSON nesting exceeds 128 levels")
		}
		nodes++
		if nodes > 1_000_000 {
			return fmt.Errorf("JSON contains too many values")
		}
		token, err := dec.Token()
		if err != nil {
			return err
		}
		delim, isDelim := token.(json.Delim)
		if !isDelim {
			return nil
		}
		switch delim {
		case '{':
			seen := make(map[string]struct{})
			for dec.More() {
				keyToken, err := dec.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok {
					return fmt.Errorf("JSON object key is not a string")
				}
				if _, duplicate := seen[key]; duplicate {
					return fmt.Errorf("duplicate JSON object key %q", key)
				}
				seen[key] = struct{}{}
				if err := parseValue(depth + 1); err != nil {
					return err
				}
			}
			end, err := dec.Token()
			if err != nil || end != json.Delim('}') {
				return fmt.Errorf("malformed JSON object")
			}
		case '[':
			for dec.More() {
				if err := parseValue(depth + 1); err != nil {
					return err
				}
			}
			end, err := dec.Token()
			if err != nil || end != json.Delim(']') {
				return fmt.Errorf("malformed JSON array")
			}
		default:
			return fmt.Errorf("unexpected JSON delimiter %q", delim)
		}
		return nil
	}
	if err := parseValue(0); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("trailing JSON value")
		}
		return err
	}
	return nil
}

func printComparison(w io.Writer, a, b noobug.Run) {
	type diff struct {
		field       string
		left, right string
	}
	var diffs []diff
	add := func(name, x, y string) {
		if x != y {
			diffs = append(diffs, diff{name, x, y})
		}
	}
	add("status", a.Status, b.Status)
	add("platform", a.Platform+"/"+a.Architecture, b.Platform+"/"+b.Architecture)
	add("executable", a.Executable, b.Executable)
	add("argument_count", fmt.Sprint(a.ArgumentCount), fmt.Sprint(b.ArgumentCount))
	add("repository_commit", unknown(a.RepositoryCommit), unknown(b.RepositoryCommit))
	add("workspace_identity_sha256", a.WorkspaceIdentity, b.WorkspaceIdentity)
	add("process_coverage", a.ProcessCoverage, b.ProcessCoverage)
	add("exit_code", intPointer(a.ExitCode), intPointer(b.ExitCode))
	add("duration_ms", int64Pointer(a.DurationMS), int64Pointer(b.DurationMS))
	add("process_observation_count", fmt.Sprint(len(a.ProcessObservations)), fmt.Sprint(len(b.ProcessObservations)))
	fmt.Fprintf(w, "Comparison %s → %s\n", a.ID, b.ID)
	if len(diffs) == 0 {
		fmt.Fprintln(w, "No differences in fields recorded by NOOBUG.")
	} else {
		fmt.Fprintln(w, "Observed differences (they do not establish causation):")
		for _, d := range diffs {
			fmt.Fprintf(w, "- %s: %s → %s\n", d.field, d.left, d.right)
		}
	}
}
func intPointer(v *int) string {
	if v == nil {
		return "unknown"
	}
	return fmt.Sprint(*v)
}
func int64Pointer(v *int64) string {
	if v == nil {
		return "unknown"
	}
	return fmt.Sprint(*v)
}
func unknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}
func atomicWrite(path string, data []byte) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(abs)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".noobug-export-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if runtime.GOOS != "windows" {
		if err := f.Chmod(0600); err != nil {
			f.Close()
			return err
		}
	}
	if err := noobug.SecureExportFile(temp); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(temp, abs)
}
func ensureEOF(dec *json.Decoder) error {
	var extra any
	err := dec.Decode(&extra)
	if !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("trailing JSON value")
		}
		return err
	}
	return nil
}

func parseHumanDuration(value string) (time.Duration, error) {
	value = strings.TrimSpace(strings.ToLower(value))
	if strings.HasSuffix(value, "d") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(value, "d"), 64)
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("invalid days")
		}
		return time.Duration(n * float64(24*time.Hour)), nil
	}
	if strings.HasSuffix(value, "w") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(value, "w"), 64)
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("invalid weeks")
		}
		return time.Duration(n * float64(7*24*time.Hour)), nil
	}
	return time.ParseDuration(value)
}
func usageError(w io.Writer, usage string) int { fmt.Fprintf(w, "usage: noobug %s\n", usage); return 2 }
func reportError(w io.Writer, err error) int   { fmt.Fprintf(w, "noobug: %v\n", err); return 1 }

func printHelp(w io.Writer) {
	fmt.Fprint(w, `NOOBUG — local execution evidence

Usage:
  noobug capture [--db PATH] [--timeout DURATION] [--stderr-file FILE] -- COMMAND [ARG...]
  noobug runs [--db PATH] [--status STATUS] [--limit N]
  noobug inspect [--db PATH] RUN_ID
  noobug diagnose [--db PATH] [--trace FILE] RUN_ID
  noobug trace [--db PATH] --events FILE RUN_ID
  noobug compare [--db PATH] RUN_ID_A RUN_ID_B
  noobug export [--db PATH] [--out FILE] RUN_ID
  noobug import [--db PATH] FILE
  noobug prune [--db PATH] [--older-than 720h] [--apply]
  noobug doctor [--db PATH]
  noobug version

The command after capture is started directly; no shell is inserted.
By default NOOBUG stores only local, minimized metadata. It does not save
argument values, environment values, stdout/stderr, file contents, or memory.
Use --help after a command for command-specific details.
`)
}
func printCommandHelp(command string, w io.Writer) {
	switch command {
	case "capture":
		fmt.Fprintln(w, "capture [--db PATH] [--timeout DURATION] [--stderr-file FILE] -- COMMAND [ARG...]\nRun an explicit child command. Stderr is saved only when requested, to a new file. A timeout or caught interrupt yields status interrupted.")
	case "runs":
		fmt.Fprintln(w, "runs [--db PATH] [--status STATUS] [--since 7d] [--limit N]\nList local records. Status values: running, success, failure, spawn_failed, interrupted, abandoned, unknown.")
	case "inspect":
		fmt.Fprintln(w, "inspect [--db PATH] RUN_ID\nPrint sanitized evidence as JSON, including certainty and process sampling limits.")
	case "diagnose":
		fmt.Fprintln(w, "diagnose [--db PATH] [--trace FILE] RUN_ID\nReport observed stack locations and a tentative candidate. Trace contents are not saved.")
	case "trace":
		fmt.Fprintln(w, "trace [--db PATH] --events FILE RUN_ID\nCorrelate supplied JSONL spans. Events are not saved.")
	case "compare":
		fmt.Fprintln(w, "compare [--db PATH] RUN_ID_A RUN_ID_B\nCompare recorded fields. Differences are not causal proof.")
	case "export":
		fmt.Fprintln(w, "export [--db PATH] [--out FILE] RUN_ID\nWrite portable JSON with a SHA-256 integrity digest. The digest is not a signature.")
	case "import":
		fmt.Fprintln(w, "import [--db PATH] FILE\nValidate schema and digest; imported records never overwrite existing IDs.")
	case "prune":
		fmt.Fprintln(w, "prune [--db PATH] [--older-than 30d] [--apply]\nPreview by default. --apply deletes completed records older than the cutoff; running records are retained.")
	case "doctor":
		fmt.Fprintln(w, "doctor [--db PATH]\nCheck SQLite integrity and display platform and capture limitations.")
	default:
		printHelp(w)
	}
}
