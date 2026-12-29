package coach

import (
	"fmt"
	"time"

	"github.com/claude-code/observability/internal/domain"
)

// Observe uses only Claude Code api_request events. Hook results carry no
// billable tokens. The exporter can deliver requests late or in a new order.
func (e *Engine) Observe(p *domain.Span) {
	if p.SessionID == "" || p.Kind != domain.SpanKindGeneration {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.rows[p.SessionID]
	if s == nil {
		return
	}
	s.Updated = time.Now().UnixMicro()
	if s.duplicate("request:" + p.ID) {
		return
	}
	s.Cost += p.CostUSD
	s.Tokens += p.Tokens.TotalTokens
	if s.fraction(e.policy) >= .8 {
		s.Issues["budget"] = 1
	}
	if p.CostUSD == 0 && !p.Priced && p.Tokens.TotalTokens > 0 {
		s.Unknown++
	}
	if p.AgentID != "" {
		if s.agents == nil {
			s.agents = map[string]amount{}
		}
		id := digest(p.AgentID)[:10]
		a, exists := s.agents[id]
		if !exists && len(s.agents) >= 64 {
			return
		}
		a.tokens += p.Tokens.TotalTokens
		a.cost += p.CostUSD
		s.agents[id] = a
		if a.tokens >= s.AgentTokens {
			s.TopAgent = id
			s.AgentTokens = a.tokens
			s.AgentCost = a.cost
			if e.policy.AgentTokens > 0 && a.tokens >= e.policy.AgentTokens {
				s.Issues["delegate"] = 1
			}
		}
	} else if at := p.EndTime.UnixNano(); at >= s.LastUsage {
		s.Context = p.Tokens.ContextSaturationPct
		if s.Context >= 80 {
			s.Issues["context"] = 1
		}
		s.LastUsage = at
		if s.Context < 70 {
			s.ContextLevel = 0
		}
	}
}

func (s *session) fraction(p Policy) float64 {
	fraction := 0.0
	if p.USD > 0 {
		fraction = s.Cost / p.USD
	}
	if p.Tokens > 0 {
		fraction = max(fraction, float64(s.Tokens)/float64(p.Tokens))
	}
	return fraction
}
func (s *session) warnings(p Policy) string {
	fraction := s.fraction(p)
	msg := ""
	for _, pct := range []int{100, 80} {
		if s.BudgetLevel < pct && fraction >= float64(pct)/100 {
			s.BudgetLevel = pct
			s.Issues["budget"] = 1
			msg += fmt.Sprintf(" Budget reached %d%% (%s known, %d tokens). Review spend.", pct, domain.FormatUSD(s.Cost), s.Tokens)
			break
		}
	}
	for _, pct := range []int{95, 80} {
		if s.ContextLevel < pct && s.Context >= float64(pct) {
			s.ContextLevel = pct
			s.Issues["context"] = 1
			if pct == 95 {
				msg += " Context almost full. Save a handoff and start a fresh session."
			} else {
				msg += " " + lesson("context").Advice
			}
			break
		}
	}
	if s.AgentTokens >= p.AgentTokens && p.AgentTokens > 0 && !s.AgentWarned {
		s.AgentWarned = true
		msg += fmt.Sprintf(" A subagent used %d tokens. %s", s.AgentTokens, lesson("delegate").Advice)
	}
	return msg
}
