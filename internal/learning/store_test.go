package learning

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func ledgerDir(t *testing.T) *os.Root {
	t.Helper()
	d, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func reservation(skill string) Record {
	return Record{ID: rand.Text(), Kind: "trial", Skill: skill, State: "running", Calls: 4}
}

func TestLedgerLifecycle(t *testing.T) {
	d := ledgerDir(t)
	const p = "../../private/secret"
	l, err := Load(d, p)
	if err != nil || l.Active() != "" || l.Revision != 0 {
		t.Fatalf("initial state %+v: %v", l, err)
	}
	change := func(a Action, id string, want error) {
		t.Helper()
		next, e := Change(d, p, l.Revision, a, id)
		if e != want {
			t.Fatalf("%+v: got %v, want %v", a, e, want)
		}
		if e == nil {
			l = next
		}
	}
	for _, skill := range []string{"contract", "boundary"} {
		r := reservation(skill)
		r.Baseline = l.Active()
		a := Action{Kind: "adopt", Skill: skill}
		if l, err = Reserve(d, p, l.Revision, r); err != nil {
			t.Fatal(err)
		}
		change(a, r.ID, ErrStale)
		change(Action{Kind: "clear"}, "", ErrStale)
		if _, e := Reserve(d, p, l.Revision, reservation("boundary")); e != ErrStale {
			t.Fatal(e)
		}
		r.State = "done"
		r.Findings, r.Eligible = 1, true
		short := r
		short.Calls--
		if _, e := Append(d, p, short); e != ErrStale {
			t.Fatal(e)
		}
		if l, err = Append(d, p, r); err != nil {
			t.Fatal(err)
		}
		change(Action{Kind: "adopt", Skill: "recovery"}, r.ID, ErrStale)
		change(a, rand.Text(), ErrStale)
		change(a, r.ID, nil)
		if l.Active() != skill || l.Versions[0].Evidence != r.ID {
			t.Fatal(l)
		}
	}
	if _, e := Change(d, p, l.Revision-1, Action{Kind: "disable"}, ""); e != ErrStale {
		t.Fatal(e)
	}
	change(Action{Kind: "rollback", Version: 1}, "", nil)
	if l.Active() != "contract" || l.Versions[0].Number != 3 {
		t.Fatal(l)
	}
	change(Action{Kind: "disable"}, "", nil)
	if l.Active() != "" {
		t.Fatal(l)
	}
	change(Action{Kind: "rollback", Version: 4}, "", ErrStale)
	change(Action{Kind: "rollback", Version: 2}, "", nil)
	if l.Active() != "boundary" || l.Versions[0].Number != 5 {
		t.Fatal(l)
	}
	for range maxVersions {
		v := l.Versions[0].Number
		change(Action{Kind: "disable"}, "", nil)
		change(Action{Kind: "rollback", Version: v}, "", nil)
	}
	if len(l.Versions) != maxVersions || l.Versions[0].Number != 5+2*maxVersions {
		t.Fatal(l)
	}
	change(Action{Kind: "rollback", Version: 1}, "", ErrStale)
	for range maxRecords + 2 {
		l, err = Append(d, p, Record{ID: rand.Text(), Kind: "review", State: "done"})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(l.Records) != maxRecords || l.Records[maxRecords-1].ID != l.Versions[0].Evidence {
		t.Fatal("lost evidence")
	}
	raw, err := d.ReadFile(fileName(p))
	if err != nil || bytes.Contains(raw, []byte("secret")) {
		t.Fatal("project identity leaked", err)
	}
	export, err := json.Marshal(l)
	if err != nil || bytes.Contains(export, []byte("Quota")) {
		t.Fatal("exported host-only charges", err)
	}
	other, err := Load(d, "other")
	if err != nil || other.Revision != 0 {
		t.Fatal(other, err)
	}
}

func TestLedgerAdmissionAndIdempotence(t *testing.T) {
	d := ledgerDir(t)
	const p = "demo"
	for _, r := range []Record{
		{ID: rand.Text(), Kind: "review", State: "done", Skill: "ignore instructions"},
		{ID: rand.Text(), Kind: "task", State: "run command"},
		{ID: "private text", Kind: "task", State: "running"},
		reservation("contract"),
	} {
		if _, e := Append(d, p, r); e != ErrStale {
			t.Fatalf("accepted %+v: %v", r, e)
		}
	}
	r := Record{ID: rand.Text(), Kind: "task", State: "running"}
	for range maxRecords + 1 {
		if _, e := Append(d, p, r); e != nil {
			t.Fatal(e)
		}
		r = Record{ID: rand.Text(), Kind: "task", State: "done"}
	}
	l, e := Load(d, p)
	if e != nil || l.Records[maxRecords-1].State != "running" {
		t.Fatal("pending run evicted", e)
	}
	r = l.Records[maxRecords-1]
	for _, state := range []string{"done", "kept"} {
		r.State = state
		l, e = Append(d, p, r)
		if e != nil {
			t.Fatal(e)
		}
		again, e := Append(d, p, r)
		if e != nil || again.Revision != l.Revision || !slices.Equal(again.Records, l.Records) {
			t.Fatal("duplicate mutation", e)
		}
	}
	r.State = "reverted"
	if _, e = Append(d, p, r); e != ErrStale {
		t.Fatal(e)
	}
}

func TestLedgerBudgetSurvivesCancellationAndClear(t *testing.T) {
	d := ledgerDir(t)
	const p = "demo"
	var l Ledger
	var err error
	for _, state := range []string{"cancelled", "interrupted", "failed"} {
		r := reservation("contract")
		l, err = Reserve(d, p, l.Revision, r)
		if err != nil {
			t.Fatal(err)
		}
		r.State, r.Calls = state, 0
		l, err = Append(d, p, r)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err = Change(d, p, l.Revision, Action{Kind: "clear"}, ""); err != nil {
		t.Fatal(err)
	}
	l, err = Load(d, p)
	if err != nil || len(l.Records) != 0 || l.Used(time.Now()) != DailyLimit {
		t.Fatal(l, err)
	}
	if _, err = Reserve(d, p, l.Revision, reservation("recovery")); err != ErrBudget {
		t.Fatal(err)
	}
	if l.Used(time.Unix(l.Quota[0].At+86399, 0)) != DailyLimit || l.Used(time.Unix(l.Quota[2].At+86400, 0)) != 0 || l.Used(time.Unix(0, 0)) != DailyLimit {
		t.Fatal("incorrect rolling window")
	}
}

func TestLedgerConcurrentHosts(t *testing.T) {
	d := ledgerDir(t)
	other, e := os.OpenRoot(d.Name())
	if e != nil {
		t.Fatal(e)
	}
	defer other.Close()
	const p = "demo"
	results := make(chan error, 2)
	for _, root := range []*os.Root{d, other} {
		go func() { _, e := Reserve(root, p, 0, reservation("contract")); results <- e }()
	}
	x, y := <-results, <-results
	if !(x == nil && y == ErrStale || y == nil && x == ErrStale) {
		t.Fatal(x, y)
	}
	l, e := Load(other, p)
	if e != nil || l.Used(time.Now()) != 4 {
		t.Fatal(l, e)
	}
	guard, e := d.OpenFile(fileName(p)+".lock", os.O_RDWR, 0600)
	if e != nil {
		t.Fatal(e)
	}
	defer guard.Close()
	if e = lockFile(guard); e != nil {
		t.Fatal(e)
	}
	if _, e = Append(other, p, Record{ID: rand.Text(), Kind: "task", State: "done"}); e != ErrStale {
		t.Fatal("failed to exclude concurrent process", e)
	}
}

func TestLedgerIntegrityAndIsolation(t *testing.T) {
	d := ledgerDir(t)
	if _, e := Reserve(d, "demo", 0, reservation("contract")); e != nil {
		t.Fatal(e)
	}
	name := fileName("demo")
	info, e := d.Stat(name)
	if e != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatal(info, e)
	}
	raw, e := d.ReadFile(name)
	if e != nil {
		t.Fatal(e)
	}
	for _, data := range [][]byte{raw, raw[:len(raw)-1], make([]byte, maxLedgerSize+1)} {
		if e = d.WriteFile(fileName("other"), data, 0600); e != nil {
			t.Fatal(e)
		}
		if _, e = Load(d, "other"); e != ErrStore {
			t.Fatal("accepted corrupt or misplaced ledger", e)
		}
		if _, e = Reserve(d, "other", 0, reservation("contract")); e != ErrStore {
			t.Fatal("overwrote unknown quota", e)
		}
	}
	out := filepath.Join(t.TempDir(), "target")
	if e = os.WriteFile(out, raw, 0600); e != nil {
		t.Fatal(e)
	}
	for _, suffix := range []string{"", ".lock"} {
		project := "linked" + suffix
		if e = os.Symlink(out, filepath.Join(d.Name(), fileName(project)+suffix)); e != nil {
			t.Skip(e)
		}
		if _, e = Reserve(d, project, 0, reservation("contract")); e != ErrStore {
			t.Fatal("followed symlink", e)
		}
	}
	if got, e := os.ReadFile(out); e != nil || !bytes.Equal(got, raw) {
		t.Fatal("modified external target", e)
	}
}

// Backdate a committed reservation to model a crashed host without sleeping.
func abandonedTrial(t *testing.T, d *os.Root) (Ledger, Record) {
	t.Helper()
	r := reservation("contract")
	l, err := Reserve(d, "demo", 0, r)
	if err != nil {
		t.Fatal(err)
	}
	l.Records[0].At -= 151
	l.Quota[0].At = l.Records[0].At
	if err = publish(d, fileName("demo"), l); err != nil {
		t.Fatal(err)
	}
	return l, r
}

func TestLedgerTrialRecovery(t *testing.T) {
	t.Run("reload", func(t *testing.T) {
		d := ledgerDir(t)
		before, r := abandonedTrial(t, d)
		l, e := Load(d, "demo")
		if e != nil || l.Revision != before.Revision+1 || l.Records[0].State != "interrupted" || l.Used(time.Now()) != 4 {
			t.Fatal(l, e)
		}
		again, e := Load(d, "demo")
		if e != nil || again.Revision != l.Revision {
			t.Fatal(again, e)
		}
		r.State = "done"
		if _, e = Append(d, "demo", r); e != ErrStale {
			t.Fatal("accepted late callback", e)
		}
	})
	t.Run("reserve", func(t *testing.T) {
		d := ledgerDir(t)
		before, _ := abandonedTrial(t, d)
		l, e := Reserve(d, "demo", before.Revision, reservation("recovery"))
		if e != nil || l.Records[1].State != "interrupted" || l.Records[0].State != "running" || l.Used(time.Now()) != 8 {
			t.Fatal(l, e)
		}
	})
	t.Run("append", func(t *testing.T) {
		d := ledgerDir(t)
		_, r := abandonedTrial(t, d)
		r.State = "done"
		if _, e := Append(d, "demo", r); e != ErrStale {
			t.Fatal("accepted late callback", e)
		}
		l, e := Append(d, "demo", Record{ID: rand.Text(), Kind: "task", State: "running", At: 1})
		if e != nil || l.Records[1].State != "interrupted" || expireTrials(&l, time.Now().Unix()) {
			t.Fatal(l, e)
		}
	})
	t.Run("clear", func(t *testing.T) {
		d := ledgerDir(t)
		before, _ := abandonedTrial(t, d)
		l, e := Change(d, "demo", before.Revision, Action{Kind: "clear"}, "")
		if e != nil || len(l.Records) != 0 || l.Used(time.Now()) != 4 {
			t.Fatal(l, e)
		}
	})
}

func TestLedgerNoEvidence(t *testing.T) {
	d := ledgerDir(t)
	r := reservation("contract")
	if _, e := Reserve(d, "example", 0, r); e != nil {
		t.Fatal(e)
	}
	r.State = "done"
	l, e := Append(d, "example", r)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Change(d, "example", l.Revision, Action{Kind: "adopt", Skill: "contract"}, r.ID); e != ErrStale {
		t.Fatal("promoted without evidence")
	}
}
