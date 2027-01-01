package arena

import (
	"crypto/rand"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestArenaTaskKinds(t *testing.T) {
	for goal, want := range map[string]string{
		"fix parsing and add a regression test": "fix", "Please ADD support for bulk updates": "feature",
		"refactor this class and fix a typo": "refactor", "Repair Add": "fix",
		"prefix, address, debug_mode, support_plan": "general", "": "general",
		"请修复乱码并添加测试": "fix", "支援匯出": "feature", "UIを最適化する": "refactor",
		"CSS 버그 수정": "fix", "Añadir un filtro": "feature", "Corriger la recherche": "fix",
		"Refactoring der Datenbank": "refactor", "Исправить логику": "fix", "Thêm endpoint": "feature",
	} {
		if got := Classify(goal); got != want {
			t.Errorf("%q: got %s want %s", goal, got, want)
		}
	}
}

func TestArenaJournalTags(t *testing.T) {
	d := journalRoot(t)
	for _, bad := range []struct{ h, k string }{{"sh -c", "fix"}, {"claude", ""}, {"codex", "arbitrary goal"}, {"", "bug fix"}} {
		badRecord := startRecord()
		badRecord.Harness, badRecord.TaskKind = bad.h, bad.k
		if _, err := Reserve(d, "p", 0, badRecord); err != ErrStale {
			t.Fatalf("reserved %+v: %v", bad, err)
		}
	}
	var ledger Ledger
	for i, h := range []string{"", "codex", "claude", "opencode"} {
		r := startRecord()
		r.Route = rankRoute(string("abcd"[i]))
		r.Harness = h
		if h != "" {
			r.TaskKind = "fix"
		}
		var err error
		ledger, err = Reserve(d, "p", ledger.Revision, r)
		if err != nil {
			t.Fatal(err)
		}
		r.State, r.Calls, r.Cost = "passed", 1, 300
		altered := r
		altered.TaskKind = "feature"
		if _, err = Finish(d, "p", altered); err != ErrStale {
			t.Fatal("modified reserved intent", err)
		}
		altered = r
		altered.Harness = "codex"
		if h == "codex" {
			altered.Harness = "claude"
		}
		if _, err = Finish(d, "p", altered); err != ErrStale {
			t.Fatal("modified reserved engine", err)
		}
		ledger, err = Finish(d, "p", r)
		if err != nil {
			t.Fatal(err)
		}
	}
	actual, err := Load(d, "p")
	if err != nil || !reflect.DeepEqual(actual, ledger) {
		t.Fatal("failed round trip", err)
	}
	if calls, cost := actual.Used(time.Now()); calls != 4 || cost != 400_000 {
		t.Fatal("quotas no longer shared", calls, cost)
	}
	forged := startRecord()
	forged.Harness, forged.TaskKind = "opencode", "fix"
	if _, err = Reserve(d, "p", actual.Revision, forged); err != ErrStale {
		t.Fatal("relabelled API route as CLI", err)
	}
}

// Records are newest first, as in the checksummed file.
func profileRecord(now time.Time, route Route, engine, kind string, pass bool) Record {
	state := "failed"
	if pass {
		state = "passed"
	}
	return Record{ID: rand.Text(), At: now.Add(-48 * time.Hour).Unix(), Family: "go", Harness: engine, TaskKind: kind, State: state, Route: route, Calls: 1, Millis: 5500, Cost: 3000}
}

func TestArenaAdaptiveRouting(t *testing.T) {
	now := time.Now()
	a, b := rankRoute("a"), rankRoute("b")
	ledger := Ledger{}
	for range 2 {
		ledger.Records = append(ledger.Records, profileRecord(now, a, "", "fix", true), profileRecord(now, b, "claude", "fix", false))
	}
	for range 20 {
		ledger.Records = append(ledger.Records, profileRecord(now, a, "", "feature", false), profileRecord(now, b, "claude", "feature", true))
	}
	routes := []Route{a, b}
	for _, mode := range []string{"balanced", "economy", "quality"} {
		for kind, want := range map[string]Route{"fix": a, "feature": b, "refactor": b} {
			choices := ledger.RankFor(routes, "go", kind, mode, now)
			if len(choices) != 2 || choices[0].Route != want || choices[0].Stats.Runs != 22 || choices[0].Stats.Matching != map[string]int{"fix": 2, "feature": 20, "refactor": 0}[kind] {
				t.Fatalf("bad %s %s projection: %+v", kind, mode, choices)
			}
		}
	}
	for _, bad := range []string{"", "override", "/private/path"} {
		if picks := ledger.RankFor(routes, "go", bad, "quality", now); len(picks) > 0 {
			t.Fatal("unknown class", picks)
		}
	}
	old := Ledger{Records: []Record{profileRecord(now, b, "", "", true)}}
	before := slices.Clone(old.Records)
	ranked := old.RankFor(routes, "go", "fix", "quality", now)
	if ranked[0].Route != b || ranked[0].Stats.Matching != 0 || ranked[0].Stats.Score >= 67 || !slices.Equal(before, old.Records) {
		t.Fatal("legacy ranking", ranked)
	}
	a.Limit = ModeLimit("economy") + 1
	if picks := ledger.RankFor([]Route{a, b}, "go", "fix", "economy", now); len(picks) != 1 || picks[0].Route != b {
		t.Fatal("budget bypassed", picks)
	}
	for range DailyCalls {
		ledger.Records = append(ledger.Records, Record{At: now.Unix(), State: "cancelled", Route: b})
	}
	if picks := ledger.RankFor(routes, "go", "fix", "quality", now); len(picks) > 0 {
		t.Fatal("debit bypassed", picks)
	}
}

func TestArenaProfiles(t *testing.T) {
	now := time.Now()
	a, b := rankRoute("a"), rankRoute("b")
	repair := a
	repair.Strategy, repair.Calls, repair.Limit = "repair", 2, 2*a.Limit
	members := []Candidate{{a.Key, "first"}, {b.Key, "second"}}
	ledger := Ledger{}
	for i := range 10 {
		r := profileRecord(now, a, "opencode", "fix", i != 0 && i != 2)
		r.Estimated = i == 3
		ledger.Records = append(ledger.Records, r)
	}
	for range 3 {
		r := profileRecord(now, repair, "opencode", "feature", true)
		r.Calls, r.Repairs = 2, 1
		ledger.Records = append(ledger.Records, r)
	}
	for range 3 {
		ledger.Records = append(ledger.Records, profileRecord(now, b, "codex", "fix", false))
	}
	ledger.Records = append(ledger.Records, profileRecord(now, rankRoute("c"), "", "fix", true))
	for _, exclude := range []func(*Record){
		func(r *Record) { r.At = now.Add(-historyWindow).Unix() },
		func(r *Record) { r.At = now.Add(time.Hour).Unix() },
		func(r *Record) { r.State = "cancelled" },
		func(r *Record) { r.State = "invalid" },
		func(r *Record) { r.State = "interrupted" },
		func(r *Record) { r.State = "running" },
		func(r *Record) { r.Family = "python" },
	} {
		item := profileRecord(now, a, "opencode", "fix", true)
		exclude(&item)
		ledger.Records = append(ledger.Records, item)
	}
	before := slices.Clone(ledger.Records)
	rows := ledger.Profiles(members, "go", "fix", now)
	if len(rows) != 3 || rows[0].Name != "first" || rows[0].Strategy != "direct" || rows[0].Harness != "opencode" || rows[0].Confidence != "high" || rows[0].Strongest != "fix" || rows[0].Matching != 10 {
		t.Fatal("bad leader", rows)
	}
	if !slices.Equal(rows[0].Recent, []bool{true, true, true, true, true, false, true, false}) {
		t.Fatal("chronology", rows[0].Recent)
	}
	s := rows[0].Stats
	if s.Runs != 10 || s.Passed != 8 || s.Millis != 55000 || s.Cost != 30000 || !s.Estimated || s.Matching != 10 {
		t.Fatal("raw totals", s)
	}
	if rows[1].Strategy != "repair" || rows[1].Strongest != "feature" || rows[1].Confidence != "low" || rows[1].Stats.Repairs != 3 || rows[1].Matching != 0 {
		t.Fatal("repair history", rows)
	}
	if rows[2].Key != b.Key || rows[2].Confidence != "medium" || rows[2].Strongest != "" {
		t.Fatal("bad failure profile", rows)
	}
	slices.Reverse(members)
	if !reflect.DeepEqual(rows, ledger.Profiles(members, "go", "fix", now)) || !slices.Equal(before, ledger.Records) {
		t.Fatal("unstable projection")
	}
	if other := ledger.Profiles(nil, "go", "fix", now); len(other) != 0 {
		t.Fatal("inactive profile leaked", other)
	}
}

func TestArenaSpecialtyRequiresEvidence(t *testing.T) {
	a, now := rankRoute("a"), time.Now()
	ledger := Ledger{}
	for i, kind := range []string{"fix", "fix", "feature", "feature"} {
		ledger.Records = append(ledger.Records, profileRecord(now, a, "claude", kind, true))
		got := ledger.Profiles([]Candidate{{a.Key, "current"}}, "go", "feature", now)
		want := []string{"", "fix", "fix", ""}[i]
		if len(got) != 1 || got[0].Strongest != want {
			t.Fatalf("step %d: %+v", i, got)
		}
	}
}

func TestArenaReviewerCohorts(t *testing.T) {
	now := time.Now()
	a := agentReservation()
	a.State, a.At, a.Tools, a.Calls, a.Cost, a.Millis = "passed", now.Add(-48*time.Hour).Unix(), 3, 4, 33000, 15000
	a.Reviewed, a.Approved, a.Quality = true, true, MinQuality
	b := a
	b.Route.Reviewer = rankRoute("c").Key
	b.Quality = 100
	members := []Candidate{{a.Route.Key, "worker"}, {a.Route.Reviewer, "one"}, {b.Route.Reviewer, "two"}}
	l := Ledger{}
	for range 4 {
		l.Records = append(l.Records, a, b)
	}
	for _, mode := range []string{"economy", "balanced", "quality"} {
		picks := l.RankFor([]Route{a.Route, b.Route}, "go", "fix", mode, now)
		if len(picks) != 1 || picks[0].Route != b.Route || picks[0].Stats.Matching != 4 {
			t.Fatal("quality did not break the tie or duplicate worker shortlisted", picks)
		}
	}
	rows := l.Profiles(members, "go", "fix", now)
	if len(rows) != 2 || rows[0].Reviewer != b.Route.Reviewer || rows[0].Stats.Score <= rows[1].Stats.Score {
		t.Fatal(rows)
	}
	rows = l.Profiles(members[:2], "go", "fix", now)
	if len(rows) != 1 || rows[0].Reviewer != a.Route.Reviewer {
		t.Fatal("inactive reviewer leaked", rows)
	}
	failed := b
	failed.Approved, failed.Quality, failed.State = false, 0, "failed"
	exhausted := failed
	exhausted.Reviewed = false
	l.Records = append([]Record{failed, exhausted}, l.Records...)
	picks := l.RankFor([]Route{b.Route, a.Route}, "go", "fix", "quality", now)
	if len(picks) != 1 || picks[0].Route != a.Route {
		t.Fatal(picks)
	}
	rows = l.Profiles(members, "go", "fix", now)
	s := rows[1].Stats
	if s.Runs != 6 || s.Tools != 18 || s.Reviewed != 5 || s.Quality != 400 || s.Approved != 4 || s.Passed != 4 || s.Repairs != 0 {
		t.Fatal("reviewer metrics conflated with all trials", s)
	}
	if !slices.Equal(rows[1].Recent, []bool{true, true, true, true, false, false}) {
		t.Fatal(rows[1])
	}
	// Direct history is separate, and cannot make an unreviewed autonomous
	// run eligible for delivery.
	direct := rankRoute("a")
	direct.ViaCLI = true
	forged := a
	forged.Reviewed = false
	if s := (Ledger{Records: []Record{forged}}).samples(a.Route, "go", now); s.Runs != 0 {
		t.Fatal(s)
	}
	if s := l.samples(direct, "go", now); s.Runs != 0 {
		t.Fatal(s)
	}
	direct.Limit = 100
	if picks := l.RankFor([]Route{direct, a.Route}, "go", "fix", "quality", now); len(picks) != 2 || picks[0].Route != a.Route {
		t.Fatal("successful agent could not win auto selection", picks)
	}
}
