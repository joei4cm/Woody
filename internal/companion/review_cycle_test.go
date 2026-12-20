package companion

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

func TestReviewCyclePhone(t *testing.T) {
	for _, tag := range locale.Tags() {
		t.Run(tag, func(t *testing.T) {
			m, h := reviewFixture()
			w := h.view.Work
			w.Members = []link.Member{{ID: "qa", Name: "Mira", Model: "review"}}
			r := w.Review
			r.CanLoop, r.CanInspect = true, true
			r.Reviewers = []string{"qa"}
			tt := ui.NewTester(m.View, 320, 660)
			tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
			tt.SetLocale(tag)
			tt.Frame()
			tt.Frame()
			click := func(key string) {
				t.Helper()
				name := locale.Text(tag, key)
				b, ok := tt.AccessByRole(ui.RoleButton, name)
				if !ok || b.Offscreen || b.Bounds.H < 48 || b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > 321 {
					t.Fatalf("%s %v", key, b.Bounds)
				}
				if err := tt.Click(name); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
			}
			click("独立复核")
			click("自动返修")
			if h.pending == nil || h.pending.Target != "qa" || h.pending.Kind != "reviewLoop" || h.busy {
				t.Fatal("no confirmation")
			}
			click("取消")
			w.Loop = &link.RepairLoop{Active: true, Writer: "Lin", Reviewer: "Mira", Stage: "review", Round: 1}
			tt.Frame()
			tt.Frame()
			if h.attention() || h.taskStateLabel() != "自动返修" {
				t.Fatal("asked for acceptance during repair")
			}
			click("停止返修")
			if h.pending == nil || h.pending.Kind != "stopLoop" || h.busy {
				t.Fatal("cannot stop")
			}
		})
	}
}
