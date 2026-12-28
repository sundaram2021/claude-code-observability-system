package repository

import (
	"slices"

	"github.com/claude-code/observability/internal/domain"
)

// ListTraces filters and returns traces according to query parameters.
func (s *MemoryStore) ListTraces(filter domain.TraceFilter) ([]*domain.Trace, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var total int
	filtered := make([]*domain.Trace, 0, min(64, s.order.Len()))
	for e := s.order.Front(); e != nil; e = e.Next() {
		t := e.Value.(*domain.Trace)
		if !filter.Matches(t) {
			continue
		}
		if total >= filter.Offset && (filter.Limit <= 0 || len(filtered) < filter.Limit) {
			filtered = append(filtered, t)
		}
		total++
	}
	return filtered, total, nil
}

// SaveSession registers or updates a Claude Code session.
func (s *MemoryStore) SaveSession(sess *domain.Session) error {
	if sess == nil || sess.ID == "" {
		return ErrInvalid
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.sessions[sess.ID]; !exists {
		if len(s.sessionOrder) >= s.maxSessions {
			oldest := s.sessionOrder[0]
			s.sessionOrder = s.sessionOrder[1:]
			delete(s.sessions, oldest)
		}
		s.sessionOrder = append(s.sessionOrder, sess.ID)
	}

	s.sessions[sess.ID] = sess
	return nil
}

// GetSession retrieves a Claude Code session by ID.
func (s *MemoryStore) GetSession(id string) (*domain.Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	sess, exists := s.sessions[id]
	if !exists {
		return nil, ErrNotFound
	}
	return sess, nil
}

// ListSessions returns recent sessions as summaries with pagination.
func (s *MemoryStore) ListSessions(limit, offset int) ([]domain.SessionSummary, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	total := len(s.sessionOrder)
	if offset >= total {
		return []domain.SessionSummary{}, total, nil
	}

	end := offset + min(limit, total-offset)
	if end > total {
		end = total
	}

	summaries := make([]domain.SessionSummary, 0, end-offset)
	// Iterate backwards from newest to oldest
	for i := total - 1 - offset; i >= total-end; i-- {
		id := s.sessionOrder[i]
		if sess, exists := s.sessions[id]; exists {
			summaries = append(summaries, sess.ToSummary())
		}
	}

	return summaries, total, nil
}

// Rebuild only the session whose retained membership changed.
func (s *MemoryStore) rebuild(id string) {
	group := s.members[id]
	if len(group) == 0 {
		delete(s.members, id)
		delete(s.sessions, id)
		if i := slices.Index(s.sessionOrder, id); i >= 0 {
			s.sessionOrder = slices.Delete(s.sessionOrder, i, i+1)
		}
		return
	}
	if s.sessions[id] == nil {
		if len(s.sessionOrder) >= s.maxSessions {
			delete(s.sessions, s.sessionOrder[0])
			s.sessionOrder = s.sessionOrder[1:]
		}
		s.sessionOrder = append(s.sessionOrder, id)
	}
	sess := &domain.Session{ID: id, Status: domain.StatusSuccess}
	for _, t := range group {
		sess.UpdateTotals(t)
	}
	s.sessions[id] = sess
}

// Keep the same recency order as the live view after a reload.
func (s *MemoryStore) touch(id string) {
	if len(s.sessionOrder) == 0 || s.sessionOrder[len(s.sessionOrder)-1] == id {
		return
	}
	if i := slices.Index(s.sessionOrder, id); i >= 0 {
		copy(s.sessionOrder[i:], s.sessionOrder[i+1:])
		s.sessionOrder[len(s.sessionOrder)-1] = id
	}
}
