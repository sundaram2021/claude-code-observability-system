package service

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/claude-code/observability/internal/domain"
)

// BuildSpanTree organizes a flat slice of spans into a hierarchical tree.
func BuildSpanTree(spans []*domain.Span) *domain.Span {
	if len(spans) == 0 {
		return nil
	}

	spanMap := make(map[string]*domain.Span, len(spans))
	for _, p := range spans {
		cp := *p
		cp.Children = nil
		spanMap[p.ID] = &cp
	}
	var root *domain.Span
	for _, p := range spans {
		node := spanMap[p.ID]
		parent := spanMap[p.ParentID]
		// Bound nesting and break malformed cycles.
		for cur, depth := parent, 0; cur != nil; cur, depth = spanMap[cur.ParentID], depth+1 {
			if cur == node || depth >= 64 {
				parent = nil
				break
			}
		}
		if parent != nil {
			parent.Children = append(parent.Children, node)
		} else if root == nil {
			root = node
		}
	}

	// Fallback to first span if no explicit root found
	if root == nil && len(spans) > 0 {
		root = spans[0]
	}

	return root
}

// generateID creates a collision-resistant unique identifier with a given prefix.
func generateID(prefix string) string {
	bytes := make([]byte, 8)
	if _, err := rand.Read(bytes); err != nil {
		// Fallback to nanosecond timestamp if entropy read fails
		return prefix + hex.EncodeToString([]byte(time.Now().String()))[:16]
	}
	return prefix + hex.EncodeToString(bytes)
}
