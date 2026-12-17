//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestAtomicExportAppliesPrivateACL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export evidence ñ.json")
	if err := atomicWrite(path, []byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	sddl := sd.String()
	for _, broadSID := range []string{";;;WD)", ";;;AU)", ";;;BU)", ";;;IU)"} {
		if strings.Contains(sddl, broadSID) {
			t.Fatalf("broad principal %q in export ACL: %s", broadSID, sddl)
		}
	}
}
