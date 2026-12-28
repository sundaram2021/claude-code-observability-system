package stream

import (
	"strings"
	"testing"

	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/repository"
	"github.com/claude-code/observability/internal/service"
)

func TestStreams(t *testing.T) {
	for _, c := range []struct {
		source, input string
		tokens        int
		cost          float64
	}{
		{"codex", `{"type":"thread.started","thread_id":"a"}
{"type":"turn.started"}
{"type":"item.completed","item":{"id":"i","type":"command_execution","command":"secret","exit_code":1}}
{"type":"turn.completed","usage":{"input_tokens":120,"output_tokens":50,"cached_input_tokens":80}}`, 170, 0},
		{"gemini", `{"type":"init","session_id":"a","model":"auto"}
{"type":"tool_use","tool_id":"t","tool_name":"read","parameters":{"text":"secret"}}
{"type":"tool_result","tool_id":"t","status":"error"}
{"type":"result","stats":{"input_tokens":100,"output_tokens":55,"cached":50,"models":{"gemini":{"input_tokens":100,"output_tokens":55,"cached":50}}}}`, 155, 0},
		{"opencode", `{"type":"step_start","sessionID":"a"}
{"type":"tool_use","part":{"id":"i","tool":"edit","state":{"status":"error","error":"secret"}}}
{"type":"step_finish","part":{"id":"j","cost":0.42,"tokens":{"input":20,"output":10,"cache":{"read":15,"write":5}}}}`, 50, .42},
	} {
		t.Run(c.source, func(t *testing.T) {
			store := repository.NewMemoryStore(10, 10)
			svc := service.NewTraceService(store, nil)
			for i := 0; i < 2; i++ {
				if err := Read(strings.NewReader(c.input), c.source, "stable", "", false, svc.IngestTrace); err != nil {
					t.Fatal(err)
				}
			}
			s, err := store.GetSession(c.source + "-a")
			if err != nil || s.TotalTurns != 1 || s.Tokens.TotalTokens != c.tokens || s.TotalCost != c.cost || s.Status != domain.StatusError {
				t.Fatalf("%v %+v", err, s)
			}
			rows, _, _ := svc.ListTraces(domain.TraceFilter{})
			if len(rows[0].Spans) != 3 {
				t.Fatalf("%d spans", len(rows[0].Spans))
			}
			for _, p := range rows[0].Spans {
				if p.Tool != nil && (p.Tool.Input != "" || p.Tool.Output != "") {
					t.Fatal("captured tool content")
				}
			}
		})
	}
}
func TestInvalidStream(t *testing.T) {
	for _, input := range []string{"", "junk", `{"type":"unknown"}`} {
		if err := Read(strings.NewReader(input), "gemini", "", "", false, nil); err == nil {
			t.Error("expected invalid input")
		}
	}
}
