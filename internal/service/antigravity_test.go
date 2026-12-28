package service

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/claude-code/observability/internal/antigravity"
	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
)

func TestIDEConversations(t *testing.T) {
	store := repository.NewMemoryStore(25, 25)
	svc := NewTraceService(store, nil)
	svc.MetadataOnly()
	now := time.Unix(1700000000, 0)
	send := func(kind, conversation string, failed, idle bool) {
		t.Helper()
		now = now.Add(time.Second)
		e := antigravity.Event{Root: "main", Conversation: conversation, Kind: kind, Model: "example-model", ToolName: "read_file", CallID: "call1", Failed: failed, Idle: idle, Prompt: "private prompt", Input: "private input", Output: "private result"}
		if err := svc.IngestIDE(e, now); err != nil {
			t.Fatal(err)
		}
	}
	send("SessionStart", "main", false, false)
	if s, err := store.GetSession("antigravity-ide-main"); err != nil || s.Status != domain.StatusRunning {
		t.Fatalf("active session: %+v %v", s, err)
	}
	send("PreInvocation", "main", false, false)
	send("PostInvocation", "main", false, false)
	send("PreToolUse", "child", false, false)
	send("PreToolUse", "main", false, false)
	send("PostToolUse", "child", true, false)
	send("PostToolUse", "child", true, false)
	send("Stop", "child", false, true)
	send("Stop", "main", false, false)
	send("PostToolUse", "main", false, false)
	send("Stop", "main", false, true)
	send("Stop", "main", false, true)
	send("PostToolUse", "child", true, false)
	send("PostInvocation", "main", false, false)
	rows, n, err := svc.ListTraces(domain.TraceFilter{})
	if err != nil || n != 1 {
		t.Fatalf("got %d turns: %v", n, err)
	}
	tr := rows[0]
	if len(tr.Spans) != 5 || tr.DurationMs != 10000 || tr.ToolCount != 2 || tr.ToolDurationMs != 7000 || tr.GenerationDurationMs != 1000 || tr.Status != domain.StatusError {
		t.Fatalf("unexpected turn: %+v", tr)
	}
	data, _ := json.Marshal(tr)
	if strings.Contains(string(data), "private") {
		t.Fatal("leaked content")
	}
	child := tr.Spans[2]
	if child.ParentID != tr.ID || tr.Spans[3].ParentID != child.ID || tr.Spans[3].Status != domain.StatusError || tr.Spans[3].DurationMs != 2000 || tr.Spans[4].ParentID != tr.ID || tr.Spans[4].Status != domain.StatusSuccess {
		t.Fatal("incorrect subagent tree or duration")
	}
	send("PreInvocation", "main", false, false)
	send("PostInvocation", "main", false, false)
	send("Stop", "main", false, true)
	s, err := store.GetSession("antigravity-ide-main")
	if err != nil || s.TotalTurns != 2 || !s.ToSummary().UsageUnavailable || s.TotalCost != 0 || s.Project != "Antigravity IDE" {
		t.Fatalf("%v %+v", err, s)
	}
	m, err := NewMetricsService(store, store).GetMetrics()
	if err != nil || m.MissingUsage != 2 || len(m.Models) != 1 || m.Models[0].Calls != 2 || m.Models[0].MissingUsage != 2 {
		t.Fatalf("%v %+v", err, m)
	}
}
func TestIDERestartBetweenHooks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ide.db")
	now := time.Now()
	for i, kind := range []string{"PreToolUse", "PostToolUse", "Stop"} {
		store, err := repository.OpenStore(path, 10, 10, true)
		if err != nil {
			t.Fatal(err)
		}
		svc := NewTraceService(store, nil)
		e := antigravity.Event{Conversation: "a", Root: "a", Kind: kind, ToolName: "edit_file", Step: 32, Idle: true}
		if i == 0 {
			e.Input = "input"
			e.Prompt = "task"
		}
		if i == 1 {
			e.Output = "result"
		}
		if err := svc.IngestIDE(e, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
		rows, n, err := svc.ListTraces(domain.TraceFilter{})
		if err != nil || n != 1 || len(rows[0].Spans) != 2 {
			t.Fatalf("hook %s: %v %d", kind, err, n)
		}
		if i == 2 {
			tr := rows[0]
			tool := tr.Spans[1].Tool
			if tr.Spans[0].Status != domain.StatusSuccess || tr.UserPrompt != "task" || tool.Input != "input" || tool.Output != "result" || tr.ToolDurationMs != 1000 || !tr.UsageUnavailable {
				t.Fatalf("lost hook data: %+v %+v", tr, tool)
			}
		}
		store.Close()
	}
}
