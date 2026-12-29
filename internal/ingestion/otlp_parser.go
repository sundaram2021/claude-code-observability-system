package ingestion

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/claude-code/observability/internal/domain"
)

// ParseOTLPTraces converts an OpenTelemetry traces payload into domain Traces.
func ParseOTLPTraces(payload *OTLPTracesPayload) []*domain.Trace {
	if payload == nil {
		return nil
	}

	traceMap := make(map[string]*domain.Trace)

	for _, rs := range payload.ResourceSpans {
		resAttrs := flattenAttributes(rs.Resource.Attributes)
		project := resAttrs["service.name"]
		if project == "" {
			project = resAttrs["service.namespace"]
		}

		for _, ss := range rs.ScopeSpans {
			for _, s := range ss.Spans {
				span := convertOTLPSpan(s, resAttrs)
				trace, exists := traceMap[span.TraceID]
				if !exists {
					trace = &domain.Trace{
						ID:        span.TraceID,
						SessionID: span.SessionID,
						Project:   project,
						Name:      span.Name,
						StartTime: span.StartTime,
						EndTime:   span.EndTime,
						Spans:     make([]*domain.Span, 0, 8),
					}
					traceMap[span.TraceID] = trace
				}
				trace.Spans = append(trace.Spans, span)
				if trace.UserPrompt == "" {
					trace.UserPrompt = extractPromptFromAttrs(span.Metadata)
					if trace.UserPrompt != "" && strings.HasPrefix(trace.Name, "claude_code.") {
						trace.Name = trace.UserPrompt
					}
				}
				if trace.UserOutput == "" {
					trace.UserOutput = extractResponseFromAttrs(span.Metadata)
				}
				if span.StartTime.Before(trace.StartTime) || trace.StartTime.IsZero() {
					trace.StartTime = span.StartTime
				}
				if span.EndTime.After(trace.EndTime) {
					trace.EndTime = span.EndTime
				}
			}
		}
	}

	result := make([]*domain.Trace, 0, len(traceMap))
	for _, t := range traceMap {
		result = append(result, t)
	}
	return result
}

func convertOTLPSpan(s OTLPSpan, resAttrs map[string]string) *domain.Span {
	attrs := flattenAttributes(s.Attributes)
	start := parseNanoTime(s.StartTimeUnixNano)
	end := parseNanoTime(s.EndTimeUnixNano)

	status := domain.StatusSuccess
	if s.Status.Code == 2 || attrs["error"] == "true" {
		status = domain.StatusError
	}

	model := requestModel(attrs)
	kind := domain.SpanKindWorkflow
	if strings.Contains(s.Name, "tool") || attrs["tool_name"] != "" || attrs["gen_ai.tool.name"] != "" {
		kind = domain.SpanKindTool
	} else if strings.Contains(s.Name, "llm_request") || strings.Contains(s.Name, "generation") || model != "" {
		kind = domain.SpanKindGeneration
	}

	tool := extractToolCall(s, attrs, status)
	var usage domain.TokenUsage
	var cost float64
	var source string
	if kind == domain.SpanKindGeneration {
		usage = extractOTLPUsage(attrs)
		enrichContextTokens(&usage, attrs)
		cost, source = reportedCost(attrs)
	}
	sessID := attrs["session.id"]
	if sessID == "" {
		sessID = resAttrs["session.id"]
	}

	return &domain.Span{
		ID:          s.SpanID,
		TraceID:     s.TraceID,
		ParentID:    s.ParentSpanID,
		SessionID:   sessID,
		Name:        s.Name,
		Kind:        kind,
		Status:      status,
		Model:       model,
		StartTime:   start,
		EndTime:     end,
		TTFTMs:      float64(parseNum(attrs, "ttft_ms", "first_content_ms")),
		Effort:      attrs["effort"],
		Speed:       attrs["speed"],
		USInference: attrs["inference_geo"] == "us",
		Tokens:      usage,
		CostUSD:     cost,
		Priced:      source != "",
		CostSource:  source,
		Tool:        tool,
		Metadata:    attrs,
	}
}

