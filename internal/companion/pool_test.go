package companion

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
	"woody/internal/link"
	"woody/internal/locale"
)

func TestPoolControls(t *testing.T) {
	for _, width := range []int{320, 390, 820} {
		m, a, b := pairedTask()
		a.tab = settings
		a.panel = "pool"
		a.view.State = "repo-open"
		a.view.CanConfirm = false
		a.view.Work.Ready = true
		b.view.Work.Node = "node"
		a.view.Work.Cluster = &link.Cluster{Nodes: []link.Machine{{Name: "home.ts.net", Node: "node", Until: time.Now().Add(time.Hour), Online: true, Ready: true, Project: "work", Platform: "linux/arm64", Writers: []link.Preset{{Name: "Mira · Codex", ID: "test"}}}}}
		tt := ui.NewTester(m.View, width, 844)
		for _, tag := range locale.Tags() {
			tt.SetLocale(tag)
			tt.SetDirection(ui.LeftToRight)
			if tag == "ar" {
				tt.SetDirection(ui.RightToLeft)
			}
			tt.Frame()
			for _, name := range []string{"返回", "撤销"} {
				label := locale.Text(tag, name)
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.X+r.W > float32(width+1) || r.Y+r.H > 844 || r.H < 38 {
					t.Fatalf("%s %d %s %+v", tag, width, label, r)
				}
			}
		}
	}
}
