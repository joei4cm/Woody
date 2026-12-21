package app

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/core"
)

func restartModel(t *testing.T, m *Model) *Model {
	t.Helper()
	fresh := NewModel(filepath.Join(filepath.Dir(m.appearancePath), "providers.json"))
	fresh.SetFixture(true)
	fresh.OpenRepo(m.repoPath)
	waitFor(t, func() bool { fresh.mu.Lock(); defer fresh.mu.Unlock(); return !fresh.opening })
	if fresh.repoError != "" {
		t.Fatal(fresh.repoError)
	}
	return fresh
}
func clickSave(t *testing.T, tt *ui.Tester, labels ...string) {
	t.Helper()
	for _, label := range labels {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
}

func TestLocalChatAcrossRestart(t *testing.T) {
	m := workspaceModel(t)
	t.Setenv("OPENAI_API_KEY", "test-key-12345")
	m.draft = "未发送的草稿"
	m.thread().turns = []turn{{"解释 Add", "test-key-12345", false, ""}, {"如何补充测试", "边界条件", true, ""}}
	m.thread().proposal = "计划"
	m.thread().attach(core.ContextRef{Kind: "path", ID: "PRIVATE.md", Label: "PRIVATE.md"})
	m.SelectAgent("codex")
	if m.draft != "" || len(m.thread().turns) > 0 {
		t.Fatal("draft leaked across agents")
	}
	m.draft = "other"
	m.SelectAgent("fake")
	if m.draft != "未发送的草稿" {
		t.Fatal("lost draft")
	}
	tt := ui.NewTester(m.View, 1024, 720)
	clickSave(t, tt, "对话记录 2")
	m.query = "边界"
	tt.Frame()
	if !tt.HasText("边界条件") || tt.HasText("解释 Add") {
		t.Fatal("history filter failed")
	}
	clickSave(t, tt, "保存会话", "关闭")
	path := m.savePath(false)
	b, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(b), "test-key-12345") || strings.Contains(string(b), "PRIVATE.md") {
		t.Fatalf("unsafe save: %v", err)
	}
	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0600 {
		t.Fatal("private mode required")
	}
	n := restartModel(t, m)
	if n.draft != "" || len(n.thread().turns) > 0 || !n.thread().savedChat {
		t.Fatal("restored without consent or missing save")
	}
	n.draft = "existing"
	tt = ui.NewTester(n.View, 1024, 720)
	clickSave(t, tt, "已存会话", "恢复对话", "取消")
	if n.draft != "existing" {
		t.Fatal("cancel lost draft")
	}
	clickSave(t, tt, "恢复对话", "确认恢复对话")
	if n.draft != m.draft || n.thread().proposal != "计划" || len(n.thread().turns) != 2 || !n.thread().turns[1].Plan || len(n.thread().attachments) != 0 {
		t.Fatalf("bad recovery: %s", n.problem)
	}
	clickSave(t, tt, "对话记录 2", "删除存档", "确认删除存档", "关闭")
	if _, err := os.Stat(path); !os.IsNotExist(err) || len(n.thread().turns) != 2 {
		t.Fatal("deleting save changed active conversation")
	}
}

func savedReviewModel(t *testing.T) *Model {
	t.Helper()
	m := workspaceModel(t)
	if err := os.WriteFile(filepath.Join(m.repoPath, "notes.txt"), []byte("private note"), 0600); err != nil {
		t.Fatal(err)
	}
	s := m.session
	s.SetAssignment(m.currentProjectID, "", core.Assignee{Kind: core.AssigneeAgent, ID: "fake"})
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.DraftTask("实现 Sub"))
	must(s.Plan(ctx))
	must(s.Confirm(ctx))
	must(s.Revise("验证负数"))
	t.Setenv("WOODY_FAKE_AGENT", "fail_test")
	must(s.Confirm(ctx))
	if r := s.Review(); r == nil || r.Round != 2 || len(r.RoundFiles) == 0 {
		t.Fatal("missing second round")
	}
	m.recordTask(core.StateReviewing)
	tt := ui.NewTester(m.View, 1024, 720)
	clickSave(t, tt, "保存审查", "保存进度", "关闭")
	if !m.thread().savedReview {
		t.Fatalf("save failed: %s", m.problem)
	}
	return m
}

