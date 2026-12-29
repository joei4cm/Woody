package assets

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

// ExecutionOrder groups ready-at-the-same-time modules without promising
// worker capacity. Numbers always refer to editor IDs, not schedule indices.
func ExecutionOrder(c *ui.Context, waves [][]int, selected int, touch bool, goal func(int) string) int {
	t := c.Theme()
	result := -1
	side := float32(32)
	if touch {
		side = 48
	}
	title := locale.T(c, "执行顺序")
	ui.Row(c).Wrap().Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(12).TextColor(t.TextMuted).SingleLine().Shrink(1)
		for j, wave := range waves {
			ui.Row(c).AlignItems(ui.Center).Gap(4).Shrink(1).Children(func() {
				if j > 0 {
					Inline(c, nextChange).TextColor(t.TextMuted)
				}
				ui.Row(c).Wrap().Shrink(1).AlignItems(ui.Center).Children(func() {
					for k, i := range wave {
						if k > 0 {
							ui.Text(c, "+").FontSize(12).TextColor(t.TextMuted)
						}
						label := fmt.Sprintf("%s · %02d", title, i+1)
						b := Control(c).Key(i).Size(side, side).Label(label).Tooltip(label + "  " + goal(i)).Center()
						b.Children(func() {
							face := Feedback(c, ui.Box(c).Size(side-4, 25).Center().Radius(7).Background(t.TextMuted.Alpha(.09)))
							fg := Selection(c, b, face, i == selected)
							face.Children(func() {
								ui.Text(c, fmt.Sprintf("%02d", i+1)).SingleLine().FontFeatures("tnum").FontSize(12).FontWeight(600).TextColor(fg)
							})
						})
						if b.Clicked() {
							result = i
						}
					}
				})
			})
		}
	})
	return result
}

var stagePlan = Icon("plan")
var stageWork = Icon("agent-local")
var stageReview = Icon("scan")

func StageIcon(c *ui.Context, kind string) ui.Color {
	t := c.Theme()
	icon, tone := stageWork, t.Accent
	switch kind {
	case "规划":
		icon, tone = stagePlan, ui.Hex("#4264bd")
	case "复核":
		icon, tone = stageReview, ui.Hex("#8450b5")
	}
	if t.Dark && kind != "实现" {
		tone = tone.Mix(t.Text, .44)
	}
	if c.Preferences().HighContrast {
		tone = t.Text
	}
	Inline(c, icon).TextColor(tone)
	return tone
}
