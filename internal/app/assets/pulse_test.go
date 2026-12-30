package assets

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

func TestActivityTargets(t *testing.T) {
	records := []PendingRecord{{ID: "a", Goal: "A", State: "failed"}, {ID: "b", Goal: "B", State: "reviewing"}}
	items := []link.TimelineItem{{Name: "↳ read", Status: "failed"}, {Name: "verify", Status: "passed"}}
	var expanded, choice string
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			PendingFocus(c, records, &choice, true)
			Timeline(c, items, &expanded, true)
		})
	}, 320, 740)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.3, HighContrast: true, ReduceMotion: true})
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		tt.SetDirection(ui.LeftToRight)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		}
		tt.Frame()
		tt.Frame()
		for _, key := range []string{"上一个待处理任务", "下一个待处理任务", "全部", "失败", "工具调用"} {
			role := ui.RoleRadio
			if strings.HasSuffix(key, "任务") {
				role = ui.RoleButton
			}
			b, ok := tt.AccessByRole(role, locale.Text(tag, key))
			if !ok || b.Bounds.H < 47.9 || b.Bounds.W < 47.9 || b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > 320.5 {
				t.Errorf("%s %s: %+v", tag, key, b.Bounds)
			}
		}
	}
}

func TestActivityRollupBoundaries(t *testing.T) {
	if stepDuration(7200345) != "2:00:00" || stepDuration(255) != "255 ms" {
		t.Fatal("inconsistent duration")
	}
	items := []link.TimelineItem{
		{Name: "↳ read", At: 50, Status: "done", Detail: "first"},
		{Name: "check", At: 50, Status: "failed"},
		{Name: "↳ read", At: 50, Status: "done", Detail: "last"},
		{Name: "other", At: 50, Status: "unknown"},
	}
	var expanded string
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { Timeline(c, items, &expanded, false) })
	}, 500, 580)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if !tt.HasText("未验证") {
		t.Fatal("unknown status reported as success")
	}
	if err := tt.Click("工具调用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if err := tt.Click("↳ read · 已完成"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	tt.Frame()
	if tt.HasText("first") || !tt.HasText("last") || tt.HasText("check") {
		t.Fatal("hidden failure merged separate calls", tt.Texts())
	}
}
