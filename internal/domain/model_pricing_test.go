package domain_test

import (
	"math"
	"testing"

	"github.com/claude-code/observability/internal/domain"
)

func TestVersionedModelPrices(t *testing.T) {
	for _, tt := range []struct {
		model       string
		input, read float64
	}{
		{"claude-fable-5-2", 8, .20},
		{"claude-opus-5-6[1m]", 4, .20},
		{"CLAUDE-SONNET-5-6", 2, .10},
		{"claude-opus-4-0", 15, 1.5},
		{"claude-haiku-4-5@20251001", 1, .10},
		{"us.anthropic.claude-opus-4-6-v1", 5, .50},
		{"global.anthropic.claude-sonnet-4-5-20250929-v1:0", 3, .30},
		{"anthropic.claude-3-5-sonnet-20241022-v2:0", 3, .30},
		{"claude-3-haiku-20240307", .25, .025},
		{"claude-3-sonnet-20240229", 3, .30},
		{"claude-opus-5-60", 0, 0},
		{"claude-sonnet-4-5-testing", 0, 0},
		{"claude-sonnet-4-5@latest", 0, 0},
		{"other.anthropic.claude-opus-5-5", 0, 0},
		{"opusplan", 0, 0},
		{"sonnet", 0, 0},
		{"", 0, 0},
	} {
		t.Run(tt.model, func(t *testing.T) {
			r := domain.ResolveRates(tt.model)
			if r.InputPerMillion != tt.input || r.CacheReadPerMillion != tt.read {
				t.Fatalf("rates for %q: %+v", tt.model, r)
			}
		})
	}
}

func TestPricingModifiers(t *testing.T) {
	for _, tt := range []struct {
		model, speed  string
		us            bool
		cost, savings float64
	}{
		{"claude-fable-5-2", "fast", true, .01804, .01716},
		{"claude-opus-5-6", "fast", false, .0084, .0076},
		{"claude-opus-5-6", "normal", true, .00462, .00418},
		{"claude-haiku-4-5", "", true, .0011, .0009},
		{"claude-sonnet-5-6", "fast", false, 0, 0},
		{"unresolved", "", true, 0, 0},
	} {
		s := domain.Span{Model: tt.model, Speed: tt.speed, USInference: tt.us,
			Tokens: domain.TokenUsage{InputTokens: 1000, CacheReadInputTokens: 1000}}
		cost, savings, known := s.EstimateCost()
		if known != (tt.cost > 0) || math.Abs(cost-tt.cost) > 1e-14 || math.Abs(savings-tt.savings) > 1e-14 {
			t.Errorf("%+v got cost %g, savings %g, known %v", tt, cost, savings, known)
		}
	}
}

func TestCacheRateIncludesWritesOnce(t *testing.T) {
	u := domain.TokenUsage{InputTokens: 4, OutputTokens: 101, CacheReadInputTokens: 2481,
		CacheCreationInputTokens: 2645, CacheCreation5mTokens: 2645, TotalTokens: 5231}
	var m domain.SystemMetrics
	m.AddSpan(&domain.Span{Kind: domain.SpanKindGeneration, Tokens: u})
	m.FinalizeRates()
	var sess domain.Session
	sess.UpdateTotals(&domain.Trace{TotalTokens: u, Unpriced: 1})
	const want = 100.0 * 2481 / 5130
	if math.Abs(m.CacheHitRate-want) > 1e-10 || sess.CacheHitRate != m.CacheHitRate ||
		sess.Tokens.CacheCreation5mTokens != 2645 || sess.ToSummary().Unpriced != 1 {
		t.Fatal(m.CacheHitRate, sess)
	}
}
