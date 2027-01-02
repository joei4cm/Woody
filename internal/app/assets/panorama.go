package assets

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Draw the cover at the window's native scale. The horizon stays level as
// the sidebar moves. The near bank fades away behind the project name.
func Panorama(c *ui.Context, e ui.Element, scene string) ui.Element {
	return PanoramaActive(c, e, scene, true)
}

// PanoramaActive freezes the background under a modal without changing its pose.
func PanoramaActive(c *ui.Context, e ui.Element, scene string, active bool) ui.Element {
	return panorama(c, e, scene, c.Theme(), active, false)
}

// Preview uses the candidate palette without changing surrounding controls.
// Only the active preview and a hovered or focused alternative need a clock.
func (s Scene) Preview(c *ui.Context, e ui.Element, active bool) {
	t := *c.Theme()
	p := s.palette(t.Dark)
	t.Surface, t.Accent, t.Text, t.TextMuted = ui.Hex(p.canvas), ui.Hex(p.accent), ui.Hex(p.ink), ui.Hex(p.muted)
	panorama(c, e, s.ID, &t, active, true)
}

func panorama(c *ui.Context, e ui.Element, scene string, t *ui.Theme, active, thumbnail bool) ui.Element {
	rtl, dark := c.Direction() == ui.RightToLeft, t.Dark
	phase := landscapePhase(c, e, active)
	wave := func(speed, offset float64) float32 {
		return float32(math.Sin(2 * math.Pi * (speed*float64(phase) + offset)))
	}
	return e.Draw(func(g *ui.Painter, r ui.Rect) {
		if r.H <= 0 || r.W <= 0 {
			return
		}
		g.Clip(r, 0, func() {
			base := t.Surface.Mix(t.Accent, .045)
			accent := t.Accent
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
				accent = accent.Mix(t.Surface, .35)
				sun = sun.Mix(t.Surface, .18)
			}
			a := float32(90)
			if rtl {
				a = -90
			}
			// Atmospheric light sits behind the ridges. Keep the left-hand reading
			// surface opaque with a separate directional wash below.
			sky, haze := base.Mix(accent, .21), base.Mix(sun, .26)
			if scene == "stars" {
				sky, haze = base.Mix(accent, .50), base.Mix(accent, .14)
			}
			if dark {
				sky, haze = base.Mix(accent, .10), base.Mix(accent, .32)
			}
			g.FillGradient(r, ui.LinearGradient{From: sky, To: haze, End: .74, Angle: 180}, 0)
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
			sx, sy, sr := x(.755), y(.39), min(r.H*.186, r.W*.073)
			for i := 5; i > 0; i-- {
				disk(sx, sy, sr*(1+.22*float32(i)+.05*wave(3, 0)), sun.Alpha(.045))
			}
			glow := sun.Mix(ui.Hex("#fff7ce"), .45)
			if dark {
				glow = sun.Mix(t.Text, .15)
			}
			g.FillGradient(ui.Rect{X: sx - sr, Y: sy - sr, W: 2 * sr, H: 2 * sr}, ui.LinearGradient{From: glow, To: sun, Angle: 180}, sr)
			if scene == "stars" {
				disk(sx+sr*.44, sy-sr*.28, sr*.87, sky.Mix(haze, .4))
				for i := 1; i < 34; i++ {
					px, py := x(.42+float32(i*23%41)/71), y(float32(i*13%37+3)/100)
					if (px-sx)*(px-sx)+(py-sy)*(py-sy) < 1.9*sr*sr {
						continue
					}
					disk(px, py, float32(1+i%3)*.48, accent.Alpha(.62+.32*wave(float64(3+i%6), float64(i)*.41)))
				}
				// One faint trail crosses the sky, with darkness between passes.
				if phase > .12 && phase < .24 {
					u := (phase - .12) / .12
					tx, ty := x(.92-.20*u), y(.06+.36*u)
					g.Line(x(.95-.20*u), y(.006+.36*u), tx, ty, 1.15, t.Text.Alpha(.52*wave(1/.24, -.5)))
				}
			} else {
				if !thumbnail {
					for i, u := range []float32{.48, .61, .82, .93} {
						cx, cy := x(u+.012*wave(1, float64(i)*.25)), y(.15+.07*float32(i))
						w := r.H * (.26 + .07*float32(i))
						g.Line(cx-w*.45, cy, cx+w*.45, cy, 1.3, glow.Alpha(.54))
						g.Line(cx-w*.58, cy+3, cx+w*.13, cy+3, .8, glow.Alpha(.42))
					}
				}
				for i, pos := range [][2]float32{{.6, .32}, {.63, .24}, {.65, .36}} {
					cx, cy := x(pos[0]+.055*wave(1, 0)), y(pos[1]+.035*wave(2, .1*float64(i)))
					k := float32(5 - i)
					flap := k * .35 * wave(17+float64(i), float64(i)*.27)
					var wing ui.Path
					wing.MoveTo(cx-k, cy-k*.5+flap).QuadTo(cx, cy-k*.24, cx, cy+k*.3).QuadTo(cx+k*.22, cy-k*.45, cx+k, cy-k*.75+flap)
					g.StrokePath(&wing, 1.1, t.TextMuted.Alpha(.8))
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
					pt := ridges[i][j]
					h := pt.forest
					switch {
					case scene == "dunes":
						h = pt.sand + .038*float64(wave(2, u+z*.32))
					case scene == "ocean" && i >= 2:
						h = .645 + (z-2)*.145 + .026*math.Sin(14*u-z+float64(phase)*4*math.Pi) + .011*math.Cos(u*30+z-float64(phase)*8*math.Pi)
					}
					ridge.LineTo(x(float32(u)), y(min(1, float32(h))))
				}
				ridge.LineTo(x(1), y(1)).Close()
				ink := haze.Mix(accent, .26+.16*float32(i))
				if scene == "forest" && !dark {
					ink = haze.Mix(ui.Hex("#15555e"), .25+.158*float32(i))
				}
				g.FillPathGradient(&ridge, ui.LinearGradient{From: ink, To: ink.Mix(haze, .19), Angle: 180})
			}
			if scene == "ocean" {
				for i := 0; i < 32; i++ {
					u := .755 + float32(i*29%33-16)*.005 + .012*wave(5, float64(i)*.1)
					v := .67 + float32(i%14)*.021
					g.Line(x(u), y(v), x(u+.008+float32(i%4)*.006), y(v), 1.1, ui.Hex("#fff3cf").Alpha(.62+.26*wave(7, float64(i)*.36)))
				}
				var sail, boat ui.Path
				bx := x(.868 + .037*wave(1, .25))
				by := func(v float32) float32 { return y(v + .018*wave(6, .1)) }
				sail.MoveTo(bx, by(.37)).LineTo(bx, by(.75)).LineTo(bx-r.H*.24, by(.75)).Close()
				sail.MoveTo(bx+3, by(.48)).LineTo(bx+r.H*.17, by(.75)).LineTo(bx+3, by(.75)).Close()
				g.FillPath(&sail, ui.Hex("#fffdf5"))

				boat.MoveTo(bx-r.H*.28, by(.775)).LineTo(bx+r.H*.22, by(.775)).LineTo(bx+r.H*.17, by(.825)).LineTo(bx-r.H*.22, by(.825)).Close()
				g.FillPath(&boat, ui.Hex("#26417d"))
			} else if scene == "forest" || scene == "stars" {
				if !thumbnail && r.H >= 82 {
					lakeAndPines(g, r, x, y, base, accent, glow, wave, dark, scene == "stars")
				} else {
					var wood ui.Path
					for i := 0; i <= 25; i++ {
						u := .82 + float32(i)/135
						cx := x(u)
						height := r.H * (.065 + float32((i*37)%23)*.009 + 1.10*(u-.82))
						for k := 0; k < 3; k++ {
							tip := y(1) - height + float32(k)*height*.24
							half := height * (.11 + .041*float32(k))
							wood.MoveTo(cx+height*.032*wave(5, float64(i)*.061), tip).LineTo(cx-half, tip+height*.53).LineTo(cx+half, tip+height*.53).Close()
						}
					}
					forest := accent.Mix(t.Text, .24)
					if dark {
						forest = base.Mix(accent, .29)
					}
					g.FillPath(&wood, forest)
				}
			}

			if thumbnail {
				return
			}
			g.FillGradient(r, ui.LinearGradient{From: base, To: base.Alpha(0), Start: .26, End: .69, Angle: a}, 0)
		})
	})
}

