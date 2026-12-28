package antigravity

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sample = `{
 "hookEventName":"PostToolUse","stepIdx":19,
 "toolCall":{"id":"toolu_01","name":"run_command","args":{"CommandLine":"private args"}},
 "conversationId":"sub-1","rootConversationId":"root-1",
 "transcriptPath":"C:\\Users\\private\\antigravity-ide\\brain\\sub-1\\.system_generated\\logs\\transcript.jsonl",
 "lastUserInput":"private prompt","modelName":"example-model",
 "result":"private result","error":"private error"
}`

func TestForwardMetadataOnly(t *testing.T) {
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v1/antigravity" {
			t.Errorf("unexpected endpoint %v", r.URL)
		}
		b, _ := io.ReadAll(r.Body)
		got <- string(b)
		w.WriteHeader(204)
	}))
	defer srv.Close()
	if err := Forward(strings.NewReader(sample), srv.Listener.Addr().(*net.TCPAddr).Port, false); err != nil {
		t.Fatal(err)
	}
	data := <-got
	var e Event
	if err := json.Unmarshal([]byte(data), &e); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(data, "private") || e.Conversation != "sub-1" || e.Root != "root-1" || e.Step != 19 || e.CallID != "toolu_01" || !e.Failed || e.ToolName != "run_command" {
		t.Fatalf("unexpected forwarded payload: %s", data)
	}
}
func TestIDEOnlyAndCapture(t *testing.T) {
	t.Setenv("ANTIGRAVITY_VSCODE_HOST", "")
	for _, surface := range []string{"antigravity-cli", "antigravity", "unrelated"} {
		e, err := parse(strings.NewReader(strings.ReplaceAll(sample, "antigravity-ide", surface)), true)
		if err != nil || e.Kind != "" {
			t.Fatalf("%s: %v %+v", surface, err, e)
		}
	}
	e, err := parse(strings.NewReader(sample), true)
	if err != nil || e.Prompt != "" || !strings.Contains(e.Input, "private args") || e.Output != "private error" {
		t.Fatalf("%v %+v", err, e)
	}
	payload := fmt.Sprintf(`{"conversationId":"x","hookEventName":"PreInvocation","invocationNum":2,"initialNumSteps":7,"artifactDirectoryPath":"/tmp/antigravity-ide/brain/x","lastUserInput":%q}`, strings.Repeat("a", 8191)+"😀")
	e, err = parse(strings.NewReader(payload), true)
	if err != nil || e.Invocation != 2 || e.Step != 7 || len(e.Prompt) != 8191 {
		t.Fatalf("unexpected invocation %v, prompt length %d", err, len(e.Prompt))
	}
	for _, reason := range []string{"MAX_TOKEN_BUDGET_EXCEEDED", "ERROR", "NO_TOOL_CALL"} {
		raw := fmt.Sprintf(`{"conversationId":"x","hookEventName":"Stop","fullyIdle":false,"terminationReason":%q,"artifactDirectoryPath":"/home/test/antigravity-ide/brain/x","lastUserInput":%q}`, reason, strings.Repeat("a", 9000))
		e, err := parse(strings.NewReader(raw), true)
		if err != nil || e.Root != "x" || e.Idle || e.Failed != (reason != "NO_TOOL_CALL") || len(e.Prompt) != 0 {
			t.Fatalf("bad Stop event %s: %v", reason, err)
		}
	}
	for _, raw := range []string{"{", strings.Replace(sample, "PostToolUse", "Unrecognized", 1), strings.Replace(sample, "sub-1", "", 1)} {
		if _, err := parse(strings.NewReader(raw), false); err == nil {
			t.Error("expected invalid event")
		}
	}
}

func TestSharedBrainRequiresMatchingIDEHost(t *testing.T) {
	for _, dir := range []string{`C:\Users\test\.gemini\antigravity\brain\sub-1`, "/Users/test/.gemini/antigravity/brain/sub-1", "/home/test/.gemini/antigravity/brain/sub-1"} {
		for _, tc := range []struct {
			host, id string
			want     bool
		}{
			{"", "sub-1", false}, {"1", "other", false}, {"false", "sub-1", false}, {"1", "sub-1", true},
		} {
			t.Setenv("ANTIGRAVITY_VSCODE_HOST", tc.host)
			t.Setenv("ANTIGRAVITY_CONVERSATION_ID", tc.id)
			raw, _ := json.Marshal(map[string]string{"hookEventName": "SessionStart", "conversationId": "sub-1", "artifactDirectoryPath": dir})
			e, err := parse(strings.NewReader(string(raw)), false)
			if err != nil || (e.Kind == "SessionStart") != tc.want {
				t.Fatalf("%s %+v: %+v %v", dir, tc, e, err)
			}
		}
	}
	if idePath("/tmp/antigravity-cli/brain/sub-1", "sub-1") {
		t.Fatal("accepted CLI marker")
	}
}
