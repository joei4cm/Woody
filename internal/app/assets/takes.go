package assets

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// The inspector owns these two already-decoded previews. The comparison
// surface never fetches other results or opens a full-resolution MP4.
type Take struct {
	Frames  Reel
	Image   ui.ImageSource
	Node    int
	Created time.Time
}

func CompareTakes(c *ui.Context, a, b Take, wide bool, height float32) {
	t := c.Theme()
	var panel ui.Element
	if wide {
		panel = ui.Row(c).Gap(10)
	} else {
		panel = ui.Column(c).Gap(8)
	}
	Enter(c, panel).Height(height).AlignItems(ui.Stretch).Children(func() {
		for i, item := range []Take{a, b} {
			tint := t.Accent
			if i == 1 {
				tint = t.TextMuted
			}
			ui.Column(c).Grow(1).Basis(0).Radius(10).Clip().Padding(7).Gap(6).Background(tint.Alpha(.06)).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(22).Height(20).Radius(5).Center().Background(tint.Alpha(.13)).Children(func() { ui.Text(c, []string{"A", "B"}[i]).FontSize(12).FontWeight(600).TextColor(tint) })
					ui.Text(c, fmt.Sprintf("%02d  ·  %s", item.Node, item.Created.Local().Format("01-02  15:04:05"))).FontSize(12).FontFeatures("tnum").SingleLine().Grow(1).Basis(0)
				})
				ui.Box(c).Grow(1).Basis(0).Clip().Radius(6).Children(func() { ui.Image(c, item.Image).Fill().Fit(ui.Contain) })
			})
		}
	})
}
