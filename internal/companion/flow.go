package companion

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/flowui"
	"woody/internal/link"
	"woody/internal/locale"
)

// The touch editor numbers modules in dependency order. Independent modules
// share a column. Pick a card to edit it, leaving room for the keyboard.
func (m *Model) flow(c *ui.Context, parts []link.Part, w *link.Workbench, selected *int) bool {
	clicked := false
	if len(parts) == 0 || len(parts) > 6 {
		return false
	}
	const width, height, dx, dy = 116, 68, 151, 83
	t := c.Theme()
	levels, counts := [6]int{}, [6]int{}
	rows, cols := 1, 1
	rects := make([]ui.Rect, len(parts))
	hint, show := partGraph(parts).First()
	moving := false
	for i, p := range parts {
		for _, k := range p.After {
			if k < 0 || k >= i {
				return false
			}
			levels[i] = max(levels[i], levels[k]+1)
		}
		d := levels[i]
		rects[i] = ui.Rect{X: float32(10 + d*dx), Y: float32(10 + counts[d]*dy), W: width, H: height}
		counts[d]++
		rows = max(rows, counts[d])
		cols = max(cols, d+1)
		moving = moving || p.Status == "running"
	}
	for i, d := range levels[:len(parts)] {
		rects[i].Y += float32(rows-counts[d]) * dy / 2
	}
	ui.ScrollBoth(c).Direction(ui.LeftToRight).Radius(14).Clip().Height(float32(min(rows, 3)*dy + 6)).Background(t.Accent.Alpha(.06)).Children(func() {
		plane := ui.Box(c).Size(float32(cols*dx-15), float32(rows*dy+6)).Shrink(0)
		phase := assets.WirePhase(c, plane, moving)
		plane.Draw(func(g *ui.Painter, r ui.Rect) {
			if selected != nil && show {
				flowui.Suggestion(g, r, rects[hint.From], rects[hint.To], t.Accent)
			}
			for i, p := range parts {
				b := rects[i]
				for _, k := range p.After {
					a := rects[k]
					flowui.Wire(g, r, height, a.X+width, a.Y+height/2, b.X, b.Y+height/2, t.Accent, p.Status == "running", phase)
				}
			}
		})
		plane.Children(func() {
			for i, p := range parts {
				rect := rects[i]
				name := p.Member
				if selected != nil {
					for _, a := range w.Members {
						if a.ID == p.Member {
							name = a.Name
						}
					}
				}
				if p.Node != "" && p.Peer != "" {
					name = "→ " + peerName(m.destination(p.Node), p.Peer)
					if p.Node == link.Pool {
						name = "→ " + locale.T(c, "协作主机")
					}
				}
				if name == "" {
					name = locale.T(c, "待分配")
				}
				status := locale.T(c, p.Kind)
				if p.Status != "" {
					status = locale.T(c, label(p.Status))
				}
				b := assets.Control(c).Key(i).Label(fmt.Sprintf(locale.T(c, "模块 %d"), i+1)).Absolute().Left(rect.X).Top(rect.Y).Size(width, height).Radius(12).Center().Background(t.Background).Border(1, t.Border)
				if selected != nil && i == *selected || p.Status == "running" {
					b.Border(2, t.Accent)
				}
				if p.Status == "failed" {
					b.Border(2, t.Danger)
				}
				b.Children(func() {
					ui.Column(c).Center().Gap(5).Children(func() {
						ui.Text(c, fmt.Sprintf("%02d   %s", i+1, status)).FontSize(12).Bold().TextColor(t.Accent)
						ui.Text(c, name).MaxWidth(width - 14).FontSize(13).SingleLine()
					})
				})
				if b.Clicked() && selected != nil {
					*selected = i
					clicked = true
				}
			}
		})
	})
	return clicked
}
