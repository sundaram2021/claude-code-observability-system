// Package antigravity connects Antigravity IDE's native workspace hooks to
// the loopback collector. The hook never opens an artifact or transcript.
package antigravity

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Event is the narrow payload sent to the collector. Workspace and transcript
// paths are not included. User content requires explicit opt-in.
type Event struct {
	Kind         string `json:"event"`
	Conversation string `json:"conversation"`
	Root         string `json:"root"`
	Model        string `json:"model,omitempty"`
	ToolName     string `json:"tool,omitempty"`
	CallID       string `json:"callId,omitempty"`
	Invocation   int    `json:"invocation,omitempty"`
	Step         int    `json:"step,omitempty"`
	Failed       bool   `json:"failed,omitempty"`
	Idle         bool   `json:"idle,omitempty"`
	Prompt       string `json:"prompt,omitempty"`
	Input        string `json:"input,omitempty"`
	Output       string `json:"output,omitempty"`
}

var events = []string{"SessionStart", "PreInvocation", "PostInvocation", "PreToolUse", "PostToolUse", "Stop"}
var identifier = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,160}$`)

func (e Event) Valid() bool {
	if len(e.Input) > 8192 || len(e.Output) > 8192 || len(e.Prompt) > 8192 {
		return false
	}
	if !identifier.MatchString(e.Root) || !identifier.MatchString(e.Conversation) || len(e.Model) > 256 || len(e.ToolName) > 256 || len(e.CallID) > 256 || e.Step < 0 || e.Invocation < 0 {
		return false
	}
	switch e.Kind {
	case "PreToolUse", "PostToolUse":
		return e.ToolName != ""
	case "SessionStart", "PreInvocation", "PostInvocation", "Stop":
		return true
	}
	return false
}

// Workspace hooks are shared between Google products. Restrict collection to
// the IDE data directory, using the path as a marker only.
func idePath(path string) bool {
	return strings.Contains(strings.ToLower(strings.ReplaceAll(path, "\\", "/")), "/antigravity-ide/brain/")
}

func parse(r io.Reader, capture bool) (Event, error) {
	var in struct {
		HookEventName, ConversationID, RootConversationID, ModelName string
		TranscriptPath, ArtifactDirectoryPath                        string
		ToolCall                                                     struct {
			ID, Name string
			Args     json.RawMessage
		}
		InvocationNum, StepIdx, InitialNumSteps         int
		LastUserInput, Result, Error, TerminationReason string
		FullyIdle                                       *bool
	}
	if err := json.NewDecoder(io.LimitReader(r, 8<<20)).Decode(&in); err != nil {
		return Event{}, err
	}
	if !idePath(in.TranscriptPath) && !idePath(in.ArtifactDirectoryPath) {
		return Event{}, nil
	}
	e := Event{
		Kind: in.HookEventName, Conversation: in.ConversationID, Root: in.RootConversationID,
		Model: in.ModelName, ToolName: in.ToolCall.Name, CallID: in.ToolCall.ID,
		Invocation: in.InvocationNum, Step: in.StepIdx, Failed: in.Error != "",
		Idle: in.HookEventName == "Stop" && (in.FullyIdle == nil || *in.FullyIdle),
	}
	if e.Kind == "PreInvocation" || e.Kind == "PostInvocation" {
		e.Step = in.InitialNumSteps
	}
	if e.Root == "" {
		e.Root = e.Conversation
	}
	if e.Kind == "Stop" && (in.TerminationReason == "ERROR" || strings.HasPrefix(in.TerminationReason, "MAX_")) {
		e.Failed = true
	}
	if capture {
		if e.Conversation == e.Root && (e.Kind == "SessionStart" || e.Kind == "PreInvocation") {
			e.Prompt = clip(in.LastUserInput)
		}
		e.Input = clip(string(in.ToolCall.Args))
		output := in.Result
		if in.Error != "" {
			output = in.Error
		}
		e.Output = clip(output)
	}
	if !e.Valid() {
		return Event{}, fmt.Errorf("unsupported IDE hook payload")
	}
	return e, nil
}

func clip(s string) string {
	if len(s) <= 8192 {
		return s
	}
	n := 8192
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// Forward is deliberately independent of agent control. Failures only affect
// observability. The caller always prints an empty object, even when offline.
func Forward(r io.Reader, port int, capture bool) error {
	e, err := parse(r, capture)
	if err != nil || e.Kind == "" {
		return err
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Post(fmt.Sprintf("http://127.0.0.1:%d/api/v1/antigravity", port), "application/json", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("collector returned %s", res.Status)
	}
	return nil
}
