package repository

import (
	"encoding/json"
	"slices"

	"github.com/claude-code/observability/internal/domain"
)

// Scores belong to retained turns. Update the SQLite row in place so adding
// a rating never changes the turn's ingestion order or extends its lifetime.
func (s *MemoryStore) SaveScore(score *domain.Score) error {
	if score == nil || score.ID == "" || score.TraceID == "" || score.Name == "" {
		return ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.traceIndex[score.TraceID]
	if e == nil {
		return ErrNotFound
	}
	t := *e.Value.(*domain.Trace)
	sc := *score
	t.Scores = slices.Clone(t.Scores)
	i := slices.IndexFunc(t.Scores, func(v *domain.Score) bool { return v != nil && v.ID == sc.ID })
	if i < 0 {
		t.Scores = append(t.Scores, &sc)
	} else {
		t.Scores[i] = &sc
	}
	if s.db != nil {
		b, err := json.Marshal(&t)
		if err != nil {
			return err
		}
		if _, err = s.db.Exec("UPDATE turns SET payload = ? WHERE id = ?", b, t.ID); err != nil {
			return err
		}
	}
	e.Value = &t
	if t.SessionID != "" {
		s.members[t.SessionID][t.ID] = &t
	}
	return nil
}

func (s *MemoryStore) GetScores(id string) ([]*domain.Score, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if e := s.traceIndex[id]; e != nil {
		return append([]*domain.Score{}, e.Value.(*domain.Trace).Scores...), nil
	}
	return []*domain.Score{}, nil
}

func (s *MemoryStore) ListAllScores() ([]*domain.Score, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	scores := []*domain.Score{}
	for e := s.order.Back(); e != nil; e = e.Prev() {
		scores = append(scores, e.Value.(*domain.Trace).Scores...)
	}
	return scores, nil
}
