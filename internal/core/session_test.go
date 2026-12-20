package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"woody/internal/agent"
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

	// Sub is already present, so this run changes no file. Revert is
	// refused and the kept edit stays the baseline.
	empty := New(fakeagent.New())
	if _, err := empty.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	base := empty.Baseline()
	if err := empty.DraftTask("add Sub again"); err != nil {
		t.Fatal(err)
	}
	if err := empty.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := empty.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := empty.Revert(); err != ErrNoChanges {
		t.Fatalf("revert empty diff: %v", err)
	}
	state, _ := empty.State()
	if state != StateReviewing {
		t.Fatalf("state %s, want reviewing", state)
	}
	assertNo(t, empty.Events(), "changes.reverted")
	eq, report := baseline.BaselineEqual(repo, base)
	if !eq {
		t.Fatalf("empty run changed the baseline:\n%s", report)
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
	if err := s.RerunTests(nil); err != nil {
		t.Fatal(err)
	}
	if rerun := s.Review(); rerun.TestStatus != TestFailed || rerun.ExitCode == 0 {
		t.Fatalf("rerun review = %+v", rerun)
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

	// The fixture is already broken, so put the original Add back before
	// the second task; the agent looks for the original line.
	original, err := os.ReadFile(filepath.Join("..", "..", "testdata", "tiny", "add.go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "add.go"), original, 0o644); err != nil {
		t.Fatal(err)
	}
	base, err := baseline.CaptureBaseline(repo)
	if err != nil {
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
	// The edit made after opening the repo is the user's new starting point.
	if rev := again.Review(); rev == nil || len(rev.Files) != 1 || rev.Files[0] != "add.go" {
		t.Fatalf("missing edit against the confirmed baseline: %+v", rev)
	}
	if err := again.Revert(); err != nil {
		t.Fatal(err)
	}
	if state, _ = again.State(); state != StateReverted {
		t.Fatalf("state %s, want reverted", state)
	}
	eq, report := baseline.BaselineEqual(repo, base)
	if !eq {
		t.Fatalf("revert lost the pre-execution edit:\n%s", report)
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

// TestRedraftAllowsSendingAgain covers the draft screen's own loop: plan,
// go back to the draft, and send again. The redraft leaves the last task's
// husk behind, and the second draft must go through, not trip ErrBusy.
func TestRedraftAllowsSendingAgain(t *testing.T) {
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
		t.Fatalf("double draft: %v", err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Redraft(); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("second"); err != nil {
		t.Fatalf("draft after a redraft: %v", err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if state, _ := s.State(); state != StatePlanned {
		t.Fatalf("state %s after the second plan, want planned", state)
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

// failTwoAgent edits add.go and add_test.go and then stops with a non-zero
// exit, the way a real agent that dies mid-run would.
type failTwoAgent struct{}

// SubprocessRun opts into the step-boundary write model: this fake
// simulates a CLI run's attribution contract.
func (failTwoAgent) SubprocessRun() bool { return true }

func (failTwoAgent) Plan(_ context.Context, _ agent.Request) ([]string, error) {
	return []string{"edit-add", "edit-test"}, nil
}

func (failTwoAgent) Run(_ context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	add := filepath.Join(req.Repo, "add.go")
	test := filepath.Join(req.Repo, "add_test.go")
	// Publish each boundary before writing, as the step-based CLI contract
	// requires. Otherwise the watcher may see an unowned external edit.
	emit(agent.Step{StepID: "edit-add", Status: "started"})
	if err := appendLine(add, "\nfunc Sub(a, b int) int { return a - b }\n"); err != nil {
		return agent.Result{}, err
	}
	emit(agent.Step{StepID: "edit-add", StepName: "edit-add", Status: "done"})
	emit(agent.Step{StepID: "edit-test", Status: "started"})
	if err := appendLine(test, "\nfunc TestSub(t *testing.T) {}\n"); err != nil {
		return agent.Result{}, err
	}
	emit(agent.Step{StepID: "edit-test", StepName: "edit-test", Status: "done"})
	return agent.Result{ExitCode: 2, Reason: "agent exited 2"}, nil
}

func appendLine(path, line string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, []byte(line)...), 0o644)
}

// TestFailureConflictKeepsUserEditAndBlocksRetry drives the same-file
// conflict: the agent edits two files and fails, the user writes one of
// them before the tree is put back. The user's write has to survive, the
// untouched file goes back to the baseline, and no new task may start
// until the conflict is resolved.
func TestFailureConflictKeepsUserEditAndBlocksRetry(t *testing.T) {
	repo := prepare(t)
	notes := read(t, repo, "LOCAL_NOTES.txt")
	addTestOriginal := read(t, repo, "add_test.go")
	userText := "package tiny\n\nfunc Add(a, b int) int { return a + b }\n// user kept typing\n"

	s := New(failTwoAgent{})
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	base := s.Baseline()
	if err := s.DraftTask("edit two files then die"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.beforeRestore = func() {
		os.WriteFile(filepath.Join(repo, "add.go"), []byte(userText), 0o644)
	}
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	state, _ := s.State()
	if state != StateFailed {
		t.Fatalf("state %s, want failed", state)
	}
	failed := s.Failure()
	if failed == nil || !failed.WorkspaceDirty || len(failed.ConflictFiles) != 1 || failed.ConflictFiles[0] != "add.go" {
		t.Fatalf("failure = %+v", failed)
	}
	ev := find(t, s.Events(), "task.failed")
	if ev.Data["restored"] != false || ev.Data["workspace_dirty"] != true {
		t.Fatalf("task.failed data %v", ev.Data)
	}
	files, ok := ev.Data["conflict_files"].([]string)
	if !ok || len(files) != 1 || files[0] != "add.go" {
		t.Fatalf("conflict_files %v", ev.Data["conflict_files"])
	}
	if got := read(t, repo, "add.go"); got != userText {
		t.Fatalf("user write was overwritten:\n%s", got)
	}
	if got := read(t, repo, "add_test.go"); got != addTestOriginal {
		t.Fatalf("the untouched task file was not restored:\n%s", got)
	}
	if read(t, repo, "LOCAL_NOTES.txt") != notes {
		t.Fatalf("LOCAL_NOTES.txt changed")
	}

	if err := s.DraftTask("retry"); err != ErrConflictGate {
		t.Fatalf("retry draft: %v", err)
	}
	if err := s.Redraft(); err != ErrConflictGate {
		t.Fatalf("retry redraft: %v", err)
	}
	if err := s.ResolveConflicts(); err != nil {
		t.Fatal(err)
	}
	if s.ConflictGate() {
		t.Fatal("gate is still set after resolve")
	}
	resolved := s.Baseline()
	if resolved.ID == base.ID {
		t.Fatal("resolve did not re-capture the baseline")
	}
	if !strings.Contains(string(resolved.Files["add.go"].Content), "user kept typing") {
		t.Fatal("the new baseline does not hold the user's content")
	}
	assertOrder(t, s.Events(), "task.failed", "conflicts.resolved")
	if err := s.DraftTask("second try"); err != nil {
		t.Fatalf("draft after resolve: %v", err)
	}
}

// TestCancelConflictKeepsUserWriteAndBlocksRetry runs the same conflict on
// the cancel path.
func TestCancelConflictKeepsUserWriteAndBlocksRetry(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	t.Setenv("WOODY_FAKE_PAUSE", "1")
	repo := prepare(t)
	userText := "package tiny\n\nfunc Add(a, b int) int { return a + b }\n// user typed during cancel\n"

	s := New(fakeagent.New())
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("add Sub"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.beforeRestore = func() {
		os.WriteFile(filepath.Join(repo, "add.go"), []byte(userText), 0o644)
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
	cancelled := s.Cancellation()
	if cancelled == nil || !cancelled.WorkspaceDirty || len(cancelled.ConflictFiles) != 1 || cancelled.ConflictFiles[0] != "add.go" {
		t.Fatalf("cancellation = %+v", cancelled)
	}
	if got := read(t, repo, "add.go"); got != userText {
		t.Fatalf("user write was overwritten:\n%s", got)
	}
	if read(t, repo, "LOCAL_NOTES.txt") != "do-not-touch\n" {
		t.Fatal("LOCAL_NOTES.txt changed")
	}
	if err := s.DraftTask("retry"); err != ErrConflictGate {
		t.Fatalf("retry draft: %v", err)
	}
	if err := s.ResolveConflicts(); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("second try"); err != nil {
		t.Fatalf("draft after resolve: %v", err)
	}
}

// TestRevertConflictStopsAndGates covers the reviewing path: the user
// writes the task's file after the diff is shown, and Revert must stop,
// keep the user's content, and gate the next task.
func TestRevertConflictStopsAndGates(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	repo := prepare(t)
	userText := "package tiny\n\nfunc Add(a, b int) int { return a + b }\n// user reviewed and typed\n"

	s := New(fakeagent.New())
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("add Sub"); err != nil {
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
	os.WriteFile(filepath.Join(repo, "add.go"), []byte(userText), 0o644)
	if err := s.Revert(); err != nil {
		t.Fatal(err)
	}
	state, _ = s.State()
	if state != StateFailed {
		t.Fatalf("state %s, want failed after a conflicted revert", state)
	}
	failed := s.Failure()
	if failed == nil || !failed.WorkspaceDirty || len(failed.ConflictFiles) != 1 || failed.ConflictFiles[0] != "add.go" {
		t.Fatalf("failure = %+v", failed)
	}
	if got := read(t, repo, "add.go"); got != userText {
		t.Fatalf("user write was overwritten:\n%s", got)
	}
	if s.ConflictGate() != true {
		t.Fatal("conflicted revert did not set the gate")
	}
	if err := s.DraftTask("retry"); err != ErrConflictGate {
		t.Fatalf("retry draft: %v", err)
	}
	if err := s.ResolveConflicts(); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("second try"); err != nil {
		t.Fatalf("draft after resolve: %v", err)
	}
}

// TestFailureRestoreLeavesUserFilesAlone checks the no-conflict side of
// the safe restore: edits and new files on paths the task never touched
// stay, the task's own file goes back, and no gate is set.
func TestFailureRestoreLeavesUserFilesAlone(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "fail_agent")
	repo := prepare(t)
	notes := read(t, repo, "LOCAL_NOTES.txt")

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
	s.beforeRestore = func() {
		os.WriteFile(filepath.Join(repo, "LOCAL_NOTES.txt"), []byte(notes+"// user note mid-task\n"), 0o644)
		os.WriteFile(filepath.Join(repo, "USER_SCRATCH.txt"), []byte("user scratch\n"), 0o644)
	}
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	state, _ := s.State()
	if state != StateFailed {
		t.Fatalf("state %s, want failed", state)
	}
	failed := s.Failure()
	if failed == nil || failed.WorkspaceDirty || len(failed.ConflictFiles) != 0 {
		t.Fatalf("failure = %+v", failed)
	}
	failed2 := find(t, s.Events(), "task.failed")
	if failed2.Data["restored"] != true || failed2.Data["workspace_dirty"] != false {
		t.Fatalf("task.failed data %v", failed2.Data)
	}
	if got := read(t, repo, "add.go"); got != "package tiny\n\nfunc Add(a, b int) int { return a + b }\n" {
		t.Fatalf("add.go was not restored:\n%s", got)
	}
	if got := read(t, repo, "LOCAL_NOTES.txt"); got != notes+"// user note mid-task\n" {
		t.Fatalf("the user's untracked edit was clobbered:\n%s", got)
	}
	data, err := os.ReadFile(filepath.Join(repo, "USER_SCRATCH.txt"))
	if err != nil || string(data) != "user scratch\n" {
		t.Fatalf("the user's new untracked file did not survive: %v", err)
	}
	eq, report := baseline.BaselineEqual(repo, base)
	if eq {
		t.Fatal("the user's own files should still differ from the baseline")
	}
	if !strings.Contains(report, "USER_SCRATCH.txt") {
		t.Fatalf("report does not name the user file:\n%s", report)
	}
	if err := s.DraftTask("next task"); err != nil {
		t.Fatalf("draft after a clean restore: %v", err)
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

type gatingAgent struct {
	fail    bool
	steps   int
	started chan struct{}
	release chan struct{}
	wrote   sync.Once
}

func (g *gatingAgent) Plan(context.Context, agent.Request) ([]string, error) {
	return []string{"edit"}, nil
}

// SubprocessRun opts this fake into the step-boundary write model: these
// tests simulate a CLI run's attribution contract, not an in-process one.
func (g *gatingAgent) SubprocessRun() bool { return true }

func (g *gatingAgent) Run(ctx context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	for i := 0; i < g.steps; i++ {
		emit(agent.Step{StepID: "edit", Status: "started"})
		body, err := os.ReadFile(filepath.Join(req.Repo, "add.go"))
		if err != nil {
			return agent.Result{}, err
		}
		body = append(body, []byte("\nfunc Mul(a, b int) int { return a * b }\n")...)
		if i > 0 {
			body = append(body, []byte("// second write\n")...)
		}
		if err := os.WriteFile(filepath.Join(req.Repo, "add.go"), body, 0o644); err != nil {
			return agent.Result{}, err
		}
		if i == 0 {
			g.wrote.Do(func() { close(g.started) })
			select {
			case <-g.release:
			case <-ctx.Done():
				return agent.Result{}, ctx.Err()
			}
		}
	}
	if g.fail {
		return agent.Result{}, context.Canceled
	}
	return agent.Result{}, nil
}

func waitSample() { time.Sleep(120 * time.Millisecond) }

func TestConcurrentEditSurvivesRevert(t *testing.T) {
	repo := prepare(t)
	started, release := make(chan struct{}), make(chan struct{})
	agent := &gatingAgent{steps: 1, started: started, release: release}
	s := New(agent)
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	base := s.Baseline()
	if err := s.DraftTask("add Mul"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		<-started
		waitSample()
		path := filepath.Join(repo, "add.go")
		body, err := os.ReadFile(path)
		if err != nil {
			done <- err
			close(release)
			return
		}
		if err := os.WriteFile(path, append(body, []byte("// user concurrent edit\n")...), 0o644); err != nil {
			done <- err
			close(release)
			return
		}
		waitSample()
		close(release)
		done <- nil
	}()
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := s.Revert(); err != nil {
		t.Fatal(err)
	}
	state, _ := s.State()
	if state != StateFailed {
		t.Fatalf("state %s", state)
	}
	if !s.ConflictGate() {
		t.Fatal("retry was not blocked")
	}
	failed := s.Failure()
	if failed == nil || !failed.WorkspaceDirty || len(failed.ConflictFiles) != 1 || failed.ConflictFiles[0] != "add.go" {
		t.Fatalf("failure %+v", failed)
	}
	body := read(t, repo, "add.go")
	if !strings.Contains(body, "func Mul") || !strings.Contains(body, "user concurrent edit") {
		t.Fatalf("user edit was overwritten:\n%s", body)
	}
	eq, _ := baseline.BaselineEqual(repo, base)
	if eq {
		t.Fatal("conflict restore reported the baseline")
	}
	for _, ev := range s.Events() {
		if ev.Name == "changes.reverted" || ev.Name == "changes.kept" {
			t.Fatalf("emitted %s", ev.Name)
		}
		if ev.Name == "task.failed" && ev.Data["restored"] != false {
			t.Fatalf("restored %+v", ev.Data)
		}
		if ev.Name == "task.failed" && ev.Data["retry_blocked"] != true {
			t.Fatalf("retry_blocked %+v", ev.Data)
		}
	}
}

func TestConcurrentEditOnFailureAndCancel(t *testing.T) {
	for _, fail := range []bool{true, false} {
		t.Run(map[bool]string{true: "fail", false: "cancel"}[fail], func(t *testing.T) {
			repo := prepare(t)
			started, release := make(chan struct{}), make(chan struct{})
			agent := &gatingAgent{steps: 1, fail: fail, started: started, release: release}
			s := New(agent)
			if _, err := s.OpenRepo(repo); err != nil {
				t.Fatal(err)
			}
			if err := s.DraftTask("add Mul"); err != nil {
				t.Fatal(err)
			}
			if err := s.Plan(context.Background()); err != nil {
				t.Fatal(err)
			}
			go func() {
				<-started
				waitSample()
				path := filepath.Join(repo, "add.go")
				body, _ := os.ReadFile(path)
				_ = os.WriteFile(path, append(body, []byte("// user concurrent edit\n")...), 0o644)
				waitSample()
				if fail {
					close(release)
					return
				}
				_ = s.Cancel()
			}()
			if err := s.Confirm(context.Background()); err != nil {
				t.Fatal(err)
			}
			body := read(t, repo, "add.go")
			if !strings.Contains(body, "user concurrent edit") || !strings.Contains(body, "func Mul") {
				t.Fatalf("user edit was overwritten:\n%s", body)
			}
			if !s.ConflictGate() {
				t.Fatal("retry was not blocked")
			}
			for _, ev := range s.Events() {
				if ev.Name == "changes.reverted" {
					t.Fatal("emitted changes.reverted")
				}
			}
		})
	}
}

// pureWaitAgent is an in-process agent that writes nothing: it plans one
// step, waits, and finishes. It deliberately does not implement
// agent.SubprocessAgent, so the run must use sampling only.
type pureWaitAgent struct {
	started chan struct{}
	release chan struct{}
}

func (a *pureWaitAgent) Plan(context.Context, agent.Request) ([]string, error) {
	return []string{"edit"}, nil
}

func (a *pureWaitAgent) Run(ctx context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	emit(agent.Step{StepID: "edit", Status: "started"})
	close(a.started)
	select {
	case <-a.release:
	case <-ctx.Done():
		return agent.Result{}, ctx.Err()
	}
	return agent.Result{}, nil
}

// TestInProcessUserEditSurvivesRevert is the no-process contract: a run
// with no process behind it must never claim a disk write, so the user's
// edit made while it waits survives the revert — no conflict gate, no
// wiped bytes — and the revert still succeeds.
func TestInProcessUserEditSurvivesRevert(t *testing.T) {
	repo := prepare(t)
	started, release := make(chan struct{}), make(chan struct{})
	s := New(&pureWaitAgent{started: started, release: release})
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	base := s.Baseline()
	if err := s.DraftTask("noop"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Confirm(context.Background()) }()
	<-started
	body, _ := os.ReadFile(filepath.Join(repo, "add.go"))
	userBody := append(append([]byte(nil), body...), []byte("\n// user only edit\n")...)
	if err := os.WriteFile(filepath.Join(repo, "add.go"), userBody, 0o644); err != nil {
		t.Fatal(err)
	}
	waitSample()
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	state, _ := s.State()
	if state != StateReviewing {
		t.Fatalf("state=%s failure=%+v", state, s.Failure())
	}
	if err := s.Revert(); err != nil {
		t.Fatalf("revert err=%v", err)
	}
	state2, _ := s.State()
	if state2 != StateReverted {
		t.Fatalf("state after revert = %s, want reverted; failure=%+v", state2, s.Failure())
	}
	if s.ConflictGate() {
		t.Fatal("a pure user edit set the conflict gate")
	}
	if got := read(t, repo, "add.go"); !strings.Contains(got, "user only edit") {
		t.Fatalf("user edit was wiped on revert:\n%s", got)
	}
	if eq, _ := baseline.BaselineEqual(repo, base); eq {
		t.Fatal("baseline_equal must be false: the user's edit is still on disk")
	}
	sawPreserved := false
	for _, ev := range s.Events() {
		if ev.Name != "changes.reverted" {
			continue
		}
		files, _ := ev.Data["preserved_files"].([]string)
		if len(files) == 1 && files[0] == "add.go" {
			sawPreserved = true
		}
	}
	if !sawPreserved {
		t.Fatal("changes.reverted did not name the preserved user edit")
	}
}

func TestStepBoundaryWritesStillRevert(t *testing.T) {
	repo := prepare(t)
	started, release := make(chan struct{}), make(chan struct{})
	close(release)
	agent := &gatingAgent{steps: 2, started: started, release: release}
	s := New(agent)
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	base := s.Baseline()
	if err := s.DraftTask("add Mul twice"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Revert(); err != nil {
		t.Fatal(err)
	}
	eq, report := baseline.BaselineEqual(repo, base)
	if !eq {
		t.Fatalf("step-bounded writes did not revert:\n%s", report)
	}
}

func TestUntouchedEditSurvivesRevert(t *testing.T) {
	repo := prepare(t)
	started, release := make(chan struct{}), make(chan struct{})
	agent := &gatingAgent{steps: 1, started: started, release: release}
	s := New(agent)
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("add Mul"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	go func() {
		<-started
		waitSample()
		_ = os.WriteFile(filepath.Join(repo, "LOCAL_NOTES.txt"), []byte("do-not-touch\nuser added\n"), 0o644)
		waitSample()
		close(release)
	}()
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Revert(); err != nil {
		t.Fatal(err)
	}
	if read(t, repo, "LOCAL_NOTES.txt") != "do-not-touch\nuser added\n" {
		t.Fatalf("untouched edit was lost: %q", read(t, repo, "LOCAL_NOTES.txt"))
	}
	if strings.Contains(read(t, repo, "add.go"), "func Mul") {
		t.Fatal("agent write was not reverted")
	}
	if s.ConflictGate() {
		t.Fatal("an untouched edit blocked retry")
	}
}

func TestAppendEventsOnlyExtendsSnapshot(t *testing.T) {
	s := New(nil)
	s.emitLocked("one", nil)
	view := s.AppendEvents(nil)
	view[0].Name = "local"
	if s.Events()[0].Name != "one" {
		t.Fatal("view aliases live log")
	}
	s.emitLocked("two", nil)
	view = s.AppendEvents(view)
	if len(view) != 2 || view[0].Name != "local" || view[1].Name != "two" {
		t.Fatal(view)
	}
	if testing.AllocsPerRun(100, func() { view = s.AppendEvents(view) }) != 0 {
		t.Error("unchanged events allocated")
	}
}
