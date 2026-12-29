package domain_test

import (
	"github.com/claude-code/observability/internal/domain"
	"testing"
)

func TestCurrentPricing(t *testing.T) {
	for model, want := range map[string]float64{
		"claude-haiku-4-5-20251001": 1,
		"claude-opus-4":             15,
		"claude-opus-4-5":           5,
		"claude-opus-4-99":          0,
		"claude-opus-5-5":           4,
		"claude-sonnet-4-6":         3,
		"claude-sonnet-5":           2,
		"unknown":                   0,
	} {
		cost, _ := domain.CalculateCost(model, domain.TokenUsage{InputTokens: 1000000})
		if cost != want {
			t.Fatal(model, cost, want)
		}
	}
	// One million 5m writes plus one million 1h writes. Do not count the aggregate again.
	cost, _ := domain.CalculateCost("claude-haiku-4-5", domain.TokenUsage{
		CacheCreationInputTokens: 2000000, CacheCreation1hTokens: 1000000, CacheCreation5mTokens: 1000000,
	})
	if cost != 3.25 {
		t.Fatal(cost)
	}
}
