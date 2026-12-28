package domain

import "strings"

// Redact removes content and arbitrary metadata before storage, notifications,
// exports or trace responses. Technical IDs, project, model and tool names stay.
func (t *Trace) Redact() {
	t.UserPrompt = ""
	t.UserOutput = ""
	t.Name = "Agent turn"
	t.UserID = ""
	t.Metadata = nil
	t.Tags = nil
	t.RootSpan = nil
	for _, p := range t.Spans {
		if p == nil {
			continue
		}
		p.Name = string(p.Kind)
		if p.Kind == SpanKindWorkflow && strings.HasPrefix(p.ID, "agent_") {
			p.Name = "Subagent " + p.ID[6:min(14, len(p.ID))]
		}
		p.Metadata = nil
		p.ErrorMsg = ""
		p.Message = ""
		p.Children = nil
		if p.Tool != nil {
			p.Tool.Input = ""
			p.Tool.Output = ""
			p.Name = p.Tool.Name
		}
		if p.Model != "" && p.Kind == SpanKindGeneration {
			p.Name = p.Model
		}
	}
}
