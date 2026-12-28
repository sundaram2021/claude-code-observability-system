package repository_test

import (
	"testing"

	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
)

func TestScoreStore_SaveAndRetrieve(t *testing.T) {
	store := repository.NewMemoryStore(2, 2)
	for _, id := range []string{"trc_1", "trc_2"} {
		if err := store.SaveTrace(&domain.Trace{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SaveScore(&domain.Score{ID: "x", TraceID: "missing", Name: "test"}); err != repository.ErrNotFound {
		t.Fatalf("missing trace: %v", err)
	}

	// Invalid checks
	if err := store.SaveScore(nil); err != repository.ErrInvalid {
		t.Errorf("expected ErrInvalid for nil score")
	}
	if err := store.SaveScore(&domain.Score{ID: ""}); err != repository.ErrInvalid {
		t.Errorf("expected ErrInvalid for empty ID")
	}

	sc1 := domain.NewScore("sc_1", "trc_1", "", "accuracy", 1.0, "perfect", "USER")
	sc2 := domain.NewScore("sc_2", "trc_1", "", "latency_rating", 0.8, "fast", "USER")
	sc3 := domain.NewScore("sc_3", "trc_2", "", "accuracy", 0.5, "partial", "USER")

	for _, sc := range []*domain.Score{sc1, sc2, sc3, sc2} {
		if err := store.SaveScore(sc); err != nil {
			t.Fatal(err)
		}
	}
	scoresT1, err := store.GetScores("trc_1")
	if err != nil || len(scoresT1) != 2 {
		t.Fatalf("expected two distinct scores, got %+v (%v)", scoresT1, err)
	}
	if err := store.SaveTrace(&domain.Trace{ID: "trc_3"}); err != nil {
		t.Fatal(err)
	}
	scoresT1, _ = store.GetScores("trc_1")
	if len(scoresT1) != 0 {
		t.Fatalf("scores for expired trace: %+v", scoresT1)
	}
	// Empty trace ID
	emptyScores, _ := store.GetScores("non_existent_trace")
	if len(emptyScores) != 0 {
		t.Errorf("expected empty slice for non-existent trace")
	}

	all, _ := store.ListAllScores()
	if len(all) != 1 || all[0].ID != "sc_3" {
		t.Errorf("expected only the score on trc_2, got %v", all)
	}
}
