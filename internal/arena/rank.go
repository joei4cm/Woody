package arena

import (
	"math"
	"regexp"
	"time"
)

const (
	DailyCalls    = 12
	DailyCost     = 5_000_000 // micro-USD
	historyWindow = 30 * 24 * time.Hour
)

func ModeLimit(mode string) int {
	switch mode {
	case "balanced":
		return 1_000_000
	case "quality":
		return 2_000_000
	case "economy":
		return 250_000
	}
	return 0
}

var routeKey = regexp.MustCompile("^[0-9a-f]{64}$")

func (r Route) valid() bool {
	return r.Limit <= ModeLimit("quality") && r.validCandidate()
}

// Quoted combinations may exceed even the highest mode. Count them as
// over-budget before discarding them, never as reservable routes.
func (r Route) validCandidate() bool {
	if !routeKey.MatchString(r.Key) || r.Limit <= 0 {
		return false
	}
	if r.Strategy == "autonomous" {
		turns := AgentTurns
		if r.RevisionOf != "" {
			if !runID.MatchString(r.RevisionOf) {
				return false
			}
			turns = RevisionTurns
		}
		return r.Calls == turns+1 && routeKey.MatchString(r.Reviewer) && r.Reviewer != r.Key
	}
	return r.RevisionOf == "" && r.Reviewer == "" && (r.Strategy == "direct" && r.Calls == 1 || r.Strategy == "repair" && r.Calls == 2)
}

// Cohorts track both identities. Changing the evaluator must not silently
// transfer a previous reviewer's successful verdicts to the new pairing.
type cohort struct{ key, strategy, reviewer string }

func (r Route) cohort() cohort { return cohort{r.Key, r.Strategy, r.Reviewer} }

func validFamily(f string) bool { return f == "go" || f == "python" || f == "node" }

// Used charges the whole reservation, including unspent repair calls.
// A backwards clock must not make recent reservations disappear.
func (l Ledger) Used(now time.Time) (calls, cost int) {
	cutoff := now.Add(-24 * time.Hour).Unix()
	for _, r := range l.Records {
		if r.At > cutoff {
			calls += r.Route.Calls
			cost += r.Route.Limit
		}
	}
	return
}

// Choose ranks only the host-provided, eligible routes. Task outcome,
// strategy and account configuration must all be comparable. The maximum
// debit for this request may differ as the input size varies.
func (l Ledger) Choose(routes []Route, family, mode string, now time.Time) (Choice, bool) {
	ranked := l.Shortlist(routes, family, mode, now)
	if len(ranked) == 0 {
		return Choice{}, false
	}
	return ranked[0], true
}

func (l Ledger) samples(route Route, family string, now time.Time) Stats {
	stats, _ := l.assess(route, family, "", "balanced", now)
	stats.Score = 0
	return stats
}

// assess reports raw totals for the UI, keeping task-specific shrinkage out
// of the sample count. Empty kind selects the original family-wide policy.
func (l Ledger) assess(route Route, family, kind, mode string, now time.Time) (Stats, float64) {
	all, utility := l.evaluate(route, family, kind, mode, now)
	return all, utility.score()
}

func (l Ledger) evaluate(route Route, family, kind, mode string, now time.Time) (Stats, utility) {
	var all, matching Stats
	revision := route.RevisionOf != ""
	for _, r := range l.Records {
		if r.Route.cohort() != route.cohort() || !r.finished(family, now) {
			continue
		}
		followup := r.Route.RevisionOf != ""
		// First attempts never learn from a follow-up. Revisions use only
		// same-kind revisions, borrowing limited evidence from same-kind first
		// attempts when few returns have been observed.
		match, eligible := r.TaskKind == kind, !followup
		if revision {
			match, eligible = followup, r.TaskKind == kind
		}
		if !eligible {
			continue
		}
		all.observe(r)
		if match {
			matching.observe(r)
		}
	}
	if kind == "" {
		matching = all
	} else {
		all.Matching = matching.Runs
	}
	u := matching.weightedUtility(all, route, mode)
	all.Score = int(math.Round(100 * u.score()))
	return all, u
}

