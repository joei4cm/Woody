package assets

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// Icon geometry is independent of the surrounding font and of the hit area.
func symbol(c *ui.Context, icon *ui.SVG, size float32) ui.Element {
	return ui.Icon(c, icon).Size(size, size).FontSize(size).Shrink(0)
}
func Inline(c *ui.Context, icon *ui.SVG) ui.Element  { return symbol(c, icon, 14) }
func Symbol(c *ui.Context, icon *ui.SVG) ui.Element  { return symbol(c, icon, 16) }
func Heading(c *ui.Context, icon *ui.SVG) ui.Element { return symbol(c, icon, 20) }
func Feature(c *ui.Context, icon *ui.SVG) ui.Element { return symbol(c, icon, 24) }

const (
	FeedbackTime = 120 * time.Millisecond
	ChangeTime   = 190 * time.Millisecond
)

// Feedback only interpolates paint. Resizing panes, focus rings, scrolling
// and pointer targets must never lag behind the user's input.
func Feedback(c *ui.Context, e ui.Element) ui.Element {
	if !c.Preferences().ReduceMotion && !c.Preferences().HighContrast {
		e.Transition(ui.ElementTransition{Duration: FeedbackTime, Colors: true, Shadows: true})
	}
	return e
}

func Control(c *ui.Context) ui.Element { return Feedback(c, ui.ButtonBase(c)) }

// PressIcon animates the graphic inside a stationary control.
func PressIcon(c *ui.Context, b ui.Element, icon *ui.SVG) ui.Element {
	e := Symbol(c, icon)
	if c.Preferences().ReduceMotion {
		return e
	}
	scale := float32(1)
	if b.Pressed() {
		scale = .95
	} else if b.Hovered() {
		scale = 1.025
	}
	scale = b.Animate("icon-press", scale, FeedbackTime)
	if scale != 1 {
		e.TransformOrigin(.5, .5).Scale(scale, scale)
	}
	return e
}

type changeState[T comparable] struct {
	value T
	at    time.Time
}

// Change applies a short entrance to new content, never to the outgoing
// view. It does not key or recreate text inputs or retain a previous frame.
// Use a comparable identity that changes on navigation, never on typing.
func Change[T comparable](c *ui.Context, e ui.Element, id T) ui.Element {
	s := ui.Local(e, "content-change", func() changeState[T] { return changeState[T]{value: id} })
	if s.value != id {
		s.value = id
		s.at = c.Now()
	}
	prefs := c.Preferences()
	if prefs.ReduceMotion {
		s.at = time.Time{}
	}
	if s.at.IsZero() {
		return e
	}
	elapsed := c.Now().Sub(s.at)
	if elapsed >= ChangeTime {
		s.at = time.Time{}
		return e
	}
	rest := 1 - float32(elapsed)/float32(ChangeTime)
	rest = rest * rest * rest
	c.After(time.Second / 60)
	if !prefs.ReduceTransparency && !prefs.HighContrast {
		e.Opacity(1 - .12*rest)
	}
	return e.Translate(0, 2*rest)
}

// Enter is for transient panels. Never delay closing or preserve a copy of
// potentially sensitive settings after dismissal.
func Enter(c *ui.Context, e ui.Element) ui.Element {
	prefs := c.Preferences()
	if prefs.ReduceMotion {
		return e
	}
	alpha := float32(.88)
	if prefs.ReduceTransparency || prefs.HighContrast {
		alpha = 1
	}
	return e.Transition(ui.ElementTransition{Duration: ChangeTime, Colors: true, Enter: &ui.Motion{Y: 2, Opacity: alpha}})
}

// Cycle schedules only visible, active effects. The UI frame clock makes
// simultaneous wires agree and headless tests deterministic.
func Cycle(c *ui.Context, e ui.Element, period time.Duration, enabled bool) float32 {
	if !enabled || c.Preferences().ReduceMotion || !e.InView() {
		return 0
	}
	c.After(time.Second / 24)
	start := ui.Local(e, "cycle-start", c.Now)
	return float32(c.Now().Sub(*start)%period) / float32(period)
}

func Spin(c *ui.Context, mark ui.Element, busy bool) {
	if busy {
		mark.TransformOrigin(.5, .5).Rotate(360 * Cycle(c, mark, time.Second, true))
	}
}

// WirePhase leaves the activity indicator halfway along a live connection
// when movement is suppressed. At the endpoints it would hide under a card.
func WirePhase(c *ui.Context, canvas ui.Element, live bool) float32 {
	if c.Preferences().ReduceMotion {
		return .5
	}
	return Cycle(c, canvas, 1500*time.Millisecond, live)
}

// Activity marks indeterminate work without implying a completion percentage.
func Activity(c *ui.Context, color ui.Color) {
	e := ui.Box(c).Height(3).Radius(2).Background(color.Alpha(.12))
	phase := WirePhase(c, e, true)
	rtl := c.Direction() == ui.RightToLeft
	if rtl {
		phase = 1 - phase
	}
	e.Draw(func(g *ui.Painter, r ui.Rect) {
		from, to := max(float32(0), phase*1.32-.32), min(float32(1), phase*1.32)
		g.Fill(ui.Rect{X: r.X + from*r.W, Y: r.Y, W: (to - from) * r.W, H: r.H}, color, 2)
	})
}

// TimeLeft only needs to wake at a second boundary. A waiting approval
// must not keep the animation loop alive.
func TimeLeft(c *ui.Context, until time.Time) {
	d := max(time.Duration(0), time.Until(until))
	sec := int((d + time.Second - 1) / time.Second)
	color := c.Theme().TextMuted
	if sec <= 20 {
		color = c.Theme().Danger
	}
	e := ui.Text(c, fmt.Sprintf("%02d:%02d", sec/60, sec%60)).FontSize(13).FontWeight(600).FontFeatures("tnum").TextColor(color)
	if sec > 0 && e.InView() {
		c.After(d - time.Duration(sec-1)*time.Second)
	}
}
