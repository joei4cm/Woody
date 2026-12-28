package assets

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// Selection stays local. Only the authored path, never the currently
// selected marker or a running playhead, participates in canvas sync.
func keyframePanel(c *ui.Context, h float32, id int, curves bool, track *workflow.Track, tab func(string, bool, bool) bool, slider func(string, *int, int, int)) {
	t := c.Theme()
	tr := func(s string) string { return locale.T(c, s) }
	m := &track.Motion
	panel := Enter(c, ui.Column(c.Key(id))).Gap(3)
	at := ui.Local(panel, "marker", func() int { return 2 })
	if *at == 1 && m.At == 0 {
		*at = 2
	}
	editor := ui.Local(panel, "curve", func() curveEditor { return curveEditor{} })
	panel.Children(func() {
		if curves && editor.Open {
			editor.edit(c, h, m, tab, slider)
			return
		}
		ui.Row(c).Gap(3).Children(func() {
			if tab("首帧", *at == 0, false) {
				*at = 0
			}
			if m.At == 0 {
				if tab("添加中间帧", false, false) {
					m.At = 50
					m.Tail = m.Curve
					m.Via = workflow.InsetPoint{X: (m.From.X + m.To.X) / 2, Y: (m.From.Y + m.To.Y) / 2}
					*at = 1
				}
			} else if tab("中间帧", *at == 1, false) {
				*at = 1
			}
			if tab("末帧", *at == 2, false) {
				*at = 2
			}
			label := tr("关闭动画")
			close := Control(c).Size(h, h).Radius(7).Center().Label(label).Tooltip(label)
			close.Children(func() { PressIcon(c, close, cutRemove).TextColor(t.TextMuted) })
			if close.Clicked() {
				*m = workflow.Motion{}
				*at = 2
			}
		})
		if !m.Enabled {
			return
		}
		point := []*workflow.InsetPoint{&m.From, &m.Via, &m.To}[*at]
		pad := ui.Box(c).Label(tr("移动关键帧")).Height(max(96, h*2.6)).Radius(8).Background(t.Accent.Alpha(.055)).Clip()
		r := pad.Bounds()
		const edge = float32(13)
		x, y, over := pad.PointerPosition()
		_, _, held := pad.Dragged()
		if r.W > 2*edge && r.H > 2*edge && (held || over && (pad.Clicked() || pad.Pressed())) {
			coordinate := func(v, size float32) int { return max(0, min(100, int((v-edge)*100/(size-2*edge)+.5))) }
			*point = workflow.InsetPoint{X: coordinate(x, r.W), Y: coordinate(y, r.H)}
		}
		// The pad maps all allowable placements, not the output image. Equally
		// spaced time marks show how the easing changes velocity along each leg.
		state, selected := *track, *at
		pad.Draw(func(p *ui.Painter, r ui.Rect) {
			w, h := r.W-2*edge, r.H-2*edge
			if w <= 0 || h <= 0 {
				return
			}
			ox, oy := r.X+edge, r.Y+edge
			dot := func(x, y, radius float32, color ui.Color) {
				p.Fill(ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}, color, radius)
			}
			for i := range 5 {
				x, y := ox+w*float32(i)/4, oy+h*float32(i)/4
				p.Line(x, oy, x, oy+h, 1, t.TextMuted.Alpha(.12))
				p.Line(ox, y, ox+w, y, 1, t.TextMuted.Alpha(.12))
			}
			motion := state.Motion
			keys := [3]workflow.InsetPoint{motion.From, motion.Via, motion.To}
			xy := func(k int) (float32, float32) { return ox + w*float32(keys[k].X)/100, oy + h*float32(keys[k].Y)/100 }
			a, b := xy(0)
			for _, i := range []int{1, 2} {
				if i == 1 && motion.At == 0 {
					continue
				}
				x, y := xy(i)
				p.StrokePolyline([][2]float32{{a, b}, {x, y}}, 1.5, t.Accent.Alpha(.52))
				if length := float32(math.Hypot(float64(x-a), float64(y-b))); length > 40 {
					dx, dy := (x-a)/length, (y-b)/length
					u, v := a+(x-a)*.6, b+(y-b)*.6
					p.StrokePolyline([][2]float32{{u - 5*dx - 3*dy, v - 5*dy + 3*dx}, {u, v}, {u - 5*dx + 3*dy, v - 5*dy - 3*dx}}, 1.7, t.Accent)
				}
				a, b = x, y
			}
			for i := 1; i < 16; i++ {
				u, v := state.Position(float64(i) / 16)
				dot(ox+w*float32(u), oy+h*float32(v), 1.7, t.Accent)
			}
			for _, i := range []int{0, 1, 2} {
				if i == 1 && motion.At == 0 {
					continue
				}
				x, y := xy(i)
				dot(x, y, 5, t.Accent)
				dot(x, y, 3, t.Surface)
				if i == selected {
					dot(x, y, 11, t.Accent.Alpha(.17))
					dot(x, y, 7, t.Accent)
					dot(x, y, 3, t.Surface)
				}
			}
		})
		precise := ui.Local(panel, "fine", func() bool { return false })
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if curves {
				if curveButton(c, h, m.CustomCurve()) {
					*editor = curveEditor{Open: true, Mark: .5, Tail: m.At != 0 && *at == 2}
				}
			} else {
				ui.Text(c, tr("移动关键帧")).FontSize(12).TextColor(t.TextMuted).SingleLine().Shrink(1)
			}
			ui.Spacer(c)
			name := tr("精确定位")
			b := Control(c).Height(h).Label(name).Tooltip(name).Center().Radius(7).Padding(0, 8)
			Selection(c, b, b, *precise)
			b.Children(func() {
				ui.Text(c, fmt.Sprintf("X %d%%    Y %d%%", point.X, point.Y)).FontSize(12).TextColor(t.Accent).FontFeatures("tnum")
				degrees := float32(90)
				if *precise {
					degrees = -90
				}
				PressIcon(c, b, cutNext).Rotate(degrees).TextColor(t.Accent)
			})
			if b.Clicked() {
				*precise = !*precise
			}
		})
		if *precise {
			Enter(c, ui.Column(c)).Children(func() {
				slider("X", &point.X, 0, 100)
				slider("Y", &point.Y, 0, 100)
			})
		}
		if track.Width == 100 {
			ui.Text(c, tr("缩小画中画后可见移动效果")).FontSize(12).TextColor(t.Warning)
		}
		if *at == 1 {
			ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Children(func() { slider("时刻", &m.At, 5, 95) })
				name := tr("移除")
				b := Control(c).Label(name).Tooltip(name).Size(h, h).Radius(7).Center()
				b.Children(func() { PressIcon(c, b, shelfDrop).TextColor(t.TextMuted) })
				if b.Clicked() {
					m.At, m.Via, m.Tail = 0, workflow.InsetPoint{}, workflow.Easing{}
					*at = 2
				}
			})
		}
	})
}
