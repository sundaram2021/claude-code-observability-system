package coach

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/claude-code/observability/internal/domain"
)

func event(kind string) Event { return Event{Session: "s", Project: "local", Kind: kind} }
func TestFailureIdentityAndPrivacy(t *testing.T) {
	e := New(4, Policy{}, nil)
	send := func(command, err, call string) string {
		data := fmt.Sprintf(`{"hook_event_name":"PostToolUseFailure","session_id":"s","tool_name":"Bash","cwd":"/private/foo","tool_input":{"command":%q},"tool_use_id":%q,"error":%q}`, command, call, err)
		ev, ex := Decode(strings.NewReader(data))
		if ex != nil {
			t.Fatal(ex)
		}
		b, _ := json.Marshal(ev)
		for _, x := range []string{"private", command, err} {
			if strings.Contains(string(b), x) {
				t.Fatal("leaked", x)
			}
		}
		out, _ := e.Handle(ev)["systemMessage"].(string)
		return out
	}
	for i, pair := range [][2]string{{"task one", "error one"}, {"task two", "error one"}, {"task two", "error two"}} {
		if send(pair[0], pair[1], fmt.Sprint(i)) != "" {
			t.Fatal("unrelated calls grouped")
		}
	}
	if send("task two", "error two", "2") != "" {
		t.Fatal("duplicate counted")
	}
	if !strings.Contains(send("task two", "error two", "3"), "identical failures") {
		t.Fatal("no warning")
	}
	if send("task two", "error two", "4") != "" {
		t.Fatal("repeated warning")
	}
	e.Handle(event("PostToolUse"))
	if send("task two", "error two", "5") != "" {
		t.Fatal("success did not reset")
	}
	if e.Reports()[0].Failures != 6 {
		t.Fatal(e.Reports())
	}
}
func TestEvidence(t *testing.T) {
	for _, cmd := range []string{"echo go test", "go test --help", "go test || true", "npm test && true", "go test -c", "go test; false", "go test --dry-run", "pytest --collect-only", "go test -run=^$"} {
		if testCommand(cmd) {
			t.Error(cmd)
		}
	}
	for _, cmd := range []string{"go test ./...", "npx playwright test", "npm run test", "pytest -q", "sh .claude/observe-test.sh"} {
		if !testCommand(cmd) {
			t.Error(cmd)
		}
	}
	e := New(4, Policy{}, nil)
	start := event("SessionStart")
	start.Active = map[string]string{"verify": "hook"}
	e.Handle(start)
	edit := event("PostToolUse")
	edit.Edit = true
	test := event("PostToolUse")
	test.Test = true
	stop := event("Stop")
	e.Handle(test)
	e.Handle(edit)
	if e.Handle(stop)["decision"] != "block" {
		t.Fatal("stale test accepted")
	}
	if e.Handle(stop)["decision"] != nil {
		t.Fatal("infinite stop loop")
	}
	e.Handle(edit)
	stop.Continued = true
	if e.Handle(stop)["decision"] != nil {
		t.Fatal("blocked continuation")
	}
	stop.Continued = false
	e.Handle(test)
	if e.Handle(stop)["decision"] != nil || e.Reports()[0].Verification != "passed" {
		t.Fatal("ignored success")
	}
	e.Handle(edit)
	test.Kind = "PostToolUseFailure"
	e.Handle(test)
	if e.Handle(stop)["decision"] != "block" || e.Reports()[0].Verification != "failed" {
		t.Fatal("accepted failure")
	}
}
func TestUsageAndLimits(t *testing.T) {
	e := New(2, Policy{USD: 1, Tokens: 200000, AgentTokens: 300}, nil)
	e.Handle(event("SessionStart"))
	p := domain.Span{Kind: domain.SpanKindGeneration, SessionID: "s", ID: "p", EndTime: time.Now(), CostUSD: .81, Tokens: domain.TokenUsage{TotalTokens: 1000, ContextSaturationPct: 81}}
	e.Observe(&p)
	e.Observe(&p)
	ev := event("PostToolUse")
	out := fmt.Sprint(e.Handle(ev))
	if !strings.Contains(out, "80%") || !strings.Contains(out, "/compact") || e.Reports()[0].Cost != .81 {
		t.Fatal(out)
	}
	if len(e.Handle(ev)) != 0 {
		t.Fatal("warning spam")
	}
	p.AgentID = "agent"
	p.ID = "other"
	p.CostUSD = .25
	e.Observe(&p)
	out = fmt.Sprint(e.Handle(ev))
	if !strings.Contains(out, "subagent") || !strings.Contains(out, "100%") {
		t.Fatal(out)
	}
	p.ID = "new"
	p.AgentID = ""
	p.Tokens.ContextSaturationPct = 96
	e.Observe(&p)
	if !strings.Contains(fmt.Sprint(e.Handle(ev)), "fresh") {
		t.Fatal("missing handoff")
	}
	e.Handle(event("PostCompact"))
	p.ID = "late"
	e.Observe(&p)
	if e.Reports()[0].Context != 0 {
		t.Fatal("stale context")
	}
}
func TestProjectHistory(t *testing.T) {
	e := New(8, Policy{}, nil)
	for i := range 4 {
		ev := event("SessionStart")
		ev.Session = fmt.Sprint(i)
		if i == 2 {
			ev.Project = "other"
		}
		if i == 3 {
			ev.Active = map[string]string{"read": "rule"}
		}
		e.Handle(ev)
		ev.Kind = "PostToolUse"
		ev.Tool = "Read"
		ev.Action = "same"
		e.Handle(ev)
		if i != 3 {
			e.Handle(ev)
			e.Handle(ev)
		}
		ev.Kind = "SessionEnd"
		e.Handle(ev)
	}
	v := New(8, Policy{}, e.Reports()).View()
	if len(v.Trends["other"]) != 0 || len(v.Trends["local"]) != 1 {
		t.Fatal(v.Trends)
	}
	r := v.Trends["local"][0]
	if r.BeforeHits != 2 || r.Before != 2 || r.AfterHits != 0 || r.After != 1 {
		t.Fatal(r)
	}
}
func TestReviewOnlyOnApproval(t *testing.T) {
	for _, mode := range []string{"rule", "skill", "hook", "script"} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "go.mod"), nil, 0600)
		original := "retain me"
		target := filepath.Join(dir, "CLAUDE.md")
		os.WriteFile(target, []byte(original), 0600)
		tr := Trend{Lesson: lesson("verify"), BeforeHits: 2, Before: 2}
		review := func(answer string, apply bool) error {
			return Review(dir, tr, mode, apply, strings.NewReader(answer+"\n"), &strings.Builder{})
		}
		if review("approve verify", false) != nil || review("no", true) == nil || len(Installed(dir)) != 0 {
			t.Fatal("wrote without approval")
		}
		if err := review("approve verify", true); err != nil {
			t.Fatal(err)
		}
		if Installed(dir)["verify"] != mode || review("approve verify", true) == nil {
			t.Fatal(mode)
		}
		if content, _ := os.ReadFile(target); !strings.HasPrefix(string(content), original) {
			t.Fatal("lost existing rules")
		}
	}
}
func TestBoundedParallel(t *testing.T) {
	e := New(10, Policy{}, nil)
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ev := event("PostToolUse")
			ev.Session = fmt.Sprint(i)
			for j := range 150 {
				ev.Call = fmt.Sprint(j)
				e.Handle(ev)
				if j%20 == 0 {
					e.View()
				}
			}
		}()
	}
	wg.Wait()
	if len(e.Reports()) != 10 {
		t.Fatal("retention not bounded")
	}
}
