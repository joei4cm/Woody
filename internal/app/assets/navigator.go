package assets

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

// MiniNode is a snapshot in viewport coordinates. The navigator never reads
// prompts, fetches posters or changes graph selection and shared positions.
type MiniNode struct {
	Box      ui.Rect
	Tone     ui.Color
	Selected bool
	Parents  []int
}

var mapIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="3"/><path d="M6.5 9H10m4 6h3.5m-9-6v6h2"/><rect x="12" y="7" width="6" height="4" rx="1"/></svg>`))

func MapButton(c *ui.Context, open *bool, touch bool) {
	side := float32(28)
	if touch {
		side = 48
	}
	title := locale.T(c, "画布导航")
	b := Control(c).Size(side, side).Label(title).Tooltip(title).Center()
	b.Children(func() {
		face := ui.Box(c).Size(27, 27).Radius(7).Center()
		fg := Selection(c, b, face, *open)
		face.Children(func() { PressIcon(c, b, mapIcon).TextColor(fg) })
	})
	if b.Clicked() {
		*open = !*open
		c.After(time.Millisecond)
	}
}

type projection struct{ x, y, k float32 }

func (p projection) box(b ui.Rect) ui.Rect {
	return ui.Rect{X: p.x + b.X*p.k, Y: p.y + b.Y*p.k, W: b.W * p.k, H: b.H * p.k}
}
func overview(nodes map[int]MiniNode, width, height float32) projection {
	x, y, r, b := float32(math.MaxFloat32), float32(math.MaxFloat32), float32(-math.MaxFloat32), float32(-math.MaxFloat32)
	for _, n := range nodes {
		a := n.Box
		x, y, r, b = min(x, a.X), min(y, a.Y), max(r, a.X+a.W), max(b, a.Y+a.H)
	}
	k := min((width-28)/max(1, r-x), (height-28)/max(1, b-y))
	return projection{(width - (r+x)*k) / 2, (height - (b+y)*k) / 2, k}
}

// Drag continuously. On a tap snap to the nearest miniature card and
// restore a legible scale. The caller applies the offset in local space.
func MiniMap(c *ui.Context, w, h float32, nodes map[int]MiniNode, move func(dx, dy float32, snap bool)) {
	if len(nodes) == 0 || w < 196 || h < 155 {
		return
	}
	mw, mh := min(float32(176), max(float32(128), w*.24)), min(float32(108), h*.34)
	t := c.Theme()
	label := locale.T(c, "点按定位，拖动平移")
	surface := t.Surface
	if !c.Preferences().HighContrast && !c.Preferences().ReduceTransparency {
		surface = surface.Alpha(.97)
	}
	tile := Enter(c, Control(c).Key("canvas-map")).Label(label).Tooltip(label).Absolute().Right(10).Bottom(10).Size(mw, mh).Clip().Background(surface).Border(1, t.Border).Radius(10).Shadow(0, 3, 12, 0, ui.RGBA(10, 20, 32, .13))
	p := overview(nodes, mw, mh)
	x, y, over := tile.PointerPosition()
	_, _, drag := tile.Dragged()
	tap := tile.Clicked() && over
	if drag || tap {
		px, py := (x-p.x)/p.k, (y-p.y)/p.k
		best := float32(math.MaxFloat32)
		left, top, right, bottom := best, best, -best, -best
		for _, n := range nodes {
			cx, cy := n.Box.X+n.Box.W/2, n.Box.Y+n.Box.H/2
			left, top, right, bottom = min(left, cx), min(top, cy), max(right, cx), max(bottom, cy)
			d := (cx-px)*(cx-px) + (cy-py)*(cy-py)
			if tap && d < best {
				best = d
				x, y = cx, cy
			}
		}
		if tap {
			px, py = x, y
		} else {
			px, py = max(left, min(right, px)), max(top, min(bottom, py))
		}
		move(px-w/2, py-h/2, tap)
		c.After(time.Millisecond)
	}
	tile.Draw(func(g *ui.Painter, r ui.Rect) {
		tr := p
		tr.x += r.X
		tr.y += r.Y
		viewport := tr.box(ui.Rect{W: w, H: h})
		// Painter primitives can extend beyond the element clip. Bound the
		// locator explicitly, including when the user pans past every node.
		x0, y0 := max(r.X+5, viewport.X), max(r.Y+5, viewport.Y)
		x1, y1 := min(r.X+r.W-5, viewport.X+viewport.W), min(r.Y+r.H-5, viewport.Y+viewport.H)
		visible := x1 > x0 && y1 > y0
		if visible {
			viewport = ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
			g.Fill(viewport, t.Accent.Alpha(.08), 3)
		}
		for _, n := range nodes {
			b := tr.box(n.Box)
			for _, id := range n.Parents {
				if a, ok := nodes[id]; ok {
					from := tr.box(a.Box)
					g.StrokePolyline([][2]float32{{from.X + from.W/2, from.Y + from.H/2}, {b.X + b.W/2, b.Y + b.H/2}}, 1.3, t.TextMuted.Alpha(.58))
				}
			}
		}
		for _, n := range nodes {
			b := tr.box(n.Box)
			b.W, b.H = max(4, b.W), max(3, b.H)
			color := t.Surface.Mix(n.Tone, .54)
			if n.Selected {
				color = n.Tone
				g.Stroke(ui.Rect{X: b.X - 2, Y: b.Y - 2, W: b.W + 4, H: b.H + 4}, color, 4, 1.5)
			}
			g.Fill(b, color, 2)
		}
		if visible {
			g.Stroke(viewport, t.Accent, 3, 1.5)
		}
	})
}
