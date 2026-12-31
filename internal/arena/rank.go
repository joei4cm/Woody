package arena

import (
	"math"
	"regexp"
	"slices"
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
	return routeKey.MatchString(r.Key) && r.Limit > 0 && r.Limit <= ModeLimit("quality") &&
		(r.Strategy == "direct" && r.Calls == 1 || r.Strategy == "repair" && r.Calls == 2)
}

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
	cap := ModeLimit(mode)
	if !validFamily(family) || cap == 0 {
		return Choice{}, false
	}
	calls, cost := l.Used(now)
	var best Choice
	bestScore := -1.0
	for _, route := range routes {
		if !route.valid() || route.Limit > cap || calls+route.Calls > DailyCalls || cost+route.Limit > DailyCost {
			continue
		}
		stats := l.samples(route, family, now)
		score := stats.score(route, mode)
		if score < bestScore || (score == bestScore && !prefer(route, best.Route)) {
			continue
		}
		stats.Score = int(math.Round(100 * score))
		bestScore = score
		best = Choice{Route: route, Stats: stats}
	}
	return best, bestScore >= 0
}

// Equal utilities prefer lower exposure, then a stable key. Reordering the
// member list must not invalidate an otherwise identical preview.
func prefer(a, b Route) bool {
	if a.Limit != b.Limit {
		return a.Limit < b.Limit
	}
	if a.Calls != b.Calls {
		return a.Calls < b.Calls
	}
	return a.Key < b.Key
}

func (l Ledger) samples(route Route, family string, now time.Time) Stats {
	var s Stats
	cutoff := now.Add(-historyWindow).Unix()
	for _, r := range l.Records {
		if r.Family != family || r.Route.Key != route.Key || r.Route.Strategy != route.Strategy ||
			r.State != "passed" && r.State != "failed" || r.At <= cutoff || r.At > now.Unix() {
			continue
		}
		s.Runs++
		if r.State == "passed" {
			s.Passed++
		}
		s.Repairs += r.Repairs
		s.Millis += r.Millis
		s.Cost += r.Cost
		s.Estimated = s.Estimated || r.Estimated
	}
	return s
}

// A uniform Beta(1,1) prior prevents one lucky pass from looking certain.
// Use one conservative pseudo-observation for resource metrics only in
// scoring; Stats always reports raw totals. A cold start prefers a smaller
// commitment without probing other providers. Lower utility on failure is
// independent of how quickly or cheaply a failing test terminated.
func (s Stats) score(route Route, mode string) float64 {
	n := float64(s.Runs + 1)
	pass := float64(s.Passed+1) / (n + 1)
	repair := (float64(s.Repairs) + 0.5*float64(route.Calls-1)) / n
	latency := min(1, (float64(s.Millis)+60_000*float64(route.Calls))/(n*300_000))
	spend := min(1, (float64(s.Cost)+float64(route.Limit))/(n*float64(ModeLimit(mode))))
	w := Weights(mode)
	return pass * (float64(w[0]) + float64(w[1])*(1-repair) + float64(w[2])*(1-latency) + float64(w[3])*(1-spend)) / 100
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
	remaining := slices.Clone(routes)
	var out []Choice
	for len(out) < 3 {
		choice, ok := l.Choose(remaining, family, mode, now)
		if !ok {
			break
		}
		out = append(out, choice)
		remaining = slices.DeleteFunc(remaining, func(r Route) bool { return r.Key == choice.Route.Key && r.Strategy == choice.Route.Strategy })
	}
	return out
}
