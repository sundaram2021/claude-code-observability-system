package coach

import (
	"maps"
	"sync"
	"time"
)

// Runtime fingerprints are short-lived. Persist only the bounded reports.
type session struct {
	Report
	pattern
	branches    map[string]*pattern
	seen, prior map[uint64]bool
	agents      map[string]amount
	blocked     bool
}
type pattern struct {
	last, failed    string
	repeats, streak int
}
type amount struct {
	tokens int
	cost   float64
}
type Engine struct {
	mu     sync.Mutex
	rows   map[string]*session
	limit  int
	policy Policy
}

func New(limit int, p Policy, previous []Report) *Engine {
	e := &Engine{rows: make(map[string]*session), limit: max(1, limit), policy: p}
	for _, r := range previous {
		if len(e.rows) >= e.limit {
			break
		}
		s := e.get(r.Session)
		s.Report = r
		if s.Issues == nil {
			s.Issues = map[string]int{}
		}
	}
	return e
}
func (e *Engine) get(id string) *session {
	s := e.rows[id]
	if s == nil {
		if len(e.rows) >= e.limit {
			var oldest *session
			for _, row := range e.rows {
				if oldest == nil || row.Finished && !oldest.Finished || row.Finished == oldest.Finished && row.Updated < oldest.Updated {
					oldest = row
				}
			}
			delete(e.rows, oldest.Session)
		}
		s = &session{Report: Report{Session: id, Issues: map[string]int{}}}
		e.rows[id] = s
	}
	s.Updated = time.Now().UnixMicro()
	return s
}
func (e *Engine) Reports() []Report {
	e.mu.Lock()
	defer e.mu.Unlock()
	rows := make([]Report, 0, len(e.rows))
	for _, s := range e.rows {
		if s.Project == "" {
			continue
		}
		r := s.Report
		r.Issues = maps.Clone(r.Issues)
		r.ToolCounts = maps.Clone(r.ToolCounts)
		rows = append(rows, r)
	}
	return rows
}
func (e *Engine) View() View { return BuildView(e.policy, e.Reports()) }

func (e *Engine) Handle(ev Event) map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := map[string]any{}
	s := e.get(ev.Session)
	if s.Project == "" {
		s.Project = ev.Project
	}
	advice := ""
	switch ev.Kind {
	case "SessionStart":
		if s.Started == 0 {
			s.Started = s.Updated
		}
		s.Ended = 0
		if s.Tools == 0 {
			s.Active = ev.Active
		}
		s.Finished = false
		if len(s.Active) > 0 {
			for _, l := range Lessons {
				if s.Active[l.ID] != "" {
					advice += l.Advice + " "
					if s.Active[l.ID] == "script" {
						advice += "When appropriate, run sh .claude/observe-test.sh from the project root. "
					}
				}
			}
		}
	case "PostToolUse", "PostToolUseFailure":
		s.Finished = false
		advice = s.tool(ev)
	case "PostCompact":
		s.Context = 0
		s.ContextLevel = 0
		s.LastUsage = time.Now().UnixNano()
		s.pattern = pattern{}
		s.branches = nil
		return out
	case "Stop", "SessionEnd":
		if ev.Claim && s.Verification != "passed" {
			s.Issues["claim"] = 1
		}
		missing := s.Edits > 0 && s.Verification != "passed"
		if missing {
			s.Issues["verify"] = 1
			if ev.Kind == "Stop" && s.Active["verify"] == "hook" && !s.blocked && !ev.Continued {
				out["decision"] = "block"
				out["reason"] = lesson("verify").Advice
				s.blocked = true
			}
		}
		s.Finished = out["decision"] == nil
		if ev.Kind == "SessionEnd" {
			s.Ended = s.Updated
			s.seen = nil
			s.prior = nil
			s.branches = nil
			s.streak = 0
			s.repeats = 0
			s.agents = nil
			return out
		}
		if s.Tools+s.Tokens > 0 || ev.Claim {
			out["systemMessage"] = s.Summary()
		}
	default:
		return out
	}
	if warning := s.warnings(e.policy); warning != "" {
		advice += warning
	}
	if advice != "" {
		if ev.Kind != "Stop" {
			out["hookSpecificOutput"] = map[string]string{"hookEventName": ev.Kind, "additionalContext": advice}
		}
		if prev, ok := out["systemMessage"].(string); ok {
			advice = prev + "\n" + advice
		}
		out["systemMessage"] = advice
	}
	return out
}
