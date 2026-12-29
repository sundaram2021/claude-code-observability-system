package coach

import (
	"fmt"
	"sort"
	"strings"

	"github.com/claude-code/observability/internal/domain"
)

type Lesson struct {
	ID, Title, Advice string
}

var Lessons = []Lesson{
	{"claim", "Test claim without evidence", "Only report tests as passing when a successful run is visible. Otherwise state what was not verified."},
	{"verify", "Missing test evidence", "After the last code edit, run a relevant test suite. Report the result or explain why it could not run."},
	{"missing", "Missing executable", "Check the executable with command -v and inspect the project toolchain before retrying."},
	{"path", "Missing path", "Check the working directory and verify the path exists before retrying."},
	{"retry", "Repeated failure", "After two identical failures, inspect the first error and change the input or fix the prerequisite before retrying."},
	{"read", "Repeated file read", "Reuse the previous result or narrow the line range before reading the same file again."},
	{"command", "Repeated command", "Reuse unchanged command results. Check whether the underlying state changed before running the command again."},
	{"delegate", "Expensive subagent", "Narrow the delegated task and request a short result. Avoid sending context the subagent does not need."},
	{"context", "High context use", "Summarize decisions and remaining work, then use /compact before continuing."},
	{"budget", "Session budget", "Review remaining work and confirm the cost before starting another expensive step."},
}

func lesson(id string) Lesson {
	for _, l := range Lessons {
		if l.ID == id {
			return l
		}
	}
	return Lesson{}
}

type Report struct {
	ToolCounts                                     map[string]int `json:",omitempty"`
	AgentWarned                                    bool
	Session, Project                               string
	Updated                                        int64
	Started, Ended                                 int64
	Finished                                       bool
	Tools, Failures, Edits, Tests, Tokens, Unknown int
	Verification                                   string
	Cost, Context                                  float64
	TopAgent                                       string
	AgentTokens                                    int
	AgentCost                                      float64
	Issues                                         map[string]int
	Active                                         map[string]string
	LastUsage                                      int64
	BudgetLevel, ContextLevel                      int
}
type Policy struct {
	USD                 float64
	Tokens, AgentTokens int
}
type Trend struct {
	Lesson
	Before, BeforeHits, After, AfterHits int
	Mode                                 string
}
type View struct {
	Lessons []Lesson
	Policy  Policy
	Reports []Report
	Trends  map[string][]Trend
}

func (r Report) Summary() string {
	parts := []string{fmt.Sprintf("Claude Code · %d tools, %d failures, %d tokens, %s estimated", r.Tools, r.Failures, r.Tokens, domain.FormatUSD(r.Cost))}
	if r.Unknown > 0 {
		parts = append(parts, fmt.Sprintf("%d unpriced requests excluded", r.Unknown))
	}
	if r.Edits > 0 {
		parts = append(parts, "Tests after edits: "+r.Verification)
	}
	for _, l := range Lessons {
		if n := r.Issues[l.ID]; n > 0 {
			advice := l.Advice
			if l.ID == "context" && r.Context >= 95 {
				advice = "Save a handoff and start a fresh session."
			}
			parts = append(parts, fmt.Sprintf("%s (%d). %s", l.Title, n, advice))
		}
	}
	return strings.Join(parts, "\n")
}

// Compare sessions exposed to a prevention measure with sessions without it.
// Each session votes once even when Claude retries hundreds of times.
func BuildView(p Policy, rows []Report) View {
	sort.Slice(rows, func(i, j int) bool { return rows[i].Updated > rows[j].Updated })
	v := View{Lessons, p, rows, make(map[string][]Trend)}
	groups := map[string][]Report{}
	for _, r := range rows {
		if r.Project != "" {
			groups[r.Project] = append(groups[r.Project], r)
		}
	}
	for project, g := range groups {
		for _, l := range Lessons {
			t := Trend{Lesson: l, Mode: g[0].Active[l.ID]}
			for _, r := range g {
				if !r.Finished || (l.ID == "verify" && r.Edits == 0) {
					continue
				}
				switch l.ID {
				case "delegate", "context", "budget":
					if r.Tokens == 0 && r.Cost == 0 {
						continue
					}
				case "read", "command", "retry", "path", "missing":
					if r.Tools == 0 {
						continue
					}
				}
				if r.Active[l.ID] != "" {
					t.After++
					if r.Issues[l.ID] > 0 {
						t.AfterHits++
					}
				} else {
					t.Before++
					if r.Issues[l.ID] > 0 {
						t.BeforeHits++
					}
				}
			}
			if t.BeforeHits >= 2 || t.After > 0 || t.Mode != "" {
				v.Trends[project] = append(v.Trends[project], t)
			}
		}
	}
	return v
}
