package service_test

import (
	"testing"
	"time"

	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
	"github.com/claude-code/observability/internal/service"
)

func TestWindowsMatchRetainedTurns(t *testing.T) {
	now := time.Now().Truncate(time.Millisecond)
	store := repository.NewMemoryStore(10, 10)
	ingest := service.NewTraceService(store, service.NewEventBus())
	for i, age := range []time.Duration{0, 23 * time.Hour, 24 * time.Hour, 8 * 24 * time.Hour} {
		key := string(rune('a' + i))
		at := now.Add(-age)
		tr := &domain.Trace{ID: key, SessionID: key, StartTime: at, EndTime: at, Spans: []*domain.Span{
			{ID: "a", Kind: domain.SpanKindGeneration, Model: "unknown", Tokens: domain.TokenUsage{InputTokens: 10}},
			{ID: "b", Kind: domain.SpanKindGeneration, CostUSD: .5, Priced: true},
			{ID: "c", Kind: domain.SpanKindTool, Tool: &domain.ToolCall{Name: "Read"}},
		}}
		if err := ingest.IngestTrace(tr); err != nil {
			t.Fatal(err)
		}
	}
	s := service.NewMetricsService(store, store)
	for window, count := range map[string]int{"24h": 2, "7d": 3, "all": 4} {
		m, err := s.Window(window, now)
		if err != nil || m.TotalTraces != count || m.TotalSessions != count || m.Unpriced != count {
			t.Fatalf("%s %+v %v", window, m, err)
		}
		var tokens, tools int
		var cost float64
		for i, v := range m.Activity.Tokens {
			tokens += v
			tools += m.Activity.Tools[i]
			cost += m.Activity.Spend[i]
		}
		if tokens != count*10 || tools != count || cost != .5*float64(count) || tokens != m.Tokens.TotalTokens || cost != m.TotalCostUSD {
			t.Fatalf("%s inconsistent totals %+v", window, m)
		}
	}
	if m, err := s.GetMetrics(); err != nil || m.Activity != nil || m.TotalTraces != 4 {
		t.Fatal(m, err)
	}
}
