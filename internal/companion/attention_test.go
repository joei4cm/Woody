package companion

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

func TestPendingTools(t *testing.T) {
	for _, width := range []int{360, 390, 1024} {
		m, a, b := pairedTask()
		m.selected = nil
		a.view.State = "running"
		a.view.CanConfirm = false
		a.view.Work.Permission = &link.ToolRequest{ID: "one", Title: "Update schedule", Kind: "edit", Input: "plan.go"}
		a.permissionUntil = time.Now().Add(time.Minute)
		tt := ui.NewTester(func(c *ui.Context) { a.next = time.Now().Add(time.Hour); m.View(c) }, width, 800)
		tt.Frame()
		click := func(s string) {
			t.Helper()
			if err := tt.Click(s); err != nil {
				t.Fatalf("width %d %s %v %v", width, s, err, tt.Texts())
			}
			tt.Frame()
		}
		click("待处理 1")
		if tt.HasText(b.view.Project) {
			t.Fatal("filter still shows idle host")
		}
		click(a.client.Endpoint)
		click("仅允许一次")
		if a.pending == nil || a.pending.Target != "one" || a.busy {
			t.Fatal("confirmation missing")
		}
		click("取消")
		if a.pending != nil {
			t.Fatal("cancel failed")
		}
		click("拒绝")
		a.view.Work.Permission.ID = "two"
		tt.Frame()
		if a.pending != nil {
			t.Fatal("stale decision survived")
		}
	}
}

func TestMobileToolPreview(t *testing.T) {
	m, a, _ := pairedTask()
	a.tab, a.panel, a.ext, a.tool = settings, "extensions", "0", "create"
	w := a.view.Work
	w.Ready, w.Service = true, "0"
	w.Extensions = []link.Extension{{ID: "0", Address: "https://tasks.example", Name: "Tasks", Kind: "MCP"}}
	w.Tools = []link.Tool{{Name: "create"}}
	a.args = "[]"
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	if !tt.HasText("参数必须是 JSON 对象，最多 32 KB") {
		t.Fatal("invalid arguments not caught")
	}
	a.args = "{\n\"name\":\"demo\",\n\"tag\":\"private\",\n\"notify\":true\n}"
	tt.Frame()
	if err := tt.Click("调用工具"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pending == nil || !tt.HasText("Tasks · https://tasks.example") || a.pending.Text != a.args || !tt.HasText(a.args) || a.busy {
		t.Fatal("incomplete confirmation", tt.Texts())
	}
}

func TestToolLanguages(t *testing.T) {
	m, a, _ := pairedTask()
	a.view.Work.Permission = &link.ToolRequest{ID: "t", Kind: "edit", Title: "example", Input: "schedule.go"}
	a.permissionUntil = time.Now().Add(time.Minute)
	tt := ui.NewTester(m.View, 360, 720)
	for _, lang := range locale.Tags() {
		tt.SetLocale(lang)
		if lang == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		tt.Frame()
		for _, label := range []string{"拒绝", "仅允许一次"} {
			b, ok := tt.Find(locale.Text(lang, label))
			if !ok || b.W < 26 || b.H < 40 || b.X < 0 || b.X+b.W > 361 || b.Y+b.H > 721 {
				t.Errorf("%s %s unreachable %+v", lang, label, b)
			}
		}
	}
}
