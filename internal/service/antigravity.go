package service

import (
	"strconv"
	"time"

	"github.com/claude-code/observability/internal/antigravity"
	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
)

// IngestIDE joins lifecycle events using the retained turn itself. This also
// works across collector restarts and needs no per-conversation timers or cache.
func (s *TraceService) IngestIDE(e antigravity.Event, now time.Time) error {
	if !e.Valid() {
		return repository.ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	session := "antigravity-ide-" + e.Root
	rows, _, err := s.repo.ListTraces(domain.TraceFilter{SessionID: session, Limit: 1})
	if err != nil {
		return err
	}
	var active *domain.Trace
	if len(rows) > 0 {
		for _, p := range rows[0].Spans {
			if p.ID == rows[0].ID && p.Kind == domain.SpanKindWorkflow && p.Status == domain.StatusRunning {
				active = rows[0]
				break
			}
		}
	}
	t := &domain.Trace{SessionID: session, Project: "Antigravity IDE", Name: "Agent turn", EndTime: now, UsageUnavailable: true}
	if active == nil {
		// Terminal notifications can be retried after the turn has closed.
		// A new turn must have a start event.
		if e.Kind == "Stop" || e.Kind == "PostToolUse" || e.Kind == "PostInvocation" {
			return nil
		}
		t.ID, t.StartTime = generateID("ide_"), now
	} else {
		t.ID, t.StartTime = active.ID, active.StartTime
	}
	// Each hook supplies only the current path. MergeFrom retains completed
	// siblings, including concurrent calls from other subagents.
	add := func(id, parent, name string, kind domain.SpanKind) *domain.Span {
		p := &domain.Span{
			ID: id, ParentID: parent, Name: name, Kind: kind, Status: domain.StatusRunning,
			TraceID: t.ID, SessionID: session, StartTime: now, EndTime: now,
		}
		t.Spans = append(t.Spans, p)
		return p
	}
	parent := add(t.ID, "", t.Project, domain.SpanKindWorkflow)
	parent.StartTime = t.StartTime
	if e.Conversation != e.Root {
		parent = add("agent_"+e.Conversation+"-"+t.ID, t.ID, "Subagent", domain.SpanKindWorkflow)
	} else {
		t.UserPrompt = e.Prompt
	}
	var step *domain.Span
	switch e.Kind {
	case "Stop":
		if e.Idle {
			parent.Status = domain.StatusSuccess
			if e.Failed {
				parent.Status = domain.StatusError
				parent.ErrorMsg = e.Output
			}
		}
	case "PreInvocation", "PostInvocation":
		step = add(parent.ID+"-model-"+strconv.Itoa(e.Invocation)+"-"+strconv.Itoa(e.Step), parent.ID, "Model call", domain.SpanKindGeneration)
		step.Model = e.Model
		if e.Model != "" {
			step.Name = e.Model
		}
	case "PreToolUse", "PostToolUse":
		key := "call-" + e.CallID
		if e.CallID == "" {
			key = "step-" + strconv.Itoa(e.Step)
		}
		step = add(parent.ID+"-"+key, parent.ID, e.ToolName, domain.SpanKindTool)
		step.Tool = &domain.ToolCall{Name: e.ToolName, Input: e.Input, Output: e.Output, IsError: e.Failed}
	}
	if step != nil && (e.Kind == "PostInvocation" || e.Kind == "PostToolUse") {
		step.Status = domain.StatusSuccess
		if e.Failed {
			step.Status = domain.StatusError
			step.ErrorMsg = e.Output
		}
		if active != nil {
			for _, old := range active.Spans {
				if old.ID != step.ID {
					continue
				}
				if old.Status != domain.StatusRunning {
					return nil
				}
				step.StartTime = old.StartTime
				step.CalculateDuration()
				if step.Tool != nil && old.Tool != nil && step.Tool.Input == "" {
					step.Tool.Input = old.Tool.Input
				}
				break
			}
		}
	}
	return s.ingestLocked(t)
}