func TestResumeReviewAcrossRestart(t *testing.T) {
	m := savedReviewModel(t)
	data, err := os.ReadFile(m.savePath(true))
	if err != nil || strings.Contains(string(data), base64.StdEncoding.EncodeToString([]byte("private note"))) || strings.Contains(string(data), "notes.txt") {
		t.Fatal("included unrelated files")
	}
	n := restartModel(t, m)
	tt := ui.NewTester(n.View, 1024, 720)
	clickSave(t, tt, "查看存档", "恢复审查")
	r := n.session.Review()
	if r == nil || r.Round != 2 || r.TestStatus != core.TestIdle || r.Diff != m.session.Review().Diff || r.RoundDiff != m.session.Review().RoundDiff || n.session.Task().ID != m.session.Task().ID {
		t.Fatalf("bad resume: %s %+v", n.problem, r)
	}
	clickSave(t, tt, "上一轮", "确认回到上一轮")
	if n.session.Review().Round != 1 {
		t.Fatal(n.actionError)
	}
	clickSave(t, tt, "撤销改动", "确认撤销")
	if n.sessionState() != core.StateReverted {
		t.Fatal(n.sessionState())
	}
	if _, err := os.Stat(m.savePath(true)); !os.IsNotExist(err) {
		t.Fatal("did not retire saved review")
	}
	if data, err := os.ReadFile(filepath.Join(n.repoPath, "add.go")); err != nil || strings.Contains(string(data), "Sub(") || !strings.Contains(string(data), "return a + b") {
		t.Fatal("reverted to wrong revision")
	}
}

func TestResumeRefusesChangedCheckout(t *testing.T) {
	m := savedReviewModel(t)
	n := restartModel(t, m)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = m.repoPath
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
	}
	run("switch", "-c", "different")
	if err := n.restoreSave(true); err == nil || !strings.Contains(err.Error(), "分支") {
		t.Fatalf("wrong branch: %v", err)
	}
	run("switch", "-")
	f := filepath.Join(m.repoPath, "add.go")
	if err := os.WriteFile(f, []byte("independent edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := n.restoreSave(true); err == nil || !strings.Contains(err.Error(), "工作区") {
		t.Fatalf("stale review: %v", err)
	}
	if b, _ := os.ReadFile(f); string(b) != "independent edit" || n.sessionState() != core.StateRepoOpen {
		t.Fatal("failed resume mutated project")
	}
	if err := os.WriteFile(n.savePath(true), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := n.restoreSave(true); err == nil {
		t.Fatal("accepted broken save")
	}
}

func TestReviewSaveProtectsPartialKeep(t *testing.T) {
	m := savedReviewModel(t)
	if err := m.session.DecideChange("add.go", -1, true); err != nil {
		t.Fatal(err)
	}
	m.recordTask(core.StateReviewing)
	if err := m.writeSave(true); err != nil {
		t.Fatal(err)
	}
	n := restartModel(t, m)
	if err := n.restoreSave(true); err != nil {
		t.Fatal(err)
	}
	if !n.session.HasAccepted() || n.session.Review().Round != 1 || len(n.session.Review().Files) != 1 {
		t.Fatal("lost partial decision")
	}
	n.Revert()
	data, err := os.ReadFile(filepath.Join(n.repoPath, "add.go"))
	if err != nil || !strings.Contains(string(data), "Sub(") || n.sessionState() != core.StateReverted {
		t.Fatal("lost accepted file")
	}
}

func TestSaveScopeAndSensitiveEdits(t *testing.T) {
	m := workspaceModel(t)
	m.draft = "not for another member"
	if err := m.writeSave(false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(m.savePath(false))
	if err != nil {
		t.Fatal(err)
	}
	m.SelectAgent("codex")
	if err := os.WriteFile(m.savePath(false), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.restoreSave(false); err == nil || m.draft != "" {
		t.Fatal("restored another member's draft")
	}
	m.SelectAgent("fake")
	key := "sk-1234567890-sample"
	f, err := os.OpenFile(filepath.Join(m.repoPath, "add.go"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n// " + key + "\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	ctx := context.Background()
	if err := m.session.DraftTask("test"); err != nil {
		t.Fatal(err)
	}
	if err := m.session.Plan(ctx); err != nil {
		t.Fatal(err)
	}
	if err := m.session.Confirm(ctx); err != nil {
		t.Fatal(err)
	}
	if err := m.writeSave(true); err == nil || !strings.Contains(err.Error(), "凭据") {
		t.Fatalf("sensitive save: %v", err)
	}
	if _, err := os.Stat(m.savePath(true)); !os.IsNotExist(err) {
		t.Fatal("preimage leaked")
	}
}
