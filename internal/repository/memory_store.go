package repository

import (
	"container/list"
	"slices"
	"sync"

	"github.com/claude-code/observability/internal/domain"
)

// Published trace and session pointers are immutable. Readers release the
// index lock before filtering, walking trees or encoding a snapshot.
type MemoryStore struct {
	mu                     sync.RWMutex
	order                  list.List
	traceIndex             map[string]*list.Element
	spanIndex              map[string]*domain.Span
	sessions               map[string]*domain.Session
	sessionOrder           []string
	members                map[string]map[string]*domain.Trace
	maxSessions, maxTraces int
	Changed                func()
}

func NewMemoryStore(maxTraces, maxSessions int) *MemoryStore {
	return &MemoryStore{
		traceIndex: map[string]*list.Element{}, spanIndex: map[string]*domain.Span{},
		sessions: map[string]*domain.Session{}, members: map[string]map[string]*domain.Trace{},
		maxSessions: max(1, maxSessions), maxTraces: max(1, maxTraces),
	}
}
func (s *MemoryStore) changed() {
	if s.Changed != nil {
		s.Changed()
	}
}
func (s *MemoryStore) SaveTrace(t *domain.Trace) error {
	if t == nil || t.ID == "" {
		return ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	node := s.traceIndex[t.ID]
	replaced := node != nil
	if replaced {
		prev := node.Value.(*domain.Trace)
		if prev.SessionID != t.SessionID {
			return ErrInvalid
		}
		if len(prev.Scores) > 0 {
			t.Scores = prev.Scores
		}
		s.unindex(prev)
		node.Value = t
	} else {
		if s.order.Len() >= s.maxTraces {
			s.remove(s.order.Back())
		}
		s.traceIndex[t.ID] = s.order.PushFront(t)
	}
	for _, p := range t.Spans {
		s.spanIndex[p.ID] = p
	}
	if id := t.SessionID; id != "" {
		if s.members[id] == nil {
			s.members[id] = make(map[string]*domain.Trace)
		}
		s.members[id][t.ID] = t
		if replaced || s.sessions[id] == nil && len(s.members[id]) > 1 {
			s.rebuild(id)
		} else {
			s.updateSessionUnderLock(t)
		}
	}
	s.changed()
	return nil
}
func (s *MemoryStore) unindex(t *domain.Trace) {
	for _, p := range t.Spans {
		if s.spanIndex[p.ID] == p {
			delete(s.spanIndex, p.ID)
		}
	}
}
func (s *MemoryStore) remove(el *list.Element) {
	t := el.Value.(*domain.Trace)
	s.unindex(t)
	s.order.Remove(el)
	delete(s.traceIndex, t.ID)
	if id := t.SessionID; id != "" {
		delete(s.members[id], t.ID)
		if len(s.members[id]) == 0 {
			delete(s.members, id)
			if _, ok := s.sessions[id]; ok {
				delete(s.sessions, id)
				s.sessionOrder = slices.DeleteFunc(s.sessionOrder, func(key string) bool { return key == id })
			}
		} else if s.sessions[id] != nil {
			s.rebuild(id)
		}
	}
}
func (s *MemoryStore) GetTrace(id string) (*domain.Trace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if el := s.traceIndex[id]; el != nil {
		return el.Value.(*domain.Trace), nil
	}
	return nil, ErrNotFound
}
func (s *MemoryStore) AttachScore(score *domain.Score) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if el := s.traceIndex[score.TraceID]; el != nil {
		t := *el.Value.(*domain.Trace)
		t.Scores = append(slices.Clone(t.Scores), score)
		el.Value = &t
		if t.SessionID != "" {
			s.members[t.SessionID][t.ID] = &t
		}
		s.changed()
	}
}
func (s *MemoryStore) SaveSpan(p *domain.Span) error {
	if p == nil || p.ID == "" {
		return ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.spanIndex[p.ID] = p
	if el := s.traceIndex[p.TraceID]; el != nil {
		t := *el.Value.(*domain.Trace)
		t.Spans = slices.Clone(t.Spans)
		i := slices.IndexFunc(t.Spans, func(v *domain.Span) bool { return v.ID == p.ID })
		if i < 0 {
			t.Spans = append(t.Spans, p)
		} else {
			t.Spans[i] = p
		}
		el.Value = &t
		if t.SessionID != "" {
			s.members[t.SessionID][t.ID] = &t
		}
		s.changed()
	}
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
	if el := s.traceIndex[id]; el != nil {
		s.remove(el)
		s.changed()
	}
	return nil
}
func (s *MemoryStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.order.Init()
	clear(s.traceIndex)
	clear(s.spanIndex)
	clear(s.sessions)
	clear(s.members)
	s.sessionOrder = nil
	s.changed()
	return nil
}
