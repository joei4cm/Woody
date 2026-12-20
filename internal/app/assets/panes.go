package assets

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"woody/internal/locale"
)

// Pane stores the requested size. Clamping for a small window must not
// overwrite the user's preference for when space becomes available again.
type Pane struct {
	Size   float32
	Hidden bool
}

func (p Pane) Extent(auto, low, high float32) float32 {
	if p.Hidden {
		return 0
	}
	if p.Size > 0 {
		auto = p.Size
	}
	return max(low, min(high, auto))
}

// Grip sits inside the pane, so the handle costs no space. Negative
// direction is for the top or left edge of a bottom or right pane.
func (p *Pane) Grip(c *ui.Context, name string, vertical bool, direction, current, low, high float32, save func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).TabStop(false).AccessHidden(true).Absolute().Label(locale.T(c, "调整") + name).Tooltip(locale.T(c, "拖动调整") + name).Center()
	if vertical && c.Direction() == ui.RightToLeft {
		direction = -direction
	}
	if vertical {
		b.Top(0).Bottom(0).Width(7).Cursor(ui.CursorResizeEW)
		if direction > 0 {
			b.Right(0)
		} else {
			b.Left(0)
		}
	} else {
		b.Top(0).Left(0).Right(0).Height(7).Cursor(ui.CursorResizeNS)
	}
	dx, dy, held := b.Dragged()
	if !vertical {
		dx = dy
	}
	if held && dx != 0 {
		p.Size = max(low, min(high, current+direction*dx))
		c.After(0)
	}
	if _, _, end := b.DragEnded(); end {
		save()
	}
	col := ui.Color{}
	if held || b.Hovered() || b.FocusWithin() || c.Preferences().HighContrast {
		col = t.Accent
		b.Background(t.Accent.Alpha(.12))
	}
	b.Children(func() {
		grip := ui.Box(c).Radius(2).Background(col)
		if vertical {
			grip.Size(3, 32)
		} else {
			grip.Size(32, 3)
		}
	})
}

var showPane, hidePane = Icon("show"), Icon("hide")

// Controls give keyboard and touch users an alternative to precision dragging.
func (p *Pane) Controls(c *ui.Context, name string, auto, low, high, step float32, save func()) {
	t := c.Theme()
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		current := p.Extent(auto, low, high)
		label := locale.T(c, "隐藏")
		if p.Hidden {
			label = locale.T(c, "显示")
		}
		ui.Text(c, name).FontSize(13).Basis(0).Grow(1)
		adjust := func(symbol, desc string, disabled bool, action func()) {
			b := Control(c).Label(desc+name).Tooltip(desc+name).Disabled(disabled).Size(48, 48).Radius(7).Center()
			b.Children(func() {
				iconFace(c, b, 48, t.SurfaceHover)
				if symbol != "" {
					ui.Text(c, symbol).FontSize(16).TextColor(t.Text)
					return
				}
				icon := hidePane
				if p.Hidden {
					icon = showPane
				}
				Symbol(c, icon).TextColor(t.Text)
			})
			if b.Clicked() && !disabled {
				action()
				save()
				c.After(0)
			}
		}
		adjust("−", locale.T(c, "缩小"), current <= low, func() { p.Size = max(low, current-step) })
		value := fmt.Sprintf("%.0f", current)
		if p.Hidden {
			value = "—"
		} else if p.Size == 0 {
			value = locale.T(c, "自动")
		}
		ui.Text(c, value).Width(45).SingleLine().Tooltip(value).TextAlign(ui.Center).FontSize(12).TextColor(t.TextMuted)
		adjust("+", locale.T(c, "增大"), p.Hidden || current >= high, func() { p.Size = min(high, current+step) })
		adjust("", label, false, func() { p.Hidden = !p.Hidden })
	})
}
