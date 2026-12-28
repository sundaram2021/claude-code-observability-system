package repository_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
	"github.com/claude-code/observability/internal/service"
)

func TestSQLiteRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traces.db")
	open := func() *repository.MemoryStore {
		store, err := repository.OpenStore(path, 2, 2, false)
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	store := open()
	svc := service.NewTraceService(store, nil)
	svc.MetadataOnly()
	put := func(id string, cost float64) {
		tr := &domain.Trace{ID: id, Name: "private", UserPrompt: "private", UserOutput: "private", SessionID: "session", Metadata: map[string]string{"key": "private"}, Spans: []*domain.Span{
			{ID: id + "-gen", Name: "private", Model: "new-model", CostUSD: cost, Tokens: domain.TokenUsage{InputTokens: 500}, Metadata: map[string]string{"prompt": "private"}},
			{ID: id + "-tool", ErrorMsg: "private", Tool: &domain.ToolCall{Name: "Bash", Input: "private", Output: "private"}},
		}}
		if err := svc.IngestTrace(tr); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(tr)
		if strings.Contains(string(b), "private") {
			t.Fatal("content exposed")
		}
	}
	put("a", 1)
	put("a", 2)
	put("b", 3)
	s, _ := store.GetSession("session")
	if s.TotalCost != 5 || s.TotalTurns != 2 || s.Tokens.TotalTokens != 1000 {
		t.Fatal(s)
	}
	put("c", 4)
	store.Close()
	store = open()
	s, _ = store.GetSession("session")
	if store.Count() != 2 || s.TotalCost != 7 || s.TotalTurns != 2 {
		t.Fatal(s)
	}
	if _, err := store.GetTrace("a"); err != repository.ErrNotFound {
		t.Fatal("eviction was not persisted")
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	store.Close()
	store = open()
	defer store.Close()
	if store.Count() != 0 {
		t.Fatal("cleared traces returned")
	}
}
func TestParallelUpdatesAndReads(t *testing.T) {
	store := repository.NewMemoryStore(10, 10)
	svc := service.NewTraceService(store, nil)
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			err := svc.IngestTrace(&domain.Trace{ID: "turn", SessionID: "run", Spans: []*domain.Span{{ID: fmt.Sprint(i), CostUSD: 1}}})
			if err != nil {
				t.Error(err)
			}
			data, _ := svc.GetTrace("turn")
			if _, err = json.Marshal(data); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	session, _ := store.GetSession("run")
	if session.TotalTurns != 1 || session.TotalCost != 40 {
		t.Fatalf("%+v", session)
	}
}
