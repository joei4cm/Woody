package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/agent"
	"woody/internal/core"

	"woody/internal/perf"
)

func TestProviderListKeepsScrollPosition(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.SetDemo("provider")
	m.editModel = "selected"
	m.editName = "reviewer"
	m.filtered = nil
	for i := range 40 {
		id := fmt.Sprintf("model-%02d", i)
		m.filtered = append(m.filtered, modelRow{ProviderID: "test", ProviderName: "Test", ModelID: id, ModelName: id})
	}
	tt := ui.NewTester(m.View, 1280, 800)
	tt.Frame()
	tt.Wheel(200, 400, 0, 5000)
	tt.Advance(time.Second)
	tt.Frame()
	_, last := m.modelState.Visible()
	if last < 39 {
		t.Fatalf("last model remains out of view after scrolling: visible end %d", last)
	}
	tt.Frame()
	_, last = m.modelState.Visible()
	if last < 39 {
		t.Fatalf("model list lost its scroll position on the next frame: visible end %d", last)
	}
}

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
	if err := tt.Click("add_test.go"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	found = false
	for _, text := range tt.Texts() {
		if strings.Contains(text, "func TestSub") {
			found = true
		}
	}
	if !found {
		t.Fatal("switching diff files did not show the test changes")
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

// TestReviewHeaderFits checks the review header shows a labeled test button
// instead of the bare command, which used to run off the window's edge, and
// that the command itself moved into the test drawer.
func TestReviewHeaderFits(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.SetDemo("review")
	tt := ui.NewTester(m.View, 1280, 800)
	if !tt.HasText("运行测试") {
		t.Fatal("the test action is not a labeled button")
	}
	r, ok := tt.Find("运行测试")
	if !ok {
		t.Fatal("the test button has no bounds")
	}
	if r.X+r.W > 1280 {
		t.Fatalf("the test button runs past the window: x=%.0f w=%.0f", r.X, r.W)
	}
	if !tt.HasText("go test .") {
		t.Fatal("the test command is not shown in the drawer")
	}
}

// TestConflictPageIsOneCard checks the failure page says the stop once: one
// heading, one red card, the file list and the technical detail, rather than
// a stack of red boxes.
func TestConflictPageIsOneCard(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.SetDemo("conflict")
	tt := ui.NewTester(m.View, 1280, 800)
	for _, want := range []string{"代理执行失败 · 同文件冲突", "已停止自动撤销，保留你的内容", "冲突文件", "src/auth/login.go", "技术详情"} {
		if !tt.HasText(want) {
			t.Fatalf("the conflict page is missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("同文件冲突") && tt.HasText("代理执行失败 · 同文件冲突") {
		// The short heading must not stand on its own beside the combined one.
		n := 0
		for _, s := range tt.Texts() {
			if s == "同文件冲突" {
				n++
			}
		}
		if n > 0 {
			t.Fatal("the conflict heading is repeated on its own")
		}
	}
}

// TestScrollOffsetMark records a perf.scroll_offset annotation for a frame
// that moved the progress list, and none for a frame that did not. These
// marks annotate the offset only; the counted perf.scroll_frame records
// come from the render side's frame log, which woody-measure maps in.
func TestScrollOffsetMark(t *testing.T) {
	perf.Reset()
	t.Cleanup(perf.Reset)
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.SetDemo("stream")
	m.SetDemoLong(true)
	tt := ui.NewTester(m.View, 1280, 800)
	tt.Frame()
	if got := perf.Snapshot(); len(got) != 0 {
		t.Fatalf("a frame that did not scroll recorded %v", got)
	}
	m.eventState.HoldPlace()
	m.eventScroll.Y += 240
	tt.Frame()
	var offsets int
	for _, mark := range perf.Snapshot() {
		if mark.Name == "perf.scroll_offset" && mark.OffsetPx == 240 {
			offsets++
		}
	}
	if offsets != 1 {
		t.Fatalf("a scrolled frame recorded %d perf.scroll_offset marks, want 1", offsets)
	}
}

type quietAgent struct{ tail string }

func (quietAgent) Plan(context.Context, agent.Request) ([]string, error) {
	return []string{"edit"}, nil
}

func (a quietAgent) Run(context.Context, agent.Request, func(agent.Step)) (agent.Result, error) {
	return agent.Result{OutputTail: a.tail}, nil
}

func TestEmptyDiffHidesKeepAndKeepsDraft(t *testing.T) {
	repo := fixture(t)
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	if _, err := m.session.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	m.repoPath = repo
	m.session.SetAgent(quietAgent{tail: "stopped sk-abcdefghijklmnop"}, core.AgentRef{
		Kind: core.AgentLocalInstalled, ID: "quiet", Name: "quiet",
	})
	m.draft = "keep this wording"
	if err := m.session.DraftTask(m.draft); err != nil {
		t.Fatal(err)
	}
	if err := m.session.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := m.session.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(m.View, 1280, 800)
	if !tt.HasText("Agent 已完成，但工作区没有文件改动") {
		t.Fatalf("empty review title missing: %v", tt.Texts())
	}
	if !tt.HasText("[redacted]") {
		t.Fatalf("output tail was not redacted: %v", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "sk-abcdefghijklmnop") {
			t.Fatalf("credential-shaped output is visible: %q", text)
		}
	}
	if tt.HasText("保留改动") || tt.HasText("撤销改动") {
		t.Fatal("empty review still offers keep or revert")
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyR)
	tt.Frame()
	st, _ := m.session.State()
	if st != core.StateReviewing || m.draft != "keep this wording" {
		t.Fatalf("shortcut changed state %s draft %q", st, m.draft)
	}
	if err := tt.Click("返回修改描述"); err != nil {
		t.Fatal(err)
	}
	st, _ = m.session.State()
	if st != core.StateTaskDraft {
		t.Fatalf("redraft landed in %s", st)
	}
	if m.draft != "keep this wording" {
		t.Fatalf("draft was cleared: %q", m.draft)
	}
	for _, ev := range m.session.Events() {
		if ev.Name == "changes.kept" || ev.Name == "changes.reverted" {
			t.Fatalf("empty review emitted %s", ev.Name)
		}
	}
}

func TestEmptyDiffWithoutReason(t *testing.T) {
	repo := fixture(t)
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	if _, err := m.session.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	m.repoPath = repo
	m.session.SetAgent(quietAgent{}, core.AgentRef{Kind: core.AgentLocalInstalled, ID: "quiet", Name: "quiet"})
	if err := m.session.DraftTask("nothing"); err != nil {
		t.Fatal(err)
	}
	if err := m.session.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := m.session.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(m.View, 1024, 720)
	if !tt.HasText("Agent 未提供原因") {
		t.Fatalf("missing empty reason: %v", tt.Texts())
	}
	if tt.HasText("保留改动") || tt.HasText("撤销改动") {
		t.Fatal("empty review still offers keep or revert")
	}
}

func TestV5Keyboard(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	tt := ui.NewTester(m.View, 1280, 800)
	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if !tt.HasText("协作板") || !tt.HasText("当前项目还没有任务") {
		t.Fatalf("board page missing honest empty state: %v", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.Key3)
	tt.Frame()
	if !tt.HasText("交付物") || !tt.HasText("当前没有进行中的交付") || !tt.HasText("图像与视频交付暂未开放") {
		t.Fatalf("delivery page missing real code section and honest placeholder: %v", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	tt.Frame()
	if !m.prefs.open || !tt.HasText("成员与模型") {
		t.Fatalf("preferences missing: %v", tt.Texts())
	}
	clickSave(t, tt, "成员与设置")
	tt.Frame()
	if !tt.HasText("模型目录") || !tt.HasText("接入") {
		t.Fatalf("settings did not open: %v", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !tt.HasText("协作板") {
		t.Fatal("command palette did not open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("Esc 关闭") {
		t.Fatal("escape left the command palette open")
	}
	if m.page != pageProvider || !tt.HasText("模型目录") {
		t.Fatal("Escape also closed the underlying settings")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.HasText("选择仓库目录…") && !tt.HasText("仓库已就绪") {
		t.Fatalf("escape did not leave settings: %v", tt.Texts())
	}
	if diffLineNumWidth != 44 || diffSignWidth != 20 || diffCodePad != 12 {
		t.Fatalf("diff geometry %v %v %v", diffLineNumWidth, diffSignWidth, diffCodePad)
	}
}
