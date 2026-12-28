package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
	"github.com/claude-code/observability/internal/service"
)

func TestSessionLeases(t *testing.T) {
	stopped := make(chan bool, 1)
	h := NewLeases(func() { stopped <- true }, 25*time.Millisecond)
	change := func(id, action string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"id":"`+id+`","action":"`+action+`"}`)))
		if w.Code != 200 {
			t.Fatal(w.Body)
		}
	}
	change("one", "start")
	change("one", "start")
	change("two", "start")
	change("one", "stop")
	select {
	case <-stopped:
		t.Fatal("second session is still active")
	case <-time.After(45 * time.Millisecond):
	}
	change("two", "stop")
	change("three", "start")
	select {
	case <-stopped:
		t.Fatal("new session must cancel shutdown")
	case <-time.After(45 * time.Millisecond):
	}
	change("three", "stop")
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("missing shutdown")
	}
}

func TestOTLPCounters(t *testing.T) {
	h := NewIngestHandler(service.NewTraceService(repository.NewMemoryStore(1, 1), nil))
	post := func(body string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		h.IngestOTLPMetrics(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		if w.Code != want {
			t.Fatal(w.Body)
		}
	}
	post("oops", 400)
	for _, ts := range []string{"1", "2", "2", "1"} {
		post(`{"resourceMetrics":[{"scopeMetrics":[{"metrics":[{"name":"tokens","sum":{"aggregationTemporality":1,"dataPoints":[{"asInt":"3","timeUnixNano":"`+ts+`"}]}},{"name":"cpu","gauge":{"dataPoints":[{"asDouble":0.2}]}}]}]}]}`, 200)
	}
	w := httptest.NewRecorder()
	h.ListMeasurements(w, nil)
	var result struct{ Data []sample }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Data) != 2 || result.Data[0].Value != .2 || result.Data[1].Value != 6 {
		t.Fatal(w.Body)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestLocalDiagnosisUsesOnlyFacts(t *testing.T) {
	store := repository.NewMemoryStore(5, 5)
	for _, id := range []string{"1", "2", "3"} {
		tr := &domain.Trace{ID: id, SessionID: "run", UserPrompt: "private", Spans: []*domain.Span{{ID: id, Status: domain.StatusError, Tool: &domain.ToolCall{Name: "Bash", Input: "private", Output: "private", ExitCode: 1}}}}
		if err := store.SaveTrace(tr); err != nil {
			t.Fatal(err)
		}
	}
	ai := NewLocalAI("local")
	ai.Client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Host != "127.0.0.1:11434" || strings.Contains(string(b), "private") || !strings.Contains(string(b), "Bash failed 3 times") {
			t.Fatalf("unexpected local request %s", b)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"response":"Check the first exit code."}`))}, nil
	})
	router := NewRouter(RouterConfig{AI: ai, SessionHandler: NewSessionHandler(service.NewSessionService(store, store))})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/sessions/run/diagnose", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "first exit code") {
		t.Fatal(w.Body)
	}
}
