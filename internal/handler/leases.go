package handler

import (
	"net/http"
	"sync"
	"time"
)

// A manually launched server is never owned by a plugin session.
type Leases struct {
	mu     sync.Mutex
	active map[string]bool
	timer  *time.Timer
	delay  time.Duration
	stop   func()
}

func NewLeases(stop func(), delay time.Duration) *Leases {
	return &Leases{active: map[string]bool{}, delay: delay, stop: stop}
}
func (l *Leases) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID     string
		Action string
	}
	if err := ReadJSON(r, &req); err != nil || req.ID == "" || len(req.ID) > 256 || (req.Action != "start" && req.Action != "stop") {
		WriteError(w, 400, "invalid session lease")
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if req.Action == "start" {
		if l.timer != nil {
			l.timer.Stop()
			l.timer = nil
		}
		l.active[req.ID] = true
	} else if l.active[req.ID] {
		delete(l.active, req.ID)
		if len(l.active) == 0 && l.stop != nil {
			l.timer = time.AfterFunc(l.delay, func() {
				l.mu.Lock()
				defer l.mu.Unlock()
				if len(l.active) == 0 {
					l.stop()
				}
			})
		}
	}
	WriteSuccess(w, 200, len(l.active), 1)
}
