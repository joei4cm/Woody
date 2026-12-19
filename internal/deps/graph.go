// Package deps shares graph analysis between the host and both editors.
// Nodes retain editor IDs, which need not be in topological order.
package deps

import (
	"fmt"
	"path"
	"strings"
)

type Role uint8

const (
	Write Role = iota
	Plan
	Review
)

type Node struct {
	Role  Role
	Scope string
	After []int
}
type Suggestion struct {
	From, To int
	Reason   string
}

const (
	Overlap      = "写入范围重叠"
	Reference    = "代码引用"
	Test         = "对应测试"
	Coverage     = "复核缺少上游"
	Prerequisite = "等待规划"
)

type Analysis struct {
	Suggestions []Suggestion
	Waves       [][]int
}

// Reach includes all transitive predecessors of i. Invalid graphs are
// rejected separately by the editor and by Batch.Validate.
func Reach(nodes []Node, i int) []bool {
	seen := make([]bool, len(nodes))
	var visit func(int)
	visit = func(n int) {
		if n < 0 || n >= len(nodes) || seen[n] {
			return
		}
		seen[n] = true
		for _, p := range nodes[n].After {
			visit(p)
		}
	}
	visit(i)
	if i >= 0 && i < len(nodes) {
		seen[i] = false
	}
	return seen
}
func scope(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	return strings.ToLower(path.Clean(strings.ReplaceAll(s, "\\", "/")))
}
func contains(a, b string) bool { return a != "" && b != "" && (a == b || strings.HasPrefix(b, a+"/")) }

func Analyze(nodes []Node, links map[string]map[string]bool) Analysis {
	var a Analysis
	parents := make([][]bool, len(nodes))
	for i := range nodes {
		parents[i] = Reach(nodes, i)
	}
	remaining := len(nodes)
	done := make([]bool, remaining)
	for remaining > 0 {
		var wave []int
		for i, n := range nodes {
			if done[i] {
				continue
			}
			ready := true
			for _, p := range n.After {
				if p < 0 || p >= len(nodes) || !done[p] {
					ready = false
					break
				}
			}
			if ready {
				wave = append(wave, i)
			}
		}
		if len(wave) == 0 {
			return Analysis{}
		}
		a.Waves = append(a.Waves, wave)
		for _, i := range wave {
			done[i] = true
		}
		remaining -= len(wave)
	}
	// Suggest against the current graph, one edge at a time. Recompute
	// after acceptance so suggestions never override explicit ordering.
	for i, u := range nodes {
		for j := i + 1; j < len(nodes); j++ {
			v := nodes[j]
			if parents[i][j] || parents[j][i] {
				continue
			}
			from, to := i, j
			reason := ""
			x, y := scope(u.Scope), scope(v.Scope)
			switch {
			case u.Role == Write && v.Role == Write:
				switch {
				case contains(x, y) || contains(y, x):
					reason = Overlap
				case links[v.Scope][u.Scope] && !links[u.Scope][v.Scope]:
					reason = Reference
				case links[u.Scope][v.Scope] && !links[v.Scope][u.Scope]:
					from, to, reason = j, i, Reference
				case strings.HasSuffix(x, ".go") && strings.TrimSuffix(x, ".go")+"_test.go" == y:
					reason = Test
				case strings.HasSuffix(y, ".go") && strings.TrimSuffix(y, ".go")+"_test.go" == x:
					from, to, reason = j, i, Test
				}
			case u.Role == Write && v.Role == Review:
				reason = Coverage
			case u.Role == Review && v.Role == Write:
				from, to, reason = j, i, Coverage
			case u.Role == Plan && v.Role == Write:
				reason = Prerequisite
			case u.Role == Write && v.Role == Plan:
				from, to, reason = j, i, Prerequisite
			}
			if reason != "" {
				a.Suggestions = append(a.Suggestions, Suggestion{from, to, reason})
			}
		}
	}
	return a
}

// Sequence is a compact dependency view, not a promise of worker capacity.
func (a Analysis) Sequence() string {
	var groups []string
	for _, wave := range a.Waves {
		var ids []string
		for _, i := range wave {
			ids = append(ids, fmt.Sprintf("%02d", i+1))
		}
		groups = append(groups, strings.Join(ids, " + "))
	}
	return strings.Join(groups, "  →  ")
}
func (a Analysis) First() (Suggestion, bool) {
	for _, reason := range []string{Overlap, Reference, Test, Prerequisite, Coverage} {
		for _, s := range a.Suggestions {
			if s.Reason == reason {
				return s, true
			}
		}
	}
	return Suggestion{}, false
}
