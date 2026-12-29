package handler_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/claude-code/observability/internal/handler"
	"github.com/claude-code/observability/internal/repository"
	"github.com/claude-code/observability/internal/service"
)

func setupFullHandlerRouter() http.Handler {
	store := repository.NewMemoryStore(10, 10)
	bus := service.NewEventBus()
	traceSvc := service.NewTraceService(store, bus)
	sessSvc := service.NewSessionService(store, store)
	metricSvc := service.NewMetricsService(store, store)

	return handler.NewRouter(handler.RouterConfig{
		TraceHandler:   handler.NewTraceHandler(traceSvc, store),
		SessionHandler: handler.NewSessionHandler(sessSvc),
		MetricsHandler: handler.NewMetricsHandler(metricSvc),
		IngestHandler:  handler.NewIngestHandler(traceSvc),
		SSEHandler:     handler.NewSSEHandler(bus),
	})
}

func TestHandler_TraceEndpoints(t *testing.T) {
	router := setupFullHandlerRouter()

	// 1. GetTrace not found
	req := httptest.NewRequest(http.MethodGet, "/api/v1/traces/non_existent", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}

	// 2. CreateTrace malformed
	req = httptest.NewRequest(http.MethodPost, "/api/v1/traces", bytes.NewBufferString("{bad-json"))
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for bad json, got %d", w.Code)
	}

	// 3. CreateTrace valid
	validTrace := `{"id":"trc_manual_01","name":"Manual Trace"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/traces", bytes.NewBufferString(validTrace))
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Errorf("expected 201 Created, got %d", w.Code)
	}

	// 4. GetTrace found
	req = httptest.NewRequest(http.MethodGet, "/api/v1/traces/trc_manual_01", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 OK, got %d", w.Code)
	}

	// 5. Clear traces
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/traces", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 OK for delete, got %d", w.Code)
	}
}

func TestHandler_SessionAndAgentEndpoints(t *testing.T) {
	router := setupFullHandlerRouter()

	// 1. Session not found
	req := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/missing_sess", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404 for missing session, got %d", w.Code)
	}

	for _, path := range []string{"/api/v1/agent/run", "/api/chat"} {
		req = httptest.NewRequest(http.MethodPost, path, nil)
		w = httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != 404 && w.Code != 405 {
			t.Errorf("unexpected response from removed endpoint %s: %d", path, w.Code)
		}
	}

	// 6. CORS OPTIONS Preflight
	req = httptest.NewRequest(http.MethodOptions, "/api/v1/traces", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Errorf("expected 204 No Content for OPTIONS, got %d", w.Code)
	}
}

func TestHandler_IngestEdgeCases(t *testing.T) {
	router := setupFullHandlerRouter()

	// 1. OTLP bad json
	req := httptest.NewRequest(http.MethodPost, "/v1/traces", bytes.NewBufferString(`invalid`))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for bad OTLP json")
	}

	// 2. Claude event bad json
	req = httptest.NewRequest(http.MethodPost, "/api/v1/events", bytes.NewBufferString(`invalid`))
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for bad claude event json")
	}

	// 3. Langfuse bad json
	req = httptest.NewRequest(http.MethodPost, "/api/public/ingestion", bytes.NewBufferString(`invalid`))
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for bad langfuse json")
	}

	// 4. Legacy telemetry GET
	req = httptest.NewRequest(http.MethodGet, "/api/telemetry", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 OK for legacy telemetry")
	}
}

func TestDashboardQueries(t *testing.T) {
	router := setupFullHandlerRouter()
	body := `{"id":"turn","userOutput":"large","spans":[{"kind":"TOOL","tool":{"name":"Read","output":"raw"}}]}`
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/traces", bytes.NewBufferString(body)))
	if w.Code != 201 {
		t.Fatal(w.Body)
	}
	for path, want := range map[string]string{
		"/api/v1/traces?focus=tools&compact=1": `"Tools":1`,
		"/api/v1/traces?focus=cache&compact=1": `"data":[]`,
		"/api/v1/traces?focus=slow&compact=1":  `"data":[]`,
		"/api/v1/metrics?window=mystery":       `unknown window`,
	} {
		w = httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if !bytes.Contains(w.Body.Bytes(), []byte(want)) || bytes.Contains(w.Body.Bytes(), []byte("raw")) || bytes.Contains(w.Body.Bytes(), []byte("large")) {
			t.Fatal(path, w.Body)
		}
	}
}
