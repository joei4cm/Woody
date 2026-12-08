package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/core"
)

// TestWorkbenchFlow drives the window's view without a window: open the
// fixture, send a task to the scripted agent, confirm the plan, and read the
// diff back from the view.
func TestWorkbenchFlow(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	repo := fixture(t)
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.OpenRepo(repo)
	waitFor(t, func() bool {
		st, _ := m.session.State()
		return st == core.StateRepoOpen
	})

	tt := ui.NewTester(m.View, 1280, 800)
	if !tt.HasText("选择仓库目录…") && !tt.HasText("仓库已就绪") {
		// The open page shows until a repo is open; the ready page after.
		t.Fatalf("neither the open page nor the ready page is showing: %v", tt.Texts())
	}
	if !tt.HasText("仓库已就绪") {
		t.Fatalf("repo is open but the ready page is not showing: %v", tt.Texts())
	}

	m.draft = "add Sub"
	m.SubmitDraft()
	waitFor(t, func() bool {
		st, _ := m.session.State()
		return st == core.StatePlanned
	})
	tt.Frame()
	if !tt.HasText("确认并执行") {
		t.Fatalf("plan is ready but the confirm button is missing: %v", tt.Texts())
	}

	m.ConfirmPlan()
	waitFor(t, func() bool {
		st, _ := m.session.State()
		return st == core.StateReviewing
	})
	tt.Frame()
	if !tt.HasText("差异审查与测试") {
		t.Fatalf("review is up but the review heading is missing: %v", tt.Texts())
	}
	found := false
	for _, s := range tt.Texts() {
		if strings.Contains(s, "func Sub") {
			found = true
		}
	}
	if !found {
		t.Fatal("the diff view does not show func Sub")
	}

	if err := tt.Click("保留改动"); err != nil {
		t.Fatal(err)
	}
	st, _ := m.session.State()
	if st != core.StateKept {
		t.Fatalf("keeping landed in %s, want kept", st)
	}
}

// TestConflictGateRenders opens the recovery view on a gated failure and
// checks the conflict file is listed and retry is refused.
func TestConflictGateRenders(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "fail_agent")
	repo := fixture(t)
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	if _, err := m.session.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	m.repoPath = repo
	if err := m.session.DraftTask("break it"); err != nil {
		t.Fatal(err)
	}
	// A write landing between the exit snapshot and the restore is a conflict.
	m.session.SetBeforeRestore(func() {
		os.WriteFile(filepath.Join(repo, "add.go"), []byte("package tiny\nfunc userEdit() {}\n"), 0o644)
	})
	if err := m.session.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := m.session.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !m.session.ConflictGate() {
		t.Fatal("expected the conflict gate")
	}

	tt := ui.NewTester(m.View, 1280, 800)
	if !tt.HasText("add.go") {
		t.Fatal("the conflict file is not listed")
	}
	if !tt.HasText("已解决冲突，重新建立基准") {
		t.Fatal("the resolve action is missing")
	}
	// The gate refuses a new task outright, whatever the button does.
	if err := m.session.DraftTask("again"); err == nil {
		t.Fatal("drafting was allowed while the gate is set")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for state")
}

// fixture builds the tiny module with one commit and an untracked note.
func fixture(t *testing.T) string {
	t.Helper()
	dest := t.TempDir()
	src := filepath.Join("..", "..", "testdata", "tiny")
	for _, name := range []string{"add.go", "add_test.go", "go.mod"} {
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dest, name), data, 0o644)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dest
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Woody Fixture", "GIT_AUTHOR_EMAIL=woody-fixture@example.com",
			"GIT_COMMITTER_NAME=Woody Fixture", "GIT_COMMITTER_EMAIL=woody-fixture@example.com")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %s", strings.Join(args, " "), out)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "fixture baseline")
	os.WriteFile(filepath.Join(dest, "LOCAL_NOTES.txt"), []byte("do-not-touch\n"), 0o644)
	return dest
}
