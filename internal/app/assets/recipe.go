package assets

import "github.com/egoist/mygo/ui"

// Recipe shows the actual topology of the draft before it is inserted.
// The thumbnail is vector paint only. It never requests a media preview.
func Recipe(c *ui.Context, label string, pair, disabled bool) bool {
	t := c.Theme()
	b := Control(c).Label(label).Tooltip(label).Disabled(disabled).Padding(11, 12).MinHeight(72).Radius(13).Gap(12).AlignItems(ui.Center).Background(t.Surface).Border(1, t.Border)
	hot := !disabled && (b.Hovered() || b.FocusWithin() || b.Pressed())
	if hot {
		b.Border(1, t.Accent).Background(t.Surface.Mix(t.Accent, .035))
	}
	b.Children(func() {
		ink := t.TextMuted
		thumb := ui.Box(c).Size(84, 49).Background(t.Surface.Mix(t.Accent, .065)).Radius(9)
		colors := [3]ui.Color{ui.Hex("#905bc0"), ui.Hex("#be663e"), t.Accent}
		rtl := c.Direction() == ui.RightToLeft
		highContrast := c.Preferences().HighContrast
		lift := float32(0)
		if hot && !c.Preferences().ReduceMotion {
			lift = 1
		}
		if !c.Preferences().ReduceMotion && c.WindowActive() {
			lift = b.Animate("recipe", lift, ChangeTime)
		}
		thumb.Draw(func(g *ui.Painter, r ui.Rect) {
			x := func(v float32) float32 {
				if rtl {
					return r.X + r.W - v
				}
				return r.X + v
			}
			y := r.Y + r.H/2
			block := func(at, dy float32, k int) {
				color := colors[k]
				if t.Dark {
					color = color.Mix(t.Text, .32)
				}
				if highContrast {
					color = t.Text
				}
				box := ui.Rect{X: x(at) - 8, Y: y + dy - 5.5, W: 16, H: 11}
				g.Fill(box, t.Surface.Mix(color, .17), 3)
				g.Stroke(box, color, 3, 1.3)
				g.Line(x(at-4), y+dy, x(at+3), y+dy, 1.6, color)
			}
			if pair {
				for _, dy := range []float32{-9 - lift, 9 + lift} {
					g.Line(x(23), y+dy, x(33), y+dy, 1.4, ink)
					var path ui.Path
					path.MoveTo(x(49), y+dy).QuadTo(x(54), y+dy, x(55), y+dy*.5).QuadTo(x(56), y, x(61), y)
					g.StrokePath(&path, 1.4, ink)
					block(15, dy, 0)
					block(41, dy, 1)
				}
				block(69, 0, 2)
			} else {
				g.Line(x(30), y, x(54), y, 1.4, ink)
				block(22-lift, 0, 0)
				block(62+lift, 0, 1)
			}
		})
		detail := "PNG  →  MP4"
		if pair {
			detail = "2 × PNG  →  2 × MP4  →  FFmpeg"
		}
		ui.Column(c).Basis(0).Grow(1).Gap(5).Children(func() {
			ui.Text(c, label).FontSize(LabelSize(c, 14)).FontWeight(600)
			ui.Text(c, detail).FontSize(11).TextColor(ink)
		})
		Inline(c, insertArrow).TextColor(t.Accent)
	})
	return b.Clicked() && !disabled
}
