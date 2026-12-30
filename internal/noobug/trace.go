package noobug

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"time"
)

// Span is an application-supplied observation. Timestamps can come from different clocks.
type Span struct {
	TraceID  string    `json:"trace_id"`
	SpanID   string    `json:"span_id"`
	ParentID string    `json:"parent_span_id,omitempty"`
	Service  string    `json:"service"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Status   string    `json:"status,omitempty"`
}

type TraceReport struct {
	RunID    string            `json:"run_id"`
	Traces   map[string][]Span `json:"traces"`
	Warnings []string          `json:"warnings"`
}

// ReadTraceEvents correlates newline-delimited application spans without assuming
// synchronized clocks. Events are supplied by the caller and are never persisted.
func ReadTraceEvents(runID string, input io.Reader) (TraceReport, error) {
	r := TraceReport{RunID: runID, Traces: make(map[string][]Span), Warnings: []string{}}
	seen := make(map[string]map[string]Span)
	limited := &io.LimitedReader{R: input, N: (16 << 20) + 1}
	s := bufio.NewScanner(limited)
	s.Buffer(make([]byte, 4096), 1<<20)
	line := 0
	for s.Scan() {
		line++
		if line > 10000 {
			return r, fmt.Errorf("span limit exceeded")
		}
		var p Span
		if err := json.Unmarshal(s.Bytes(), &p); err != nil {
			return r, fmt.Errorf("line %d: %w", line, err)
		}
		if p.TraceID == "" || p.SpanID == "" || p.Service == "" || p.Start.IsZero() || p.End.IsZero() || p.End.Before(p.Start) {
			return r, fmt.Errorf("line %d: missing or invalid span fields", line)
		}
		if seen[p.TraceID] == nil {
			seen[p.TraceID] = make(map[string]Span)
		}
		if _, ok := seen[p.TraceID][p.SpanID]; ok {
			return r, fmt.Errorf("line %d: duplicate span ID in trace", line)
		}
		seen[p.TraceID][p.SpanID] = p
		r.Traces[p.TraceID] = append(r.Traces[p.TraceID], p)
	}
	if err := s.Err(); err != nil {
		return r, err
	}
	if limited.N == 0 {
		return r, fmt.Errorf("span input exceeds 16 MiB limit")
	}
	for trace, spans := range r.Traces {
		sort.SliceStable(spans, func(i, j int) bool {
			if spans[i].Start.Equal(spans[j].Start) {
				return spans[i].SpanID < spans[j].SpanID
			}
			return spans[i].Start.Before(spans[j].Start)
		})
		state := make(map[string]int)
		for _, p := range spans {
			if p.ParentID != "" {
				if _, ok := seen[trace][p.ParentID]; !ok {
					r.Warnings = append(r.Warnings, fmt.Sprintf("trace %s span %s: parent not supplied", trace, p.SpanID))
				}
			}
			if state[p.SpanID] != 0 {
				continue
			}
			path := []string{}
			for id := p.SpanID; id != ""; {
				if state[id] == 2 {
					break
				}
				if state[id] == 1 {
					r.Warnings = append(r.Warnings, fmt.Sprintf("trace %s span %s: parent cycle", trace, id))
					break
				}
				current, ok := seen[trace][id]
				if !ok {
					break
				}
				state[id] = 1
				path = append(path, id)
				id = current.ParentID
			}
			for _, id := range path {
				state[id] = 2
			}
		}
	}
	sort.Strings(r.Warnings)
	r.Warnings = append(r.Warnings, "Timestamp order across services may be affected by clock skew; parent links do not prove root cause.")
	return r, nil
}
