package assets

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
	"woody/internal/workflow"
)

type curveEditor struct {
	Open, Tail, Fine, Holding, Scrub bool
	Mark                             float64
	Handle                           int
	Started                          time.Time
}

type curvePreset struct {
	name  string
	curve workflow.Easing
}

func bezier(x1, y1, x2, y2 int) workflow.Easing {
	return workflow.Easing{Bezier: true, P1: workflow.InsetPoint{X: x1, Y: y1}, P2: workflow.InsetPoint{X: x2, Y: y2}}
}

var curves = []curvePreset{
	{"平滑", workflow.Easing{}},
	{"匀速", bezier(25, 25, 75, 75)},
	{"缓入", bezier(42, 0, 100, 100)},
	{"缓出", bezier(0, 0, 58, 100)},
	{"缓入缓出", bezier(65, 0, 35, 100)},
}

func curveButton(c *ui.Context, h float32, active bool) bool {
	label := locale.T(c, "缓动曲线")
	b := Control(c).Label(label).Tooltip(label).Height(h).Gap(6).Padding(0, 7).Center().Radius(7).Shrink(1)
	fg := Selection(c, b, b, active)
	b.Children(func() {
		ui.Box(c).Size(19, 13).Draw(func(p *ui.Painter, r ui.Rect) {
			var path [17][2]float32
			for i := range path {
				t := float32(i) / 16
				path[i] = [2]float32{r.X + t*r.W, r.Y + r.H*(1-t*t*(3-2*t))}
			}
			p.StrokePolyline(path[:], 1.8, fg)
		})
		ui.Text(c, label).SingleLine().FontSize(12).FontWeight(550).TextColor(fg).Shrink(1)
	})
	return b.Clicked()
}

