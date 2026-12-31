package arena

import (
	"strings"
	"testing"
	"time"
)

func rankRoute(key string) Route {
	return Route{Key: strings.Repeat(key, 64), Strategy: "direct", Calls: 1, Limit: 100_000}
}

func TestArenaRankCold(t *testing.T) {
	now := time.Now()
	a, b := rankRoute("a"), rankRoute("b")
	repair := a
	repair.Strategy, repair.Calls, repair.Limit = "repair", 2, 2*a.Limit
	unknown := b
	unknown.Limit = 0
	invalid := a
	invalid.Strategy = "arbitrary"
	l := Ledger{}
	for _, routes := range [][]Route{{unknown, invalid, a, b, repair}, {repair, b, a}} {
		chosen, ok := l.Choose(routes, "go", "quality", now)
		if !ok || chosen.Route != a || chosen.Stats.Runs != 0 || chosen.Stats.Score >= 50 {
			t.Fatal("unstable or overconfident cold start", chosen)
		}
	}
	for _, r := range []Route{invalid, unknown, {Key: a.Key, Strategy: "repair", Calls: 1, Limit: 100}, {Key: "plain-text", Strategy: "direct", Calls: 1, Limit: 1}} {
		if _, ok := l.Choose([]Route{r}, "go", "quality", now); ok {
			t.Fatal("admitted invalid route", r)
		}
	}
	if _, ok := l.Choose([]Route{a}, "go", "custom", now); ok {
		t.Fatal("unknown policy")
	}
	if _, ok := l.Choose([]Route{a}, "custom", "quality", now); ok {
		t.Fatal("unknown family")
	}
	// A cheap failure must not improve utility.
	for _, mode := range []string{"economy", "balanced", "quality"} {
		for _, route := range []Route{a, repair} {
			prior := Stats{}
			utility := prior.score(route, mode)
			for i := range 20 {
				prior.Runs++
				current := prior.score(route, mode)
				if current >= utility {
					t.Fatalf("%d failures improved utility in %s", i+1, mode)
				}
				utility = current
			}
		}
	}
}

func TestArenaRankScope(t *testing.T) {
	now := time.Now()
	a, b := rankRoute("a"), rankRoute("b")
	repair := a
	repair.Strategy, repair.Calls, repair.Limit = "repair", 2, 2*a.Limit
	base := Record{At: now.Add(-2 * 24 * time.Hour).Unix(), Family: "go", State: "passed", Route: repair, Calls: 2, Repairs: 1, Millis: 110_000, Cost: 130_000, Estimated: true}
	l := Ledger{Records: []Record{base}}
	for _, s := range []string{"running", "interrupted", "invalid", "cancelled"} {
		r := base
		r.State = s
		l.Records = append(l.Records, r)
	}
	other := base
	other.Family = "node"
	l.Records = append(l.Records, other)
	other = base
	other.At = now.Add(-historyWindow).Unix()
	l.Records = append(l.Records, other)
	other = base
	other.At = now.Add(time.Hour).Unix()
	l.Records = append(l.Records, other)
	for _, r := range []Route{a, b} {
		if s := l.samples(r, "go", now); s.Runs != 0 {
			t.Fatal("cross strategy/model learning", s)
		}
	}
	chosen, ok := l.Choose([]Route{a, b, repair}, "go", "balanced", now)
	s := chosen.Stats
	if !ok || chosen.Route != repair || s.Runs != 1 || s.Passed != 1 || s.Repairs != 1 || s.Millis != base.Millis || s.Cost != base.Cost || !s.Estimated || s.Score >= 67 {
		t.Fatal("wrong cohort, totals, or smoothing", chosen)
	}
	// A real failed verification remains a negative sample.
	lost := base
	lost.State = "failed"
	l.Records = append(l.Records, lost)
	if chosen, ok = l.Choose([]Route{a, repair}, "go", "balanced", now); !ok || chosen.Route != a {
		t.Fatal("repeated repair no longer justified", chosen)
	}
}

