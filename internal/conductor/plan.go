// Package conductor proposes editable workgroup graphs. It has no access to
// files, credentials, model transports or the approval/execution machinery.
package conductor

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"woody/internal/deps"
)

type Skill int

const (
	Code Skill = iota
	Test
	Interface
	Docs
	Review
	skills
)

var words = [skills][]string{
	{"开发", "实现", "工程", "code", "dev", "backend", "api", "server", "后端"},
	{"测试", "验证", "回归", "test", "qa", "spec"},
	{"交互", "前端", "界面", "设计", "frontend", "design", "ux", "ui", "css", "tsx"},
	{"文档", "说明", "doc", "readme", "guide", "manual"},
	{"审查", "复核", "review", "qa"},
}

func Match(profile string) (matches [skills]bool) {
	profile = strings.ToLower(profile)
	tokens := strings.FieldsFunc(profile, func(r rune) bool { return r < 'a' || r > 'z' })
	for i, keys := range words {
		for _, key := range keys {
			// Avoid false matches such as "build" (UI) and "latest" (test).
			hit := strings.Contains(profile, key)
			switch key {
			case "ui", "ux", "qa", "api":
				hit = slices.Contains(tokens, key)
			case "test":
				hit = slices.ContainsFunc(tokens, func(w string) bool { return w == "test" || w == "tests" || w == "testing" || w == "tester" })
			}
			if hit {
				matches[i] = true
				break
			}
		}
	}
	return
}

func Class(goal, scope string) Skill {
	matches := Match(goal + " " + path.Base(scope))
	for _, k := range []Skill{Test, Docs, Interface} {
		if matches[k] {
			return k
		}
	}
	return Code
}

// Only the current group's public identity, eligibility, skill matches and
// accepted counts travel to a fully paired device. No historic text.
type Agent struct {
	ID, Name       string
	Writer, Reader bool
	Source         int // opaque local equivalence class
	Matches        [skills]bool
	Kept           [skills]int
}

type Options struct{ IgnoreHistory, Serial, SkipReview bool }
type Step struct {
	deps.Node
	Agent    Agent
	Goal     string
	Skill    Skill
	Evidence int
}
type Plan struct {
	Steps   []Step
	Waves   [][]int
	Problem string
}

const (
	TooMany  = "模块过多，请精简目标"
	BadScope = "每项用一个 @文件 开头，路径须在项目内"
	Empty    = "请先填写工作组目标"
	NoWriter = "请为每一项选择工作组内可执行的成员"
	Limit    = 6
)

// Scope syntax is deliberately narrow. Never turn a malformed scope into
// an unrestricted job. The host still validates all submitted assignments.
func ValidScope(s string) bool {
	if s == "" || len(s) > 512 || path.Clean(s) != s || strings.HasPrefix(s, "/") {
		return false
	}
	for _, c := range s {
		if !unicode.IsLetter(c) && !unicode.IsNumber(c) && !strings.ContainsRune("-._/", c) {
			return false
		}
	}
	for _, part := range strings.Split(strings.ToLower(s), "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".") || strings.HasPrefix(part, "id_rsa") {
			return false
		}
		switch part {
		case "credentials", "credentials.json", "secrets", "secrets.json", "id_ed25519", "google-services.json", "fcm.json":
			return false
		}
		switch path.Ext(part) {
		case ".env", ".pem", ".key", ".p8", ".p12", ".pfx", ".keystore", ".jks":
			return false
		}
	}
	return true
}

// Only split a plain-language goal at an explicit sequencing phrase
// followed by an action. Never detach text from a supplied scope.
var nextAction = regexp.MustCompile(`(?i)(?:[，。] *(?:然后|再|接着|最后) *(实现|补充|修复|更新|添加|编写|开发|验证|测试|设计|补齐|补|写)|,? +(?:and +)?then +(build|implement|add|fix|update|test|verify|write|document)\b)`)