// The scene is periodic. Let it settle on the first frame between flights
// without keeping the whole window's render loop alive.
func landscapePhase(c *ui.Context, e ui.Element, active bool) float32 {
	if c.Preferences().ReduceMotion || !e.InView() {
		return 0
	}
	const flight, interval = 24 * time.Second, 72 * time.Second
	type clock struct {
		start, pause time.Time
		pose         float32
	}
	t := ui.Local(e, "landscape", func() clock { return clock{start: c.Now()} })
	if !active || !c.WindowActive() {
		if t.pause.IsZero() {
			t.pause = c.Now()
		}
		return t.pose
	}
	if !t.pause.IsZero() {
		t.start = t.start.Add(c.Now().Sub(t.pause))
		t.pause = time.Time{}
	}
	elapsed := c.Now().Sub(t.start) % interval
	t.pose = 0
	if elapsed >= flight {
		c.After(interval - elapsed)
		return 0
	}
	c.After(time.Second / 24)
	t.pose = float32(elapsed) / float32(flight)
	return t.pose
}

// Normalized positions are shared across themes, window sizes and DPI.
type ridgePoint struct{ sand, forest float64 }

var ridges = func() (out [5][181]ridgePoint) {
	for i := range out {
		z := float64(i)
		for j := range out[i] {
			u := float64(j) / 180
			h := .61 + z*.105 + .09*math.Sin(14*u+z*2.3) + .04*math.Cos(24*u+z) - .19*math.Exp(-120*(u-.98)*(u-.98))
			out[i][j] = ridgePoint{h, h + .024*math.Sin(u*63+z) + .011*math.Cos(u*145-z) + .008*math.Cos(350*u)}
		}
	}
	return
}()