func (s *curveEditor) edit(c *ui.Context, h float32, m *workflow.Motion, tab func(string, bool, bool) bool, slider func(string, *int, int, int)) {
	t := c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	if m.At == 0 {
		s.Tail = false
	}
	action := func(key string, icon *ui.SVG) bool {
		name := tr(key)
		b := Control(c).Size(h, h).Label(name).Tooltip(name).Center().Radius(7)
		fg := Selection(c, b, b, false)
		b.Children(func() {
			mark := PressIcon(c, b, icon).TextColor(fg)
			if key == "精确定位" && s.Fine {
				mark.Rotate(-90)
			}
		})
		return b.Clicked()
	}
	ui.Row(c).AlignItems(ui.Center).Gap(3).Children(func() {
		if action("返回", cutPrevious) {
			*s = curveEditor{}
		}
		if m.At == 0 {
			ui.Text(c, tr("缓动曲线")).Grow(1).Basis(0).FontSize(13).FontWeight(550).SingleLine()
		} else {
			if tab("前段", !s.Tail, false) {
				s.Tail = false
			}
			if tab("后段", s.Tail, false) {
				s.Tail = true
			}
		}
		if action("重置曲线", cutReset) {
			if s.Tail {
				m.Tail = workflow.Easing{}
			} else {
				m.Curve = workflow.Easing{}
			}
			s.Fine = false
		}
		if action("预览曲线", reelPlay) {
			if c.Preferences().ReduceMotion {
				s.Mark += .25
				if s.Mark > 1 {
					s.Mark = 0
				}
			} else {
				s.Started = c.Now()
			}
		}
	})
	current := &m.Curve
	if s.Tail {
		current = &m.Tail
	}
	ui.Row(c).Gap(2).Children(func() {
		for _, preset := range curves {
			label := tr(preset.name)
			b := Control(c).Height(h).Grow(1).Basis(0).Radius(7).Label(label).Tooltip(label).Center()
			ink := Selection(c, b, b, *current == preset.curve)
			b.Children(func() {
				ui.Column(c).Gap(1).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(24, 10).Draw(func(p *ui.Painter, r ui.Rect) {
						var path [25][2]float32
						for i := range path {
							u := float64(i) / 24
							path[i] = [2]float32{r.X + r.W*float32(u), r.Y + r.H*(1-float32(preset.curve.Value(u)))}
						}
						p.StrokePolyline(path[:], 1.5, ink)
					})
					ui.Text(c, label).SingleLine().FontWeight(550).FontSize(12).TextColor(ink)
				})
			})
			if b.Clicked() {
				*current = preset.curve
				if !c.Preferences().ReduceMotion {
					s.Started = c.Now()
				}
			}
		}
	})
	// Cosine remains exact until the first explicit control-point edit.
	points := *current
	if !points.Bezier {
		points = bezier(36, 0, 64, 100)
	}
	pad := ui.Box(c).Height(max(136, h*3.45)).Label(tr("拖动控制点")).Clip().Radius(9).Background(t.Accent.Alpha(.055))
	bounds := pad.Bounds()
	const margin = float32(18)
	w, height := bounds.W-2*margin, bounds.H-2*margin
	handles := [2]*workflow.InsetPoint{&points.P1, &points.P2}
	px, py, over := pad.PointerPosition()
	_, _, down := pad.Dragged()
	if w > 0 && height > 0 && (down || over && pad.Clicked()) {
		x, y := px-margin, bounds.H-margin-py
		if !s.Holding {
			dist := func(a *workflow.InsetPoint) float64 {
				return math.Hypot(float64(w*float32(a.X)/100-x), float64(height*float32(a.Y)/100-y))
			}
			i := s.Handle
			if dist(handles[1-i]) < dist(handles[i]) {
				i = 1 - i
			}
			s.Scrub = dist(handles[i]) > max(22, float64(h/2))
			if !s.Scrub {
				s.Handle = i
			}
		}
		axis := func(v, span float32) int { return max(0, min(100, int(math.Round(float64(100*v/span))))) }
		if s.Scrub {
			s.Mark = min(1., max(0., float64(x/w)))
		} else {
			*handles[s.Handle] = workflow.InsetPoint{X: axis(x, w), Y: axis(y, height)}
			*current = points
		}
		s.Started = time.Time{}
	}
	s.Holding = down
	progress := s.Mark
	if !s.Started.IsZero() {
		elapsed := float64(c.Now().Sub(s.Started)) / float64(1300*time.Millisecond)
		if elapsed >= 1 || !c.WindowActive() || !pad.InView() || c.Preferences().ReduceMotion {
			s.Started = time.Time{}
		} else {
			progress = max(0., elapsed)
			c.After(time.Second / 30)
		}
	}
	value, selected := *current, s.Handle
	pad.Draw(func(p *ui.Painter, r ui.Rect) {
		w, height := r.W-2*margin, r.H-2*margin
		if w <= 0 || height <= 0 {
			return
		}
		left, bottom := r.X+margin, r.Y+r.H-margin
		dot := func(x, y, size float32, col ui.Color) {
			p.Fill(ui.Rect{X: x - size, Y: y - size, W: size * 2, H: size * 2}, col, size)
		}
		for i := range 5 {
			x, y := left+w*float32(i)/4, bottom-height*float32(i)/4
			p.Line(x, bottom-height, x, bottom, 1, t.TextMuted.Alpha(.13))
			p.Line(left, y, left+w, y, 1, t.TextMuted.Alpha(.13))
		}
		p.Line(left, bottom, left+w, bottom-height, 1, t.TextMuted.Alpha(.26))
		var path [81][2]float32
		for i := range path {
			u := float64(i) / 80
			path[i] = [2]float32{left + w*float32(u), bottom - height*float32(value.Value(u))}
		}
		x, y := left+w*float32(progress), bottom-height*float32(value.Value(progress))
		p.Line(left, y, x, y, 1, t.Accent.Alpha(.4))
		p.Line(x, y, x, bottom, 1, t.Accent.Alpha(.4))
		p.StrokePolyline(path[:], 2.3, t.Accent)
		dot(x, y, 5, t.Surface)
		dot(x, y, 3, t.Accent)
		for i, k := range []int{1 - selected, selected} {
			handle := handles[k]
			a, b := left+float32(k)*w, bottom-float32(k)*height
			u, v := left+float32(handle.X)*w/100, bottom-float32(handle.Y)*height/100
			ink := t.TextMuted
			if i == 1 {
				ink = t.Accent
			}
			p.Line(a, b, u, v, 1.55, ink.Alpha(.75))
			dot(a, b, 3.5, t.Accent)
			if i == 1 {
				dot(u, v, 13, ink.Alpha(.16))
			}
			dot(u, v, 7, ink)
			dot(u, v, 4, t.Surface)
		}
	})
	ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
		for i, v := range handles {
			label := fmt.Sprintf("P%d", i+1)
			b := Control(c).Label(label).Height(h).Grow(1).Basis(0).Center().Radius(7).Gap(6)
			fg := Selection(c, b, b, i == s.Handle)
			b.Children(func() {
				ui.Text(c, label).FontWeight(600).FontFeatures("tnum").FontSize(12).TextColor(fg)
				ui.Text(c, fmt.Sprintf("%d, %d", v.X, v.Y)).FontSize(12).FontFeatures("tnum").TextColor(fg)
			})
			if b.Clicked() {
				s.Handle = i
				s.Fine = true
			}
		}
		if action("精确定位", cutNext) {
			s.Fine = !s.Fine
		}
	})
	if s.Fine {
		Enter(c, ui.Column(c)).Children(func() {
			v := handles[s.Handle]
			old := *v
			fine := func(label string, n *int) {
				ui.Row(c).AlignItems(ui.Center).Gap(3).Children(func() {
					step := func(delta int, sign string) {
						disabled := *n+delta < 0 || *n+delta > 100
						b := Control(c).Label(tr(label)+" "+sign).Size(h, h).Radius(7).Center().Disabled(disabled)
						fg := Selection(c, b, b, false)
						b.Children(func() { ui.Text(c, sign).FontSize(17).TextColor(fg) })
						if b.Clicked() && !disabled {
							*n += delta
						}
					}
					step(-1, "−")
					ui.Column(c).Grow(1).Basis(0).Children(func() { slider(label, n, 0, 100) })
					step(1, "+")
				})
			}
			fine("时刻", &v.X)
			fine("位移", &v.Y)
			if *v != old {
				*current = points
			}
		})
	}
}
