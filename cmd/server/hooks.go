package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/claude-code/observability/internal/cli"
	"github.com/claude-code/observability/internal/coach"
)

func localURL(port int) string { return fmt.Sprintf("http://127.0.0.1:%d", port) }

var client = http.Client{Timeout: 450 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// A failed observer must not interrupt Claude or grant any tool permission.
func runHook(port int) {
	out := map[string]any{}
	defer func() { _ = json.NewEncoder(os.Stdout).Encode(out) }()
	ev, err := coach.Decode(os.Stdin)
	if err != nil {
		return
	}
	if ev.Kind == "SessionStart" {
		if err := cli.StartManaged(port); err != nil {
			out["systemMessage"] = "Claude observer could not start. Check the local port."
			return
		}
	}
	b, _ := json.Marshal(ev)
	req, err := http.NewRequest("POST", localURL(port)+"/api/v1/coach", bytes.NewReader(b))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Claude-Observer", "1")
	res, err := client.Do(req)
	if err != nil {
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return
	}
	var result map[string]any
	if json.NewDecoder(io.LimitReader(res.Body, 16384)).Decode(&result) != nil || result == nil {
		return
	}
	for _, key := range []string{"systemMessage", "hookSpecificOutput", "decision", "reason"} {
		if v, ok := result[key]; ok {
			out[key] = v
		}
	}
	if ev.Kind == "SessionStart" && os.Getenv("OBS_CONFIGURE") != "0" {
		changed, err := configure(port)
		if err != nil {
			out["systemMessage"] = "Observer: " + err.Error()
		} else if changed {
			out["systemMessage"] = "Local usage telemetry configured. Restart Claude Code once to activate cost and context reports."
		}
	}
}

// Only configure a local log exporter. Respect existing remote destinations,
// including signal-specific settings. Never opt the user into content capture.
func configure(port int) (bool, error) {
	dir := configDir()
	path := filepath.Join(dir, "settings.json")
	if info, e := os.Lstat(path); e == nil && !info.Mode().IsRegular() {
		return false, errors.New("settings link preserved. Configure your OTLP log exporter manually")
	}
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	settings := map[string]any{}
	if err == nil && (json.Unmarshal(b, &settings) != nil || settings == nil) {
		return false, errors.New("settings.json unchanged. Check JSON format")
	}
	env, ok := settings["env"].(map[string]any)
	if !ok {
		if settings["env"] != nil {
			return false, errors.New("settings.env unchanged")
		}
		env = map[string]any{}
		settings["env"] = env
	}
	endpoint := localURL(port)
	old := fmt.Sprintf("http://localhost:%d", port)
	for _, key := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT"} {
		for _, v := range []any{env[key], os.Getenv(key)} {
			if v != nil && v != "" && v != endpoint && v != old && v != endpoint+"/v1/logs" && v != old+"/v1/logs" {
				return false, errors.New("existing OTLP exporter preserved. Forward Claude Code logs to " + endpoint + "/v1/logs for usage reports")
			}
		}
	}
	changed := false
	if env["OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"] == old+"/v1/traces" && env["OTEL_EXPORTER_OTLP_ENDPOINT"] == old {
		for _, k := range []string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_TRACES_EXPORTER", "CLAUDE_CODE_ENHANCED_TELEMETRY_BETA", "OTEL_METRICS_EXPORTER", "OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_PROTOCOL"} {
			delete(env, k)
		}
		for _, k := range []string{"OTEL_LOG_USER_PROMPTS", "OTEL_LOG_TOOL_DETAILS", "OTEL_LOG_TOOL_CONTENT", "OTEL_LOG_ASSISTANT_RESPONSES"} {
			env[k] = "0"
		}
		changed = true
	}
	for k, v := range map[string]string{
		"CLAUDE_CODE_ENABLE_TELEMETRY": "1", "OTEL_LOGS_EXPORTER": "otlp",
		"OTEL_EXPORTER_OTLP_LOGS_PROTOCOL": "http/json", "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": endpoint + "/v1/logs",
	} {
		if env[k] != v {
			env[k] = v
			changed = true
		}
	}
	if env["OTEL_LOGS_EXPORT_INTERVAL"] == nil {
		env["OTEL_LOGS_EXPORT_INTERVAL"] = "1000"
		changed = true
	}
	if !changed {
		return false, nil
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(dir, ".observe-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err := enc.Encode(settings); err != nil {
		tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	now, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) || !bytes.Equal(b, now) {
		return false, errors.New("settings changed, retry on next launch")
	}
	return true, os.Rename(tmp.Name(), path)
}
