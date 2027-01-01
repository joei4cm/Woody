package arena

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"woody/internal/learning"
)

func journalRoot(t *testing.T) *os.Root {
	t.Helper()
	root, e := os.OpenRoot(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

func startRecord() Record {
	return Record{ID: rand.Text(), Family: "go", State: "running", Route: rankRoute("a")}
}

func TestArenaJournalLifecycle(t *testing.T) {
	d := journalRoot(t)
	const project = "../../private/worktree"
	l, e := Load(d, project)
	if e != nil || l.Revision != 0 {
		t.Fatal(l, e)
	}
	r := startRecord()
	r.Route.Strategy, r.Route.Calls = "repair", 2
	l, e = Reserve(d, project, l.Revision, r)
	if e != nil || l.Revision != 1 {
		t.Fatal(l, e)
	}
	reserved := l.Records[0]
	if now := time.Now().Unix(); reserved.At <= 0 || reserved.At > now {
		t.Fatal("untrusted reservation time")
	}
	if _, e = Reserve(d, project, l.Revision, startRecord()); e != ErrStale {
		t.Fatal("overlap", e)
	}
	r.Calls, r.Repairs, r.State, r.Millis = 2, 1, "passed", 1000
	for _, change := range []func(*Record){
		func(r *Record) { r.Route.Key = strings.Repeat("b", 64) },
		func(r *Record) { r.ID = rand.Text() },
		func(r *Record) { r.Family = "node" },
		func(r *Record) { r.Cost = r.Route.Limit + 1 },
		func(r *Record) { r.Calls = 3 },
		func(r *Record) { r.Repairs = 0 },
		func(r *Record) { r.State = "run shell" },
	} {
		forged := r
		change(&forged)
		if _, e = Finish(d, project, forged); e != ErrStale {
			t.Fatal("changed reservation", forged, e)
		}
	}
	r.At = 1
	l, e = Finish(d, project, r)
	if e != nil || l.Revision != 2 || l.Records[0].At != reserved.At || l.Records[0].Cost != r.Route.Limit || !l.Records[0].Estimated {
		t.Fatal(l, e)
	}
	if _, e = Finish(d, project, r); e != ErrStale {
		t.Fatal("replayed completion")
	}
	if _, e = Reserve(d, project, 1, startRecord()); e != ErrStale {
		t.Fatal("stale revision")
	}
	if _, e = Reserve(d, project, l.Revision, reserved); e != ErrStale {
		t.Fatal("reused ID")
	}
	if l, e = Load(d, "other"); e != nil || l.Revision != 0 {
		t.Fatal("project mix", l, e)
	}
	if l, e = Load(d, project); e != nil || l.Revision != 2 || l.Records[0].State != "passed" {
		t.Fatal(l, e)
	}
	if s := l.samples(r.Route, "go", time.Now()); s.Passed != 1 || s.Runs != 1 || s.Repairs != 1 || !s.Estimated || s.Cost != r.Route.Limit {
		t.Fatal(s)
	}
}

func TestArenaJournalRollingLimits(t *testing.T) {
	for _, tc := range []struct{ limit, count int }{{100_000, DailyCalls}, {1_000_000, 5}} {
		d := journalRoot(t)
		var l Ledger
		var err error
		for i := range tc.count {
			r := startRecord()
			r.Route.Limit = tc.limit
			if _, err = Reserve(d, "project", l.Revision, r); err != nil {
				t.Fatal(err)
			}
			r.State = []string{"invalid", "cancelled", "failed", "passed"}[i%4]
			r.Calls, r.Cost = 1, 1
			if l, err = Finish(d, "project", r); err != nil {
				t.Fatal(err)
			}
		}
		reloaded, err := Load(d, "project")
		if err != nil {
			t.Fatal(err)
		}
		if calls, cost := reloaded.Used(time.Now()); calls != tc.count || cost != tc.limit*tc.count {
			t.Fatal("debit changed", calls, cost)
		}
		if _, err = Reserve(d, "project", reloaded.Revision, startRecord()); err != ErrBudget {
			t.Fatal("overdraft", err)
		}
	}
}

// Modify checksummed times without replacing process clocks or sleeping.
func editFile(t *testing.T, d *os.Root, fn func(*Ledger)) {
	t.Helper()
	e := learning.WithJournal(d, "p", func(data []byte) ([]byte, error) {
		var f fileLedger
		if err := json.Unmarshal(data, &f); err != nil {
			return nil, err
		}
		fn(&f.Ledger)
		return json.Marshal(f)
	})
	if e != nil {
		t.Fatal(e)
	}
}

func TestArenaJournalCrashAndExpiry(t *testing.T) {
	d := journalRoot(t)
	r := startRecord()
	l, e := Reserve(d, "p", 0, r)
	if e != nil {
		t.Fatal(e)
	}
	editFile(t, d, func(l *Ledger) { l.Records[0].At -= leaseSeconds })
	r.State, r.Calls = "passed", 1
	if _, e = Finish(d, "p", r); e != ErrStale {
		t.Fatal("revived stale attempt")
	}
	next, e := Load(d, "p")
	if e != nil || next.Revision != l.Revision+1 || next.Records[0].State != "interrupted" {
		t.Fatal(next, e)
	}
	if _, cost := next.Used(time.Now()); cost != r.Route.Limit {
		t.Fatal("interruption erased charge")
	}
	again, e := Load(d, "p")
	if e != nil || again.Revision != next.Revision {
		t.Fatal("repeated recovery")
	}
	other := startRecord()
	if _, e = Reserve(d, "p", next.Revision, other); e != nil {
		t.Fatal(e)
	}
	if _, e = Finish(d, "p", r); e != ErrStale {
		t.Fatal("late completion")
	}
	editFile(t, d, func(l *Ledger) {
		l.Revision = maxHistory
		l.Records = nil
		for i := range maxHistory {
			r := startRecord()
			r.At = time.Now().Add(-time.Duration(i+1) * 3 * time.Hour).Unix()
			r.State = "invalid"
			l.Records = append(l.Records, r)
		}
	})
	l, e = Reserve(d, "p", maxHistory, startRecord())
	if e != nil || len(l.Records) != maxHistory {
		t.Fatal(len(l.Records), e)
	}
	if calls, _ := l.Used(time.Now()); calls != 8 {
		t.Fatal(calls)
	}
}

func TestArenaJournalConcurrent(t *testing.T) {
	d := journalRoot(t)
	other, e := os.OpenRoot(d.Name())
	if e != nil {
		t.Fatal(e)
	}
	defer other.Close()
	errs := make(chan error, 8)
	for i := range cap(errs) {
		go func() {
			_, err := Reserve([]*os.Root{d, other}[i%2], "p", 0, startRecord())
			errs <- err
		}()
	}
	granted := 0
	for range cap(errs) {
		if e := <-errs; e == nil {
			granted++
		} else if e != ErrStale {
			t.Fatal(e)
		}
	}
	if granted != 1 {
		t.Fatal(granted)
	}
	l, e := Load(d, "p")
	if e != nil || l.Revision != 1 || len(l.Records) != 1 {
		t.Fatal(l, e)
	}
}

func TestArenaJournalIntegrity(t *testing.T) {
	d := journalRoot(t)
	for _, alter := range []func(*Record){
		func(r *Record) { r.Route.Key = "secret-token" },
		func(r *Record) { r.Family = "/private/repo" },
		func(r *Record) { r.ID = "user instructions" },
		func(r *Record) { r.Route.Strategy = "rm" },
		func(r *Record) { r.Route.Limit = 0 },
	} {
		r := startRecord()
		alter(&r)
		if _, e := Reserve(d, "p", 0, r); e != ErrStale {
			t.Fatal(e)
		}
	}
	const project = "project/at/private/path"
	if _, e := Reserve(d, project, 0, startRecord()); e != nil {
		t.Fatal(e)
	}
	files, e := filepath.Glob(filepath.Join(d.Name(), "*.journal"))
	if e != nil || len(files) != 1 {
		t.Fatal(files, e)
	}
	raw, e := os.ReadFile(files[0])
	if e != nil || bytes.Contains(raw, []byte(project)) {
		t.Fatal("project path persisted", e)
	}
	info, e := os.Stat(files[0])
	if e != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatal("permissions", e)
	}
	if e = learning.WithJournal(d, "copied", func([]byte) ([]byte, error) { return bytes.SplitN(raw, []byte{'\n'}, 2)[0], nil }); e != nil {
		t.Fatal(e)
	}
	if _, e = Load(d, "copied"); e != ErrStore {
		t.Fatal("accepted copied journal", e)
	}
	if e = os.WriteFile(files[0], raw[:len(raw)-1], 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = Load(d, project); e != ErrStore {
		t.Fatal("corrupt journal", e)
	}
	if _, e = Reserve(d, project, 0, startRecord()); e != ErrStore {
		t.Fatal("reset corrupt budget", e)
	}
}

func agentReservation() Record {
	r := startRecord()
	r.TaskKind, r.Harness = "fix", "codex"
	r.Route.ViaCLI = true
	r.Route.Strategy, r.Route.Calls = "autonomous", AgentTurns+1
	r.Route.Reviewer = rankRoute("b").Key
	return r
}

func TestArenaAutonomousReservation(t *testing.T) {
	d := journalRoot(t)
	r := agentReservation()
	for _, alter := range []func(*Record){
		func(x *Record) { x.Route.Calls-- },
		func(x *Record) { x.Route.Calls++ },
		func(x *Record) { x.Route.Reviewer = "" },
		func(x *Record) { x.Route.Reviewer = x.Route.Key },
		func(x *Record) { x.Route.Reviewer = "untrusted name" },
		func(x *Record) { x.Route.ViaCLI = false },
		func(x *Record) { x.Harness = "" },
		func(x *Record) { x.TaskKind = "" },
		func(x *Record) { x.Tools = 1 },
		func(x *Record) { x.Reviewed = true },
		func(x *Record) { x.Route.Strategy, x.Route.Calls = "repair", 2 },
	} {
		invalid := r
		alter(&invalid)
		if _, e := Reserve(d, "p", 0, invalid); e != ErrStale {
			t.Fatalf("accepted invalid reservation %+v: %v", invalid, e)
		}
	}
	if _, e := Reserve(d, "p", 0, r); e != nil {
		t.Fatal(e)
	}
	r.State, r.Calls, r.Tools, r.Cost = "passed", 3, 2, 1000
	r.Reviewed, r.Approved, r.Quality = true, true, MinQuality
	for _, alter := range []func(*Record){
		func(x *Record) { x.Route.Reviewer = rankRoute("e").Key },
		func(x *Record) { x.Approved = false },
		func(x *Record) { x.Reviewed = false },
		func(x *Record) { x.State = "failed" },
		func(x *Record) { x.Quality = MinQuality - 1 },
		func(x *Record) { x.Quality = 101 },
		func(x *Record) { x.Calls = 1 },
		func(x *Record) { x.Tools = 0 },
		func(x *Record) { x.Tools = 3 },
		func(x *Record) { x.Repairs = 2 },
	} {
		invalid := r
		alter(&invalid)
		if _, e := Finish(d, "p", invalid); e != ErrStale {
			t.Fatalf("accepted invalid settlement %+v: %v", invalid, e)
		}
	}
	l, e := Finish(d, "p", r)
	if e != nil {
		t.Fatal(e)
	}
	// Attempting to relabel the active reviewer as a CLI must not silently
	// change either set of route statistics or consume a new reservation.
	other := startRecord()
	other.TaskKind, other.Harness, other.Route.ViaCLI, other.Route.Key = "fix", "opencode", true, r.Route.Reviewer
	if _, e = Reserve(d, "p", l.Revision, other); e != ErrStale {
		t.Fatal(e)
	}

	other = agentReservation()
	other.Route.Key, other.Route.ViaCLI, other.Harness = rankRoute("d").Key, false, ""
	if _, e = Reserve(d, "p", l.Revision, other); e != nil {
		t.Fatal(e)
	}
	other.Calls, other.Tools, other.Reviewed, other.Quality, other.State = AgentTurns+1, AgentTurns, true, 92, "failed"
	if _, e = Finish(d, "p", other); e != nil {
		t.Fatal(e)
	}
	l, e = Load(d, "p")
	if e != nil || len(l.Records) != 2 || !l.Records[1].Approved || l.Records[1].Quality != MinQuality || !l.Records[0].Reviewed || l.Records[0].Approved || !l.Records[0].Estimated {
		t.Fatal(l, e)
	}
	if calls, cost := l.Used(time.Now()); calls != 2*(AgentTurns+1) || cost != r.Route.Limit+other.Route.Limit {
		t.Fatal("early success refunded reserved turns", calls, cost)
	}
	if _, e = Reserve(d, "p", l.Revision, startRecord()); e != ErrBudget {
		t.Fatal(e)
	}
	editFile(t, d, func(l *Ledger) { l.Records[1].Quality = 0 })
	if _, e = Load(d, "p"); e != ErrStore {
		t.Fatal("persisted passing result without positive review", e)
	}
}

func TestArenaAutonomousInterruptedOrPartial(t *testing.T) {
	for _, state := range []string{"cancelled", "invalid", "interrupted", "failed"} {
		t.Run(state, func(t *testing.T) {
			d, r := journalRoot(t), agentReservation()
			if _, e := Reserve(d, "p", 0, r); e != nil {
				t.Fatal(e)
			}
			if state == "interrupted" {
				editFile(t, d, func(l *Ledger) { l.Records[0].At -= leaseSeconds })
			} else {
				r.State, r.Calls, r.Tools, r.Repairs = state, AgentTurns, AgentTurns, 2
				if state == "invalid" {
					r.Calls++ // charged reviewer returned an invalid response
				}
				if _, e := Finish(d, "p", r); e != nil {
					t.Fatal(e)
				}
			}
			l, e := Load(d, "p")
			if e != nil || l.Records[0].State != state {
				t.Fatal(e, l)
			}
			if calls, cost := l.Used(time.Now()); calls != AgentTurns+1 || cost != r.Route.Limit {
				t.Fatal(calls, cost)
			}
			s := l.samples(r.Route, "go", time.Now())
			if s.Reviewed != 0 || s.Passed != 0 || s.Quality != 0 || (s.Runs == 1) != (state == "failed") {
				t.Fatal("bad partial evidence", s)
			}
		})
	}
}

func TestArenaLegacyActionWire(t *testing.T) {
	// Older hosts reject unknown fields in paired writes. A client talking
	// to a host that never advertised autonomy must send the old schema.
	body, e := json.Marshal(Action{Kind: "preview", Token: "id", Mode: "quality"})
	if e != nil || bytes.Contains(body, []byte("Reviewer")) || bytes.Contains(body, []byte("AllowAutonomous")) {
		t.Fatal(string(body), e)
	}
	request := Action{Kind: "preview", Strategy: "autonomous", Reviewer: rankRoute("c").Key, AllowAutonomous: true}
	body, e = json.Marshal(request)
	var decoded Action
	if e != nil || json.Unmarshal(body, &decoded) != nil || !decoded.AllowAutonomous || decoded.Reviewer != request.Reviewer {
		t.Fatal(string(body), e)
	}
}

func TestArenaReturnReservation(t *testing.T) {
	d := journalRoot(t)
	first := agentReservation()
	if _, err := Reserve(d, "p", 0, first); err != nil {
		t.Fatal(err)
	}
	first.State, first.Calls, first.Tools, first.Cost = "failed", 4, 3, 700
	first.Reviewed, first.Quality = true, 68
	l, err := Finish(d, "p", first)
	if err != nil {
		t.Fatal(err)
	}
	next := agentReservation()
	next.Route.RevisionOf = first.ID
	next.Route.Calls = RevisionTurns + 1
	next.Route.Limit /= 2
	if _, ok := l.Choose([]Route{next.Route}, "go", "balanced", time.Now()); ok {
		t.Fatal("automatic revision")
	}
	for _, alter := range []func(*Record){
		func(r *Record) { r.Route.RevisionOf = rand.Text() },
		func(r *Record) { r.Route.Calls++ },
		func(r *Record) { r.Route.Reviewer = rankRoute("e").Key },
		func(r *Record) { r.Route.Key = rankRoute("e").Key },
		func(r *Record) { r.Route.Limit = first.Route.Limit + 1 },
		func(r *Record) { r.TaskKind = "feature" },
		func(r *Record) { r.Family = "node" },
		func(r *Record) { r.Harness = "claude" },
	} {
		bad := next
		alter(&bad)
		if _, e := Reserve(d, "p", l.Revision, bad); e != ErrStale {
			t.Fatal("accepted mismatched follow-up", bad, e)
		}
	}
	if _, e := Reserve(d, "p", l.Revision, next); e != nil {
		t.Fatal(e)
	}
	next.State = "cancelled"
	l, err = Finish(d, "p", next)
	if err != nil {
		t.Fatal(err)
	}
	if calls, cost := l.Used(time.Now()); calls != 9 || cost != 150000 {
		t.Fatal(calls, cost)
	}
	next.ID, next.State = rand.Text(), "running"
	if _, e := Reserve(d, "p", l.Revision, next); e != ErrStale {
		t.Fatal("replayed cancelled revision", e)
	}
}

func TestArenaRelayJournal(t *testing.T) {
	d := journalRoot(t)
	first := agentReservation()
	if _, err := Reserve(d, "p", 0, first); err != nil {
		t.Fatal(err)
	}
	first.Calls, first.Tools, first.Cost, first.State = 6, 5, 1000, "failed"
	first.Reviewed, first.Quality = true, 80
	l, err := Finish(d, "p", first)
	if err != nil {
		t.Fatal(err)
	}
	offer := agentReservation()
	offer.Route.RevisionOf = first.ID
	offer.Route.Calls = RevisionTurns + 1
	offer.Route.Limit /= 2
	offer.RelayFrom = first.Route.Key
	offer.Route.Key = rankRoute("c").Key
	offer.Harness = "opencode"
	for _, mutate := range []func(*Record){
		func(r *Record) { r.RelayFrom = "" },
		func(r *Record) { r.RelayFrom = rankRoute("d").Key },
		func(r *Record) { r.Route.Key = first.Route.Key },
		func(r *Record) { r.Route.Key = first.Route.Reviewer },
		func(r *Record) { r.Route.Reviewer = rankRoute("d").Key },
		func(r *Record) { r.Route.Limit = first.Route.Limit + 1 },
		func(r *Record) { r.Route.RevisionOf = ""; r.Route.Calls = AgentTurns + 1 },
	} {
		bad := offer
		mutate(&bad)
		if _, e := Reserve(d, "p", l.Revision, bad); e != ErrStale {
			t.Fatal("accepted altered offer", bad, e)
		}
	}
	if _, e := Reserve(d, "p", l.Revision, offer); e != nil {
		t.Fatal(e)
	}
	offer.State, offer.Calls, offer.Cost, offer.Tools = "passed", 3, 800, 2
	offer.Reviewed, offer.Approved, offer.Quality = true, true, 86
	bad := offer
	bad.RelayFrom = rankRoute("e").Key
	if _, e := Finish(d, "p", bad); e != ErrStale {
		t.Fatal("changed original executor", e)
	}
	if _, e := Finish(d, "p", offer); e != nil {
		t.Fatal(e)
	}
	l, err = Load(d, "p")
	if err != nil {
		t.Fatal(err)
	}
	if n, wins := l.RevisionOutcomes(offer.Route, "go", "fix", time.Now()); n != 1 || wins != 1 {
		t.Fatal(n, wins)
	}
	if n, _ := l.RevisionOutcomes(offer.Route, "go", "feature", time.Now()); n != 0 {
		t.Fatal("unrelated evidence")
	}
	if _, ok := l.Choose([]Route{offer.Route}, "go", "balanced", time.Now()); ok {
		t.Fatal("unauthorized relay")
	}
	next := agentReservation()
	next.Route.RevisionOf, next.Route.Calls = first.ID, RevisionTurns+1
	if _, e := Reserve(d, "p", l.Revision, next); e != ErrStale {
		t.Fatal("original agent repeated a relay", e)
	}
	l.Records[0].RelayFrom = ""
	if l.valid() {
		t.Fatal("tampered journal")
	}
}
