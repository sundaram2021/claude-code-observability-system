package ingestion

import (
	"github.com/claude-code/observability/internal/domain"
	"testing"
)

func TestLogToolIDsAndAgents(t *testing.T) {
	var logs []OTLPLogRecord
	for _, id := range []string{"call1", "call2", "call3"} {
		rec := OTLPLogRecord{}
		for k, v := range map[string]string{"tool_use_id": id, "tool_name": "Bash", "request_id": "same-request", "event.name": "tool_result", "agent_id": "child", "parent_agent_id": "parent", "success": "false", "session.id": "run"} {
			rec.Attributes = append(rec.Attributes, OTLPAttribute{Key: k, Value: OTLPValue{StringValue: v}})
		}
		logs = append(logs, rec)
	}
	traces := ParseOTLPLogs(&OTLPLogsPayload{ResourceLogs: []OTLPResourceLog{{ScopeLogs: []OTLPScopeLog{{LogRecords: logs}}}}})
	if len(traces) != 1 || len(traces[0].Spans) != 4 {
		t.Fatal(traces)
	}
	spans := traces[0].Spans
	if spans[0].ParentID != "agent_parent" || spans[1].ParentID != spans[0].ID || spans[1].ID == spans[2].ID {
		t.Fatal("lost ancestry or tool identity")
	}
	if d := domain.Diagnose(traces); d.Failures != 3 || d.Loop == "" || d.Rule == "" {
		t.Fatal(d)
	}
	spans[2].Status = domain.StatusSuccess
	if domain.Diagnose(traces).Loop != "" {
		t.Fatal("successful retry should break failure streak")
	}
}