func extractToolCall(s OTLPSpan, attrs map[string]string, status domain.SpanStatus) *domain.ToolCall {
	toolName := attrs["gen_ai.tool.name"]
	if toolName == "" {
		toolName = attrs["tool_name"]
	}
	if toolName == "" {
		toolName = attrs["tool.name"]
	}
	if toolName == "" {
		return nil
	}

	in := attrs["gen_ai.tool.arguments"]
	if in == "" {
		in = attrs["full_command"]
	}
	out := attrs["gen_ai.tool.result"]
	if out == "" {
		out = attrs["output"]
	}
	if out == "" {
		for _, ev := range s.Events {
			for _, a := range ev.Attributes {
				if a.Key == "output" {
					out = a.Value.StringValue
				}
			}
		}
	}
	return &domain.ToolCall{Name: toolName, Input: in, Output: out, IsError: status == domain.StatusError}
}

func flattenAttributes(attrs []OTLPAttribute) map[string]string {
	m := make(map[string]string, len(attrs))
	for _, a := range attrs {
		if a.Value.StringValue != "" {
			m[a.Key] = a.Value.StringValue
		} else if a.Value.IntValue != nil {
			m[a.Key] = numericText(a.Value.IntValue)
		} else if a.Value.DoubleValue != nil {
			m[a.Key] = numericText(a.Value.DoubleValue)
		} else if a.Key == "success" {
			m[a.Key] = strconv.FormatBool(a.Value.BoolValue)
		} else if a.Value.BoolValue {
			m[a.Key] = "true"
		}
	}
	return m
}

// The JSON exporter accepts both strings and numbers. Exponent notation
// from fmt.Sprint on large float64 integers would break ParseInt and Atoi.
func numericText(value any) string {
	switch v := value.(type) {
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case string:
		return v
	default:
		return fmt.Sprint(v)
	}
}

// Claude Code can emit both fields for one request. Rounding each
// generation to whole microdollars before summing loses precision.
func reportedCost(attrs map[string]string) (float64, string) {
	if raw, ok := attrs["cost_usd"]; ok {
		if usd, err := strconv.ParseFloat(raw, 64); err == nil && usd >= 0 && usd < 1e9 {
			return usd, "cost_usd"
		}
	}
	if raw, ok := attrs["cost_usd_micros"]; ok {
		if micros, err := strconv.ParseInt(raw, 10, 64); err == nil && micros >= 0 && micros < 1e15 {
			return float64(micros) / 1e6, "cost_usd_micros"
		}
	}
	return 0, ""
}

// Claude may resolve a requested alias or fall back to a different version.
func requestModel(attrs map[string]string) string {
	for _, name := range []string{"gen_ai.response.model", "model", "gen_ai.request.model", "llm.model_name"} {
		if m := attrs[name]; m != "" {
			return m
		}
	}
	return ""
}

func extractOTLPUsage(attrs map[string]string) domain.TokenUsage {
	return domain.TokenUsage{
		InputTokens:              parseNum(attrs, "gen_ai.usage.input_tokens", "llm.token_count.prompt", "input_tokens"),
		OutputTokens:             parseNum(attrs, "gen_ai.usage.output_tokens", "llm.token_count.completion", "output_tokens"),
		CacheReadInputTokens:     parseNum(attrs, "gen_ai.usage.cache_read_input_tokens", "anthropic.cache_read_tokens", "cache_read_tokens", "cache_read_input_tokens"),
		CacheCreationInputTokens: parseNum(attrs, "gen_ai.usage.cache_creation_input_tokens", "anthropic.cache_creation_tokens", "cache_creation_tokens", "cache_creation_input_tokens"),
	}
}

func parseNum(attrs map[string]string, keys ...string) int {
	for _, k := range keys {
		if val, ok := attrs[k]; ok {
			if n, err := strconv.Atoi(val); err == nil {
				return n
			}
		}
	}
	return 0
}
