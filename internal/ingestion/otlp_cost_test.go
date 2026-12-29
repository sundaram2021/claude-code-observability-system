package ingestion

import (
	"encoding/json"
	"testing"
)

func TestOTLPReportedCost(t *testing.T) {
	for _, tt := range []struct {
		name, attrs string
		want        float64
		priced      bool
	}{
		{"precise decimal", `[{"key":"cost_usd","value":{"doubleValue":0.000352825}},{"key":"cost_usd_micros","value":{"intValue":"353"}}]`, 0.000352825, true},
		{"sub micro", `[{"key":"cost_usd_micros","value":{"intValue":"0"}},{"key":"cost_usd","value":{"stringValue":"0.000000125"}}]`, 0.000000125, true},
		{"zero double", `[{"key":"cost_usd","value":{"doubleValue":0}}]`, 0, true},
		{"only micros", `[{"key":"cost_usd_micros","value":{"intValue":"53"}}]`, 0.000053, true},
		{"invalid decimal", `[{"key":"cost_usd","value":{"stringValue":"NaN"}},{"key":"cost_usd_micros","value":{"intValue":53}}]`, 0.000053, true},
		{"invalid micros", `[{"key":"cost_usd","value":{"doubleValue":0.013}},{"key":"cost_usd_micros","value":{"intValue":"-1"}}]`, 0.013, true},
		{"invalid both", `[{"key":"cost_usd","value":{"stringValue":"-1"}},{"key":"cost_usd_micros","value":{"stringValue":"garbage"}}]`, 0, false},
		{"missing", `[]`, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var rec OTLPLogRecord
			if err := json.Unmarshal([]byte(tt.attrs), &rec.Attributes); err != nil {
				t.Fatal(err)
			}
			rec.Body.StringValue = "claude_code.api_request"
			s := convertLogRecordToSpan(rec, nil)
			if s.CostUSD != tt.want || s.Priced != tt.priced {
				t.Fatalf("got %.12f, priced=%t; want %.12f, priced=%t", s.CostUSD, s.Priced, tt.want, tt.priced)
			}
		})
	}
}

func TestUsageOnlyOnModelResponses(t *testing.T) {
	attrs := []OTLPAttribute{
		{Key: "gen_ai.request.model", Value: OTLPValue{StringValue: "opus"}},
		{Key: "gen_ai.response.model", Value: OTLPValue{StringValue: "claude-opus-5-6"}},
		{Key: "cost_usd", Value: OTLPValue{DoubleValue: .000000237}},
		{Key: "cost_usd_micros", Value: OTLPValue{IntValue: 0}},
		{Key: "input_tokens", Value: OTLPValue{IntValue: float64(1000000)}},
		{Key: "inference_geo", Value: OTLPValue{StringValue: "us"}},
		{Key: "request_id", Value: OTLPValue{StringValue: "abc"}},
	}
	for _, event := range []string{"api_request", "claude_code.api_request", "tool_result", "api_error", "user_prompt"} {
		record := OTLPLogRecord{Attributes: append(attrs, OTLPAttribute{Key: "event.name", Value: OTLPValue{StringValue: event}})}
		s := convertLogRecordToSpan(record, nil)
		if event == "api_request" || event == "claude_code.api_request" {
			if s.ID != "api_abc" || s.Model != "claude-opus-5-6" || !s.USInference || s.CostUSD != .000000237 || s.Tokens.InputTokens != 1000000 {
				t.Fatalf("%s: %+v", event, s)
			}
		} else if s.CostUSD != 0 || s.Priced || s.Tokens.InputTokens != 0 {
			t.Fatalf("non-generation usage on %s", event)
		}
	}
	s := convertOTLPSpan(OTLPSpan{Name: "claude_code.llm_request", Attributes: attrs}, nil)
	if s.Model != "claude-opus-5-6" || s.CostUSD != .000000237 || s.CostSource != "cost_usd" || !s.USInference {
		t.Fatalf("incorrect span: %+v", s)
	}
}

func TestMissingModelDoesNotGuessSonnet(t *testing.T) {
	tr := ParseClaudeEvent(&ClaudeEventPayload{Tokens: ClaudeTokenUsage{InputTokens: 13}})
	if len(tr.Spans) != 2 || tr.Spans[1].Model != "" || tr.Spans[1].Tokens.InputTokens != 13 {
		t.Fatal(tr.Spans)
	}
}
