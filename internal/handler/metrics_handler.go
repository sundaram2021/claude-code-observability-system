package handler

import (
	"net/http"
	"time"

	"github.com/claude-code/observability/internal/service"
)

// MetricsHandler provides aggregated telemetry and financial performance statistics.
type MetricsHandler struct {
	metricsService *service.MetricsService
}

// NewMetricsHandler creates an instance of MetricsHandler.
func NewMetricsHandler(metricsService *service.MetricsService) *MetricsHandler {
	return &MetricsHandler{
		metricsService: metricsService,
	}
}

// GetMetrics handles GET /api/v1/metrics.
func (h *MetricsHandler) GetMetrics(w http.ResponseWriter, r *http.Request) {
	window := r.URL.Query().Get("window")
	if window != "" && window != "24h" && window != "7d" && window != "all" {
		WriteError(w, 400, "unknown window")
		return
	}
	metrics, err := h.metricsService.Window(window, time.Now())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	WriteSuccess(w, http.StatusOK, metrics, 1)
}
