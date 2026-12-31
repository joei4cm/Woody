package learning

// Each method is a curated review checklist. Only its ID is stored, never
// generated directives, user content, tool names or permission settings.
// Do not change the meaning of an existing ID. Introduce a new version.
var skills = [...]Skill{
	{"contract", "共享约定", "改变上游默认值，检查调用方是否跟随，并保留显式覆盖。"},
	{"boundary", "边界条件", "检查空值、上下限和超出边界一步时的行为。"},
	{"recovery", "中断恢复", "检查超时、重复请求和取消后是否会重复写入或丢失进度。"},
}

func Lookup(id string) (Skill, bool) {
	for _, s := range skills {
		if s.ID == id {
			return s, true
		}
	}
	return Skill{}, false
}
func Skills() []Skill { return append([]Skill(nil), skills[:]...) }

// Suggest a contrasting probe without persisting the project data or
// turning instructions embedded in it into a new skill.
func (l Ledger) Suggest(files int, failed bool) string {
	active := l.Active()
	first := "boundary"
	if files > 1 {
		first = "contract"
	} else if failed {
		first = "recovery"
	}
	// Prefer a fresh perspective if this project's most recent comparison
	// found no evidence for the default suggestion. Never promote it here.
	avoid := active
	for _, r := range l.Records {
		if r.Kind == "trial" && r.State == "done" && r.Baseline == active {
			if !r.Eligible {
				avoid = r.Skill
			}
			break
		}
	}
	for _, id := range []string{first, "boundary", "contract", "recovery"} {
		if id != active && id != avoid {
			return id
		}
	}
	return first
}

// A finding is evidence for a human decision, not proof of a better agent.
// Never recommend a method that drops an existing high-severity anchor.
func (t Trial) CanAdopt() bool {
	if _, ok := Lookup(t.B.Skill); !ok || t.A.Skill == t.B.Skill || t.State != "done" {
		return false
	}
	contains := func(set []Finding, x Finding) bool {
		for _, f := range set {
			if f.File == x.File && f.Line == x.Line && f.Severity == x.Severity {
				return true
			}
		}
		return false
	}
	for _, f := range t.A.Findings {
		if f.Severity == "high" && !contains(t.B.Findings, f) {
			return false
		}
	}
	for _, f := range t.B.Findings {
		if !contains(t.A.Findings, f) {
			return true
		}
	}
	return false
}
