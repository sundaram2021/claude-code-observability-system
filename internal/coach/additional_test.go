package coach

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestTestClaim(t *testing.T) {
	e := New(2, Policy{}, nil)
	for _, msg := range []string{"Tests did not pass.", "No tests were run.", "Tests failed."} {
		ev, err := Decode(strings.NewReader(fmt.Sprintf(`{"session_id":"session","cwd":"/tmp","hook_event_name":"Stop","last_assistant_message":%q}`, msg)))
		if err != nil || ev.Claim {
			t.Fatal(msg)
		}
	}
	ev, err := Decode(strings.NewReader(`{"session_id":"session","cwd":"/tmp","hook_event_name":"Stop","last_assistant_message":"All tests passed. Sensitive message."}`))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(ev)
	if strings.Contains(string(data), "Sensitive") || !ev.Claim {
		t.Fatal(string(data))
	}
	result := e.Handle(ev)
	if !strings.Contains(fmt.Sprint(result), "without evidence") {
		t.Fatal(result)
	}
}

func TestInterleavedAgents(t *testing.T) {
	e := New(2, Policy{}, nil)
	failure := event("PostToolUseFailure")
	failure.Action = "same"
	failure.Agent = "A"
	e.Handle(failure)
	failure.Agent = "B"
	if len(e.Handle(failure)) != 0 {
		t.Fatal("mixed agents")
	}
	failure.Agent = "A"
	if len(e.Handle(failure)) == 0 {
		t.Fatal("lost agent streak")
	}
	cmd := event("PostToolUse")
	cmd.Tool = "Bash"
	cmd.Action = "build"
	for range 3 {
		e.Handle(cmd)
	}
	if e.Reports()[0].Issues["command"] != 1 {
		t.Fatal("missing waste signal")
	}
}

func TestBackgroundAndFailure(t *testing.T) {
	for _, details := range []string{`"tool_input":{"command":"go test ./...","run_in_background":true}`,
		`"tool_input":{"command":"go test ./..."},"tool_response":{"exit_code":1}`,
		`"tool_input":{"command":"go test ./..."},"tool_response":{"interrupted":true}`} {
		ev, err := Decode(strings.NewReader(`{"session_id":"A","hook_event_name":"PostToolUse","cwd":"/tmp","tool_name":"Bash",` + details + `}`))
		if err != nil || ev.Test && ev.Kind == "PostToolUse" {
			t.Fatalf("%+v %v", ev, err)
		}
	}
}
