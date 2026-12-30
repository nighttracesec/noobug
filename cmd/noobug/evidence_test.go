package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidenceChild(t *testing.T) {
	if os.Getenv("NOOBUG_TEST_EVIDENCE_CHILD") != "1" {
		return
	}
	fmt.Fprintln(os.Stderr, `  File "app.py", line 9, in work`)
	os.Exit(1)
}

func TestCaptureStderrFile(t *testing.T) {
	t.Setenv("NOOBUG_TEST_EVIDENCE_CHILD", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "stderr.txt")
	db := filepath.Join(dir, "runs.sqlite3")
	args := []string{"capture", "--db", db, "--stderr-file", path, "--", exe, "-test.run=^TestEvidenceChild$"}
	var out, stderr bytes.Buffer
	if code := run(args, &out, &stderr); code != 1 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "app.py") || !strings.Contains(stderr.String(), "app.py") {
		t.Fatalf("capture: %q, %v", data, err)
	}
	if code := run(args, &out, &stderr); code == 0 {
		t.Fatal("existing file should not be overwritten")
	}
}
