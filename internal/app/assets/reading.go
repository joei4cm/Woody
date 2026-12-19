package assets

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// ReadingPoint is UI-thread only. Exchange a one-based row, never a scroll
// offset. A different type size or width can change every row's height.
type ReadingPoint struct {
	Visible, Jump, pin int
	until              time.Time
	top, bottom        float32
}

func (p *ReadingPoint) Begin(view ui.Element) {
	r := view.Bounds()
	p.top, p.bottom = r.Y, r.Y+r.H
	p.Visible = 0
}

func (p *ReadingPoint) Observe(c *ui.Context, row ui.Element, index int) {
	if index == p.Jump {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart})
	}
	p.Mark(c, row, index)
	if p.Visible == 0 {
		b := row.Bounds()
		if b.H > 0 && b.Y+b.H > p.top+3 && b.Y < p.bottom {
			p.Visible = index
		}
	}
}

// Mark is also used by virtual lists, which own their own scroll request.
// A short accent requires a single wakeup and never moves surrounding rows.
func (p *ReadingPoint) Mark(c *ui.Context, row ui.Element, index int) {
	if index == p.Jump {
		p.pin = index
		p.until = c.Now().Add(1400 * time.Millisecond)
		c.After(1400 * time.Millisecond)
		p.Jump = 0
	}
	if index == p.pin && c.Now().Before(p.until) {
		row.InsetShadow(0, 0, 0, 1.5, c.Theme().Accent.Alpha(.78))
	}
}

// Break groups at the requested patch line, retaining the boundary after
// the one-shot jump so subsequent frames keep the same layout.
func (p *ReadingPoint) Break(line int) bool {
	if p.Jump > 0 {
		p.pin = p.Jump
	}
	return p.pin > 0 && (line == p.pin || line+1 == p.pin)
}

func (p *ReadingPoint) ResetMark() {
	p.pin, p.Jump = 0, 0
	p.until = time.Time{}
}
