// Package flowui draws dependency edges in the native workspace and Bullseye.
package flowui

import (
	"math"

	"github.com/egoist/mygo/ui"
)

func Wire(g *ui.Painter, r ui.Rect, cardHeight, x, y, u, v float32, col ui.Color, live bool, phase float32) {
	// A backward edge needs a visible lane outside both cards.
	if u <= x && v-y < cardHeight+12 && y-v < cardHeight+12 {
		lane := min(y, v) - cardHeight/2 - 13
		corners := [][2]float32{{x, y}, {x + 14, y}, {x + 14, lane}, {u - 14, lane}, {u - 14, v}, {u, v}}
		for i := range corners {
			corners[i][0] += r.X
			corners[i][1] += r.Y
		}
		drawWire(g, corners, col, live, phase)
		return
	}
	reach := max(22, min(130, (u-x)*.48))
	var points [41][2]float32
	for i := range points {
		t := float32(i) / 40
		q := 1 - t
		a, b := q*q*(1+2*t), t*t*(1+2*q)
		points[i] = [2]float32{r.X + a*x + b*u + 3*reach*q*t*(q-t), r.Y + a*y + b*v}
	}
	drawWire(g, points[:], col, live, phase)
}
func drawWire(g *ui.Painter, points [][2]float32, col ui.Color, live bool, phase float32) {
	g.StrokePolyline(points, 2, col.Alpha(.8))
	tip := points[len(points)-1]
	u, v := tip[0], tip[1]
	g.StrokePolyline([][2]float32{{u - 14, v - 4}, {u - 8, v}, {u - 14, v + 4}}, 2, col)
	if live {
		dot := along(points, phase)
		for _, size := range []float32{8, 4} {
			color := col
			if size > 4 {
				color = col.Alpha(.22)
			}
			g.Fill(ui.Rect{X: dot[0] - size, Y: dot[1] - size, W: 2 * size, H: 2 * size}, color, size)
		}
	}
}

// Interpolate by distance so the indicator keeps its speed through bends,
// including the short entry and exit segments of a backward edge.
func along(points [][2]float32, phase float32) [2]float32 {
	length := func(a, b [2]float32) float32 {
		dx, dy := b[0]-a[0], b[1]-a[1]
		return float32(math.Sqrt(float64(dx*dx + dy*dy)))
	}
	var total float32
	for i := 1; i < len(points); i++ {
		total += length(points[i-1], points[i])
	}
	remaining := total * phase
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		d := length(a, b)
		if remaining <= d && d > 0 {
			t := remaining / d
			return [2]float32{a[0] + t*(b[0]-a[0]), a[1] + t*(b[1]-a[1])}
		}
		remaining -= d
	}
	return points[len(points)-1]
}

// Suggestion is deliberately static and dashed. Only confirmed edges carry
// moving status indicators. Route vertically for cards sharing a column.
func Suggestion(g *ui.Painter, r, a, b ui.Rect, col ui.Color) {
	x, y, u, v := a.X+a.W, a.Y+a.H/2, b.X, b.Y+b.H/2
	if b.X+b.W <= a.X {
		x, u = a.X, b.X+b.W
	} else if b.X < a.X+a.W {
		x, u = a.X+a.W/2, b.X+b.W/2
		y, v = a.Y+a.H, b.Y
		if b.Y < a.Y {
			y, v = a.Y, b.Y+b.H
		}
	}
	dx, dy := u-x, v-y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < 10 {
		return
	}
	dx, dy = dx/length, dy/length
	for d := float32(3); d < length-4; d += 9 {
		end := min(d+4, length)
		g.StrokePolyline([][2]float32{{r.X + x + d*dx, r.Y + y + d*dy}, {r.X + x + end*dx, r.Y + y + end*dy}}, 1.5, col.Alpha(.6))
	}
	u += r.X
	v += r.Y
	g.StrokePolyline([][2]float32{{u - 9*dx - 3*dy, v - 9*dy + 3*dx}, {u - 4*dx, v - 4*dy}, {u - 9*dx + 3*dy, v - 9*dy - 3*dx}}, 1.5, col.Alpha(.8))
}
