package domain

// Discard text before storage. Leave technical identifiers for correlation.
func (t *Trace) Redact() {
	t.Name = "Claude Code turn"
	t.UserPrompt = ""
	t.UserOutput = ""
	t.UserID = ""
	t.Tags = nil
	t.Metadata = nil
	t.RootSpan = nil
	for _, p := range t.Spans {
		p.Metadata = nil
		p.ErrorMsg = ""
		p.Children = nil
		p.Name = string(p.Kind)
		if p.Model != "" {
			p.Name = p.Model
		}
		if p.Tool != nil {
			p.Tool.Input = ""
			p.Tool.Output = ""
			p.Name = p.Tool.Name
		}
	}
}
