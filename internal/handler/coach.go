package handler

import (
	"net/http"
	"sync"
	"time"

	"github.com/claude-code/observability/internal/coach"
	"github.com/claude-code/observability/internal/service"
)

// A manually started collector outlives every session. A managed collector
// gives the last exporter time to flush before terminating.
type CoachHandler struct {
	Companion  bool
	Engine     *coach.Engine
	Bus        *service.EventBus
	Dirty      func()
	Shutdown   func()
	mu         sync.Mutex
	live       map[string]bool
	generation int
}

func (h *CoachHandler) lease(ev coach.Event) {
	if h.Shutdown == nil || (ev.Kind != "SessionStart" && ev.Kind != "SessionEnd") {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.live == nil {
		h.live = map[string]bool{}
	}
	switch ev.Kind {
	case "SessionStart":
		h.generation++
		h.live[ev.Session] = true
	case "SessionEnd":
		delete(h.live, ev.Session)
		if len(h.live) == 0 {
			h.generation++
			gen := h.generation
			time.AfterFunc(6*time.Second, func() {
				h.mu.Lock()
				defer h.mu.Unlock()
				if gen == h.generation {
					h.Shutdown()
				}
			})
		}
	}
}
func (h *CoachHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		WriteJSON(w, 200, struct {
			coach.View
			Companion bool `json:"companion,omitempty"`
		}{h.Engine.View(), h.Companion})
		return
	}
	if r.Header.Get("X-Claude-Observer") != "1" || r.Header.Get("Origin") != "" {
		WriteError(w, 403, "local hook only")
		return
	}
	var ev coach.Event
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := ReadJSON(r, &ev); err != nil || ev.Session == "" || len(ev.Session) > 160 || len(ev.Project) != 24 || len(ev.Active) > len(coach.Lessons) {
		WriteError(w, 400, "invalid hook")
		return
	}
	h.lease(ev)
	result := h.Engine.Handle(ev)
	h.Dirty()
	if h.Bus.SubscriberCount() > 0 {
		h.Bus.Publish(service.RealtimeEvent{Type: service.EventSessionAlert})
	}
	WriteJSON(w, 200, result)
}
