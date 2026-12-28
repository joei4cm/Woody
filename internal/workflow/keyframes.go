package workflow

import (
	"fmt"
	"math"
)

// Point coordinates are percentages of the space available to move the
// inset. The same path fits every aspect ratio and never crops the image.
type InsetPoint struct{ X, Y int }

func (p InsetPoint) valid() bool { return p.X >= 0 && p.X <= 100 && p.Y >= 0 && p.Y <= 100 }

// Motion is relative to the visible interval of a trimmed inset. Via is
// optional. At==0 omits it. Integer, comparable values keep snapshots
// deterministic and edits independent of a device's pixel scale.
type Motion struct {
	Enabled  bool
	From, To InsetPoint
	Via      InsetPoint `json:",omitzero"`
	At       int        `json:",omitempty"`
}

func (m Motion) valid(width int) bool {
	if !m.Enabled {
		return m == (Motion{})
	}
	return width > 0 && m.From.valid() && m.To.valid() && (m.At == 0 && m.Via == (InsetPoint{}) || m.At >= 5 && m.At <= 95 && m.Via.valid())
}

func (m Motion) summary() string {
	path := fmt.Sprintf("(%d,%d)", m.From.X, m.From.Y)
	if m.At != 0 {
		path += fmt.Sprintf(" → (%d,%d) @ %d%%", m.Via.X, m.Via.Y, m.At)
	}
	return path + fmt.Sprintf(" → (%d,%d)", m.To.X, m.To.Y)
}

// Position and overlayAxis use the same cosine ease. Progress runs from
// the first visible frame (0) to the last (1), even if the cut ends early.
func (t Track) Position(progress float64) (x, y float64) {
	m := t.Motion
	if !m.Enabled {
		return float64(t.Corner % 2), float64(t.Corner / 2)
	}
	a, b := m.From, m.To
	u := min(1., max(0., progress))
	if m.At > 0 {
		via := float64(m.At) / 100
		if u < via {
			b = m.Via
			u /= via
		} else {
			a = m.Via
			u = (u - via) / (1 - via)
		}
	}
	ease := (1 - math.Cos(math.Pi*u)) / 2
	return (float64(a.X) + float64(b.X-a.X)*ease) / 100, (float64(a.Y) + float64(b.Y-a.Y)*ease) / 100
}

// Only bounded integers from validated keyframes are formatted into the
// filtergraph. Using timestamps avoids differing frame-number origins in
// ffmpeg versions. Round back to frames after concat's timebase conversion.
func overlayAxis(space string, a, b, c, at, start, frames, fps int) string {
	delta := func(from, to, begin, end int) string {
		if from == to || frames <= 1 {
			return ""
		}
		return fmt.Sprintf("+%d*(1-cos(PI*clip(((round(t*%d)-%d)*100/%d-%d)/%d,0,1)))/2", to-from, fps, start, frames-1, begin, end-begin)
	}
	curve := delta(a, c, 0, 100)
	if at != 0 {
		curve = delta(a, b, 0, at) + delta(b, c, at, 100)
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
	// The optional middle key and its time are one editing unit.
	b.From, l.From, r.From = InsetPoint{}, InsetPoint{}, InsetPoint{}
	b.To, l.To, r.To = InsetPoint{}, InsetPoint{}, InsetPoint{}
	mid := resolveValue(b, l, r, bad)
	out.Via, out.At = mid.Via, mid.At
	return out
}
