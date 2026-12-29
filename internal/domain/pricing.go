package domain

import (
	"strconv"
	"strings"
)

type ModelRates struct {
	InputPerMillion, OutputPerMillion, CacheWritePerMillion, CacheReadPerMillion float64
}

// Standard API prices in USD per million tokens. Prefer Claude's own
// request estimate, which can account for provider and service tier.
// https://platform.claude.com/docs/en/about-claude/pricing
var ModelRegistry = map[string]ModelRates{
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
	"claude-3-opus":     {15, 75, 18.75, 1.5},
	"claude-opus-4":     {15, 75, 18.75, 1.5},
	"claude-opus-4-1":   {15, 75, 18.75, 1.5},
	"claude-opus-4-5":   {5, 25, 6.25, .5},
	"claude-opus-4-6":   {5, 25, 6.25, .5},
	"claude-opus-4-7":   {5, 25, 6.25, .5},
	"claude-opus-4-8":   {5, 25, 6.25, .5},
	"claude-opus-5":     {5, 25, 6.25, .5},
	"claude-opus-5-5":   {4, 20, 5, .2},
	"claude-mythos-5":   {10, 50, 12.5, 1},
	"claude-fable-5":    {10, 50, 12.5, 1},
	"claude-mythos-5-1": {10, 50, 12.5, .25},
	"claude-fable-5-1":  {10, 50, 12.5, .25},
	"claude-mythos-5-2": {8, 40, 10, .2},
}

func pricingKey(model string) string {
	key := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(model)), "-latest")
	if i := strings.LastIndexByte(key, '-'); i > 0 && len(key)-i == 9 {
		if _, err := strconv.Atoi(key[i+1:]); err == nil {
			key = key[:i]
		}
	}
	return key
}

func ResolveRates(model string) ModelRates {
	return ModelRegistry[pricingKey(model)]
}

func CalculateCost(model string, u TokenUsage) (float64, float64) {
	key := pricingKey(model)
	r := ModelRegistry[key]
	writes := max(u.CacheCreationInputTokens, u.CacheCreation1hTokens+u.CacheCreation5mTokens)
	// The threshold is per request. Include cached input but exclude output.
	// https://platform.claude.com/docs/en/models/haiku-5-5/overview
	if key == "claude-haiku-5-5" && u.InputTokens+u.CacheReadInputTokens+writes > 100000 {
		r = ModelRates{.5, 2.5, .625, .05}
	}
	cost := float64(u.InputTokens)*r.InputPerMillion + float64(u.OutputTokens)*r.OutputPerMillion +
		float64(writes-u.CacheCreation1hTokens)*r.CacheWritePerMillion + float64(u.CacheCreation1hTokens)*2*r.InputPerMillion +
		float64(u.CacheReadInputTokens)*r.CacheReadPerMillion
	return cost / 1e6, float64(u.CacheReadInputTokens) * (r.InputPerMillion - r.CacheReadPerMillion) / 1e6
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
