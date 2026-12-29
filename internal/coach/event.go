package coach

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"regexp"
	"strings"
)

// Event is the entire payload sent by a hook. Never forward tool text, errors,
// file names, transcripts or assistant messages to the daemon.
type Event struct {
	Session, Project, Kind, Tool, Action, Failure, Call, Agent string
	Test, Edit, Continued, Interrupted, Claim                  bool
	Active                                                     map[string]string `json:",omitempty"`
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:12])
}
func Project(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	return digest(filepath.Clean(dir))
}

var testStart = regexp.MustCompile(`^(go test|cargo test|npm (run )?test|pnpm (run )?test|yarn (run )?test|bun test|pytest|python3? -m pytest|npx (jest|vitest run|playwright test)|node --test|make test|dotnet test|mvn test|\./gradlew test|bundle exec rspec|sh \.claude/observe-test\.sh)( |$)`)

func testCommand(s string) bool {
	if strings.ContainsAny(s, ";&|\n\r\x60$<>") {
		return false
	}
	s = strings.Join(strings.Fields(s), " ")
	if !testStart.MatchString(s) || strings.Contains(s, " --if-present") || strings.Contains(s, " --passWithNoTests") {
		return false
	}
	for _, flag := range []string{"--help", "-h", "--version", "--list", "-list", "--collect-only", "--dry-run", "-run=^$", "-c", "--watch"} {
		if strings.Contains(" "+s+" ", " "+flag+" ") {
			return false
		}
	}
	return true
}
func failureClass(msg string) string {
	msg = strings.ToLower(msg)
	switch {
	case strings.Contains(msg, "command not found"), strings.Contains(msg, "not recognized as"):
		return "missing"
	case strings.Contains(msg, "no such file"), strings.Contains(msg, "enoent"):
		return "path"
	default:
		return "retry"
	}
}

var passedClaim = regexp.MustCompile(`(?i)\b(tests?|test suite|checks?) (all |have |are )?(pass(ed|ing)?|succeeded|green)\b`)

func Decode(r io.Reader) (Event, error) {
	var h struct {
		Session     string          `json:"session_id"`
		Kind        string          `json:"hook_event_name"`
		Tool        string          `json:"tool_name"`
		Input       json.RawMessage `json:"tool_input"`
		Response    json.RawMessage `json:"tool_response"`
		Call        string          `json:"tool_use_id"`
		Agent       string          `json:"agent_id"`
		Continued   bool            `json:"stop_hook_active"`
		Interrupted bool            `json:"is_interrupt"`
		Message     string          `json:"last_assistant_message"`
		Error, Cwd  string
	}
	if err := json.NewDecoder(io.LimitReader(r, 8<<20)).Decode(&h); err != nil {
		return Event{}, err
	}
	if h.Session == "" || h.Cwd == "" {
		return Event{}, errors.New("missing hook session or cwd")
	}
	e := Event{Session: h.Session, Project: Project(h.Cwd), Kind: h.Kind, Continued: h.Continued, Interrupted: h.Interrupted}
	if h.Kind == "Stop" {
		e.Claim = passedClaim.MatchString(h.Message)
	}
	if h.Agent != "" {
		e.Agent = digest(h.Agent)
	}
	if h.Call != "" {
		e.Call = digest(h.Call)
	}
	if h.Kind == "SessionStart" {
		e.Active = Installed(h.Cwd)
	}
	if h.Kind != "PostToolUse" && h.Kind != "PostToolUseFailure" {
		return e, nil
	}
	var in struct {
		Command       string
		File          string `json:"file_path"`
		Offset, Limit int
		Pages         string
		Background    bool `json:"run_in_background"`
	}
	_ = json.Unmarshal(h.Input, &in)
	e.Tool = h.Tool
	key := string(h.Input)
	switch h.Tool {
	case "Bash", "PowerShell":
		key = strings.TrimSpace(in.Command)
		e.Test = !in.Background && testCommand(key)
		var out struct {
			Exit        int `json:"exitCode"`
			Code        int `json:"exit_code"`
			Interrupted bool
			Background  string `json:"backgroundTaskId"`
			Failed      bool   `json:"is_error"`
		}
		_ = json.Unmarshal(h.Response, &out)
		if out.Background != "" || out.Interrupted {
			e.Test = false
		}
		if out.Exit != 0 || out.Code != 0 || out.Failed {
			e.Kind = "PostToolUseFailure"
		}
	case "Read":
		if in.File == "" {
			key = ""
			break
		}
		raw, _ := json.Marshal([]any{in.File, in.Offset, in.Limit, in.Pages})
		key = string(raw)
	case "Edit", "Write", "MultiEdit", "NotebookEdit":
		e.Edit = true
		if strings.HasSuffix(strings.ToLower(in.File), ".md") {
			e.Edit = false
		}
	default:
		e.Tool = "Other"
	}
	if key != "" && key != "{}" && key != "null" {
		e.Action = digest(e.Agent + "\x00" + h.Tool + "\x00" + key)
	}
	if e.Kind == "PostToolUseFailure" {
		e.Failure = failureClass(h.Error)
		if e.Action != "" && h.Error != "" {
			e.Action = digest(e.Action + "\x00" + h.Error)
		}
	}
	return e, nil
}
