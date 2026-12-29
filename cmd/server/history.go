package main

import (
	"log"
	"os"
	"path/filepath"
	"strconv"

	"github.com/claude-code/observability/internal/coach"
	"github.com/claude-code/observability/internal/config"
	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
)

func configDir() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}
func reportPath() string { return filepath.Join(configDir(), "observability_reports.json") }
func policy() coach.Policy {
	usd, _ := strconv.ParseFloat(os.Getenv("OBS_BUDGET_USD"), 64)
	if !(usd > 0 && usd < 1e9) {
		usd = 0
	}
	tokens, _ := strconv.Atoi(os.Getenv("OBS_BUDGET_TOKENS"))
	agent, err := strconv.Atoi(os.Getenv("OBS_AGENT_TOKENS"))
	if err != nil {
		agent = 50000
	}
	return coach.Policy{USD: usd, Tokens: tokens, AgentTokens: agent}
}
func captureContent() bool {
	return !isCompanion(os.Args[0]) && os.Getenv("OBS_CAPTURE_CONTENT") == "1"
}

func history(cfg *config.Config, store *repository.MemoryStore) (*coach.Engine, func(), func()) {
	path := filepath.Join(configDir(), "observability_traces_v2.json")
	input := path
	if _, err := os.Stat(path); os.IsNotExist(err) {
		input = filepath.Join(configDir(), "observability_traces.json")
	}
	rows, err := repository.LoadArray[*domain.Trace](input, cfg.MaxTraces)
	if err != nil {
		log.Println("trace history:", err)
	}
	capture := captureContent()
	for i := len(rows) - 1; i >= 0; i-- {
		t := rows[i]
		if t == nil {
			continue
		}
		t.RootSpan = nil
		valid := true
		for _, p := range t.Spans {
			// Older dashboards stored generated examples alongside actual runs.
			if p == nil || (p.ID == "gen_1_"+t.ID && p.ParentID == "span_root_"+t.ID) {
				valid = false
				break
			}
			p.Children = nil
		}
		if !valid {
			continue
		}
		if !capture {
			t.Redact()
		}
		_ = store.SaveTrace(t)
	}
	reports, rerr := repository.LoadArray[coach.Report](reportPath(), cfg.MaxSessions)
	if rerr != nil {
		log.Println("report history:", rerr)
	}
	engine := coach.New(cfg.MaxSessions, policy(), reports)
	traces := repository.NewSnapshot(func() error { return repository.SaveHistory(store, path) })
	lessons := repository.NewSnapshot(func() error { return repository.SaveArray(reportPath(), engine.View().Reports) })
	// Never overwrite a history file that could not be decoded.
	if err == nil {
		store.Changed = traces.Dirty
	}
	dirty := lessons.Dirty
	if rerr != nil {
		dirty = func() {}
	}
	return engine, dirty, func() { traces.Flush(); lessons.Flush() }
}
