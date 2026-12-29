package repository

import (
	"bufio"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/claude-code/observability/internal/domain"
)

// Coalesce bursts. No polling goroutine, timers or disk writes while idle.
// A mutation during a flush schedules its own next flush.
type Snapshot struct {
	scheduled atomic.Bool
	writer    sync.Mutex
	save      func() error
}

func NewSnapshot(save func() error) *Snapshot { return &Snapshot{save: save} }
func (s *Snapshot) Dirty() {
	if s.scheduled.CompareAndSwap(false, true) {
		time.AfterFunc(2*time.Second, s.Flush)
	}
}
func (s *Snapshot) Flush() {
	s.writer.Lock()
	defer s.writer.Unlock()
	if !s.scheduled.Swap(false) {
		return
	}
	if err := s.save(); err != nil {
		log.Printf("snapshot: %v", err)
		s.Dirty()
	}
}

// Write an array one record at a time to bound transient memory.
func SaveArray[T any](path string, items []T) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".observer-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	w := bufio.NewWriterSize(f, 32768)
	enc := json.NewEncoder(w)
	w.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			w.WriteByte(',')
		}
		if err := enc.Encode(item); err != nil {
			return err
		}
	}
	w.WriteByte(']')
	if err := w.Flush(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func LoadArray[T any](path string, limit int) ([]T, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	d := json.NewDecoder(f)
	if tok, err := d.Token(); err != nil || tok != json.Delim('[') {
		return nil, errors.New("invalid snapshot")
	}
	var result []T
	for d.More() && len(result) < limit {
		var v T
		if err := d.Decode(&v); err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	if !d.More() {
		if _, err = d.Token(); err != nil {
			return nil, err
		}
	}
	return result, nil
}
func SaveHistory(store TraceRepository, path string) error {
	rows, _, err := store.ListTraces(domain.TraceFilter{})
	if err != nil {
		return err
	}
	return SaveArray(path, rows)
}
