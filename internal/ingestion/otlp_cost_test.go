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
