package coach

import "hash/maphash"

var dedupSeed = maphash.MakeSeed()

// Cap fingerprints per live session. A successful action, a changed input
// or a different error breaks a failure streak.
func (s *session) duplicate(id string) bool {
	if id == "" {
		return false
	}
	key := maphash.String(dedupSeed, id)
	if s.seen[key] || s.prior[key] {
		return true
	}
	if len(s.seen) >= 128 || s.seen == nil {
		s.prior = s.seen
		s.seen = make(map[uint64]bool)
	}
	s.seen[key] = true
	return false
}
func (s *session) tool(ev Event) string {
	if ev.Interrupted || s.duplicate(ev.Call) {
		return ""
	}
	lane := &s.pattern
	if ev.Agent != "" {
		if s.branches == nil {
			s.branches = map[string]*pattern{}
		}
		if s.branches[ev.Agent] == nil && len(s.branches) < 64 {
			s.branches[ev.Agent] = &pattern{}
		}
		if a := s.branches[ev.Agent]; a != nil {
			lane = a
		}
	}
	s.Tools++
	// Use the same small set of categories on every input path.
	name := ev.Tool
	switch name {
	case "Bash", "PowerShell", "Read", "Edit", "Write", "MultiEdit", "NotebookEdit":
	default:
		name = "Other"
	}
	if s.ToolCounts == nil {
		s.ToolCounts = make(map[string]int)
	}
	s.ToolCounts[name]++
	if ev.Test {
		s.Tests++
	}
	if ev.Kind == "PostToolUseFailure" {
		s.Failures++
		if ev.Test {
			s.Verification = "failed"
		}
		lane.repeats = 0
		if lane.failed != ev.Action {
			lane.streak = 0
		}
		lane.failed = ev.Action
		lane.streak++
		if lane.streak == 2 && ev.Action != "" {
			id := ev.Failure
			if id != "path" && id != "missing" {
				id = "retry"
			}
			s.Issues[id]++
			return lesson(id).Advice
		}
		return ""
	}
	lane.streak = 0
	if ev.Edit {
		s.Edits++
		s.Verification = "unverified"
		s.blocked = false
	}
	if ev.Test {
		s.Verification = "passed"
		delete(s.Issues, "verify")
		delete(s.Issues, "claim")
	}
	if lane.last != ev.Action {
		lane.repeats = 0
	}
	lane.last = ev.Action
	lane.repeats++
	if lane.repeats == 3 && ev.Action != "" && !ev.Test {
		var id string
		switch ev.Tool {
		case "Read":
			id = "read"
		case "Bash", "PowerShell":
			id = "command"
		default:
			return ""
		}
		s.Issues[id]++
		return lesson(id).Advice
	}
	return ""
}
