package service

import (
	"github.com/claude-code/observability/internal/domain"
)

// enrichTracePrompt discovers user prompt and assistant output from spans.
func enrichTracePrompt(t *domain.Trace) {
	if t != nil {
		t.EnrichPromptAndOutput()
	}
}

// enrichSpans computes costs and durations for individual spans.
func enrichSpans(t *domain.Trace) {
	for _, span := range t.Spans {
		if !span.StartTime.IsZero() && !span.EndTime.IsZero() {
			span.CalculateDuration()
		}
		if span.Tokens.TotalTokens == 0 {
			span.Tokens.TotalTokens = span.Tokens.InputTokens + span.Tokens.OutputTokens +
				span.Tokens.CacheReadInputTokens + span.Tokens.CacheCreationInputTokens
		}
		if span.CostUSD == 0 && domain.KnownModel(span.Model) {
			cost, _ := domain.CalculateCost(span.Model, span.Tokens)
			span.CostUSD = cost
		}
		if span.Status == "" {
			span.Status = domain.StatusSuccess
		}
	}
}

// calculateTotals aggregates tokens, costs, performance, and overall status for the trace.
func calculateTotals(t *domain.Trace) {
	var totalCost float64
	var usage domain.TokenUsage
	var toolDur, genDur, sumTTFT, sumVel float64
	var toolCount, genCount int
	hasError, selfCorrected, running := false, false, false
	var savings float64
	failedTools := map[string]bool{}

	for _, span := range t.Spans {
		totalCost += span.CostUSD
		usage.InputTokens += span.Tokens.InputTokens
		usage.OutputTokens += span.Tokens.OutputTokens
		usage.CacheReadInputTokens += span.Tokens.CacheReadInputTokens
		usage.CacheCreationInputTokens += span.Tokens.CacheCreationInputTokens
		usage.CacheCreation5mTokens += span.Tokens.CacheCreation5mTokens
		usage.CacheCreation1hTokens += span.Tokens.CacheCreation1hTokens
		usage.TotalTokens += span.Tokens.TotalTokens

		if domain.KnownModel(span.Model) {
			_, saved := domain.CalculateCost(span.Model, span.Tokens)
			savings += saved
		}

		if span.Kind == domain.SpanKindTool {
			toolCount++
			toolDur += span.DurationMs
		} else if span.Kind == domain.SpanKindGeneration {
			// A turn can contain multiple requests, each with its own limit.
			// Show the highest observed saturation, never their sum.
			u := &span.Tokens
			u.UpdateContext()
			if u.ContextSaturationPct > usage.ContextSaturationPct {
				usage.ContextTokens = u.ContextTokens
				usage.ContextWindowLimit = u.ContextWindowLimit
				usage.ContextSaturationPct = u.ContextSaturationPct
			}
			genCount++
			genDur += span.DurationMs
			if span.TTFTMs > 0 {
				sumTTFT += span.TTFTMs
			}
			if span.TokensPerSec > 0 {
				sumVel += span.TokensPerSec
			}
		}

		if span.IsRoot() && span.Status == domain.StatusRunning {
			running = true
		}
		if span.Status == domain.StatusError {
			hasError = true
			if span.Tool != nil {
				failedTools[span.Tool.Name] = true
			}
		} else if span.Tool != nil && failedTools[span.Tool.Name] && span.Status == domain.StatusSuccess {
			selfCorrected = true
		}
	}

	t.TotalCost = totalCost
	t.TotalTokens = usage
	t.ToolCount = toolCount
	t.ToolDurationMs = toolDur
	t.GenerationDurationMs = genDur
	t.SelfCorrected = selfCorrected
	t.ContextSaturationPct = usage.ContextSaturationPct

	if genCount > 0 {
		t.AvgTTFTMs = sumTTFT / float64(genCount)
		t.TokensPerSec = sumVel / float64(genCount)
	}

	t.CacheMultiplier = 0
	t.CacheSavingsUSD = savings
	uncached := totalCost + savings
	if totalCost > 0 && uncached > 0 {
		t.CacheMultiplier = uncached / totalCost
	}

	if hasError {
		t.Status = domain.StatusError
	} else if running && t.Status != domain.StatusError {
		t.Status = domain.StatusRunning
	} else if t.Status == "" || t.Status == domain.StatusRunning {
		t.Status = domain.StatusSuccess
	}
}
