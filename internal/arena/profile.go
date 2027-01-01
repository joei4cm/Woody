package arena

import (
	"cmp"
	"regexp"
	"slices"
	"time"
)

// Classify is a local hint only. Match the first explicit engineering intent,
// not a prompt-supplied category, route or budget. Only the enum is stored.
func Classify(goal string) string {
	kind, first := "general", len(goal)
	for _, rule := range kindRules {
		if loc := rule.pattern.FindStringIndex(goal); loc != nil && loc[0] < first {
			kind, first = rule.kind, loc[0]
		}
	}
	return kind
}

// Word boundaries keep code identifiers such as prefix and address from
// becoming intents. Scripts that do not separate words have explicit stems.
var kindRules = []struct {
	kind    string
	pattern *regexp.Regexp
}{
	{"fix", regexp.MustCompile(`(?i)修复|修復|修正|修补|修補|解决|解決|排错|排錯|故障|崩溃|崩潰|バグ|不具合|버그|수정|고쳐|\b(?:fix(?:es|ing)?|bug(?:fix)?|repair|debug|resolve|regression|crash|corriger|corregir|corrige|arreglar|correggi|beheben|fehler|herstel|oplossen|corrigir|napraw|düzelt|perbaiki|sửa)\b|исправ|виправ|إصلاح`)},
	{"refactor", regexp.MustCompile(`(?i)重构|重構|重写|重寫|优化|優化|整理|拆分|简化|簡化|リファクタ|最適化|리팩터|리팩토|최적화|\b(?:refactor(?:ing)?|optimi[sz]e|simplify|restructure|migrate|rename|cleanup|clean up|réorganiser|optimiser|refactorizar|ottimizza|optimieren|umstrukturieren|herstructureer|refatorar|zoptymalizuj|iyileştir|optimalkan|tối ưu)\b|рефактор|оптимиз|оптиміз|إعادة هيكلة`)},
	{"feature", regexp.MustCompile(`(?i)新增|添加|增加|实现|實現|支持|支援|加入|扩展|擴展|实装|実装|追加|추가|구현|\b(?:add|implement|feature|introduce|enable|support|create|build|ajouter|añadir|agregar|implementar|aggiungi|implementa|hinzufügen|implementieren|voeg|toevoegen|adicionar|dodaj|ekle|tambahkan|thêm)\b|добав|додат|إضافة`)},
}

func validKind(s string) bool {
	return s == "general" || s == "fix" || s == "refactor" || s == "feature"
}

func (r Record) validTags() bool {
	if r.Harness == "" && r.TaskKind == "" {
		return true
	} // pre-Harness journal
	return validKind(r.TaskKind) && (r.Harness == "" || r.Harness == "codex" || r.Harness == "claude" || r.Harness == "opencode")
}

// Profiles returns one row per active route + strategy with evidence in this
// project. Score uses balanced weights and the latest observed reservation;
// actual execution always rechecks the live route, mode and remaining budget.
func (l Ledger) Profiles(members []Candidate, family, taskKind string, now time.Time) []Profile {
	if !validFamily(family) || !validKind(taskKind) || len(l.Records) == 0 {
		return nil
	}
	names := make(map[string]string, len(members))
	for _, m := range members {
		names[m.ID] = m.Name
	}
	indices := map[cohort]int{}
	var out []Profile
	for _, r := range l.Records {
		if !r.comparable(family, now) {
			continue
		}
		name, ok := names[r.Route.Key]
		if !ok {
			continue
		}
		k := r.Route.cohort()
		if _, available := names[k.reviewer]; k.reviewer != "" && !available {
			continue
		}
		i, ok := indices[k]
		if !ok {
			stats, _ := l.assess(r.Route, family, taskKind, "balanced", now)
			i = len(out)
			indices[k] = i
			out = append(out, Profile{
				Key: k.key, Reviewer: k.reviewer, Name: name, Harness: r.Harness, Strategy: k.strategy,
				Stats: stats, Matching: stats.Matching, Confidence: confidence(stats.Matching),
				Strongest: l.strongest(r.Route, family, now),
			})
		}
		// Ledger order is newest first, even for identical timestamps.
		if len(out[i].Recent) < 8 {
			out[i].Recent = append(out[i].Recent, r.State == "passed")
		}
	}
	for _, r := range l.Records {
		if r.Route.RevisionOf == "" || !r.finished(family, now) {
			continue
		}
		k := r.Route.cohort()
		i, ok := indices[k]
		if !ok {
			// A specialist may have only assisted other agents. This cannot
			// manufacture a first-attempt score or an independent success.
			name, active := names[k.key]
			if _, available := names[k.reviewer]; !active || !available {
				continue
			}
			i = len(out)
			indices[k] = i
			out = append(out, Profile{Key: k.key, Reviewer: k.reviewer, Name: name, Harness: r.Harness, Strategy: k.strategy, Confidence: confidence(0)})
		}
		out[i].Revisions++
		if r.State == "passed" {
			out[i].Recovered++
		}
	}
	for i := range out {
		slices.Reverse(out[i].Recent)
	}
	slices.SortFunc(out, func(a, b Profile) int {
		return cmp.Or(cmp.Compare(b.Stats.Score, a.Stats.Score), cmp.Compare(b.Matching, a.Matching), cmp.Compare(b.Stats.Runs, a.Stats.Runs), cmp.Compare(a.Key, b.Key), cmp.Compare(a.Strategy, b.Strategy), cmp.Compare(a.Reviewer, b.Reviewer))
	})
	return out
}

func confidence(n int) string {
	switch {
	case n >= 8:
		return "high"
	case n >= 3:
		return "medium"
	default:
		return "low"
	}
}

// A specialty needs repeated evidence and a majority of successes. Avoid
// assigning one from a lone win, an exact tie or unclassified old records.
func (l Ledger) strongest(route Route, family string, now time.Time) string {
	var best string
	var score float64
	for _, kind := range []string{"fix", "feature", "refactor"} {
		var s Stats
		for _, r := range l.Records {
			if r.TaskKind == kind && r.Route.cohort() == route.cohort() && r.comparable(family, now) {
				s.observe(r)
			}
		}
		if s.Runs < 2 || 2*s.Passed <= s.Runs {
			continue
		}
		value := float64(s.Passed+1) / float64(s.Runs+2)
		if value > score {
			score, best = value, kind
		} else if value == score {
			best = ""
		}
	}
	return best
}

// RevisionOutcomes reports actual, comparable outcomes without the first-run
// prior used for ranking. Cancelled and interrupted work is never a loss.
func (l Ledger) RevisionOutcomes(route Route, family, kind string, now time.Time) (attempts, recovered int) {
	for _, r := range l.Records {
		if r.Route.RevisionOf != "" && r.Route.cohort() == route.cohort() && r.TaskKind == kind && r.finished(family, now) {
			attempts++
			if r.State == "passed" {
				recovered++
			}
		}
	}
	return
}
