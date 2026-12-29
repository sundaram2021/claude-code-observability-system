package main

import (
	"path/filepath"
	"testing"

	"github.com/claude-code/observability/internal/config"
	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
)

func TestHistoryIgnoresOldGeneratedRuns(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	path := filepath.Join(dir, "observability_traces.json")
	records := []*domain.Trace{
		{ID: "old", Spans: []*domain.Span{{ID: "gen_1_old", ParentID: "span_root_old", Name: "claude.generation:plan"}}},
		{ID: "retain", Spans: []*domain.Span{{ID: "gen_1_retain", Name: "claude.generation:plan"}}},
	}
	if err := repository.SaveArray(path, records); err != nil {
		t.Fatal(err)
	}
	store := repository.NewMemoryStore(10, 10)
	_, _, flush := history(config.Load(), store)
	flush()
	rows, _, err := store.ListTraces(domain.TraceFilter{})
	if err != nil || len(rows) != 1 || rows[0].ID != "retain" {
		t.Fatal(rows, err)
	}
	if rows, err = repository.LoadArray[*domain.Trace](path, 10); err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
}
