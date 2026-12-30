package noobug

import (
	"strings"
	"testing"
)

func TestReadTraceEvents(t *testing.T) {
	input := `{"trace_id":"t","span_id":"a","parent_span_id":"b","service":"api","start":"2026-01-01T00:00:00Z","end":"2026-01-01T00:00:01Z"}
{"trace_id":"t","span_id":"b","parent_span_id":"a","service":"worker","start":"2026-01-01T00:00:00Z","end":"2026-01-01T00:00:01Z"}`
	r, err := ReadTraceEvents("run", strings.NewReader(input))
	if err != nil || len(r.Traces["t"]) != 2 || !strings.Contains(strings.Join(r.Warnings, " "), "parent cycle") {
		t.Fatalf("report: %+v, error: %v", r, err)
	}
	if _, err := ReadTraceEvents("run", strings.NewReader(input+"\n"+input)); err == nil {
		t.Fatal("expected duplicate error")
	}
}

func TestReadTraceMissingParent(t *testing.T) {
	input := `{"trace_id":"t","span_id":"a","parent_span_id":"missing","service":"api","start":"2026-01-01T00:00:00Z","end":"2026-01-01T00:00:01Z"}`
	r, err := ReadTraceEvents("run", strings.NewReader(input))
	if err != nil || !strings.Contains(strings.Join(r.Warnings, " "), "parent not supplied") {
		t.Fatalf("report: %+v, error: %v", r, err)
	}
}