func parse(goal string, maxJobs int) ([]Step, string) {
	if !strings.ContainsAny(goal, "@→;；\n`") {
		goal = nextAction.ReplaceAllString(goal, "→${1}${2}")
	}
	var steps []Step
	var previous []int
	// A right arrow is a barrier between two sets, not a dependency
	// on just the preceding line. Preserve original order for editing.
	for group := range strings.SplitSeq(goal, "→") {
		start := len(steps)
		for _, line := range strings.FieldsFunc(group, func(r rune) bool { return r == '\n' || r == ';' || r == '；' }) {
			text := strings.TrimSpace(line)
			if text == "" {
				continue
			}
			if len(steps) >= maxJobs {
				return nil, TooMany
			}
			scope := ""
			if strings.HasPrefix(text, "@") {
				scope = strings.Fields(text)[0][1:]
				if !ValidScope(scope) {
					return nil, BadScope
				}
				text = strings.TrimSpace(text[1+len(scope):])
				if text == "" {
					return nil, Empty
				}
			}
			if strings.Contains(text, "@") || (scope == "" && strings.Contains(goal, "@")) {
				return nil, BadScope
			}
			steps = append(steps, Step{Node: deps.Node{Scope: scope, After: slices.Clone(previous)}, Goal: text, Skill: Class(text, scope)})
		}
		if start == len(steps) {
			return nil, Empty
		}
		previous = nil
		for i := start; i < len(steps); i++ {
			previous = append(previous, i)
		}
	}
	return steps, ""
}

func HasReader(crew []Agent) bool {
	return slices.ContainsFunc(crew, func(a Agent) bool { return a.Reader })
}

func Propose(goal string, crew []Agent, opt Options) Plan {
	review := !opt.SkipReview && HasReader(crew)
	limit := Limit
	if review {
		limit--
	}
	steps, err := parse(goal, limit)
	if err != "" {
		return Plan{Problem: err}
	}
	nodes := make([]deps.Node, len(steps))
	for i, s := range steps {
		nodes[i] = s.Node
	}
	// Serialize adjacent unbounded work against every other writer. Explicit
	// barriers win over heuristic edges, including test naming conventions.
	for i := range nodes {
		for j := 0; j < i; j++ {
			if (opt.Serial || nodes[i].Scope == "" || nodes[j].Scope == "") && !deps.Reach(nodes, i)[j] {
				nodes[i].After = append(nodes[i].After, j)
			}
		}
	}
	for {
		edge, ok := deps.Analyze(nodes, nil).First()
		if !ok {
			break
		}
		nodes[edge.To].After = append(nodes[edge.To].After, edge.From)
	}
	// Schedule in topological order. Avoid reusing a writer while still
	// busy. Prefer another source for independent work and final review.
	var out Plan
	var graph []deps.Node
	index := make([]int, len(nodes))
	add := func(s Step) bool {
		best := -1 << 30
		reach := deps.Reach(append(graph, s.Node), len(graph))
		for _, a := range crew {
			if a.ID == "" || (s.Role == deps.Review && !a.Reader) || (s.Role == deps.Write && !a.Writer) {
				continue
			}
			kept := 0
			if !opt.IgnoreHistory {
				kept = a.Kept[s.Skill]
			}
			score := min(kept, 4) * 8
			if a.Matches[s.Skill] {
				score += 18
			}
			for i, prior := range out.Steps {
				if prior.Agent.ID == a.ID {
					score -= 2
					if !reach[i] || s.Role == deps.Review {
						score -= 100
					}
				}
				if prior.Agent.Source == a.Source && (!reach[i] || s.Role == deps.Review) {
					score -= 4
				}
			}
			if score > best {
				best, s.Agent, s.Evidence = score, a, kept
			}
		}
		if s.Agent.ID == "" {
			return false
		}
		for i := len(out.Steps) - 1; i >= 0; i-- {
			p := out.Steps[i]
			if s.Agent.ID == p.Agent.ID && !reach[i] {
				s.After = append(s.After, i)
				break // earlier assignments to this writer are already upstream
			}
		}
		slices.Sort(s.After)
		out.Steps = append(out.Steps, s)
		graph = append(graph, s.Node)
		return true
	}
	for _, wave := range deps.Analyze(nodes, nil).Waves {
		for _, i := range wave {
			s := steps[i]
			s.After = nil
			for _, j := range nodes[i].After {
				s.After = append(s.After, index[j])
			}
			index[i] = len(graph)
			if !add(s) {
				return Plan{Problem: NoWriter}
			}
		}
	}
	if review {
		n := deps.Node{Role: deps.Review}
		for i := range graph {
			n.After = append(n.After, i)
		}
		add(Step{Node: n, Goal: "复核差异与风险", Skill: Review})
	}
	out.Waves = deps.Analyze(graph, nil).Waves
	return out
}
