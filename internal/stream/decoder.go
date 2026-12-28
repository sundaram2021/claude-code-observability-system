package stream

import (
	"fmt"
	"strconv"
	"time"

	"github.com/claude-code/observability/internal/domain"
)

func (d *decoder) decode(e event) *domain.Trace {
	d.line++
	at := e.when()
	if d.start.IsZero() {
		d.start = at
	}
	if e.Model != "" {
		d.model = e.Model
	}
	if id := first(e.Thread, e.SessionID, e.Part.SessionID); id != "" {
		d.session = id
	}
	if e.Type == "turn.started" {
		d.turn++
		d.start = at
		return nil
	}
	id := d.source + "-" + d.run + "-" + strconv.Itoa(d.turn)
	session := d.source + "-" + first(d.session, d.run)
	t := &domain.Trace{ID: id, SessionID: session, Project: d.source, Name: d.source + " turn", StartTime: d.start, EndTime: at}
	p := &domain.Span{ID: fmt.Sprintf("%s-%d", id, d.line), TraceID: id, SessionID: session, ParentID: id, StartTime: at, EndTime: at, Kind: domain.SpanKindEvent, Name: e.Type, Status: domain.StatusSuccess}
	root := &domain.Span{ID: id, TraceID: id, SessionID: session, Kind: domain.SpanKindWorkflow, Name: d.source, StartTime: d.start, EndTime: at, Status: domain.StatusSuccess}
	t.Spans = []*domain.Span{root, p}
	if e.Type == "error" || e.Type == "turn.failed" {
		if e.Severity == "warning" && d.turn == 0 && d.source == "codex" {
			return nil
		}
		if e.Severity != "warning" {
			p.Status = domain.StatusError
		}
		return t
	}
	switch d.source {
	case "codex":
		item := e.Item
		switch e.Type {
		case "item.started":
			c := call{at: at, name: first(item.Tool, item.Type)}
			if d.capture {
				c.input = clip(first(item.Command, payload(item.Arguments)))
			}
			d.calls[item.ID] = c
			return nil
		case "item.completed":
			c := d.calls[item.ID]
			delete(d.calls, item.ID)
			c.name = first(item.Tool, item.Type, c.name)
			if d.capture && c.input == "" {
				c.input = first(item.Command, payload(item.Arguments))
			}
			if item.ID != "" {
				p.ID = id + "-" + item.ID
			}
			switch item.Type {
			case "agent_message":
				p.Name = "Response"
				if d.capture {
					t.UserOutput = clip(item.Text)
					p.Message = t.UserOutput
				}
			case "command_execution", "mcp_tool_call", "collab_tool_call", "file_change", "web_search", "dynamic_tool_call":
				failed := item.Status == "failed" || payload(item.Error) != ""
				output := item.Output
				if d.capture {
					output = first(output, payload(item.Error), payload(item.Result))
				}
				d.tool(p, c, output, item.Exit, failed)
				for _, child := range item.Receivers {
					t.Spans = append(t.Spans, &domain.Span{ID: "agent_" + child, ParentID: p.ID, TraceID: id, SessionID: session, Name: "Subagent", Kind: domain.SpanKindWorkflow, Status: p.Status, StartTime: p.StartTime, EndTime: at})
				}
			default:
				// Includes Codex's startup diagnostics (item.type=error).
				// Leave them on stdout without manufacturing a tool or turn.
				return nil
			}
		case "turn.completed":
			p.Kind = domain.SpanKindGeneration
			p.Model = d.model
			p.Name = "Turn usage"
			p.Tokens = e.Usage.tokens()
		default:
			return nil
		}
	case "opencode":
		part := e.Part
		if part.ID != "" {
			p.ID = id + "-" + part.ID
		}
		switch e.Type {
		case "step_start":
			return nil
		case "step_finish":
			p.Kind = domain.SpanKindGeneration
			p.Model = first(part.ModelID, d.model)
			p.Name = "Step usage"
			p.CostUSD = part.Cost
			u := part.Tokens
			p.Tokens = domain.TokenUsage{InputTokens: u.Input, OutputTokens: u.Output + u.Reasoning, CacheReadInputTokens: u.Cache.Read, CacheCreationInputTokens: u.Cache.Write}
		case "tool_use":
			s := part.State
			if s.Time.Start > 0 {
				p.StartTime = time.UnixMilli(s.Time.Start)
			}
			if s.Time.End > 0 {
				p.EndTime = time.UnixMilli(s.Time.End)
			}
			d.tool(p, call{p.StartTime, part.Tool, string(s.Input)}, first(s.Output, s.Error), s.Metadata.Exit, s.Status == "error")
		case "text":
			p.Name = "Response"
			if d.capture {
				t.UserOutput = clip(part.Text)
				p.Message = t.UserOutput
			}
		default:
			return nil
		}
	}
	root.CalculateDuration()
	return t
}
