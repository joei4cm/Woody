package app

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Draw the cover at the window's native scale. The horizon stays level as
// the sidebar moves. The near bank fades away behind the project name.
func (m *Model) panorama(c *ui.Context, p paint) func(*ui.Painter, ui.Rect) {
	scene := m.appearance.landscape().ID
	rtl, dark := c.Direction() == ui.RightToLeft, c.Theme().Dark
	return func(g *ui.Painter, r ui.Rect) {
		if r.H <= 0 || r.W <= 0 {
			return
		}
		g.Clip(r, 0, func() {
			base := p.canvas.Mix(p.brand, .045)
			accent := p.brand
			sun := ui.Hex("#ffbb65")
			switch scene {
			case "ocean":
				accent = accent.Mix(ui.Hex("#269ddd"), .28)
			case "forest":
				accent = accent.Mix(ui.Hex("#277b8c"), .26)
			case "dunes":
				sun = ui.Hex("#ff9556")
			case "stars":
				sun = ui.Hex("#bca0ff")
			}
			if dark {
				accent = accent.Mix(p.canvas, .35)
				sun = sun.Mix(p.canvas, .18)
			}
			a := float32(90)
			if rtl {
				a = -90
			}
			g.FillGradient(r, ui.LinearGradient{From: base, To: base.Mix(accent, .18), Angle: a}, 0)
			x := func(u float32) float32 {
				if rtl {
					u = 1 - u
				}
				return r.X + u*r.W
			}
			y := func(v float32) float32 { return r.Y + v*r.H }
			disk := func(cx, cy, radius float32, color ui.Color) {
				g.Fill(ui.Rect{X: cx - radius, Y: cy - radius, W: radius * 2, H: radius * 2}, color, radius)
			}
			sx, sy, sr := x(.755), y(.42), r.H*.205
			disk(sx, sy, sr*1.64, sun.Alpha(.10))
			disk(sx, sy, sr*1.28, sun.Alpha(.19))
			disk(sx, sy, sr, sun)
			if scene == "stars" {
				disk(sx+sr*.44, sy-sr*.28, sr*.87, base.Mix(accent, .135))
				for i := 1; i < 34; i++ {
					disk(x(.42+float32(i*23%41)/71), y(float32(i*13%37+3)/100), float32(1+i%3)*.48, accent.Alpha(.72))
				}
			} else {
				for i, pos := range [][2]float32{{.6, .32}, {.63, .24}, {.65, .36}} {
					cx, cy := x(pos[0]), y(pos[1])
					k := float32(5 - i)
					var wing ui.Path
					wing.MoveTo(cx-k, cy-k*.5).QuadTo(cx, cy-k*.24, cx, cy+k*.3).QuadTo(cx+k*.22, cy-k*.45, cx+k, cy-k*.75)
					g.StrokePath(&wing, 1.1, p.ink2.Alpha(.8))
				}
			}
			// Independent silhouettes, using a fixed sine series so the drawing
			// doesn't flicker across frames. A wider cover reveals longer ridges.
			for i := 0; i < 5; i++ {
				var ridge ui.Path
				ridge.MoveTo(x(0), y(1))
				for j := 0; j <= 180; j++ {
					u := float64(j) / 180
					z := float64(i)
					h := .61 + z*.105 + .09*math.Sin(14*u+z*2.3) + .04*math.Cos(24*u+z) - .19*math.Exp(-120*(u-.98)*(u-.98))
					if scene != "dunes" {
						h += .024*math.Sin(u*63+z) + .011*math.Cos(u*145-z) + .008*math.Cos(350*u)
					}
					if scene == "ocean" && i >= 2 {
						h = .645 + (z-2)*.145 + .026*math.Sin(14*u-z) + .011*math.Cos(u*30+z)
					}
					ridge.LineTo(x(float32(u)), y(min(1, float32(h))))
				}
				ridge.LineTo(x(1), y(1)).Close()
				ink := base.Mix(accent, .22+.175*float32(i))
				g.FillPathGradient(&ridge, ui.LinearGradient{From: ink, To: ink.Mix(base, .26), Angle: 180})
			}
			if scene == "ocean" {
				for i := 0; i < 32; i++ {
					u := .755 + float32(i*29%33-16)*.005
					v := .67 + float32(i%14)*.021
					g.Line(x(u), y(v), x(u+.008+float32(i%4)*.006), y(v), 1.1, ui.Hex("#fff3cf").Alpha(.7))
				}
				var sail, boat ui.Path
				sail.MoveTo(x(.868), y(.37)).LineTo(x(.868), y(.75)).LineTo(x(.868)-r.H*.24, y(.75)).Close()
				sail.MoveTo(x(.868)+3, y(.48)).LineTo(x(.868)+r.H*.17, y(.75)).LineTo(x(.868)+3, y(.75)).Close()
				g.FillPath(&sail, ui.Hex("#fffdf5"))
				bx := x(.868)
				boat.MoveTo(bx-r.H*.28, y(.775)).LineTo(bx+r.H*.22, y(.775)).LineTo(bx+r.H*.17, y(.825)).LineTo(bx-r.H*.22, y(.825)).Close()
				g.FillPath(&boat, ui.Hex("#26417d"))
			} else if scene == "forest" || scene == "stars" {
				var wood ui.Path
				for i := 0; i <= 25; i++ {
					u := .82 + float32(i)/135
					cx := x(u)
					height := r.H * (.065 + float32((i*37)%23)*.009 + 1.10*(u-.82))
					for k := 0; k < 3; k++ {
						tip := y(1) - height + float32(k)*height*.24
						half := height * (.11 + .041*float32(k))
						wood.MoveTo(cx, tip).LineTo(cx-half, tip+height*.53).LineTo(cx+half, tip+height*.53).Close()
					}
				}
				forest := accent.Mix(p.ink, .24)
				if dark {
					forest = base.Mix(accent, .29)
				}
				g.FillPath(&wood, forest)
			}
			g.FillGradient(r, ui.LinearGradient{From: base, To: base.Alpha(0), Start: .32, End: .69, Angle: a}, 0)
		})
	}
}
