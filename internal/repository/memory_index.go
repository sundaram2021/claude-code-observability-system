package repository

import (
	"time"

	"github.com/claude-code/observability/internal/domain"
)

// ListTraces filters and returns traces according to query parameters.
func (s *MemoryStore) ListTraces(filter domain.TraceFilter) ([]*domain.Trace, int, error) {
	s.mu.RLock()

	allTraces := make([]*domain.Trace, 0, s.order.Len())
	for node := s.order.Front(); node != nil; node = node.Next() {
		allTraces = append(allTraces, node.Value.(*domain.Trace))
	}
	s.mu.RUnlock()
	filtered := allTraces[:0]

	for _, t := range allTraces {
		if filter.Matches(t) {
			filtered = append(filtered, t)
		}
	}

	total := len(filtered)
	start := filter.Offset
	if start >= total {
		return []*domain.Trace{}, total, nil
	}

	end := total
	if filter.Limit > 0 && start+filter.Limit < total {
		end = start + filter.Limit
	}

	return filtered[start:end], total, nil
}

// SaveSession registers or updates a Claude Code session.
func (s *MemoryStore) SaveSession(sess *domain.Session) error {
	if sess == nil || sess.ID == "" {
		return ErrInvalid
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.put(sess)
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

	end := offset + limit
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

func (s *MemoryStore) put(sess *domain.Session) {
	if s.sessions[sess.ID] == nil {
		if len(s.sessionOrder) >= s.maxSessions {
			delete(s.sessions, s.sessionOrder[0])
			s.sessionOrder = s.sessionOrder[1:]
		}
		s.sessionOrder = append(s.sessionOrder, sess.ID)
	}
	s.sessions[sess.ID] = sess
}
func (s *MemoryStore) updateSessionUnderLock(t *domain.Trace) {
	v := domain.Session{ID: t.SessionID, Project: t.Project, CreatedAt: t.StartTime, Status: domain.StatusSuccess}
	if prev := s.sessions[t.SessionID]; prev != nil {
		v = *prev
	}
	if v.CreatedAt.IsZero() {
		v.CreatedAt = time.Now()
	}
	v.UpdateTotals(t)
	s.put(&v)
}
func (s *MemoryStore) rebuild(id string) {
	v := domain.Session{ID: id, Status: domain.StatusSuccess}
	for _, t := range s.members[id] {
		if v.CreatedAt.IsZero() || t.StartTime.Before(v.CreatedAt) {
			v.CreatedAt = t.StartTime
			v.Project = t.Project
		}
		v.UpdateTotals(t)
	}
	s.put(&v)
}
