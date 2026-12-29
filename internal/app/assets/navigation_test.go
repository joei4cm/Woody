package assets

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

func TestCraftNarrowNavigation(t *testing.T) {
	for _, tag := range locale.Tags() {
		t.Run(tag, func(t *testing.T) {
			picked := -1
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Padding(12).Children(func() {
					if i := ExecutionOrder(c, [][]int{{0, 1, 2, 3, 4, 5}}, 2, true, func(i int) string { return "scope" }); i >= 0 {
						picked = i
					}
					ReadingRail(c, &ReadingPoint{Visible: 30}, TurnStarts(520), true)
				})
			}, 320, 550)
			tt.SetLocale(tag)
			tt.SetDark(true)
			tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
			for range 4 {
				tt.Frame()
			}
			check := func(label string) {
				t.Helper()
				b, ok := tt.AccessByRole(ui.RoleButton, label)
				if !ok || b.Offscreen || b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > 320.5 || b.Bounds.H < 48 || b.Bounds.W < 48 {
					t.Fatalf("%s unreachable: %+v", label, b.Bounds)
				}
			}
			for i := 1; i <= 6; i++ {
				name := fmt.Sprintf("%s · %02d", locale.Text(tag, "执行顺序"), i)
				check(name)
				if i == 6 {
					if err := tt.Click(name); err != nil {
						t.Fatal(err)
					}
					tt.Frame()
					if picked != 5 {
						t.Fatal("unreachable module")
					}
				}
			}
			check(locale.Text(tag, "回到最新"))
		})
	}
}
