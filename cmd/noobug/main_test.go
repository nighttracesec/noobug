package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRejectDuplicateJSONKeysAndBoundNesting(t *testing.T) {
	for _, raw := range []string{
		`{"x":1,"x":2}`,
		`{"a":1,"\u0061":2}`,
		`{"outer":{"x":1,"x":2}}`,
	} {
		if err := rejectDuplicateJSONKeys([]byte(raw)); err == nil {
			t.Errorf("accepted duplicate JSON keys: %s", raw)
		}
	}
	for _, raw := range []string{
		`{"a":1,"b":{"a":2}}`,
		`[{"x":1},{"x":2}]`,
	} {
		if err := rejectDuplicateJSONKeys([]byte(raw)); err != nil {
			t.Errorf("rejected valid scoped keys %s: %v", raw, err)
		}
	}

	deep := strings.Repeat("[", 129) + "0" + strings.Repeat("]", 129)
	if err := rejectDuplicateJSONKeys([]byte(deep)); err == nil {
		t.Fatal("accepted JSON nesting beyond the configured limit")
	}
	if err := rejectDuplicateJSONKeys([]byte(`{} {}`)); err == nil {
		t.Fatal("accepted a trailing JSON value")
	}
}

func TestAtomicExportFileIsPrivateOnLinux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("POSIX permissions are Linux-specific")
	}
	path := filepath.Join(t.TempDir(), "export.json")
	if err := atomicWrite(path, []byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("export mode=%04o; want 0600", got)
	}
}