// Use the cover clock for all reflections. Both tree lines are batched
// paths with a fixed silhouette count, independent of the display DPI.
func lakeAndPines(g *ui.Painter, r ui.Rect, x, y func(float32) float32, base, accent, light ui.Color, wave func(float64, float64) float32, dark, night bool) {
	water := base.Mix(accent, .36)
	shore := accent.Mix(ui.Hex("#112e42"), .52)
	if night {
		shore = accent.Mix(ui.Hex("#201f56"), .58)
	}
	if dark {
		shore = base.Mix(accent, .19)
	}
	g.FillGradient(ui.Rect{X: r.X, Y: y(.795), W: r.W, H: r.H * .205}, ui.LinearGradient{From: water.Mix(light, .36), To: water, Angle: 180}, 0)
	for i := 0; i < 18; i++ {
		v := .802 + .011*float32(i)
		u := .755 + .004*float32((i*17)%13-6) + .006*wave(4, float64(i)*.19)
		d := .007 + .002*float32((i*7)%9)
		g.Line(x(u-d), y(v), x(u+d), y(v), 1, light.Alpha(.63+.26*wave(6, float64(i)*.13)))
	}
	for layer := range 2 {
		var bank, trees ui.Path
		// The shore silhouettes enclose a channel under the sun.
		for side := range 2 {
			pts := [2]float32{.23, .69}
			if side == 1 {
				pts = [2]float32{1.01, .80}
			}
			end := pts[1] + (pts[0]-pts[1])*.18*float32(layer)
			baseY := .82 + float32(layer)*.13
			bank.MoveTo(x(end), y(baseY))
			for i := 0; i <= 26; i++ {
				f := float32(i) / 26
				u := end + f*(pts[0]-end)
				h := baseY - f*f*(.09+.14*float32(layer)) - .004*float32(i%3)
				bank.LineTo(x(u), y(h))
				scale := float32(.36)
				if side == 0 {
					scale = .22
				}
				height := r.H * scale * f * (.28 + float32((i*57+7*side)%23)*.035) * (.48 + .64*float32(layer))
				if height < 3 {
					continue
				}
				cx, cy := x(u), y(h)+2
				trees.MoveTo(cx, cy-height)
				for _, sign := range []float32{1, -1} {
					for k := range 4 {
						branch := k
						if sign < 0 {
							branch = 3 - k
						}
						v := float32(branch)
						outX, outY := cx+sign*height*(.079+.036*v), cy-height*(.64-.21*v)
						inX, inY := cx+sign*height*(.030+.019*v), outY-height*.041
						if sign > 0 {
							trees.LineTo(outX, outY).LineTo(inX, inY)
						} else {
							trees.LineTo(inX, inY).LineTo(outX, outY)
						}
					}
					if sign > 0 {
						trees.LineTo(cx, cy)
					}
				}
				trees.Close()
			}
			bank.LineTo(x(pts[0]), y(baseY+.20)).LineTo(x(end), y(baseY+.006)).Close()
		}
		color := shore
		if layer == 0 {
			color = shore.Mix(water, .38)
		}
		g.FillPath(&bank, color)
		g.FillPath(&trees, color)
	}
}
