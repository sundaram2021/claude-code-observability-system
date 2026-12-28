package stream

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/claude-code/observability/internal/domain"
)

func validateSource(source string) error {
	if source != "codex" && source != "opencode" {
		return fmt.Errorf("expected codex or opencode")
	}
	return nil
}

func Read(input io.Reader, source, run, model string, capture bool, emit func(*domain.Trace) error) error {
	if err := validateSource(source); err != nil {
		return err
	}
	if run == "" {
		var b [12]byte
		if _, err := rand.Read(b[:]); err != nil {
			return err
		}
		run = fmt.Sprintf("%x", b)
	}
	d := decoder{source: source, model: model, run: run, capture: capture, calls: make(map[string]call)}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 16<<10), 8<<20)
	accepted := 0
	for line := 1; scanner.Scan(); line++ {
		if len(bytes.TrimSpace(scanner.Bytes())) == 0 {
			continue
		}
		var e event
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return fmt.Errorf("invalid %s JSON at line %d: %w", source, line, err)
		}
		if t := d.decode(e); t != nil {
			if err := emit(t); err != nil {
				return err
			}
			accepted++
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if accepted == 0 {
		return fmt.Errorf("no supported %s events in input", source)
	}
	return nil
}

func Pipe(source string, port int) error {
	if err := validateSource(source); err != nil {
		return err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	url := fmt.Sprintf("http://127.0.0.1:%d/api/v1/", port)
	info, err := client.Get(url + "info")
	if err != nil {
		return fmt.Errorf("start the observability server first: %w", err)
	}
	var cfg struct {
		App     string
		Capture bool
	}
	err = json.NewDecoder(info.Body).Decode(&cfg)
	info.Body.Close()
	if err != nil || cfg.App != "agent-observability" {
		return fmt.Errorf("expected observability server on port %d", port)
	}
	lease := fmt.Sprintf("stream-%d", os.Getpid())
	sendLease := func(action string) error {
		b, _ := json.Marshal(map[string]string{"id": lease, "action": action})
		res, err := client.Post(url+"leases", "application/json", bytes.NewReader(b))
		if err != nil {
			return err
		}
		defer res.Body.Close()
		io.Copy(io.Discard, res.Body)
		if res.StatusCode != 200 {
			return fmt.Errorf("session lease: %s", res.Status)
		}
		return nil
	}
	if err := sendLease("start"); err != nil {
		return err
	}
	defer sendLease("stop")
	capture := cfg.Capture && os.Getenv("OBS_CAPTURE_CONTENT") == "1"
	return Read(io.TeeReader(os.Stdin, os.Stdout), source, os.Getenv("OBS_RUN_ID"), os.Getenv("OBS_MODEL"), capture, func(t *domain.Trace) error {
		b, err := json.Marshal(t)
		if err != nil {
			return err
		}
		res, err := client.Post(url+"traces?compact=1&stream=1", "application/json", bytes.NewReader(b))
		if err != nil {
			return err
		}
		defer res.Body.Close()
		io.Copy(io.Discard, res.Body)
		if res.StatusCode >= 300 {
			return fmt.Errorf("ingest %s: %s", source, res.Status)
		}
		return nil
	})
}

// Import accepts the legacy JSON snapshot, newest first. Never change the
// old file. Send it through normal ingestion so local privacy policy applies.
func Import(input io.Reader, port int) error {
	var traces []*domain.Trace
	if err := json.NewDecoder(input).Decode(&traces); err != nil {
		return err
	}
	client := http.Client{Timeout: 10 * time.Second}
	for i := len(traces) - 1; i >= 0; i-- {
		t := traces[i]
		if t == nil || t.ID == "" {
			continue
		}
		t.RootSpan = nil
		scores := t.Scores
		t.Scores = nil
		for _, p := range t.Spans {
			if p != nil {
				p.Children = nil
			}
		}
		b, err := json.Marshal(t)
		if err != nil {
			return err
		}
		res, err := client.Post(fmt.Sprintf("http://127.0.0.1:%d/api/v1/traces?compact=1", port), "application/json", bytes.NewReader(b))
		if err != nil {
			return err
		}
		res.Body.Close()
		if res.StatusCode != 201 {
			return fmt.Errorf("import row %d: %s", i, res.Status)
		}
		// Restore evaluations through the same validation and persistence
		// path as manual scores. Trace redaction still applies to the turn.
		for j, score := range scores {
			if score == nil || score.Name == "" {
				continue
			}
			score.TraceID = t.ID
			if score.ID == "" {
				score.ID = fmt.Sprintf("legacy-%s-%d", t.ID, j)
			}
			data, err := json.Marshal(score)
			if err != nil {
				return err
			}
			res, err := client.Post(fmt.Sprintf("http://127.0.0.1:%d/api/v1/scores", port), "application/json", bytes.NewReader(data))
			if err != nil {
				return err
			}
			io.Copy(io.Discard, res.Body)
			res.Body.Close()
			if res.StatusCode != http.StatusCreated {
				return fmt.Errorf("import row %d score %d: %s", i, j, res.Status)
			}
		}
	}
	return nil
}
