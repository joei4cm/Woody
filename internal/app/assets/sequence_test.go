package assets

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"woody/internal/workflow"
)

func TestTimelineTouchOrder(t *testing.T) {
	var trims [workflow.MaxIdeas]workflow.Trim
	var order []int
	for i := range trims {
		order = append(order, i)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(12).Children(func() {
			var clips []TimelineClip
			for _, i := range order {
				clip := TimelineClip{ID: i + 1, Number: i + 1, Trim: &trims[i]}
				if i > 0 {
					clip.Model = workflow.SeedanceText
				}
				clips = append(clips, clip)
			}
			CutTimeline(c, true, clips, order, func(i int) { t.Fatal("accidental disconnect", i) })
		})
	}, 296, 480)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	point := func(i int) (float32, float32) {
		b, ok := tt.AccessByRole(ui.RoleButton, fmt.Sprintf("时间轴 · %02d", i))
		r := b.Bounds
		if !ok || r.X < 0 || r.X+r.W > 296 || r.W < 44 || r.H < 44 {
			t.Fatal("touch target", i, r)
		}
		return r.X + r.W/2, r.Y + r.H/2
	}
	for i := range trims {
		point(i + 1)
	}
	x, y := point(1)
	tx, ty := point(8)
	tt.FingerDown(x, y)
	tt.Frame()
	tt.FingerMove(tx, ty)
	tt.Frame()
	tt.FingerUp(tx, ty)
	frame()
	if order[7] != 0 || order[0] != 1 {
		t.Fatal("drag clip across rows", order)
	}
}
