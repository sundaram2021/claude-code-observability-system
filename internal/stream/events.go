// Package stream adapts newline-delimited events from non-interactive CLIs.
// It never reads user histories or starts an agent.
package stream

import (
	"encoding/json"
	"github.com/claude-code/observability/internal/domain"
	"time"
)

type usage struct {
	Input       int              `json:"input_tokens"`
	Output      int              `json:"output_tokens"`
	Cached      int              `json:"cached_input_tokens"`
	Written     int              `json:"cache_write_input_tokens"`
	GeminiCache int              `json:"cached"`
	Duration    int              `json:"duration_ms"`
	Models      map[string]usage `json:"models"`
}

func (u usage) tokens() domain.TokenUsage {
	read := max(u.Cached, u.GeminiCache)
	return domain.TokenUsage{InputTokens: max(0, u.Input-read-u.Written), OutputTokens: u.Output, CacheReadInputTokens: read, CacheCreationInputTokens: u.Written}
}

type event struct {
	Type, Model, Status, Content, Role, Output, Severity string
	Timestamp                                            json.RawMessage
	SessionID                                            string
	Thread                                               string `json:"thread_id"`
	Session                                              string `json:"session_id"`
	ToolName                                             string `json:"tool_name"`
	ToolID                                               string `json:"tool_id"`
	Parameters                                           json.RawMessage
	Usage, Stats                                         usage
	Item                                                 struct {
		ID, Type, Command, Text, Status, Tool string
		Output                                string   `json:"aggregated_output"`
		Exit                                  int      `json:"exit_code"`
		Receivers                             []string `json:"receiver_thread_ids"`
	}
	Part struct {
		ID, Tool, Text, SessionID, ModelID, MessageID string
		Cost                                          float64
		Tokens                                        struct {
			Input, Output, Reasoning int
			Cache                    struct{ Read, Write int }
		}
		State struct {
			Status, Output, Error string
			Input                 json.RawMessage
			Metadata              struct{ Exit int }
			Time                  struct{ Start, End int64 }
		}
	}
}

func (e event) when() time.Time {
	var t time.Time
	if json.Unmarshal(e.Timestamp, &t) == nil && !t.IsZero() {
		return t
	}
	var n int64
	if json.Unmarshal(e.Timestamp, &n) == nil && n > 0 {
		return time.UnixMilli(n)
	}
	return time.Now()
}

type call struct {
	at          time.Time
	name, input string
}
type decoder struct {
	source, session, model, run string
	turn, line                  int
	start                       time.Time
	calls                       map[string]call
	capture                     bool
}

func first(options ...string) string {
	for _, s := range options {
		if s != "" {
			return s
		}
	}
	return ""
}
func clip(s string) string { return s[:min(len(s), 8192)] }
func (d *decoder) tool(p *domain.Span, c call, out string, exit int, failed bool) {
	p.Kind = domain.SpanKindTool
	p.Name = first(c.name, "tool")
	p.Tool = &domain.ToolCall{Name: p.Name, IsError: failed || exit != 0, ExitCode: exit}
	if !c.at.IsZero() {
		p.StartTime = c.at
	}
	if p.Tool.IsError {
		p.Status = domain.StatusError
	}
	if d.capture {
		p.Tool.Input = clip(c.input)
		p.Tool.Output = clip(out)
	}
}
