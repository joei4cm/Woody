package assets

import (
	"github.com/egoist/mygo/ui"
	"time"
	"woody/internal/locale"
)

var enlargeCanvas = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M14 4h6v6m0-6-7 7M10 20H4v-6m0 6 7-7"/></svg>`))
var restoreCanvas = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M20 10h-6V4m0 6 7-7M4 14h6v6m0-6-7 7"/></svg>`))

// CanvasFocus is local to the editor. It never changes layout preferences
// for the rest of the app or writes a camera position into a shared board.
func CanvasFocus(c *ui.Context, focused *bool, touch bool) {
	label, icon := locale.T(c, "专注画布"), enlargeCanvas
	if *focused {
		label, icon = locale.T(c, "退出专注画布"), restoreCanvas
	}
	side := float32(30)
	if touch {
		side = 48
	}
	b := Control(c).Size(side, side).Center().Label(label).Tooltip(label)
	b.Children(func() {
		if touch && !*focused {
			name := locale.T(c, "专注")
			width, _ := c.MeasureText(500, ui.Span{Text: name, Font: c.Theme().Font, Size: LabelSize(c, 11)})
			if width <= 44 {
				ui.Column(c).Center().Gap(2).Children(func() {
					face := Feedback(c, ui.Box(c).Size(34, 23).Center().Radius(7))
					fg := Selection(c, b, face, false)
					face.Children(func() { PressIcon(c, b, icon).TextColor(fg) })
					ui.Text(c, name).FontSize(LabelSize(c, 11)).TextColor(fg).SingleLine()
				})
				return
			}
		}
		face := Feedback(c, ui.Box(c).Size(28, 28).Center().Radius(9))
		fg := Selection(c, b, face, *focused)
		face.Children(func() { PressIcon(c, b, icon).TextColor(fg) })
	})
	if b.Clicked() {
		*focused = !*focused
		c.After(time.Millisecond)
	}
}
