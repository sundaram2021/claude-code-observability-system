package coach

import "testing"

func TestHookDurationAndToolCategories(t *testing.T) {
	e := New(10, Policy{}, nil)
	ev := Event{Kind: "SessionStart", Project: "project", Session: "s"}
	e.Handle(ev)
	ev.Kind, ev.Tool, ev.Call = "PostToolUse", "Read", "one"
	e.Handle(ev)
	e.Handle(ev)
	first := e.Reports()[0]
	ev.Tool, ev.Call = "custom", "two"
	e.Handle(ev)
	ev.Kind = "SessionEnd"
	e.Handle(ev)
	r := e.Reports()[0]
	if first.ToolCounts["Other"] != 0 || r.Tools != 2 || r.ToolCounts["Read"] != 1 || r.ToolCounts["Other"] != 1 || r.Ended < r.Started || r.Started <= 0 {
		t.Fatal(r)
	}
	ev.Kind = "SessionStart"
	e.Handle(ev)
	if r = e.Reports()[0]; r.Ended != 0 || r.Finished {
		t.Fatal(r)
	}
}
