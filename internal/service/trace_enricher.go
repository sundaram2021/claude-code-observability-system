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
		if span.Kind == domain.SpanKindGeneration {
			span.Tokens.UpdateContext()
		}
		if span.Tokens.TotalTokens == 0 {
			span.Tokens.TotalTokens = span.Tokens.InputTokens + span.Tokens.OutputTokens +
				span.Tokens.CacheReadInputTokens + span.Tokens.CacheCreationInputTokens
		}
		if span.Kind == domain.SpanKindGeneration && !span.Priced && span.CostUSD == 0 {
			if cost, _, known := span.EstimateCost(); known {
				span.Priced = true
				span.CostSource = "model_rates"
				span.CostUSD = cost
			}
		}
		if span.Status == "" {
			span.Status = domain.StatusSuccess
		}
	}
}

// calculateTotals aggregates tokens, costs, performance, and overall status for the trace.
func calculateTotals(t *domain.Trace) {
	var totalCost float64
	t.Unpriced = 0
	var usage domain.TokenUsage
	var toolDur, genDur, sumTTFT, sumVel float64
	var toolCount, genCount int
	hasError, selfCorrected := false, false
	failed := map[string]bool{}
	var savings float64

	for _, span := range t.Spans {
		totalCost += span.CostUSD
		if span.Unpriced() {
			t.Unpriced++
		}
		usage.InputTokens += span.Tokens.InputTokens
		usage.OutputTokens += span.Tokens.OutputTokens
		usage.CacheReadInputTokens += span.Tokens.CacheReadInputTokens
		usage.CacheCreationInputTokens += span.Tokens.CacheCreationInputTokens
		usage.CacheCreation5mTokens += span.Tokens.CacheCreation5mTokens
		usage.CacheCreation1hTokens += span.Tokens.CacheCreation1hTokens
		usage.TotalTokens += span.Tokens.TotalTokens

		if span.Kind == domain.SpanKindGeneration && span.Tokens.CacheReadInputTokens > 0 && span.CostUSD > 0 {
			_, saved, _ := span.EstimateCost()
			savings += saved
		}
		if span.Tokens.ContextSaturationPct > usage.ContextSaturationPct {
			usage.ContextSaturationPct = span.Tokens.ContextSaturationPct
			usage.ContextTokens = span.Tokens.ContextTokens
			usage.ContextWindowLimit = span.Tokens.ContextWindowLimit
		}

		if span.Kind == domain.SpanKindTool {
			toolCount++
			toolDur += span.DurationMs
		} else if span.Kind == domain.SpanKindGeneration {
			genCount++
			genDur += span.DurationMs
			if span.TTFTMs > 0 {
				sumTTFT += span.TTFTMs
			}
			if span.TokensPerSec > 0 {
				sumVel += span.TokensPerSec
			}
		}

		if span.Status == domain.StatusError {
			hasError = true
		}
		if span.Tool != nil && span.Tool.Input != "" {
			key := span.Tool.Name + "\x00" + span.Tool.Input
			if span.Status == domain.StatusError {
				failed[key] = true
			} else if failed[key] && span.Status == domain.StatusSuccess {
				selfCorrected = true
			}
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

	if totalCost > 0 {
		t.CacheSavingsUSD = savings
		uncached := totalCost + savings
		if totalCost > 0 && uncached > 0 {
			t.CacheMultiplier = uncached / totalCost
		}
	}

	if hasError {
		t.Status = domain.StatusError
	} else if t.Status == "" {
		t.Status = domain.StatusSuccess
	}
}
