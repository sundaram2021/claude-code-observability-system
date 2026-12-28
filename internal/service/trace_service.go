package service

import (
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
)

// TraceService orchestrates trace and span storage, hierarchy, and notifications.
type TraceService struct {
	repo    repository.TraceRepository
	bus     *EventBus
	mu      sync.Mutex
	private bool
}

// NewTraceService creates an instance of TraceService.
func NewTraceService(repo repository.TraceRepository, bus *EventBus) *TraceService {
	return &TraceService{
		repo: repo,
		bus:  bus,
	}
}

// MetadataOnly switches off content before any data leaves ingestion.
func (s *TraceService) MetadataOnly() { s.private = true }

func (s *TraceService) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.repo.Clear(); err != nil {
		return err
	}
	if s.bus != nil {
		s.bus.Publish(RealtimeEvent{Type: "RESET"})
	}
	return nil
}

// IngestTrace enriches, builds tree, computes totals, stores, and broadcasts a trace.
func (s *TraceService) IngestTrace(t *domain.Trace) error {
	if t == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ingestLocked(t)
}

func (s *TraceService) ingestLocked(t *domain.Trace) error {
	t.RootSpan = nil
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
	if t.StartTime.IsZero() {
		t.StartTime = time.Now()
	}
	if t.EndTime.IsZero() {
		t.EndTime = time.Now()
	}
	if t.DurationMs == 0 {
		t.DurationMs = float64(t.EndTime.Sub(t.StartTime).Microseconds()) / 1000.0
	}

	// Distinct turn IDs are authoritative. Only join a legacy prompt-only
	// fragment to a generation lacking its prompt.
	existing, err := s.repo.GetTrace(t.ID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	if existing == nil && len(t.Spans) == 1 && t.Spans[0].Name == "Event: user_prompt" && t.UserPrompt == "" && t.SessionID != "" {
		if prev, _, _ := s.repo.ListTraces(domain.TraceFilter{SessionID: t.SessionID, Limit: 1}); len(prev) == 1 && prev[0].UserPrompt == "" && prev[0].IsCorrelatedWith(t) {
			existing = prev[0]
		}
	}
	if t.SessionID == "" && existing == nil {
		t.SessionID = t.ID
	}
	if s.private {
		t.Redact()
		t.Scores = nil
	}
	if existing != nil {
		if t.SessionID != "" && existing.SessionID != "" && t.SessionID != existing.SessionID {
			return repository.ErrInvalid
		}
		copyTrace := *existing
		copyTrace.Spans = make([]*domain.Span, len(existing.Spans))
		for i, p := range existing.Spans {
			cp := *p
			copyTrace.Spans[i] = &cp
		}
		copyTrace.MergeFrom(t)
		*t = copyTrace
	} else {
		// Coalesce duplicate span IDs even within one exporter batch.
		incoming := *t
		t.Spans = nil
		t.MergeFrom(&incoming)
	}
	if len(t.Spans) > 4096 {
		return repository.ErrInvalid
	}
	sort.SliceStable(t.Spans, func(i, j int) bool { return t.Spans[i].StartTime.Before(t.Spans[j].StartTime) })
	if t.EndTime.After(t.StartTime) {
		t.DurationMs = float64(t.EndTime.Sub(t.StartTime).Microseconds()) / 1000
	}
	enrichTracePrompt(t)
	enrichSpans(t)
	calculateTotals(t)
	// Persist only the flat representation. The detail route builds the tree.
	t.RootSpan = nil

	if err := s.repo.SaveTrace(t); err != nil {
		return err
	}
	if s.bus != nil && s.bus.SubscriberCount() > 0 {
		ev := RealtimeEvent{Type: EventTraceCreated, Trace: t}
		if repo, ok := s.repo.(repository.SessionRepository); ok && t.SessionID != "" {
			if sess, err := repo.GetSession(t.SessionID); err == nil {
				summary := sess.ToSummary()
				ev.Session = &summary
				if t.Status == domain.StatusError {
					if rows, _, err := s.repo.ListTraces(domain.TraceFilter{SessionID: t.SessionID}); err == nil {
						ev.Message = domain.Diagnose(rows).Loop
					}
				}
			}
		}
		s.bus.Publish(ev)
	}
	return nil
}

// GetTrace retrieves a trace by ID with reconstructed span hierarchy.
func (s *TraceService) GetTrace(id string) (*domain.Trace, error) {
	trace, err := s.repo.GetTrace(id)
	if err != nil {
		return nil, err
	}
	out := *trace
	out.RootSpan = BuildSpanTree(trace.Spans)
	return &out, nil
}

// ListTraces retrieves traces matching the provided filter.
func (s *TraceService) ListTraces(filter domain.TraceFilter) ([]*domain.Trace, int, error) {
	return s.repo.ListTraces(filter)
}

func (s *TraceService) NotifyMetrics() {
	if s.bus != nil {
		s.bus.Publish(RealtimeEvent{Type: "METRICS"})
	}
}
