package domain

import (
	"fmt"
	"sort"
)

type Diagnosis struct {
	Failures int    `json:"failures"`
	Loop     string `json:"loop,omitempty"`
	Cause    string `json:"cause"`
	Advice   string `json:"advice"`
	Rule     string `json:"rule,omitempty"`
	Hotspot  string `json:"hotspot,omitempty"`
	Unpriced int    `json:"unpriced"`
}

// Diagnose uses only recorded outcomes. A successful call to the same tool
// breaks its failure streak. Model calls between retries do not.
func Diagnose(traces []*Trace) Diagnosis {
	d := Diagnosis{Cause: "No failed steps detected", Advice: "Inspect the timeline to see where time went."}
	var steps []*Span
	for _, t := range traces {
		steps = append(steps, t.Spans...)
	}
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].StartTime.Before(steps[j].StartTime) })
	streak := make(map[string]int)
	highest, tokens, peak := 0, 0, 0
	for _, p := range steps {
		tokens += p.Tokens.TotalTokens
		if p.Tokens.TotalTokens > peak {
			peak = p.Tokens.TotalTokens
			d.Hotspot = fmt.Sprintf("Largest step · %s used %d tokens", p.Model, peak)
			if p.Model == "" {
				d.Hotspot = fmt.Sprintf("One step used %d tokens", peak)
			}
		}
		if p.Tokens.TotalTokens > 0 && p.CostUSD == 0 && !KnownModel(p.Model) {
			d.Unpriced++
		}
		if p.Status == StatusError {
			d.Failures++
		}
		if p.Tool == nil {
			continue
		}
		name := p.Tool.Name
		if p.Status != StatusError {
			streak[name] = 0
			continue
		}
		if d.Failures == 1 || highest == 0 {
			d.Cause = fmt.Sprintf("%s failed", name)
			if p.Tool.ExitCode != 0 {
				d.Cause += fmt.Sprintf(" with exit code %d", p.Tool.ExitCode)
			}
			d.Advice = "Check the first failed call and its inputs before retrying."
		}
		streak[name]++
		if streak[name] >= 3 && streak[name] > highest {
			highest = streak[name]
			d.Loop = fmt.Sprintf("%s failed %d times without a successful call", name, highest)
			d.Rule = fmt.Sprintf("If %s fails twice, stop repeating it. Check the first error, verify prerequisites, and change the input before retrying. Add a preflight check to the relevant script or skill.", name)
		}
	}
	if d.Failures > 0 && d.Cause == "No failed steps detected" {
		d.Cause = "A recorded step failed"
		d.Advice = "Check the first error in the replay."
	}
	if tokens > 0 {
		d.Hotspot += fmt.Sprintf(" (%.0f%% of session).", 100*float64(peak)/float64(tokens))
	}
	return d
}
