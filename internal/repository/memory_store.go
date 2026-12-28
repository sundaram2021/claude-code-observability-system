package repository

import (
	"container/list"
	"database/sql"
	"sync"

	"github.com/claude-code/observability/internal/domain"
)

// Stored traces are immutable. Writers replace a snapshot, so readers and SSE
// encoders never traverse slices being mutated by a concurrent ingest.
type MemoryStore struct {
	mu           sync.RWMutex
	db           *sql.DB
	capacity     int
	order        list.List
	traceIndex   map[string]*list.Element
	spanIndex    map[string]*domain.Span
	sessions     map[string]*domain.Session
	sessionOrder []string
	maxSessions  int
	members      map[string]map[string]*domain.Trace
}

func NewMemoryStore(maxTraces, maxSessions int) *MemoryStore {
	if maxTraces <= 0 {
		maxTraces = 1000
	}
	if maxSessions <= 0 {
		maxSessions = 200
	}
	return &MemoryStore{capacity: maxTraces, maxSessions: maxSessions, traceIndex: make(map[string]*list.Element),
		spanIndex: make(map[string]*domain.Span), sessions: make(map[string]*domain.Session), members: make(map[string]map[string]*domain.Trace)}
}
func (s *MemoryStore) SaveTrace(t *domain.Trace) error {
	_, err := s.SaveTraceWithEviction(t)
	return err
}

// SaveTraceWithEviction returns the other session affected by retention.
func (s *MemoryStore) SaveTraceWithEviction(t *domain.Trace) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var affected string
	if t != nil && s.traceIndex[t.ID] == nil && s.order.Len() >= s.capacity {
		id := s.order.Back().Value.(*domain.Trace).SessionID
		if id != t.SessionID && s.sessions[id] != nil {
			affected = id
		}
	}
	return affected, s.save(t)
}
func (s *MemoryStore) save(t *domain.Trace) error {
	if t == nil || t.ID == "" {
		return ErrInvalid
	}
	for _, p := range t.Spans {
		if p == nil {
			return ErrInvalid
		}
	}
	old := s.traceIndex[t.ID]
	if old != nil {
		// A rating may have arrived while the next trace fragment was merging.
		// Scores are updated separately, never replaced by an older snapshot.
		if current := old.Value.(*domain.Trace); current != t {
			t.Scores = current.Scores
		}
	}
	evict := ""
	if old == nil && s.order.Len() >= s.capacity {
		old = s.order.Back()
		evict = old.Value.(*domain.Trace).ID
	}
	if err := s.persist(t, evict); err != nil {
		return err
	}
	if old != nil {
		s.remove(old, t.SessionID)
	}
	s.traceIndex[t.ID] = s.order.PushFront(t)
	for _, p := range t.Spans {
		s.spanIndex[p.ID] = p
	}
	if id := t.SessionID; id != "" {
		if s.members[id] == nil {
			s.members[id] = make(map[string]*domain.Trace)
		}
		s.members[id][t.ID] = t
		if old == nil && s.sessions[id] != nil {
			updated := *s.sessions[id]
			updated.UpdateTotals(t)
			s.sessions[id] = &updated
		} else {
			s.rebuild(id)
		}
		s.touch(id)
	}
	return nil
}
func (s *MemoryStore) remove(e *list.Element, replacingSession string) {
	t := s.order.Remove(e).(*domain.Trace)
	delete(s.traceIndex, t.ID)
	for _, p := range t.Spans {
		if s.spanIndex[p.ID] == p {
			delete(s.spanIndex, p.ID)
		}
	}
	if id := t.SessionID; id != "" {
		delete(s.members[id], t.ID)
		if id != replacingSession && (s.sessions[id] != nil || len(s.members[id]) == 0) {
			s.rebuild(id)
		}
	}
}
func (s *MemoryStore) GetTrace(id string) (*domain.Trace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if e := s.traceIndex[id]; e != nil {
		return e.Value.(*domain.Trace), nil
	}
	return nil, ErrNotFound
}
func (s *MemoryStore) SaveSpan(p *domain.Span) error {
	if p == nil || p.ID == "" {
		return ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.traceIndex[p.TraceID]; e != nil {
		t := *e.Value.(*domain.Trace)
		t.Spans = append([]*domain.Span(nil), t.Spans...)
		for i, old := range t.Spans {
			if old.ID == p.ID {
				t.Spans[i] = p
				return s.save(&t)
			}
		}
		t.Spans = append(t.Spans, p)
		return s.save(&t)
	}
	s.spanIndex[p.ID] = p
	return nil
}
func (s *MemoryStore) GetSpan(id string) (*domain.Span, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if p := s.spanIndex[id]; p != nil {
		return p, nil
	}
	return nil, ErrNotFound
}
func (s *MemoryStore) Count() int { s.mu.RLock(); defer s.mu.RUnlock(); return s.order.Len() }
func (s *MemoryStore) DeleteTrace(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.traceIndex[id]; e != nil {
		if s.db != nil {
			if _, err := s.db.Exec("DELETE FROM turns WHERE id=?", id); err != nil {
				return err
			}
		}
		s.remove(e, "")
	}
	return nil
}
func (s *MemoryStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		if _, err := s.db.Exec("DELETE FROM turns"); err != nil {
			return err
		}
	}
	s.order.Init()
	clear(s.traceIndex)
	clear(s.spanIndex)
	clear(s.members)
	clear(s.sessions)
	s.sessionOrder = nil
	return nil
}
