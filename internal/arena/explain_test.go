package arena

import (
	"crypto/rand"
	"math"
	"slices"
	"testing"
	"time"
)

func TestArenaExplainColdAndLimits(t *testing.T) {
	now := time.Now()
	a, b := rankRoute("a"), rankRoute("b")
	a.Limit++
	routes := []Route{a, b}
	picks := (Ledger{}).RankFor(routes, "go", "fix", "balanced", now)
	if len(picks) != 2 || picks[0].Route != b || picks[0].Why.Reason != "cost" || picks[0].Why.Margin != 0 || picks[0].Why.Confidence != "low" || picks[0].Why.Total != picks[1].Why.Total {
		t.Fatal("sub-hundredth advantage must survive display rounding", picks)
	}
	if picks[0].Why.Points != [4]int{3250, 500, 400, 675} || picks[0].Why.Total != 4825 {
		t.Fatal("wrong cold priors", picks)
	}
	a.Limit = b.Limit
	for _, tc := range []struct {
		cli    bool
		reason string
		want   Route
	}{{true, "direct", b}, {false, "stable", a}} {
		a.ViaCLI = tc.cli
		picks := (Ledger{}).RankFor([]Route{b, a}, "go", "fix", "balanced", now)
		if picks[0].Route != tc.want || picks[0].Why.Reason != tc.reason || picks[0].Why.Margin != 0 {
			t.Fatal("wrong tie rule", picks)
		}
	}

	// Ten debited calls and $4.9 leave exactly enough for the first route.
	var l Ledger
	billed := a
	billed.Limit = 490000
	for range 10 {
		l.Records = append(l.Records, Record{Route: billed, At: now.Unix(), State: "cancelled"})
	}
	b.Limit++
	over := rankRoute("c")
	over.Limit = ModeLimit("quality") + 1
	highCalls := agentReservation().Route
	highCalls.Key = rankRoute("d").Key
	picks = l.RankFor([]Route{a, b, b, over, highCalls, {}}, "go", "fix", "economy", now)
	if len(picks) != 1 || picks[0].Why.Eligible != 1 || picks[0].Why.OverCalls != 1 || picks[0].Why.OverCost != 1 || picks[0].Why.OverMode != 1 || picks[0].Why.Reason != "only" {
		t.Fatal("exclusions duplicated or misattributed", picks)
	}
}

func TestArenaExplainFactors(t *testing.T) {
	now := time.Now()
	a, b := rankRoute("a"), rankRoute("b")
	a.Strategy, a.Calls = "repair", 2
	b.Strategy, b.Calls = "repair", 2
	for _, axis := range []string{"delivery", "repair", "time", "cost"} {
		var l Ledger
		for range 3 {
			left, right := profileRecord(now, a, "", "fix", true), profileRecord(now, b, "", "fix", true)
			switch axis {
			case "delivery":
				left.State = "failed"
			case "repair":
				left.Calls, left.Repairs = 2, 1
			case "time":
				left.Millis = 125000
			case "cost":
				left.Cost = 90000
			}
			l.Records = append(l.Records, left, right)
		}
		for _, mode := range []string{"economy", "balanced", "quality"} {
			picks := l.RankFor([]Route{a, b}, "go", "fix", mode, now)
			if len(picks) != 2 || picks[0].Route != b || picks[0].Why.Margin <= 0 || picks[0].Why.Margin != picks[1].Why.Margin {
				t.Fatal(picks)
			}
			for _, p := range picks {
				q := p.Why
				sum := 0
				for _, v := range q.Points {
					sum += v
				}
				_, score := l.assess(p.Route, "go", "fix", mode, now)
				if q.Reason != axis || q.Confidence != "medium" || sum != q.Total || q.Total != int(math.Round(10000*score)) || p.Stats.Score != int(math.Round(100*score)) {
					t.Fatal(axis, p)
				}
			}
		}
	}
}

func TestArenaExplainRevisions(t *testing.T) {
	now := time.Now()
	parent := agentReservation()
	parent.At, parent.State, parent.Reviewed, parent.Quality, parent.Calls, parent.Tools, parent.Cost = now.Unix(), "failed", true, 61, 5, 4, 1000
	l := Ledger{Records: []Record{parent}}
	candidate := func(key string) Route {
		r := parent.Route
		r.RevisionOf, r.Key, r.Calls = parent.ID, rankRoute(key).Key, RevisionTurns+1
		return r
	}
	c, d, e := candidate("c"), candidate("d"), candidate("e")
	for i := range 14 {
		old := parent
		old.ID, old.At, old.State, old.Approved, old.Quality = rand.Text(), now.Add(-48*time.Hour).Unix(), "passed", true, 94
		old.Route.Key = c.Key
		l.Records = append(l.Records, old)
		if i < 3 {
			// D has a small but relevant history. C's strong initial performance
			// cannot drown it out. Other tasks, stale and cancelled runs don't count.
			old.Route, old.Calls, old.Tools, old.RelayFrom = d, 3, 2, parent.Route.Key
			old.Route.RevisionOf = rand.Text()
			l.Records = append(l.Records, old)
			for _, alter := range []func(*Record){
				func(r *Record) { r.TaskKind = "feature" },
				func(r *Record) { r.At = now.Add(-historyWindow).Unix() },
				func(r *Record) { r.Route.Reviewer = rankRoute("f").Key },
				func(r *Record) { r.State = "cancelled" },
			} {
				invalid := old
				alter(&invalid)
				l.Records = append(l.Records, invalid)
			}
		}
	}
	routes := []Route{c, d, e, candidate("f")}
	groups := map[string]string{c.Key: "m", d.Key: "n", e.Key: "n"}
	rank := func() []Choice { return l.RankRevisionsByMember(routes, "go", "fix", "balanced", now, groups) }
	picks := rank()
	if len(picks) != 2 || picks[0].Route != d || picks[0].Stats.Matching != 3 || picks[0].Stats.Runs != 3 || picks[0].Why.Confidence != "medium" || picks[0].Why.Eligible != 2 || picks[1].Stats.Matching != 0 || picks[1].Stats.Runs != 14 || picks[1].Why.Confidence != "low" {
		t.Fatal("incorrect transfer of evidence", picks)
	}
	slices.Reverse(routes)
	if !slices.Equal(picks, rank()) {
		t.Fatal("reordering changed offers")
	}
	if len(l.RankFor(routes, "go", "fix", "balanced", now)) > 0 {
		t.Fatal("automatic return bypass")
	}
	normal := parent.Route
	normal.Key = d.Key
	if got := l.RankFor([]Route{normal}, "go", "fix", "balanced", now); len(got) != 1 || got[0].Stats.Runs != 0 {
		t.Fatal("initial routing learned from a revision")
	}
	routes = []Route{d}
	for _, alter := range []func(*Route){
		func(r *Route) { r.RevisionOf = rand.Text() },
		func(r *Route) { r.Reviewer = rankRoute("a").Key },
		func(r *Route) { r.Key = parent.Route.Key },
		func(r *Route) { r.Limit++ },
		func(r *Route) { r.Calls++ },
	} {
		routes[0] = d
		alter(&routes[0])
		if len(rank()) > 0 {
			t.Fatal("unbound offer", routes)
		}
	}
	routes[0] = d
	l.Records = append(l.Records, Record{Route: d, At: now.Unix(), State: "cancelled"})
	if len(rank()) > 0 {
		t.Fatal("replayed reservation")
	}
}
