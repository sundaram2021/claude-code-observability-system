package domain

import (
	"strconv"
	"strings"
)

type ModelRates struct {
	InputPerMillion, OutputPerMillion, CacheWritePerMillion, CacheReadPerMillion float64
}

// Standard API prices in USD per million tokens, checked 2026-12-29. Prefer Claude's own
// request estimate, which can account for provider and service tier.
// https://platform.claude.com/docs/en/about-claude/pricing
var ModelRegistry = map[string]ModelRates{
	"claude-3-haiku":    {.25, 1.25, .3125, .025},
	"claude-3-sonnet":   {3, 15, 3.75, .3},
	"claude-3-5-haiku":  {.8, 4, 1, .08},
	"claude-haiku-4-5":  {1, 5, 1.25, .1},
	"claude-haiku-5-5":  {.1, .5, .125, .01},
	"claude-3-5-sonnet": {3, 15, 3.75, .3},
	"claude-3-7-sonnet": {3, 15, 3.75, .3},
	"claude-sonnet-4":   {3, 15, 3.75, .3},
	"claude-sonnet-4-5": {3, 15, 3.75, .3},
	"claude-sonnet-4-6": {3, 15, 3.75, .3},
	"claude-sonnet-5":   {2, 10, 2.5, .2},
	"claude-sonnet-5-5": {2, 10, 2.5, .1},
	"claude-sonnet-5-6": {2, 10, 2.5, .1},
	"claude-3-opus":     {15, 75, 18.75, 1.5},
	"claude-opus-4":     {15, 75, 18.75, 1.5},
	"claude-opus-4-1":   {15, 75, 18.75, 1.5},
	"claude-opus-4-5":   {5, 25, 6.25, .5},
	"claude-opus-4-6":   {5, 25, 6.25, .5},
	"claude-opus-4-7":   {5, 25, 6.25, .5},
	"claude-opus-4-8":   {5, 25, 6.25, .5},
	"claude-opus-5":     {5, 25, 6.25, .5},
	"claude-opus-5-5":   {4, 20, 5, .2},
	"claude-opus-5-6":   {4, 20, 5, .2},
	"claude-mythos-5":   {10, 50, 12.5, 1},
	"claude-fable-5":    {10, 50, 12.5, 1},
	"claude-mythos-5-1": {10, 50, 12.5, .25},
	"claude-fable-5-1":  {10, 50, 12.5, .25},
	"claude-fable-5-2":  {8, 40, 10, .2},
	"claude-mythos-5-2": {8, 40, 10, .2},
}

// Only normalize versioned IDs. Claude Code's short aliases (opus, sonnet,
// opusplan, etc.) can resolve differently by account, provider and request.
func pricingKey(model string) string {
	key := strings.ToLower(strings.TrimSpace(model))
	key = strings.TrimSuffix(strings.TrimSuffix(key, "[1m]"), "[200k]")
	// Bedrock inference profiles and model IDs.
	if before, after, ok := strings.Cut(key, "anthropic.claude-"); ok {
		switch before {
		case "", "global.", "us.", "eu.", "apac.", "au.", "jp.", "ca.":
			key = "claude-" + after
			key = strings.TrimSuffix(strings.TrimSuffix(key, "-v1:0"), "-v2:0")
			key = strings.TrimSuffix(key, "-v1")
		}
	}
	key = strings.TrimSuffix(key, "-latest")
	// Snapshots use -YYYYMMDD on the Claude API and @YYYYMMDD on Vertex.
	if i := strings.LastIndexAny(key, "-@"); i > 0 && len(key)-i == 9 {
		if _, err := strconv.ParseUint(key[i+1:], 10, 32); err == nil {
			key = key[:i]
		}
	}
	switch key {
	case "claude-3-5-sonnet-v2":
		return "claude-3-5-sonnet"
	case "claude-sonnet-4-0", "claude-opus-4-0":
		return strings.TrimSuffix(key, "-0")
	}
	return key
}

func ResolveRates(model string) ModelRates {
	return ModelRegistry[pricingKey(model)]
}

func CalculateCost(model string, u TokenUsage) (float64, float64) {
	cost, savings, _ := (&Span{Model: model, Tokens: u}).EstimateCost()
	return cost, savings
}

// EstimateCost returns a list-price estimate and the gross discount on cache
// reads. It never replaces a value reported by Claude. See the pricing link above.
func (s *Span) EstimateCost() (cost, readSavings float64, known bool) {
	key := pricingKey(s.Model)
	r, ok := ModelRegistry[key]
	if !ok {
		return 0, 0, false
	}
	u := s.Tokens
	writes := max(u.CacheCreationInputTokens, u.CacheCreation1hTokens+u.CacheCreation5mTokens)
	// Each request is priced separately, including cached input but excluding output.
	if key == "claude-haiku-5-5" && u.InputTokens+u.CacheReadInputTokens+writes > 100000 {
		r = ModelRates{.5, 2.5, .625, .05}
	}
	multiplier := 1.0
	if strings.EqualFold(s.Speed, "fast") {
		switch key {
		case "claude-opus-5", "claude-opus-5-5", "claude-opus-5-6", "claude-fable-5-2", "claude-mythos-5-2":
			multiplier = 2
		default:
			// Do not charge standard rates for an unknown fast tier.
			return 0, 0, false
		}
	}
	if s.USInference {
		// Only apply the residency surcharge when explicitly reported.
		// A regional provider prefix alone does not imply this feature.
		switch key {
		case "claude-opus-4", "claude-opus-4-1", "claude-opus-4-5", "claude-sonnet-4", "claude-sonnet-4-5", "claude-haiku-4-5":
			// Pre-4.6 models do not support inference_geo.
		default:
			if !strings.HasPrefix(key, "claude-3-") {
				multiplier *= 1.1
			}
		}
	}
	// The aggregate already includes both cache lifetimes. When Claude
	// sends only an aggregate, assume the default five-minute lifetime.
	cost = float64(u.InputTokens)*r.InputPerMillion + float64(u.OutputTokens)*r.OutputPerMillion +
		float64(writes-u.CacheCreation1hTokens)*r.CacheWritePerMillion + float64(u.CacheCreation1hTokens)*2*r.InputPerMillion +
		float64(u.CacheReadInputTokens)*r.CacheReadPerMillion
	readSavings = float64(u.CacheReadInputTokens) * (r.InputPerMillion - r.CacheReadPerMillion)
	return cost * multiplier / 1e6, readSavings * multiplier / 1e6, true
}

func (u *TokenUsage) UpdateContext() {
	u.CacheCreationInputTokens = max(u.CacheCreationInputTokens, u.CacheCreation5mTokens+u.CacheCreation1hTokens)
	u.ContextTokens = u.InputTokens + u.CacheReadInputTokens + u.CacheCreationInputTokens
	if u.ContextWindowLimit <= 0 {
		u.ContextWindowLimit = 200000
	}
	u.ContextSaturationPct = float64(u.ContextTokens) * 100 / float64(u.ContextWindowLimit)
}

// FormatUSD preserves sub-cent estimates in the terminal and hook reports.
func FormatUSD(usd float64) string {
	if usd > 0 && usd < 0.01 {
		if usd < 1e-9 {
			return "<$0.000000001"
		}
		return "$" + strings.TrimRight(strconv.FormatFloat(usd, 'f', 9, 64), "0")
	}
	return "$" + strconv.FormatFloat(usd, 'f', 4, 64)
}
