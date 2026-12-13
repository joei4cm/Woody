package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/core"
	"woody/internal/workspace"
)

func TestFileSections(t *testing.T) {
	diff := "--- a/a file.go\n+++ b/a file.go\n@@ -1 +1 @@\n---old\n+++new\n" +
		"diff --git a/link b/link\nsymlink \"a\" -> \"b\"\n" +
		"--- a/b.go\n+++ b/b.go\n@@ -0,0 +1 @@\n+new\n"
	got := splitDiff(diff)
	if len(got) != 3 || got["a file.go"].added != 1 || got["a file.go"].removed != 1 || got["b.go"].added != 1 || got["link"].added != 0 || len(got["link"].lines) != 2 {
		t.Fatalf("wrong file sections: %#v", got)
	}
}

// Drive the real draft and keyboard paths. The existing headless task
// tests submit directly and cannot catch a disabled or obscured send action.
func TestTemplateReviewAndFocus(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	m := NewModel(t.TempDir() + "/providers.json")
	m.SetFixture(true)
	m.OpenRepo(fixture(t))
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.opening })
	if m.currentProjectID == "" {
		t.Fatal("opened repository not registered")
	}
	m.draft = "实现 Sub。"
	tt := ui.NewTester(m.View, 1024, 720)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("补充测试")
	if !strings.HasPrefix(m.draft, "实现 Sub。\n") || !strings.Contains(m.draft, "边界用例") {
		t.Fatal(m.draft)
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
	tt.Frame()
	if m.canSwitchRepo() {
		t.Fatal("switching repository would lose the pending plan")
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Key(ui.Cmd, ui.KeyEnter)
	if m.sessionState() != core.StatePlanned {
		t.Fatal("command palette allowed plan confirmation")
	}
	tt.Key(0, ui.KeyEscape)
	click("确认并执行")
	waitFor(t, func() bool { return m.sessionState() == core.StateReviewing })
	tt.Frame()
	if !tt.HasText("func Sub") || tt.HasText("func TestSub") || !tt.HasText("+2") {
		t.Fatalf("bad implementation diff: %v", tt.Texts())
	}
	click("add_test.go")
	if tt.HasText("func Sub") || !tt.HasText("func TestSub") || !tt.HasText("+6") {
		t.Fatal("file switch did not isolate test changes")
	}
	click("专注")
	if tt.HasText("执行成员") || !tt.HasText("保留改动") {
		t.Fatal("wrong panes in focus mode")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.HasText("执行成员") || !tt.HasText("func TestSub") {
		t.Fatal("leaving focus lost selected file")
	}
}

func TestBoardSearchAndReuse(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.SetFixture(true)
	m.OpenRepo(fixture(t))
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.opening })
	m.page = pageBoard
	m.draft = "已有草稿"
	m.workgroups = []workspace.Workgroup{{ID: "group", Name: "支付服务"}}
	m.taskRecords = []workspace.TaskRecord{
		{ID: "a", Description: "保留历史", AssigneeID: "Reviewer", Status: "kept"},
		{ID: "b", Description: "边界校验", WorkgroupID: "group", Status: "planned"},
	}
	tt := ui.NewTester(m.View, 1024, 720)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("未完成")
	if tt.HasText("保留历史") || !tt.HasText("边界校验") {
		t.Fatal("open filter included a closed task")
	}
	click("全部")
	r := fieldByPlaceholder(tt, "搜索任务、成员或工作组").Bounds
	tt.ClickAt(r.X+25, r.Y+12)
	tt.Type("支付")
	if !tt.HasText("边界校验") || tt.HasText("保留历史") {
		t.Fatal("workgroup search failed")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("reviewer")
	if tt.HasText("边界校验") || !tt.HasText("保留历史") {
		t.Fatal("assignee search failed")
	}
	click("保留历史")
	if !tt.HasText("任务详情") {
		t.Fatal("card did not open details")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("任务详情") || m.boardQuery != "reviewer" {
		t.Fatal("escape should preserve the query")
	}
	click("保留历史")
	click("追加到草稿")
	if m.page != pageDM || m.draft != "已有草稿\n保留历史" || m.session.Task() != nil {
		t.Fatal("reuse must append without sending")
	}
}

func TestRepositoryDraftsAndUnconfiguredAgent(t *testing.T) {
	t.Setenv("WOODY_FIXTURE", "")
	m := NewModel(t.TempDir() + "/providers.json")
	open := func(path string) {
		t.Helper()
		m.OpenRepo(path)
		waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.opening })
		if m.currentProjectID == "" || m.repoPath != path {
			t.Fatalf("repository not bound: %s", m.repoError)
		}
	}
	first, second := fixture(t), fixture(t)
	open(first)
	id := m.currentProjectID
	m.draft = "只对第一个仓库执行"
	tt := ui.NewTester(m.View, 1280, 800)
	tt.Key(ui.Cmd, ui.KeyEnter)
	if m.session.Task() != nil {
		t.Fatal("normal mode sent a task to an invisible fixture")
	}
	open(second)
	if m.currentProjectID == id || m.draft != "" {
		t.Fatal("old draft leaked into the next project")
	}
	open(first)
	if m.currentProjectID != id || m.draft != "只对第一个仓库执行" || len(m.projects) != 2 {
		t.Fatal("reopening failed to restore draft and identity")
	}
}
