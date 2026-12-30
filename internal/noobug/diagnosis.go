package noobug

import (
	"regexp"
	"strconv"
	"strings"
)

// Frame is a location printed in supplied evidence, not a proven cause.
type Frame struct {
	Language string `json:"language"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Function string `json:"function,omitempty"`
}

type Diagnosis struct {
	RunID       string   `json:"run_id"`
	Status      string   `json:"status"`
	Observed    []Frame  `json:"observed_locations"`
	Probable    *Frame   `json:"probable_origin,omitempty"`
	Confirmed   bool     `json:"cause_confirmed"`
	Limitations []string `json:"limitations"`
}

var (
	pythonFrame = regexp.MustCompile(`^\s*File "(.+)", line ([0-9]+)(?:, in (.+))?\s*$`)
	jsFrame     = regexp.MustCompile(`^\s*at\s+(?:(.*?)\s+\()?((?:[A-Za-z]:[\\/]|/|\.{1,2}[\\/])[^()\r\n]*?):([0-9]+):[0-9]+\)?\s*$`)
	goFrame     = regexp.MustCompile(`^\s+(.+\.go):([0-9]+)(?:\s+\+0x[0-9a-fA-F]+)?\s*$`)
)

// DiagnoseTrace recognizes common printed stack frames. It does not execute or
// persist the supplied trace. A candidate is only a location to investigate.
func DiagnoseTrace(run Run, trace string) Diagnosis {
	d := Diagnosis{RunID: run.ID, Status: run.Status, Observed: []Frame{}, Limitations: []string{
		"Stack locations are observations, not proof of causation.",
		"Only recognized frames in the supplied text are available.",
	}}
	for _, line := range strings.Split(trace, "\n") {
		line = strings.TrimSuffix(line, "\r")
		var f Frame
		var n string
		if m := pythonFrame.FindStringSubmatch(line); m != nil {
			f = Frame{Language: "python", File: m[1], Function: m[3]}
			n = m[2]
		} else if m := jsFrame.FindStringSubmatch(line); m != nil {
			f = Frame{Language: "javascript", File: m[2], Function: m[1]}
			n = m[3]
		} else if m := goFrame.FindStringSubmatch(line); m != nil {
			f = Frame{Language: "go", File: strings.TrimSpace(m[1])}
			n = m[2]
		} else {
			continue
		}
		v, err := strconv.Atoi(n)
		if err != nil || v <= 0 {
			continue
		}
		f.Line = v
		d.Observed = append(d.Observed, f)
		if len(d.Observed) >= 1000 {
			d.Limitations = append(d.Limitations, "Frame limit reached.")
			break
		}
	}
	if len(d.Observed) > 0 {
		// Python prints the innermost frame last. Go and JS usually print it first.
		idx := 0
		if d.Observed[0].Language == "python" {
			idx = len(d.Observed) - 1
		}
		candidate := d.Observed[idx]
		d.Probable = &candidate
		d.Limitations = append(d.Limitations, "Candidate uses stack order only and may be library code or a symptom.")
	} else {
		d.Limitations = append(d.Limitations, "No supported stack frames were found.")
	}
	return d
}
