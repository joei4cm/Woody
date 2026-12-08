package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"woody/internal/baseline"
	"woody/internal/fakeagent"
)

func TestHappyKeepAndRevert(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	repo := prepare(t)
	notes := read(t, repo, "LOCAL_NOTES.txt")

	kept := drive(t, repo, "add Sub", true)
	if kept.state != StateKept {
		t.Fatalf("state %s, want kept", kept.state)
	}
	assertOrder(t, kept.events, "repo.opened", "task.started", "task.plan_ready", "task.step_updated", "task.diff_ready", "test.finished", "changes.kept")
	if !strings.Contains(read(t, repo, "add.go"), "func Sub(a, b int) int { return a - b }") {
		t.Fatalf("Sub was not kept in add.go")
	}
	if !strings.Contains(read(t, repo, "add_test.go"), "func TestSub") {
		t.Fatalf("TestSub was not kept")
	}
	if read(t, repo, "LOCAL_NOTES.txt") != notes {
		t.Fatalf("LOCAL_NOTES.txt changed")
	}
	assertNo(t, kept.events, "task.failed")

	reverted := drive(t, repo, "add Sub again", false)
	if reverted.state != StateReverted {
		t.Fatalf("state %s, want reverted", reverted.state)
	}
	eq, report := baseline.BaselineEqual(repo, reverted.base)
	if !eq {
		t.Fatalf("baseline not restored:\n%s", report)
	}
	if read(t, repo, "LOCAL_NOTES.txt") != notes {
		t.Fatalf("LOCAL_NOTES.txt changed on revert")
	}
}

func TestPreDirtySurvivesRevert(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	repo := prepare(t)
	os.WriteFile(filepath.Join(repo, "add.go"), []byte("package tiny\n\nfunc Add(a, b int) int { return a + b }\n// user was here\n"), 0o644)
	before := read(t, repo, "add.go")

	out := drive(t, repo, "add Sub", false)
	if out.state != StateReverted {
		t.Fatalf("state %s", out.state)
	}
	if got := read(t, repo, "add.go"); got != before {
		t.Fatalf("pre-existing edit was not preserved:\n%s", got)
	}
	eq, report := baseline.BaselineEqual(repo, out.base)
	if !eq {
		t.Fatalf("baseline not restored:\n%s", report)
	}
}

func TestFailTestStaysInReview(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "fail_test")
	repo := prepare(t)
	notes := read(t, repo, "LOCAL_NOTES.txt")
	s := New(fakeagent.New())
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("break Add"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	state, _ := s.State()
	if state != StateReviewing {
		t.Fatalf("state %s, want reviewing", state)
	}
	review := s.Review()
	if review == nil || review.ExitCode == 0 || review.TestStatus != TestFailed {
		t.Fatalf("review = %+v", review)
	}
	assertNo(t, s.Events(), "task.failed")
	finished := find(t, s.Events(), "test.finished")
	if finished.Data["exit_code"].(int) == 0 {
		t.Fatalf("exit_code 0")
	}
	if !strings.Contains(read(t, repo, "add.go"), "a + b + 1") {
		t.Fatalf("the failing edit was not left in place")
	}
	if err := s.Keep(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, repo, "add.go"), "a + b + 1") {
		t.Fatalf("keep dropped the edit")
	}
	if read(t, repo, "LOCAL_NOTES.txt") != notes {
		t.Fatalf("LOCAL_NOTES.txt changed")
	}

	again := New(fakeagent.New())
	if _, err := again.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	base := again.Baseline()
	// The fixture is already broken, so put the original Add back before
	// the second task; the agent looks for the original line.
	original, err := os.ReadFile(filepath.Join("..", "..", "testdata", "tiny", "add.go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "add.go"), original, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := again.DraftTask("break Add once more"); err != nil {
		t.Fatal(err)
	}
	if err := again.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := again.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := again.Revert(); err != nil {
		t.Fatal(err)
	}
	eq, report := baseline.BaselineEqual(repo, base)
	if !eq {
		t.Fatalf("revert did not return to the baseline:\n%s", report)
	}
}

