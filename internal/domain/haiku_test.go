package domain_test

import (
	"math"
	"testing"

	"github.com/claude-code/observability/internal/domain"
)

func TestHaiku55Pricing(t *testing.T) {
	for _, tt := range []struct {
		name        string
		usage       domain.TokenUsage
		cost, saved float64
	}{
		{"short session rates", domain.TokenUsage{InputTokens: 4, OutputTokens: 101, CacheReadInputTokens: 2481, CacheCreationInputTokens: 2645}, 0.000406335, 0.00022329},
		{"exactly 100k ignores output", domain.TokenUsage{InputTokens: 99998, CacheReadInputTokens: 1, CacheCreationInputTokens: 1, OutputTokens: 1}, .010000435, .00000009},
		{"over 100k includes cached input", domain.TokenUsage{InputTokens: 99999, CacheReadInputTokens: 1, CacheCreationInputTokens: 1, OutputTokens: 1}, .050002675, .00000045},
		{"mixed cache lifetimes", domain.TokenUsage{CacheCreationInputTokens: 3, CacheCreation5mTokens: 1, CacheCreation1hTokens: 2}, .000000525, 0},
		{"split counts alone cross threshold", domain.TokenUsage{InputTokens: 99999, CacheCreation5mTokens: 1, CacheCreation1hTokens: 1}, .050001125, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, s := domain.CalculateCost("claude-haiku-5-5", tt.usage)
			if math.Abs(c-tt.cost) > 1e-14 || math.Abs(s-tt.saved) > 1e-14 {
				t.Fatalf("got %.12f and %.12f, want %.12f and %.12f", c, s, tt.cost, tt.saved)
			}
		})
	}
}
