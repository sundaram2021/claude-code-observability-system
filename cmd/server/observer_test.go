package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/claude-code/observability/internal/coach"
	"github.com/claude-code/observability/internal/config"
)

func TestSettings(t *testing.T) {
	d := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", d)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "")
	path := filepath.Join(d, "settings.json")
	for _, s := range []string{`{"env":{"OTEL_EXPORTER_OTLP_ENDPOINT":"https://example.org"}}`, `{invalid`} {
		os.WriteFile(path, []byte(s), 0600)
		if changed, err := configure(3456); changed || err == nil {
			t.Fatal("unexpected overwrite")
		}
		if b, _ := os.ReadFile(path); string(b) != s {
			t.Fatal("mutated original")
		}
	}
	os.WriteFile(path, []byte(`{"theme":"dark","env":{"OTHER":"keep"}}`), 0600)
	if ok, err := configure(3456); err != nil || !ok {
		t.Fatal(err)
	}
	if ok, err := configure(3456); err != nil || ok {
		t.Fatal("non-idempotent")
	}
	b, _ := os.ReadFile(path)
	if !bytes.Contains(b, []byte("keep")) || !bytes.Contains(b, []byte("dark")) {
		t.Fatal("lost preferences")
	}
}
func TestRestoreAndClear(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv("OBS_CAPTURE_CONTENT", "0")
	cfg := config.Load()
	server, _, flush := build(cfg, nil)
	request := func(method, path, body string) string {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-Claude-Observer", "1")
		w := httptest.NewRecorder()
		server.Handler.ServeHTTP(w, r)
		if w.Code >= 300 {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	request("POST", "/api/v1/coach", `{"Kind":"SessionStart","Session":"s","Project":"123456789012345678901234"}`)
	data := `{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"timeUnixNano":"1234000","attributes":[{"key":"event.name","value":{"stringValue":"api_request"}},{"key":"session.id","value":{"stringValue":"s"}},{"key":"request_id","value":{"stringValue":"abc"}},{"key":"input_tokens","value":{"intValue":"987"}},{"key":"cost_usd_micros","value":{"intValue":"60000"}},{"key":"prompt","value":{"stringValue":"private data"}}]}]}]}]}`
	for range 2 {
		request("POST", "/v1/logs", data)
	}
	flush()
	server, _, flush = build(cfg, nil)
	request("POST", "/v1/logs", data)
	var view coach.View
	if err := json.Unmarshal([]byte(request("GET", "/api/v1/coach", "")), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Reports) != 1 || view.Reports[0].Tokens != 987 || view.Reports[0].Cost != .06 {
		t.Fatal(view.Reports)
	}
	traces := request("GET", "/api/v1/traces", "")
	if strings.Contains(traces, "private data") || !strings.Contains(traces, "987") {
		t.Fatal(traces)
	}
	request("DELETE", "/api/v1/traces", "")
	flush()
	server, _, _ = build(cfg, nil)
	if strings.Contains(request("GET", "/api/v1/traces", ""), "987") {
		t.Fatal("resurrected deleted traces")
	}
}

func TestCollectorDistribution(t *testing.T) {
	for _, tc := range []struct {
		exe       string
		companion bool
	}{
		{"claude-observe", true}, {"/home/local bin/claude-observe", true},
		{"CLAUDE-OBSERVE.EXE", true}, {"server-windows-amd64.exe", false}, {"server-linux-amd64", false},
		{"other-claude-observe", false},
	} {
		t.Run(tc.exe, func(t *testing.T) {
			saved := os.Args
			defer func() { os.Args = saved }()
			os.Args = []string{tc.exe}
			t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
			t.Setenv("OBS_CAPTURE_CONTENT", "1")
			if captureContent() == tc.companion {
				t.Fatal("unexpected raw capture mode")
			}
			cfg := config.Load()
			cfg.Host = "localhost"
			srv, _, flush := build(cfg, nil)
			defer flush()
			w := httptest.NewRecorder()
			srv.Handler.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/coach", nil))
			var result struct{ Companion bool }
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Companion != tc.companion {
				t.Fatalf("incorrect dashboard commands: %v %s", err, w.Body)
			}
			if tc.companion && !strings.HasPrefix(srv.Addr, "127.0.0.1:") {
				t.Fatalf("companion address %s", srv.Addr)
			}
		})
	}
}
