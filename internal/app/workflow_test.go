package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/agent"
	"woody/internal/core"
	"woody/internal/discover"
	"woody/internal/provider"
	"woody/internal/testui"
)

func workspaceModel(t *testing.T) *Model {
	t.Helper()
	t.Setenv("WOODY_WORKSPACE", "")
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	m := NewModel(t.TempDir() + "/providers.json")
	m.SetFixture(true)
	m.OpenRepo(fixture(t))
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.opening })
	return m
}

func TestAskContextAndPlan(t *testing.T) {
	requests := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		requests <- string(b)
		io.WriteString(w, `{"content":[{"text":"edit add.go and verify"}]}`)
	}))
	defer server.Close()
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "example")
	m := workspaceModel(t)
	m.own = []provider.ConfiguredAgent{{ID: "writer", ModelID: "abc"}}
	m.SelectAgent("provider:writer")
	tt := ui.NewTester(m.View, 1024, 720)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("@ 引用")
	m.pathInput = "add.go"
	tt.Frame()
	click("添加路径")
	if len(m.thread().attachments) != 1 {
		t.Fatal("missing attachment")
	}
	for i, q := range []string{"explain add", "make a plan"} {
		if i == 1 {
			click("规划")
		}
		m.draft = q
		tt.Frame()
		click("发送任务")
		waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
		if len(m.thread().turns) != i+1 {
			t.Fatalf("turn failed: %s", m.toolError)
		}
		prompt := <-requests
		if !strings.Contains(prompt, "func Add") || !strings.Contains(prompt, "explain add") || i == 1 && !strings.Contains(prompt, "edit add.go") {
			t.Fatal(prompt)
		}
		tt.Frame()
	}
	if m.sessionState() != core.StateRepoOpen {
		t.Fatal("read changed task state")
	}
	click("对话记录 2")
	if !tt.HasText("make a plan") {
		t.Fatal("history is empty")
	}
	click("关闭")
	if _, err := os.Stat(filepath.Join(m.repoPath, "WOODY_PROVIDER_REPLY.txt")); !os.IsNotExist(err) {
		t.Fatal("unexpected file")
	}
	m.SelectAgent("fake")
	if len(m.thread().turns) != 0 {
		t.Fatal("context leaked to other member")
	}
}
func TestContextBoundaries(t *testing.T) {
	repo := fixture(t)
	if err := os.Symlink("add.go", filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"../outside", "/etc/passwd", ".git/config", "link", ".env"} {
		if _, err := fileContext(repo, p); err == nil {
			t.Fatal(p)
		}
	}
	if listing, err := fileContext(repo, "."); err != nil || !strings.Contains(listing, "add.go") || strings.Contains(listing, ".git") {
		t.Fatalf("directory: %q %v", listing, err)
	}
}
func TestReviewFeedbackAndPartial(t *testing.T) {
	m := workspaceModel(t)
	tt := ui.NewTester(m.View, 1024, 720)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	wait := func(st core.State) {
		t.Helper()
		waitFor(t, func() bool {
			m.mu.Lock()
			defer m.mu.Unlock()
			return m.sessionState() == st && len(m.taskRecords) > 0 && m.taskRecords[0].Status == string(st)
		})
		tt.Frame()
	}
	click("项目测试")
	m.editVerify.Command = "go test ./..."
	click("保存测试配置")
	m.verify = agent.Verification{}
	m.loadVerification()
	if m.verify.Label() != "go test ./..." {
		t.Fatal("not saved")
	}
	click("补充测试")
	click("发送任务")
	wait(core.StatePlanned)
	id := m.session.Task().ID
	click("确认并执行")
	wait(core.StateReviewing)
	if m.session.Review().TestCommand != "go test ./..." {
		t.Fatal("wrong test")
	}
	tt.Frame()
	testui.Capture(t, tt, "woody-review-tests")
	click("工作时间线")
	tt.Frame()
	if !tt.HasText("确认并执行") || m.feedbackOpen || m.confirmKeep || m.confirmRevert || m.decisionOpen {
		t.Fatal("timeline changed the review", tt.Texts())
	}
	testui.Capture(t, tt, "woody-review-activity")
	click("工作时间线")
	tt.Frame()
	if m.panel != "" {
		t.Fatal("timeline did not close", m.panel)
	}
	click("func Sub(a, b int) int { return a - b }")
	if !m.feedbackOpen || !strings.Contains(m.quote, "add.go · 差异行") || !strings.Contains(m.quote, "func Sub") {
		t.Fatalf("missing diff context: %s", m.quote)
	}
	m.feedback = "keep the changes"
	tt.Frame()
	click("核对修改")
	if m.sessionState() != core.StatePlanned || m.session.Task().ID != id {
		t.Fatal("did not preserve task")
	}
	click("确认并执行")
	wait(core.StateReviewing)
	rev := m.session.Review()
	if len(rev.Files) != 2 || len(rev.RoundFiles) != 0 || rev.Round != 2 {
		t.Fatalf("round: %+v", rev)
	}
	click("上一轮")
	click("确认回到上一轮")
	if m.session.Review().Round != 1 {
		t.Fatal(m.actionError)
	}
	click("局部处理")
	if m.hunk != 0 || m.diffFile != "add.go" {
		t.Fatalf("pure insertion widened to whole file: %q hunk %d", m.diffFile, m.hunk)
	}
	click("保留所选")
	click("确认保留所选")
	if len(m.session.Review().Files) != 1 {
		t.Fatal(m.actionError)
	}
	click("撤销改动")
	click("确认撤销")
	if m.sessionState() != core.StateReverted || !tt.HasText("已撤销其余改动") {
		t.Fatalf("undo confirmation did not complete: %s", m.sessionState())
	}
	for i, n := range []string{"add.go", "add_test.go"} {
		b, _ := os.ReadFile(filepath.Join(m.repoPath, n))
		if strings.Contains(string(b), "Sub(") != (i == 0) {
			t.Fatal(n, string(b))
		}
	}
}
func TestProjectTestDirectoryAndRerun(t *testing.T) {
	m := workspaceModel(t)
	sub := filepath.Join(m.repoPath, "checks")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(sub, "escape")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"..", outside, "checks/escape"} {
		m.editVerify = agent.Verification{Command: "pwd", Directory: p}
		if m.saveVerification() == nil {
			t.Fatalf("accepted %q", p)
		}
	}
	m.verify = agent.Verification{Command: "pwd", Directory: "checks"}
	s := m.session
	for _, err := range []error{s.DraftTask("check"), s.ConfigureDraft(m.verify, "", nil), s.Plan(context.Background()), s.Confirm(context.Background()), s.RerunTests(nil)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := s.Review(); got.OutputTail != sub || got.TestStatus != core.TestPassed {
		t.Fatal(fmt.Sprint(got))
	}
}

