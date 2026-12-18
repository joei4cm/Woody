package companion

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

func TestLocalizedControls(t *testing.T) {
	for _, width := range []int{320, 820} {
		w := &link.Workbench{Ready: true, Revision: "v1", Member: "dev", CanChat: true, Members: []link.Member{{ID: "dev", Name: "项目", Reader: true}}}
		h := &host{client: link.Client{Endpoint: "https://demo.ts.net"}, view: link.Snapshot{Project: "项目", Branch: "main", State: "repo-open", Work: w, Control: true}, next: time.Now().Add(time.Hour)}
		m := &Model{hosts: []*host{h}, selected: h}
		tt := ui.NewTester(m.View, width, 700)
		for _, tag := range locale.Tags() {
			tt.SetLocale(tag)
			if tag == "ar" {
				tt.SetDirection(ui.RightToLeft)
			}
			tt.Frame()
			reachable := func(text string) {
				t.Helper()
				r, ok := tt.Find(text)
				if !ok || r.X < 0 || r.X+r.W > float32(width+1) || r.Y < 0 || r.Y+r.H > 701 || r.W < 36 || r.H < 38 {
					t.Fatalf("%s %d %q unreachable %+v", tag, width, text, r)
				}
			}
			for _, name := range tabs {
				reachable(locale.Text(tag, name))
			}
			settings := locale.Text(tag, "设置")
			if err := tt.Click(settings); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if h.tab != 3 {
				t.Fatalf("%s: wrong destination", tag)
			}
			h.confirm(link.Operation{Kind: "revert"})
			tt.Frame()
			cancel := locale.Text(tag, "取消")
			reachable(cancel)
			confirm := locale.Text(tag, "确认") + " · " + locale.Text(tag, "回退变更")
			if tag == "zh-Hans" || tag == "zh-Hant" {
				confirm = locale.Text(tag, "确认") + locale.Text(tag, "回退变更")
			}
			reachable(confirm)
			if err := tt.Click(cancel); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if h.pending != nil || h.busy || h.view.Project != "项目" {
				t.Fatal("cancel changed host state")
			}
			h.goTo(0)
			m.open = true
			tt.Frame()
			if err := tt.Click(locale.Text(tag, "字体与间距")); err != nil {
				t.Fatalf("%s %d: %v", tag, width, err)
			}
			tt.Frame()
			for _, key := range []string{"界面字体", "中文字体", "等宽字体", "代码字号", "按钮字距"} {
				info, ok := tt.AccessByRole(ui.RolePopUpButton, locale.Text(tag, key))
				r := info.Bounds
				if !ok || r.W < 44 || r.H < 38 || r.X < 0 || r.X+r.W > float32(width+1) || r.Y < 0 || r.Y+r.H > 701 {
					t.Fatalf("%s %d %s unreachable %+v", tag, width, key, info)
				}
			}
			done, ok := tt.AccessByRole(ui.RoleButton, locale.Text(tag, "完成"))
			r := done.Bounds
			if !ok || r.H < 38 || r.W < 44 || r.Y+r.H > 701 {
				t.Fatalf("%s %d done button unreachable %+v", tag, width, r)
			}
			tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			tt.Frame()
			if m.open || m.typePicker.Open {
				t.Fatal("typography dialog still open")
			}
		}
	}
}
