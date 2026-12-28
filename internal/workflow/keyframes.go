package workflow

import "fmt"

// Point coordinates are percentages of the space available to move the
// inset. The same path fits every aspect ratio and never crops the image.
type InsetPoint struct{ X, Y int }

func (p InsetPoint) valid() bool { return p.X >= 0 && p.X <= 100 && p.Y >= 0 && p.Y <= 100 }

// Motion is relative to the visible interval of a trimmed inset. Via is
// optional. At==0 omits it. Integer, comparable values keep snapshots
// deterministic and edits independent of a device's pixel scale.
type Motion struct {
	Curve, Tail Easing `json:",omitzero"`
	Enabled     bool
	From, To    InsetPoint
	Via         InsetPoint `json:",omitzero"`
	At          int        `json:",omitempty"`
}

func (m Motion) valid(width int) bool {
	if !m.Enabled {
		return m == (Motion{})
	}
	return width > 0 && m.Curve.valid() && m.Tail.valid() && (m.At != 0 || m.Tail == (Easing{})) && m.From.valid() && m.To.valid() && (m.At == 0 && m.Via == (InsetPoint{}) || m.At >= 5 && m.At <= 95 && m.Via.valid())
}

func (m Motion) summary() string {
	path := fmt.Sprintf("(%d,%d)", m.From.X, m.From.Y)
	if m.At != 0 {
		path += fmt.Sprintf(" → (%d,%d) @ %d%%", m.Via.X, m.Via.Y, m.At)
	}
	path += fmt.Sprintf(" → (%d,%d)", m.To.X, m.To.Y)
	if m.CustomCurve() {
		path += " · " + m.Curve.summary()
		if m.At != 0 {
			path += " / " + m.Tail.summary()
		}
	}
	return path
}

func (m Motion) CustomCurve() bool { return m.Curve.Bezier || m.Tail.Bezier }

// Position and overlayAxis use the same easing. Progress runs from
// the first visible frame (0) to the last (1), even if the cut ends early.
func (t Track) Position(progress float64) (x, y float64) {
	m := t.Motion
	if !m.Enabled {
		return float64(t.Corner % 2), float64(t.Corner / 2)
	}
	a, b, curve := m.From, m.To, m.Curve
	u := min(1., max(0., progress)) * 100
	if m.At > 0 {
		via := float64(m.At)
		if u < via {
			b = m.Via
			u /= via
		} else {
			a = m.Via
			u = (u - via) / (100 - via)
			curve = m.Tail
		}
	} else {
		u /= 100
	}
	ease := curve.Value(u)
	return (float64(a.X) + float64(b.X-a.X)*ease) / 100, (float64(a.Y) + float64(b.Y-a.Y)*ease) / 100
}

// Only bounded integers from validated keyframes are formatted into the
// filtergraph. Using timestamps avoids differing frame-number origins in
// ffmpeg versions. Round back to frames after concat's timebase conversion.
func (m Motion) overlayAxis(space string, a, b, c, start, frames, fps int) string {
	delta := func(from, to, begin, end int, e Easing) string {
		if from == to || frames <= 1 {
			return ""
		}
		u := fmt.Sprintf("clip(((round(t*%d)-%d)/%d*100-%d)/%d,0,1)", fps, start, frames-1, begin, end-begin)
		return fmt.Sprintf("%+d*%s", to-from, e.expression(u))
	}
	var curve string
	if m.At != 0 {
		curve = delta(a, b, 0, m.At, m.Curve) + delta(b, c, m.At, 100, m.Tail)
	} else {
		curve = delta(a, c, 0, 100, m.Curve)
	}
	return fmt.Sprintf("'(%s)*(%d%s)/100'", space, a, curve)
}

func mergeMotion(b, l, r Motion, bad *bool) Motion {
	if !b.Enabled || !l.Enabled || !r.Enabled {
		return resolveValue(b, l, r, bad)
	}
	out := Motion{Enabled: true}
	out.From = resolveValue(b.From, l.From, r.From, bad)
	out.To = resolveValue(b.To, l.To, r.To, bad)
	out.Curve = resolveValue(b.Curve, l.Curve, r.Curve, bad)
	b.Curve, l.Curve, r.Curve = Easing{}, Easing{}, Easing{}
	if b.At > 0 && l.At > 0 && r.At > 0 {
		out.Tail = resolveValue(b.Tail, l.Tail, r.Tail, bad)
		b.Tail, l.Tail, r.Tail = Easing{}, Easing{}, Easing{}
	}
	// The optional middle key and its time are one editing unit.
	b.From, l.From, r.From = InsetPoint{}, InsetPoint{}, InsetPoint{}
	b.To, l.To, r.To = InsetPoint{}, InsetPoint{}, InsetPoint{}
	mid := resolveValue(b, l, r, bad)
	out.Via, out.At = mid.Via, mid.At
	if mid.Tail.Bezier {
		out.Tail = mid.Tail
	}
	return out
}
