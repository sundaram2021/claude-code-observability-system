package service_test

import (
	"fmt"
	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
	"github.com/claude-code/observability/internal/service"
	"sync"
	"testing"
)

func TestConcurrentOTLPRetries(t *testing.T) {
	store := repository.NewMemoryStore(2, 2)
	s := service.NewTraceService(store, nil)
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tr := &domain.Trace{ID: "turn", SessionID: "s", TurnKey: true, Spans: []*domain.Span{{
				ID: fmt.Sprint(i % 50), Kind: domain.SpanKindGeneration, Model: "claude-sonnet-4-6", Tokens: domain.TokenUsage{InputTokens: 1000},
			}}}
			if err := s.IngestTrace(tr); err != nil {
				t.Error(err)
			}
			if _, err := s.GetTrace("turn"); err != nil {
				t.Error(err)
			}
			_, _, _ = store.ListSessions(1, 0)
		}()
	}
	wg.Wait()
	r, _ := store.GetSession("s")
	if r.TotalTurns != 1 || r.Tokens.TotalTokens != 50000 {
		t.Fatal(r)
	}
	tr, _ := s.GetTrace("turn")
	if len(tr.Spans) != 50 || tr.ContextSaturationPct != .5 {
		t.Fatal("context accumulated across requests")
	}
	for _, id := range []string{"next", "final"} {
		if err := s.IngestTrace(&domain.Trace{ID: id, SessionID: "s", TurnKey: true, Spans: []*domain.Span{{ID: id, Name: "Event: user_prompt"}}}); err != nil {
			t.Fatal(err)
		}
	}
	r, _ = store.GetSession("s")
	if r.TotalTurns != 2 || r.Tokens.TotalTokens != 0 || r.TotalCost != 0 {
		t.Fatal(r)
	}
}