func TestFeedbackRefusesConcurrentEdits(t *testing.T) {
	m := workspaceModel(t)
	s := m.session
	if err := s.DraftTask("edit"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(m.repoPath, "add.go")
	if err := os.WriteFile(path, []byte("my newer edit"), 0644); err != nil {
		t.Fatal(err)
	}
	if s.Revise("one more") == nil || s.DecideChange("add.go", -1, false) == nil {
		t.Fatal("stale review modified worktree")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "my newer edit" {
		t.Fatal("lost concurrent edit")
	}
}

// Exercise a personalized CLI, including the transition between its read-only
// plan and writable run. The script is local and never calls a model.
func TestPersonalCLIPlanToReview(t *testing.T) {
	m := workspaceModel(t)
	path := filepath.Join(t.TempDir(), "claude")
	script := `#!/bin/sh
case "$*" in
 *--no-session-persistence*)
  test ! -f add.go || exit 10
  input=$(cat)
  case "$input" in *"func Add"*) printf "Plan: change add.go";; *) exit 11;; esac
  ;;
 *)
  case "$2" in *"review carefully"*"approved change"*) :;; *) exit 12;; esac
  printf 'package tiny\n' > generated.go
  printf '%s\n' '{"type":"assistant"}' '{"type":"result","result":"updated"}'
  ;;
esac
`
	if err := os.WriteFile(path, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	m.agents = []discover.Agent{{ID: "claude", Name: "Claude", BinaryPath: path, Status: discover.Ready}}
	m.own = []provider.ConfiguredAgent{{ID: "dev", DisplayName: "Dev", ExecKind: "cli", ExecCLI: "claude", SystemPrompt: "review carefully"}}
	m.SelectAgent("provider:dev")
	m.verify = agent.Verification{Skip: true}
	thread := m.thread()
	thread.mode = planMode
	thread.attach(core.ContextRef{Kind: "path", ID: "add.go", Label: "@add.go"})
	m.draft = "propose update"
	m.submitMessage()
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
	if len(thread.turns) != 1 || thread.turns[0].Answer != "Plan: change add.go" {
		t.Fatal(m.toolError)
	}
	m.useTurn(thread.turns[0])
	thread.proposal = "approved change"
	m.submitMessage()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.taskRecords) > 0 && m.sessionState() == core.StatePlanned
	})
	if _, err := os.Stat(filepath.Join(m.repoPath, "generated.go")); !os.IsNotExist(err) {
		t.Fatal("wrote before confirmation")
	}
	m.ConfirmPlan()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(thread.turns) > 1 || m.sessionState() == core.StateFailed
	})
	r := m.session.Review()
	if r == nil || r.Answer != "updated" || r.TestStatus != core.TestIdle || len(r.Files) != 1 || r.Files[0] != "generated.go" {
		t.Fatalf("%+v %+v", r, m.session.Failure())
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(m.appearancePath), "woody-trace.jsonl"))
	if err != nil || strings.Contains(string(data), "func Add") || strings.Contains(string(data), "approved change") {
		t.Fatalf("trace leaked data or was missing: %v", err)
	}
}
