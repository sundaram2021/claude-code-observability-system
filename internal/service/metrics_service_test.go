package service

import (
	"testing"

	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
)

func TestGenerationMetricsAndToolOutcomes(t *testing.T) {
	store := repository.NewMemoryStore(10, 1)
	svc := NewTraceService(store, nil)
	if err := svc.IngestTrace(&domain.Trace{ID: "older", SessionID: "expired"}); err != nil {
		t.Fatal(err)
	}
	trace := &domain.Trace{ID: "turn", SessionID: "visible", Spans: []*domain.Span{
		{ID: "root", Kind: domain.SpanKindWorkflow, Model: "example"},
		{ID: "unknown", Kind: domain.SpanKindGeneration, Model: "example",
			Tokens: domain.TokenUsage{InputTokens: 900}},
		{ID: "first", Kind: domain.SpanKindGeneration, Model: "example",
			Tokens: domain.TokenUsage{InputTokens: 20, CacheReadInputTokens: 30, ContextWindowLimit: 100}},
		{ID: "second", Kind: domain.SpanKindGeneration, Model: "example",
			Tokens: domain.TokenUsage{InputTokens: 40, ContextWindowLimit: 200}},
		{ID: "failed", Kind: domain.SpanKindTool, Status: domain.StatusError, Tool: &domain.ToolCall{Name: "Read"}},
		{ID: "retry", Kind: domain.SpanKindTool, Status: domain.StatusSuccess, Tool: &domain.ToolCall{Name: "Read"}},
	}}
	if err := svc.IngestTrace(trace); err != nil {
		t.Fatal(err)
	}
	if trace.ContextSaturationPct != 50 || trace.TotalTokens.ContextWindowLimit != 100 ||
		trace.TotalTokens.ContextTokens != 50 || trace.Spans[1].Tokens.ContextWindowLimit != 0 {
		t.Fatalf("expected peak request and no inferred limits, got %+v", trace.TotalTokens)
	}
	if !trace.Spans[4].Tool.IsError || trace.Spans[5].Tool.IsError || !trace.SelfCorrected {
		t.Fatal("inconsistent failure and recovery")
	}
	m, err := NewMetricsService(store, store).GetMetrics()
	if err != nil {
		t.Fatal(err)
	}
	if m.TotalSessions != 1 || m.TotalTraces != 2 || len(m.Models) != 1 || m.Models[0].Calls != 3 ||
		m.ContextSamples != 2 || m.AvgContextSaturation != 35 {
		t.Fatalf("unexpected aggregates %+v", m)
	}
}
