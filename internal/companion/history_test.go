package companion

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/testui"
)

func TestHistoryNavigation(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	h.tab = task
	h.history = "协作板"
	h.view.Work.Tasks = []link.Task{
		{ID: "a", Goal: "Old goal", Owner: "Alice", State: "kept", Issue: 12},
		{ID: "b", Goal: "Review gateway", Owner: "Kevin", State: "reviewing", Issue: 12, Pull: 21, Parts: []link.Part{{Member: "Casey", Goal: "Refund", Status: "waiting"}}},
	}
	f := h.formFor()
	f.text = "Original"
	f.mode = "ask"
	tt := ui.NewTester(m.View, 360, 760)
	tt.Frame()
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
	}
	click("待验收")
	if tt.HasText("Old goal") || !tt.HasText("Review gateway") {
		t.Fatal("review filter")
	}
	h.filter = "casey #21"
	tt.Frame()
	if !tt.HasText("Review gateway") {
		t.Fatal("search by subtask and PR")
	}
	for _, b := range tt.AccessAll() {
		if b.Role == ui.RoleButton && strings.HasPrefix(b.Name, "Review gateway") {
			tt.ClickAt(b.Bounds.X+15, b.Bounds.Y+15)
			break
		}
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("任务详情") || h.focusedTask != "b" {
		t.Fatal("detail missing")
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if h.focusedTask != "" || h.filter != "casey #21" || h.taskFilter != "待验收" {
		t.Fatal("lost filter")
	}
	h.focusedTask = "b"
	tt.Frame()
	click("追加到草稿")
	if h.tab != chat || f.text != "Original\nReview gateway" || f.mode != "ask" || h.busy {
		t.Fatalf("draft %q mode %s", f.text, f.mode)
	}
}

func TestHistoryReuse(t *testing.T) {
	_, _, h := pairedTask()
	w := h.view.Work
	f := h.formFor()
	f.text = "first"
	f.separate("aside", "other", "question", "")
	h.reuseGoal("second")
	if f.saved == nil || f.mode != "aside" || f.text != "question\nsecond" || f.saved.text != "first" {
		t.Fatal("nested draft lost")
	}
	w.InRoom = true
	h.goal = "agenda"
	h.reuseGoal("next")
	if h.goal != "agenda\nnext" || h.tab != collab {
		t.Fatal("team draft overwritten")
	}
	w.Ready = false
	h.reuseGoal("ignore")
	if h.goal != "agenda\nnext" {
		t.Fatal("busy host accepted a draft")
	}
}

func TestHistoryPull(t *testing.T) {
	m, h := gitExample(true)
	// Keep the fake GitHub client offline.
	h.hub.sending = true
	h.history = "协作板"
	h.focusedTask = "review"
	h.view.Work.Tasks = []link.Task{{ID: "review", Goal: "Draft fix", Issue: 7, Pull: 32, State: "reviewing"}}
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	if err := tt.Click("PR #32"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if h.history != "GitHub" || !h.hub.jumpPull || h.hub.jump != 32 {
		t.Fatal("wrong target", h.history, h.hub.jumpPull, h.hub.jump, tt.Texts())
	}
	m.backGitHub(h, false)
	if h.history != "协作板" || h.focusedTask != "review" {
		t.Fatal("lost original record")
	}
}

func TestHistoryAttention(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	h.tab, h.history = task, "协作板"
	h.view.Work.Tasks = []link.Task{
		{ID: "k", Goal: "完成登录页", State: "kept"},
		{ID: "b", Goal: "部署测试环境", State: "blocked", Owner: "Mika"},
		{ID: "f", Goal: "修复支付回调", State: "failed", Owner: "Kai"},
		{ID: "r", Goal: "迁移数据", State: "running"},
	}
	tt := ui.NewTester(m.View, 320, 718)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	for _, label := range []string{"未完成", "需关注"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
		tt.Frame()
		if tt.HasText("完成登录页") || !tt.HasText("修复支付回调") || !tt.HasText("部署测试环境") || tt.HasText("迁移数据") != (label == "未完成") {
			t.Fatal(label, tt.Texts())
		}
	}
	testui.Capture(t, tt, "bullseye-attention")
}
