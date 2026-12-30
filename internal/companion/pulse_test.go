package companion

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
)

func TestTaskPulse(t *testing.T) {
	m, h := uxHost()
	h.tab = task
	v := &h.view
	v.Goal = "修复支付回调重试时的重复入账，补齐并发测试"
	v.State = "running"
	v.Steps = []link.Step{{Title: "核对回调入口", Status: "done"}, {Title: "修复幂等判断", Status: "done"}, {Title: "验证并发重试", Status: "started"}, {Title: "复核交付内容", Status: "pending"}}
	w := v.Work
	w.Ready = false
	now := time.Now().UnixMilli()
	w.Timeline = []link.TimelineItem{
		{Name: "分析代码引用", At: now - 54000, Duration: 612, Status: "done"},
		{Name: "↳ read_file", Detail: "payments/handler.go", At: now - 51500, Duration: 111, Status: "done"},
		{Name: "↳ read_file", Detail: "payments/handler_test.go", At: now - 50700, Duration: 231, Status: "done"},
		{Name: "运行验证", Detail: "TestDuplicateCallback", At: now - 49000, Duration: 3720, Status: "failed"},
		{Name: "↳ edit", Detail: "payments/handler.go", At: now - 34300, Duration: 250, Status: "done"},
		{Name: "重新验证", At: now - 12000, Status: "started"},
	}
	tt := uxScreens(t, m, "execution")
	tt.SetSize(320, 760)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
		tt.Frame()
	}
	click("失败")
	if !tt.HasText("TestDuplicateCallback") || tt.HasText("edit") {
		t.Fatal("failure filter", tt.Texts())
	}
	click("工具调用")
	if !tt.HasText("edit") || tt.HasText("TestDuplicateCallback") {
		t.Fatal("tool filter", tt.Texts())
	}
	click("全部")
	h.history = "协作板"
	w.Tasks = []link.Task{
		{ID: "d", State: "kept", Owner: "Mika", Goal: "为结算页增加订单摘要"},
		{ID: "b", State: "blocked", Owner: "Kai", Goal: "部署预览环境", Issue: 94},
		{ID: "r", State: "reviewing", Owner: "Lin", Goal: "补齐并发测试", Pull: 62},
		{ID: "f", State: "review-findings", Owner: "Kai", Goal: "核对退款重试策略", Pull: 60},
		{ID: "x", State: "running", Owner: "Mika", Goal: v.Goal},
	}
	tt = uxScreens(t, m, "project")
	tt.SetSize(320, 760)
	tt.Frame()
	tt.Frame()
	click("下一个待处理任务")
	if h.pendingID != "f" || !tt.HasText("2 / 3") {
		t.Fatal(h.pendingID, tt.Texts())
	}
	w.Tasks[0], w.Tasks[3] = w.Tasks[3], w.Tasks[0]
	tt.Frame()
	if !tt.HasText("1 / 3") {
		t.Fatal("focus lost when records changed", tt.Texts())
	}
	click("核对退款重试策略")
	if h.focusedTask != "f" || h.pending != nil || h.outstanding != nil {
		t.Fatal("history navigation changed live work", h.focusedTask)
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	click("需关注")
	if !tt.HasText("核对退款重试策略") || tt.HasText("补齐并发测试") {
		t.Fatal(tt.Texts())
	}
	click("全部")
	w.Tasks = w.Tasks[1:]
	tt.Frame()
	tt.Frame()
	if h.pendingID != "" || !tt.HasText("1 / 2") {
		t.Fatal("missing fallback", tt.Texts())
	}
}

func TestMemberPolicyDraft(t *testing.T) {
	m, h := uxHost()
	w := h.view.Work
	profile := w.Members[0]
	h.panel, h.editor, h.source, h.editVersion = "edit", &profile, profile.ID, w.Revision
	tt := ui.NewTester(m.View, 390, 740)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if !tt.HasText("确认后编辑") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("允许模型编辑引用文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("只读对话") || !w.Members[0].Edit {
		t.Fatal("draft edited saved profile")
	}
	w.Members = append(w.Members, link.Member{ID: "alt", CLI: true, ACP: true, ToolPolicy: "scope", Source: "opencode", Name: "Kai"})
	h.source = "alt"
	selectMemberSource(h)
	tt.Frame()
	if h.editor.Edit || !tt.HasText("ACP · 逐次确认") || h.editor.Source != "opencode" || h.editor.Name != "Mika" {
		t.Fatal("copied elevated policy or identity", tt.Texts())
	}
	h.source = "preset:anthropic"
	selectMemberSource(h)
	if h.editor.Source != "anthropic" || h.editor.ToolPolicy != "" || h.editor.ACP || h.editor.CLI || h.editor.Edit {
		t.Fatal("old source survived")
	}
}
