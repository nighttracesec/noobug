package noobug

import "testing"

func TestDiagnoseTrace(t *testing.T) {
	cases := []struct {
		name, trace, language, file string
		line                        int
	}{
		{"python", "  File \"app.py\", line 4, in main\n  File \"task.py\", line 9, in work", "python", "task.py", 9},
		{"javascript", "    at work (/app/task.js:12:3)", "javascript", "/app/task.js", 12},
		{"go", "\t/app/task.go:7 +0x12", "go", "/app/task.go", 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := DiagnoseTrace(Run{ID: "run"}, tc.trace)
			if d.Confirmed || d.Probable == nil || d.Probable.Language != tc.language || d.Probable.File != tc.file || d.Probable.Line != tc.line {
				t.Fatalf("unexpected diagnosis: %+v", d)
			}
		})
	}
}

func TestDiagnoseUnknown(t *testing.T) {
	d := DiagnoseTrace(Run{}, "failure without a stack")
	if d.Probable != nil || d.Confirmed || len(d.Observed) != 0 {
		t.Fatalf("unexpected diagnosis: %+v", d)
	}
}
