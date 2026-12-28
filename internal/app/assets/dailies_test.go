package assets

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/workflow"
)

func TestTrialPicker(t *testing.T) {
	for _, touch := range []bool{false, true} {
		var g workflow.Canvas
		g.Starter(2, "Coast")
		g.Image = "coast.safetensors"
		g.Nodes[1].Text = "Lighthouse"
		for _, i := range []int{2, 3} {
			g.SetModel(g.Nodes[i].ID, "svd_xt.safetensors")
		}
		r, _, err := g.Compile()
		if err != nil {
			t.Fatal(err)
		}
		var choice workflow.TrialChoice
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Gap(6).Children(func() {
				TrialPicker(c, r, &choice, touch, "local", "Mika", func(i int) int { return i + 1 })
			})
		}, 320, 520)
		tt.SetLocale("zh-Hans")
		pref := ui.Preferences{ReduceMotion: true}
		if touch {
			pref.Pointer = ui.PointerCoarse
		}
		tt.SetPreferences(pref)
		frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
		frame()
		click := func(label string) {
			t.Helper()
			if err := tt.Click(label); err != nil {
				t.Fatal(err, tt.Texts())
			}
			frame()
		}
		if choice.Node != 0 || !strings.Contains(strings.Join(tt.Texts(), " "), "#04") {
			t.Fatal(tt.Texts())
		}
		click("自动试片")
		if choice.Node != 3 || choice.Judge != "" {
			t.Fatal(choice)
		}
		click("Agent · 复核")
		if choice.Judge != "local" || !strings.Contains(strings.Join(tt.Texts(), " "), "可能计费") {
			t.Fatal(choice, tt.Texts())
		}
		click("自动试片")
		if choice != (workflow.TrialChoice{}) {
			t.Fatal("approval survived opt-out")
		}
	}
}
