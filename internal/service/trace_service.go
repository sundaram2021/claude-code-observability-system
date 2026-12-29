package service

import (
	"hash/maphash"
	"sort"
	"sync"
	"time"

	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
)

type TraceService struct {
	repo    repository.TraceRepository
	bus     *EventBus
	seed    maphash.Seed
	locks   [64]sync.Mutex
	private bool
}

func NewTraceService(repo repository.TraceRepository, bus *EventBus) *TraceService {
	return &TraceService{repo: repo, bus: bus, seed: maphash.MakeSeed()}
}
func (s *TraceService) MetadataOnly() { s.private = true }

func cloneTrace(t *domain.Trace) *domain.Trace {
	out := *t
	out.RootSpan = nil
	out.Spans = make([]*domain.Span, len(t.Spans))
	for i, p := range t.Spans {
		cp := *p
		cp.Children = nil
		out.Spans[i] = &cp
	}
	return &out
}

// Serialize updates to one turn. Unrelated sessions can enrich in parallel.
// Never mutate spans that a reader, a snapshot or the event bus may still use.
func (s *TraceService) IngestTrace(t *domain.Trace) error {
	return s.IngestLogs(t, nil)
}

// IngestLogs emits each new generation once, including after a restart.
func (s *TraceService) IngestLogs(t *domain.Trace, observe func(*domain.Span)) error {
	if t == nil {
		return nil
	}
	for _, p := range t.Spans {
		if p == nil {
			return repository.ErrInvalid
		}
		p.Children = nil
		if p.ID == "" {
			p.ID = generateID("span_")
		}
		if p.Tool != nil && (p.Tool.IsError || p.Tool.ExitCode != 0) {
			p.Status = domain.StatusError
		}
	}
	if t.IsStartupPlumbing() {
		return nil
	}
	if t.ID == "" {
		t.ID = generateID("trc_")
	}
	t.RootSpan = nil
	if t.StartTime.IsZero() {
		t.StartTime = time.Now()
	}
	if t.EndTime.IsZero() {
		t.EndTime = time.Now()
	}
	if s.private {
		t.Redact()
	}

	// Only the legacy, unkeyed prompt fragment can be paired by proximity.
	// Claude OTLP explicitly sets TurnKey on events carrying a prompt ID.
	if !t.TurnKey && t.SessionID != "" && len(t.Spans) == 1 && t.Spans[0].Name == "Event: user_prompt" {
		if rows, _, _ := s.repo.ListTraces(domain.TraceFilter{SessionID: t.SessionID, Limit: 1}); len(rows) > 0 && !rows[0].TurnKey && rows[0].UserPrompt == "" && rows[0].IsCorrelatedWith(t) {
			t.ID = rows[0].ID
		}
	}
	lock := &s.locks[maphash.String(s.seed, t.ID)%uint64(len(s.locks))]
	lock.Lock()
	defer lock.Unlock()
	existing, _ := s.repo.GetTrace(t.ID)
	if existing != nil {
		if t.SessionID != "" && existing.SessionID != t.SessionID {
			return repository.ErrInvalid
		}
		dst := cloneTrace(existing)
		dst.MergeFrom(t)
		t = dst
	} else if len(t.Spans) > 1 {
		src := *t
		t.Spans = nil
		t.MergeFrom(&src)
	}
	if len(t.Spans) > 4096 {
		return repository.ErrInvalid
	}
	if t.EndTime.After(t.StartTime) {
		t.DurationMs = float64(t.EndTime.Sub(t.StartTime).Microseconds()) / 1000
	}
	var fresh []*domain.Span
	if observe != nil {
		start := 0
		if existing != nil {
			start = len(existing.Spans)
		}
		for _, p := range t.Spans[start:] {
			if p.Kind == domain.SpanKindGeneration {
				fresh = append(fresh, p)
			}
		}
	}
	sort.SliceStable(t.Spans, func(i, j int) bool { return t.Spans[i].StartTime.Before(t.Spans[j].StartTime) })
	enrichTracePrompt(t)
	enrichSpans(t)
	calculateTotals(t)
	if err := s.repo.SaveTrace(t); err != nil {
		return err
	}
	for _, p := range fresh {
		observe(p)
	}
	if s.bus != nil && s.bus.SubscriberCount() > 0 {
		s.bus.Publish(RealtimeEvent{Type: EventTraceCreated, Trace: t})
	}
	return nil
}
func (s *TraceService) GetTrace(id string) (*domain.Trace, error) {
	t, err := s.repo.GetTrace(id)
	if err != nil {
		return nil, err
	}
	out := cloneTrace(t)
	out.RootSpan = BuildSpanTree(out.Spans)
	return out, nil
}
func (s *TraceService) ListTraces(filter domain.TraceFilter) ([]*domain.Trace, int, error) {
	return s.repo.ListTraces(filter)
}
