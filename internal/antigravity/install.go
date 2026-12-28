package antigravity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const name = "agent-observability-ide"

func hookDefinition(exe string, port int) (json.RawMessage, error) {
	if strings.ContainsAny(exe, "\r\n") || port < 1 || port > 65535 {
		return nil, errors.New("invalid executable path or port")
	}
	quoted := "'" + strings.ReplaceAll(exe, "'", "'\\''") + "'"
	if runtime.GOOS == "windows" {
		if strings.ContainsAny(exe, "\"%!") {
			return nil, errors.New("move the collector to a path without quotes, % or !")
		}
		quoted = "\"" + exe + "\""
	}
	cmd := fmt.Sprintf("%s antigravity hook %d", quoted, port)
	handlers := []any{map[string]any{"type": "command", "command": cmd, "timeout": 2}}
	def := map[string]any{}
	for _, key := range events {
		if key == "PreToolUse" || key == "PostToolUse" {
			def[key] = []any{map[string]any{"matcher": "*", "hooks": handlers}}
		} else {
			def[key] = handlers
		}
	}
	return json.Marshal(def)
}

// Configure edits only the named entry in one workspace. An edited or
// unrelated definition under our name is never overwritten.
func Configure(workspace, exe string, port int, remove bool) error {
	st, err := os.Stat(workspace)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("expected an existing workspace directory")
	}
	dir := filepath.Join(workspace, ".agents")
	if st, err := os.Lstat(dir); err == nil && !st.IsDir() {
		return errors.New(".agents must be a real directory")
	}
	target := filepath.Join(dir, "hooks.json")
	if st, err := os.Lstat(target); err == nil && !st.Mode().IsRegular() {
		return errors.New("hooks.json must be a regular file")
	}
	old, err := os.ReadFile(target)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	entries := map[string]json.RawMessage{}
	if err == nil {
		if err = json.Unmarshal(old, &entries); err != nil || entries == nil {
			return errors.New("expected hooks.json to be a valid JSON object. Left it unchanged")
		}
	}
	def, err := hookDefinition(exe, port)
	if err != nil {
		return err
	}
	if current, ok := entries[name]; ok {
		var compact bytes.Buffer
		if err := json.Compact(&compact, current); err != nil {
			return err
		}
		if !bytes.Equal(compact.Bytes(), def) {
			return fmt.Errorf("existing %q differs. Review %s before changing it", name, target)
		}
		if !remove {
			return nil
		}
		delete(entries, name)
	} else if remove {
		return nil
	} else {
		entries[name] = def
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".hooks-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	closed := f.Close()
	if err != nil {
		return err
	}
	if closed != nil {
		return closed
	}
	latest, err := os.ReadFile(target)
	if (err != nil && !os.IsNotExist(err)) || !bytes.Equal(latest, old) {
		return errors.New("hooks.json changed during setup. Retry")
	}
	return os.Rename(f.Name(), target)
}
