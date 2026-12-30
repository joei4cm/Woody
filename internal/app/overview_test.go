package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/locale"
	"woody/internal/testui"
	"woody/internal/workspace"
)

func TestProjectOverviewDrilldown(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageOverview
	m.taskRecords = []workspace.TaskRecord{
		{ID: "review", Status: "reviewing", Description: "Review callback", Parts: []workspace.Part{{Goal: "Check ID", Status: "assembled"}}},
		{ID: "done", Status: "kept", Description: "Fix index"},
	}
	counts := projectCounts(m.projectTasks())
	if counts[2] != 1 || counts[3] != 1 {
		t.Fatal("subtasks counted twice", counts)
	}
	b := m.brief()
	b.Goal = "Unsaved"
	tt := ui.NewTester(m.View, 1180, 800)
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "woody-project")
	// The matching task now carries the same status text as the filter.
	// Exercise the summary button, not the first text label on the page.
	filter, ok := tt.AccessByRole(ui.RoleButton, "待验收")
	if !ok {
		t.Fatal("missing acceptance filter")
	}
	r := filter.Bounds
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if b.tab != 2 || b.filter != "待验收" || tt.HasText("Fix index") || !tt.HasText("Review callback") {
		t.Fatalf("wrong project filter: %+v", b)
	}
	clickSave(t, tt, "Review callback")
	if m.page != pageBoard || m.boardDetail != "review" || !tt.HasText("任务详情") {
		t.Fatal("missing board detail")
	}
	clickSave(t, tt, "项目概览", "开发与验收")
	if m.page != pageOverview || b.filter != "" || !tt.HasText("Fix index") {
		t.Fatal("lost overview navigation")
	}
	clickSave(t, tt, "交付物", "封装与发布")
	if b.tab != 3 || m.page != pageOverview || b.Goal != "Unsaved" {
		t.Fatal("release navigation changed the brief")
	}
}

func TestProjectOverviewPanelsAndAgent(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageOverview
	tt := ui.NewTester(m.View, 1240, 820)
	tt.Frame()
	pane := &m.panels().Secondary
	r, ok := tt.Find("调整任务摘要")
	if !ok {
		t.Fatal("no summary grip")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Press(x, y)
	tt.Move(x-33, y)
	tt.Frame()
	tt.Release(x-33, y)
	tt.Frame()
	if pane.Size <= 268 {
		t.Fatal("summary did not grow", pane.Size)
	}
	clickSave(t, tt, "收起 · 任务摘要")
	if !pane.Hidden || tt.HasText("项目工作组") {
		t.Fatal("summary not hidden")
	}
	m.loadLayout()
	if !m.panels().Secondary.Hidden || m.panels().Secondary.Size <= 268 {
		t.Fatal("panel dimensions lost")
	}
	clickSave(t, tt, "展开 · 任务摘要", "支付服务组")
	if m.page != pageDM || !m.inRoom || !m.dispatchWorkgroup {
		t.Fatal("team not selected")
	}
	clickSave(t, tt, "项目视图", "开始对话 · 测试工程师")
	if m.page != pageDM || m.inRoom || m.dispatchWorkgroup || m.selectedID != "provider:qa" || m.session.Task() != nil {
		t.Fatal("direct conversation did not select the right agent")
	}
}

func TestProjectToolbarLanguages(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageBoard
	m.projects[0].Name = "long-repository-name-with-a-prefix"
	m.taskRecords = []workspace.TaskRecord{{ID: "active", Description: "task", Status: "running"}}
	m.typePicker.Active.Tracking = 2
	tt := ui.NewTester(m.View, 800, 620)
	for _, lang := range locale.Tags() {
		tt.SetLocale(lang)
		if lang == "ar" {
			tt.SetDirection(ui.RightToLeft)
		}
		tt.Frame()
		for _, label := range []string{"全部", "未完成", "协作画布", "拆分任务"} {
			a, ok := tt.AccessByRole(ui.RoleButton, locale.Text(lang, label))
			r := a.Bounds
			if !ok || r.W < 24 || r.H < 24 || r.X < 0 || r.X+r.W > 801 {
				t.Errorf("%s %q unreachable: %+v", lang, label, r)
			}
		}
	}
}

func TestBriefSummaryPreservesEdits(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageOverview
	m.taskRecords = []workspace.TaskRecord{{ID: "record", Description: "Inspect review", Status: "reviewing"}}
	b := m.brief()
	b.Goal = "Goal"
	b.Acceptance = "Verify"
	tt := ui.NewTester(m.View, 1180, 800)
	tt.Frame()
	if !tt.HasText("Inspect review") || !tt.HasText("Verify") {
		t.Fatal("brief or recent task absent")
	}
	clickSave(t, tt, "编辑")
	b.Goal = "New goal"
	clickSave(t, tt, "收起")
	if !tt.HasText("New goal") || m.session.Task() != nil {
		t.Fatal("collapsing the brief discarded the draft or started work")
	}
	clickSave(t, tt, "保存到本机")
	m.briefs = nil
	if m.brief().Goal != "New goal" || m.brief().Acceptance != "Verify" {
		t.Fatal("saved brief changed")
	}
}

func TestProjectAttention(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageOverview
	m.taskRecords = []workspace.TaskRecord{
		{ID: "kept", Status: "kept", Description: "完成登录页"},
		{ID: "review", Status: "reviewing", Description: "复核数据迁移"},
		{ID: "fail", Status: "failed", Description: "修复支付回调"},
		{ID: "blocked", Status: "blocked", Description: "部署测试环境"},
		{ID: "cancelled", Status: "cancelled", Description: "旧版打包"},
	}
	tt := ui.NewTester(m.View, 1180, 800)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "woody-attention")
	if !slices.Equal(pendingRecords(m.taskRecords), []int{2, 3, 1}) || projectCounts(m.taskRecords)[4] != 1 {
		t.Fatal("unresolved work reported as closed")
	}
	clickSave(t, tt, "需关注")
	if !tt.HasText("部署测试环境") || !tt.HasText("修复支付回调") || tt.HasText("旧版打包") || tt.HasText("完成登录页") {
		t.Fatal("attention filter includes the wrong records", tt.Texts())
	}
	clickSave(t, tt, "需求定义", "修复支付回调")
	if m.page != pageBoard || m.boardDetail != "fail" || m.session.Task() != nil {
		t.Fatal("should only open the record")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	clickSave(t, tt, "未完成")
	if tt.HasText("完成登录页") || tt.HasText("旧版打包") || !tt.HasText("修复支付回调") || !tt.HasText("部署测试环境") {
		t.Fatal("unexpected unfinished tasks", tt.Texts())
	}
}

func TestProjectPendingSelection(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageOverview
	m.taskRecords = []workspace.TaskRecord{
		{ID: "r", Status: "reviewing", Description: "Review", Pull: 26},
		{ID: "f", Status: "review-findings", Description: "Repair", Pull: 25},
	}
	tt := ui.NewTester(m.View, 1152, 740)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("1 / 2") || projectCounts(m.taskRecords)[5] != 1 {
		t.Fatal(tt.Texts())
	}
	clickSave(t, tt, "上一个待处理任务")
	tt.Frame()
	if m.brief().pendingID != "r" || m.page != pageOverview || m.session.Task() != nil {
		t.Fatal("changed live task")
	}
	clickSave(t, tt, "Review")
	if m.boardDetail != "r" || m.session.Task() != nil {
		t.Fatal("wrong record", m.boardDetail)
	}
}