func TestArenaRankFactorsAndPolicy(t *testing.T) {
	now := time.Now()
	a, b := rankRoute("a"), rankRoute("b")
	a.Strategy, a.Calls = "repair", 2
	b.Strategy, b.Calls = "repair", 2
	base := Record{Family: "python", Route: a, At: now.Add(-2 * 24 * time.Hour).Unix(), State: "passed", Millis: 30_000, Calls: 1, Cost: 10_000}
	other := base
	other.Route = b
	for _, axis := range []string{"fail", "repair", "time", "cost"} {
		expensive := base
		switch axis {
		case "fail":
			expensive.State = "failed"
		case "repair":
			expensive.Calls, expensive.Repairs = 2, 1
		case "time":
			expensive.Millis = 200_000
		case "cost":
			expensive.Cost = 90_000
		}
		l := Ledger{Records: []Record{expensive, other}}
		choice, ok := l.Choose([]Route{a, b}, "python", "balanced", now)
		if !ok || choice.Route != b {
			t.Fatal("ignored", axis, choice)
		}
	}
	a.Limit = 220_000
	b.Limit = 20_000
	l := Ledger{}
	for i := range 6 {
		left, right := base, other
		left.Route, right.Route = a, b
		left.Cost = 200_000
		if i >= 5 {
			left.State = "failed"
		}
		if i >= 4 {
			right.State = "failed"
		}
		l.Records = append(l.Records, left, right)
	}
	for mode, want := range map[string]Route{"quality": a, "economy": b} {
		choice, ok := l.Choose([]Route{a, b}, "python", mode, now)
		if !ok || choice.Route != want {
			t.Fatal(mode, choice)
		}
	}
}

func TestArenaRankBudget(t *testing.T) {
	now := time.Now()
	a := rankRoute("a")
	for mode, cap := range map[string]int{"quality": 2_000_000, "balanced": 1_000_000, "economy": 250_000} {
		r := a
		r.Limit = cap + 1
		if _, ok := (Ledger{}).Choose([]Route{r}, "go", mode, now); ok {
			t.Fatal("above", mode)
		}
		r.Limit--
		if _, ok := (Ledger{}).Choose([]Route{r}, "go", mode, now); !ok {
			t.Fatal("at limit", mode)
		}
	}
	l := Ledger{}
	for range DailyCalls - 1 {
		l.Records = append(l.Records, Record{Route: a, State: "cancelled", At: now.Unix()})
	}
	repair := a
	repair.Strategy, repair.Calls = "repair", 2
	if _, ok := l.Choose([]Route{repair}, "go", "quality", now); ok {
		t.Fatal("unfunded second call")
	}
	if _, ok := l.Choose([]Route{a}, "go", "quality", now); !ok {
		t.Fatal("final authorized call blocked")
	}
	l = Ledger{}
	expensive := a
	expensive.Limit = 1_000_000
	for range 5 {
		l.Records = append(l.Records, Record{Route: expensive, State: "invalid", At: now.Unix()})
	}
	if _, ok := l.Choose([]Route{a}, "go", "quality", now); ok {
		t.Fatal("USD limit ignored")
	}
	if calls, cost := l.Used(now.Add(24*time.Hour - time.Second)); calls != 5 || cost != DailyCost {
		t.Fatal(calls, cost)
	}
	if calls, cost := l.Used(now.Add(24 * time.Hour)); calls+cost != 0 {
		t.Fatal(calls, cost)
	}
	if _, ok := l.Choose([]Route{a}, "go", "quality", now.Add(-time.Hour)); ok {
		t.Fatal("clock rollback removed charges")
	}
}

func TestArenaShortlist(t *testing.T) {
	now := time.Now()
	a, b, c, d := rankRoute("a"), rankRoute("b"), rankRoute("c"), rankRoute("d")
	b.Limit = ModeLimit("economy") + 1
	l := Ledger{Records: []Record{{Family: "go", Route: c, At: now.Add(-48 * time.Hour).Unix(), State: "passed", Calls: 1, Cost: 3000, Millis: 2000}}}
	candidates := []Route{a, a, b, d, c}
	ranked := l.Shortlist(candidates, "go", "economy", now)
	if len(ranked) != 3 || ranked[0].Route != c || ranked[1].Route != a || ranked[2].Route != d || ranked[0].Stats.Passed != 1 || candidates[0] != a {
		t.Fatal(ranked)
	}
}
