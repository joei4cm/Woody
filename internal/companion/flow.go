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
func (m *Model) flow(c *ui.Context, parts []link.Part, w *link.Workbench, selected *int, reveal bool) bool {
	clicked := false
	if len(parts) == 0 || len(parts) > 6 {
		return false
	}
	const height, dy = 82, 96
	scroll := ui.ScrollBoth(c).Direction(ui.LeftToRight).Radius(12).Clip()
	width := float32(130)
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
		rects[i] = ui.Rect{X: float32(10), Y: float32(10 + counts[d]*dy), W: width, H: height}
		counts[d]++
		rows = max(rows, counts[d])
		cols = max(cols, d+1)
		moving = moving || p.Status == "running"
	}
	width = max(86, min(width, (scroll.Bounds().W-20-24*float32(cols-1))/float32(cols)))
	dx := width + 24
	panelW := max(scroll.Bounds().W-2, float32(cols)*dx-4)
	for i, d := range levels[:len(parts)] {
		rects[i].W = width
		rects[i].X = (panelW-(float32(cols)*dx-24))/2 + float32(d)*dx
		rects[i].Y += float32(rows-counts[d]) * dy / 2
	}
	scroll.Height(float32(min(rows, 3)*dy+6)).Background(t.Surface.Mix(t.TextMuted, .06)).Border(1, t.Border).Children(func() {
		plane := ui.Box(c).Size(panelW, float32(rows*dy+6)).Shrink(0)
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
				b := assets.Control(c).Key(i).Label(fmt.Sprintf(locale.T(c, "模块 %d"), i+1)).Absolute().Left(rect.X).Top(rect.Y).Size(width, height).Radius(10).Center().Background(t.Surface).Border(1, t.Border).Tooltip(p.Goal)
				if reveal && selected != nil && i == *selected {
					b.ScrollIntoView(ui.ScrollIntoViewOptions{Inline: ui.ScrollCenter, Animation: &ui.Animation{Duration: assets.ChangeTime}})
				}
				if selected != nil && i == *selected || p.Status == "running" {
					b.Border(1.5, t.Accent).Shadow(0, 0, 0, 3, t.Accent.Alpha(.12))
				}
				if p.Status == "failed" {
					b.Border(2, t.Danger)
				}
				b.Children(func() {
					ui.Column(c).Fill().Padding(6, 8).Gap(4).Justify(ui.Center).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(3).Children(func() {
							tone := assets.StageIcon(c, p.Kind)
							if p.Status == "failed" {
								tone = t.Danger
							}
							ui.Text(c, fmt.Sprintf("%02d", i+1)).FontSize(11).FontFeatures("tnum").FontWeight(600).TextColor(tone)
							ui.Spacer(c)
							ui.Text(c, status).SingleLine().Shrink(1).FontSize(11).TextColor(tone)
						})
						if p.Goal != "" {
							ui.Text(c, p.Goal).FontSize(13).FontWeight(600).SingleLine()
						}
						ui.Text(c, name).FontSize(12).TextColor(t.TextMuted).SingleLine()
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