func (r Record) comparable(family string, now time.Time) bool {
	// Extra feedback makes revisions ineligible as independent routing evidence.
	return r.Route.RevisionOf == "" && r.finished(family, now)
}

func (r Record) finished(family string, now time.Time) bool {
	return r.Family == family && (r.State == "passed" || r.State == "failed") &&
		r.At > now.Add(-historyWindow).Unix() && r.At <= now.Unix() &&
		r.Route.valid() && r.validTags() && r.validReview()
}

func (s *Stats) observe(r Record) {
	s.Runs++
	if r.State == "passed" {
		s.Passed++
	}
	s.Tools += r.Tools
	if r.Reviewed {
		s.Reviewed++
		s.Quality += r.Quality
		if r.Approved {
			s.Approved++
		}
	}
	s.Repairs += r.Repairs
	s.Millis += r.Millis
	s.Cost += r.Cost
	s.Estimated = s.Estimated || r.Estimated
}

// A uniform Beta(1,1) prior prevents one lucky pass from looking certain.
// Use one conservative pseudo-observation for resource metrics only in
// scoring; Stats always reports raw totals. A cold start prefers a smaller
// commitment without probing other providers. Lower utility on failure is
// independent of how quickly or cheaply a failing test terminated.
func (s Stats) score(route Route, mode string) float64 {
	return s.weightedUtility(s, route, mode).score()
}

// Borrow no more than one trial in total from the secondary cohort,
// and at most half a trial per observation. A long prior history cannot
// drown out outcomes from the task and stage being ranked.
func (s Stats) weightedUtility(all Stats, route Route, mode string) utility {
	weight := 1 / float64(max(2, all.Runs-s.Runs))
	blend := func(match, total int) float64 { return float64(match) + float64(total-match)*weight }
	n := blend(s.Runs, all.Runs) + 1
	pass := (blend(s.Passed, all.Passed) + 1) / (n + 1)
	// Autonomous exploration and review calls are not repairs. Normalize
	// follow-up edit batches to the same 0..1 range as single-retry runs.
	maxRepairs := route.Calls - 1
	if route.Strategy == "autonomous" {
		maxRepairs = AgentTurns - 1
	}
	var repair float64
	if maxRepairs > 0 {
		repair = (blend(s.Repairs, all.Repairs)/float64(maxRepairs) + 0.5) / n
	}
	latency := min(1, (blend(s.Millis, all.Millis)+60_000*float64(route.Calls))/(n*300_000))
	spend := min(1, (blend(s.Cost, all.Cost)+float64(route.Limit))/(n*float64(ModeLimit(mode))))
	w := Weights(mode)
	delivery := float64(w[0])
	if route.Strategy == "autonomous" {
		// One fifth of the delivery component reflects reviewed quality.
		// A neutral prior of one no-deduction sample keeps sparse evidence
		// from dominating. Missing reviews are not zero-quality reviews;
		// failing to deliver already counts against the pass probability.
		reviews := blend(s.Reviewed, all.Reviewed)
		quality := (blend(s.Quality, all.Quality)/100 + 1) / (reviews + 1)
		delivery *= 0.8 + 0.2*quality
	}
	return utility{pass, [4]float64{delivery, float64(w[1]) * (1 - repair), float64(w[2]) * (1 - latency), float64(w[3]) * (1 - spend)}}
}

// Weights are percentages in display order: pass, repair, duration, price.
func Weights(mode string) [4]int {
	switch mode {
	case "quality":
		return [4]int{85, 5, 5, 5}
	case "economy":
		return [4]int{55, 5, 5, 35}
	default:
		return [4]int{65, 10, 10, 15}
	}
}

// Shortlist compares the same frozen set of admissible routes at one instant.
// Only the first entry is ever reserved. Alternatives do not trigger probes.
func (l Ledger) Shortlist(routes []Route, family, mode string, now time.Time) []Choice {
	return l.rank(routes, family, "", mode, now, false, nil)
}

// RankFor is the automatic routing entry point. Task classification may
// influence ranking, but cannot make a route eligible or increase its cap.
func (l Ledger) RankFor(routes []Route, family, taskKind, mode string, now time.Time) []Choice {
	if !validKind(taskKind) {
		return nil
	}
	return l.rank(routes, family, taskKind, mode, now, false, nil)
}
