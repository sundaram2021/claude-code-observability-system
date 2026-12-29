package handler

import (
	"errors"
	"net/http"

	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
	"github.com/claude-code/observability/internal/service"
)

// TraceHandler handles trace querying and retrieval HTTP requests.
type TraceHandler struct {
	traceService *service.TraceService
	repo         repository.TraceRepository
}

// NewTraceHandler creates an instance of TraceHandler.
func NewTraceHandler(traceService *service.TraceService, repo repository.TraceRepository) *TraceHandler {
	return &TraceHandler{
		traceService: traceService,
		repo:         repo,
	}
}

// ListTraces handles GET /api/v1/traces.
func (h *TraceHandler) ListTraces(w http.ResponseWriter, r *http.Request) {
	filter := domain.ParseTraceFilter(r.URL.Query())
	traces, total, err := h.traceService.ListTraces(filter)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Omit large span arrays and raw text on the dashboard list. The
	// selected trace is fetched separately when the user opens its timeline.
	if r.URL.Query().Get("compact") == "1" {
		rows := make([]traceSummary, 0, len(traces))
		for _, t := range traces {
			model := ""
			for _, s := range t.Spans {
				if s.Model != "" {
					model = s.Model
					break
				}
			}
			rows = append(rows, traceSummary{ID: t.ID, Session: t.SessionID, Name: t.Name, Model: model, Status: t.Status, At: t.StartTime.UnixMilli(), Duration: t.DurationMs, Cost: t.TotalCost, Unpriced: t.Unpriced, Tokens: t.TotalTokens.TotalTokens, Count: len(t.Spans), Tools: t.ToolCount})
		}
		WriteSuccess(w, 200, rows, total)
		return
	}
	WriteSuccess(w, http.StatusOK, traces, total)
}

// GetTrace handles GET /api/v1/traces/{id}.
func (h *TraceHandler) GetTrace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		WriteError(w, http.StatusBadRequest, "missing trace id")
		return
	}

	trace, err := h.traceService.GetTrace(id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "trace not found")
			return
		}
		WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	WriteSuccess(w, http.StatusOK, trace, 1)
}

// ClearTraces handles DELETE /api/v1/traces.
func (h *TraceHandler) ClearTraces(w http.ResponseWriter, _ *http.Request) {
	if err := h.repo.Clear(); err != nil {
		WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	WriteSuccess(w, http.StatusOK, map[string]string{"message": "traces cleared"}, 0)
}

// CreateTrace handles manual POST /api/v1/traces.
func (h *TraceHandler) CreateTrace(w http.ResponseWriter, r *http.Request) {
	var trace domain.Trace
	if err := ReadJSON(r, &trace); err != nil {
		WriteError(w, http.StatusBadRequest, "malformed trace JSON: "+err.Error())
		return
	}

	if err := h.traceService.IngestTrace(&trace); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	WriteSuccess(w, http.StatusCreated, trace, 1)
}

type traceSummary struct {
	ID, Session, Name, Model       string
	Status                         domain.SpanStatus
	At                             int64
	Duration, Cost                 float64
	Tokens, Count, Tools, Unpriced int
}
