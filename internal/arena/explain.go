package arena

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"time"
)

// Explanation is host-computed. Points follow Weights (delivery including
// review quality, repairs, time, cost). Each unit is 0.01 points out of 100.
// Margin compares first with second, then each alternative with first.
// Reason names the winning factor or tie-break. No excluded identity is sent.
type Explanation struct {
	Points                        [4]int
	Total, Margin                 int
	Reason, Confidence            string
	Eligible                      int // distinct selectable member + strategy pairs, before truncation
	OverMode, OverCalls, OverCost int // disjoint counts of route combinations
}

// Preserve full precision through selection. Only the display projection
// apportions fractional hundredths, with largest remainders paid first.
type utility struct {
	pass    float64
	factors [4]float64
}

func (u utility) score() float64 {
	f := u.factors
	return u.pass * (f[0] + f[1] + f[2] + f[3]) / 100
}

func (e *Explanation) project(u utility) {
	e.Total = int(math.Round(10000 * u.score()))
	left := e.Total
	var fractions [4]float64
	for i, f := range u.factors {
		v := u.pass * f * 100
		e.Points[i] = int(v)
		fractions[i] = v - float64(e.Points[i])
		left -= e.Points[i]
	}
	for ; left > 0; left-- {
		i := slices.Index(fractions[:], slices.Max(fractions[:]))
		e.Points[i]++
		fractions[i] = -1
	}
}

type rankedChoice struct {
	Choice
	utility
}

// Use the very same comparison for ranking and its explanation. Exact ties
// favor lower exposure, then direct execution, then a stable route key.
func (a rankedChoice) compare(b rankedChoice) (int, string) {
	if c := cmp.Compare(b.score(), a.score()); c != 0 {
		var gain [4]float64
		for i := range gain {
			gain[i] = a.pass*a.factors[i] - b.pass*b.factors[i]
		}
		main := slices.Index(gain[:], slices.Max(gain[:]))
		return c, [4]string{"delivery", "repair", "time", "cost"}[main]
	}
	x, y := a.Route, b.Route
	if x.Limit != y.Limit {
		return cmp.Compare(x.Limit, y.Limit), "limit"
	}
	if x.Calls != y.Calls {
		return cmp.Compare(x.Calls, y.Calls), "calls"
	}
	if x.ViaCLI != y.ViaCLI {
		if x.ViaCLI {
			return 1, "direct"
		}
		return -1, "direct"
	}
	return cmp.Or(cmp.Compare(x.Key, y.Key), cmp.Compare(x.Reviewer, y.Reviewer)), "stable"
}

func (a rankedChoice) better(b rankedChoice) bool {
	order, _ := a.compare(b)
	return order < 0
}

// RankRevisionsByMember ranks only a single rejected candidate's return
// options. Host-supplied groups collapse CLI mirrors to the best engine per
// member. A missing mapping cannot create a new member. Reservation still
// checks the journal and the caller must validate permissions and identity.
func (l Ledger) RankRevisionsByMember(routes []Route, family, taskKind, mode string, now time.Time, group map[string]string) []Choice {
	if !validKind(taskKind) || len(routes) == 0 {
		return nil
	}
	first := routes[0]
	if !runID.MatchString(first.RevisionOf) {
		return nil
	}
	var parent Record
	for _, r := range l.Records {
		if r.Route.RevisionOf == first.RevisionOf {
			return nil
		}
		if r.ID == first.RevisionOf {
			parent = r
		}
	}
	if !parent.comparable(family, now) {
		return nil
	}
	for _, route := range routes {
		intent := Record{Route: route, Family: family, TaskKind: taskKind, RelayFrom: parent.Route.Key}
		if route.RevisionOf != parent.ID || !parent.acceptsRevision(intent) {
			return nil
		}
	}
	return l.rank(routes, family, taskKind, mode, now, true, group)
}

func (l Ledger) rank(routes []Route, family, kind, mode string, now time.Time, revisions bool, group map[string]string) []Choice {
	cap := ModeLimit(mode)
	if !validFamily(family) || cap == 0 {
		return nil
	}
	calls, cost := l.Used(now)
	seen := map[Route]bool{}
	best := map[[2]string]rankedChoice{}
	var summary Explanation
	for _, route := range routes {
		if seen[route] || (route.RevisionOf != "") != revisions || !route.validCandidate() {
			continue
		}
		seen[route] = true
		member := route.Key
		if group != nil {
			member = group[route.Key]
			if member == "" {
				continue
			}
		}
		switch {
		case route.Limit > cap:
			summary.OverMode++
			continue
		case calls+route.Calls > DailyCalls:
			summary.OverCalls++
			continue
		case cost+route.Limit > DailyCost:
			summary.OverCost++
			continue
		}
		stats, u := l.evaluate(route, family, kind, mode, now)
		item := rankedChoice{Choice{Route: route, Stats: stats}, u}
		key := [2]string{member, route.Strategy}
		if prior, ok := best[key]; !ok || item.better(prior) {
			best[key] = item
		}
	}
	if len(best) == 0 {
		return nil
	}
	summary.Eligible = len(best)
	ranked := slices.Collect(maps.Values(best))
	slices.SortFunc(ranked, func(a, b rankedChoice) int { order, _ := a.compare(b); return order })
	var out []Choice
	for i, item := range ranked[:min(3, len(ranked))] {
		e := summary
		e.project(item.utility)
		samples := item.Stats.Matching
		if kind == "" {
			samples = item.Stats.Runs
		}
		e.Confidence = confidence(samples)
		e.Reason = "only"
		if len(ranked) > 1 {
			other := ranked[max(1, i)]
			_, e.Reason = ranked[0].compare(other)
			e.Margin = int(math.Round(10000 * (ranked[0].score() - other.score())))
		}
		item.Why = e
		out = append(out, item.Choice)
	}
	return out
}
