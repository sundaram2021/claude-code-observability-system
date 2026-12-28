package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigureWorkspace(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "user's tools", "server")
	path := filepath.Join(dir, ".agents", "hooks.json")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"my-linter":{"PostToolUse":[]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, remove := range []bool{false, false, true, true} {
		if err := Configure(dir, exe, 4567, remove); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]map[string][]struct {
			Command string
			Timeout int
			Matcher string
			Hooks   []struct {
				Command string
				Timeout int
			}
		}
		if err = json.Unmarshal(data, &out); err != nil {
			t.Fatal(err)
		}
		if out["my-linter"]["PostToolUse"] == nil || remove != (out[name] == nil) {
			t.Fatalf("unexpected contents: %s", data)
		}
		if remove {
			continue
		}
		for _, key := range events {
			h := out[name][key][0]
			if strings.HasSuffix(key, "ToolUse") {
				if h.Matcher != "*" || len(h.Hooks) != 1 {
					t.Fatal("tool matcher missing")
				}
				h.Command, h.Timeout = h.Hooks[0].Command, h.Hooks[0].Timeout
			}
			if h.Timeout != 2 || !strings.HasSuffix(h.Command, " antigravity hook 4567") {
				t.Errorf("%s: %+v", key, h)
			}
		}
	}
}
func TestConfigureRefusesConflicts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".agents", "hooks.json")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{`null`, `{invalid`, `{"agent-observability-ide":{"Stop":[]}}`} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		for _, remove := range []bool{false, true} {
			if err := Configure(dir, "/bin/server", 3456, remove); err == nil {
				t.Fatal("expected conflict")
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != raw {
				t.Fatal("existing config modified")
			}
		}
	}
}