func TestFailAgentRestores(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "fail_agent")
	repo := prepare(t)
	s := New(fakeagent.New())
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	base := s.Baseline()
	if err := s.DraftTask("break the file"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	state, _ := s.State()
	if state != StateFailed {
		t.Fatalf("state %s, want failed", state)
	}
	failed := find(t, s.Events(), "task.failed")
	if failed.Data["restored"] != true {
		t.Fatalf("restored = %v", failed.Data["restored"])
	}
	started := find(t, s.Events(), "task.started")
	if failed.Data["baseline_id"] != started.Data["baseline_id"] {
		t.Fatalf("baseline ids differ")
	}
	assertNo(t, s.Events(), "task.diff_ready")
	eq, report := baseline.BaselineEqual(repo, base)
	if !eq {
		t.Fatalf("not restored:\n%s", report)
	}
	if _, err := os.Stat(filepath.Join(repo, "LOCAL_NOTES.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestCancelRestoresPartialWrite(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	t.Setenv("WOODY_FAKE_PAUSE", "1")
	repo := prepare(t)
	s := New(fakeagent.New())
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	base := s.Baseline()
	if err := s.DraftTask("add Sub"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = s.Confirm(context.Background())
	}()
	waitFor(t, filepath.Join(repo, "add.go"), "func Sub(")
	if err := s.Cancel(); err != nil {
		t.Fatal(err)
	}
	<-done
	state, cancelling := s.State()
	if state != StateCancelled || cancelling {
		t.Fatalf("state %s cancelling %v", state, cancelling)
	}
	cancelled := find(t, s.Events(), "task.cancelled")
	if cancelled.Data["restored"] != true {
		t.Fatalf("restored = %v", cancelled.Data["restored"])
	}
	eq, report := baseline.BaselineEqual(repo, base)
	if !eq {
		t.Fatalf("not restored:\n%s", report)
	}
}

func TestSecondTaskRefused(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	repo := prepare(t)
	s := New(fakeagent.New())
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("first"); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("second"); err != ErrBusy {
		t.Fatalf("second draft: %v", err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("third"); err != ErrBusy {
		t.Fatalf("draft during planned: %v", err)
	}
}

func TestEventsCarryTimestamps(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	repo := prepare(t)
	s := New(fakeagent.New())
	when := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	s.SetClock(func() time.Time { return when })
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	for _, ev := range s.Events() {
		if ev.Timestamp.IsZero() {
			t.Fatalf("%s has no timestamp", ev.Name)
		}
	}
}

type driven struct {
	state  State
	events []Event
	base   baseline.Baseline
}

func drive(t *testing.T, repo, description string, keep bool) driven {
	t.Helper()
	s := New(fakeagent.New())
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	base := s.Baseline()
	if err := s.DraftTask(description); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if keep {
		if err := s.Keep(); err != nil {
			t.Fatal(err)
		}
	} else if err := s.Revert(); err != nil {
		t.Fatal(err)
	}
	state, _ := s.State()
	return driven{state: state, events: s.Events(), base: base}
}

func prepare(t *testing.T) string {
	t.Helper()
	dest := t.TempDir()
	src := filepath.Join("..", "..", "testdata", "tiny")
	for _, name := range []string{"add.go", "add_test.go", "go.mod"} {
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dest, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dest
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Woody Fixture", "GIT_AUTHOR_EMAIL=woody-fixture@example.com", "GIT_COMMITTER_NAME=Woody Fixture", "GIT_COMMITTER_EMAIL=woody-fixture@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %s", strings.Join(args, " "), out)
		}
	}
	git("init", "-q")
	git("add", "add.go", "add_test.go", "go.mod")
	git("commit", "-q", "-m", "fixture baseline")
	if err := os.WriteFile(filepath.Join(dest, "LOCAL_NOTES.txt"), []byte("do-not-touch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dest
}

func read(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertOrder(t *testing.T, events []Event, names ...string) {
	t.Helper()
	var got []string
	for _, ev := range events {
		got = append(got, ev.Name)
	}
	at := 0
	for _, name := range names {
		found := false
		for at < len(got) {
			if got[at] == name {
				found = true
				at++
				break
			}
			at++
		}
		if !found {
			t.Fatalf("missing %s in %v", name, got)
		}
	}
}

func assertNo(t *testing.T, events []Event, name string) {
	t.Helper()
	for _, ev := range events {
		if ev.Name == name {
			t.Fatalf("unexpected %s", name)
		}
	}
}

func find(t *testing.T, events []Event, name string) Event {
	t.Helper()
	for _, ev := range events {
		if ev.Name == name {
			return ev
		}
	}
	t.Fatalf("no %s event", name)
	return Event{}
}

func waitFor(t *testing.T, path, needle string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), needle) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s never contained %q", path, needle)
}
