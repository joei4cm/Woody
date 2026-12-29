package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/flowui"
	"woody/internal/locale"
)

const (
	maxCardWidth float32 = 174
	cardHeight   float32 = 104
	flowInset    float32 = 20
)

func flowTone(p paint, s string) ui.Color {
	switch s {
	case "running":
		return p.brand
	case "assembled", "kept":
		return p.green
	case "failed", "blocked":
		return p.red
	case "waiting", "cancelled", "reverted":
		return p.ink3
	}
	return p.ink2
}
func unit(v float32) float32 { return min(1, max(0, v)) }

func (m *Model) flowSurface(c *ui.Context, p paint, nodes []module, edit bool) {
	scroll := ui.ScrollBoth(c).Direction(ui.LeftToRight).Basis(0).Grow(1).Radius(14).Clip().Border(1, p.line).Background(p.subtle)
	viewport := scroll.Bounds()
	// Leave space for an entire chain and for tall fan-outs even in a
	// compact window. The graph can be scrolled on either axis.
	depth, rows := 1, 1
	levels := make([]int, len(nodes))
	if order, e := flowOrder(nodes); e == nil {
		count := make([]int, len(nodes))
		for _, i := range order {
			for _, d := range nodes[i].After {
				levels[i] = max(levels[i], levels[d]+1)
			}
			depth = max(depth, levels[i]+1)
			count[levels[i]]++
			rows = max(rows, count[levels[i]])
		}
	}
	if depth == 1 {
		depth = min(len(nodes), 3)
		rows = (len(nodes) + 2) / 3
	}
	cols := float32(max(2, depth))
	cardWidth := min(maxCardWidth, max(138, (viewport.W-2*flowInset-4-(cols-1)*32)/cols))
	dx := max(viewport.W-cardWidth-2*flowInset-4, (cols-1)*(cardWidth+32))
	dy := max(viewport.H-cardHeight-2*flowInset-4, max(1.65, float32(rows-1))*(cardHeight+28))
	w, h := dx+cardWidth+2*flowInset, dy+cardHeight+2*flowInset
	boxes := make([]ui.Rect, len(nodes))
	moving := false
	for i, n := range nodes {
		boxes[i] = ui.Rect{X: flowInset + unit(n.position.X)*dx, Y: flowInset + unit(n.position.Y)*dy, W: cardWidth, H: cardHeight}
		moving = moving || n.status == "running"
	}
	phase := assets.WirePhase(c, scroll, moving && len(m.permissions) == 0)
	scroll.Children(func() {
		plane := ui.Box(c).Size(w, h).Shrink(0)
		f := &m.flow
		if edit && plane.Clicked() {
			f.linking = 0
			f.dragging = false
			m.teamError = ""
		}
		plane.Children(func() {
			for i, n := range nodes {
				rect := boxes[i]
				active := edit && (i == f.selected || f.linking == i+1)
				border := p.lineStrong
				if active || n.status == "running" {
					border = p.brand
				}
				if n.status == "failed" {
					border = p.red
				}
				card := assets.Control(c).Key(i).Label(fmt.Sprintf(locale.T(c, "模块 %d"), i+1)).Absolute().Left(rect.X).Top(rect.Y).Size(cardWidth, cardHeight).Radius(11).Background(p.elevated).Shadow(0, 2, 7, 0, ui.RGBA(20, 42, 68, .07))
				if active {
					card.Shadow(0, 0, 0, 4, p.brand.Alpha(.12))
					if f.reveal && i == f.selected {
						f.reveal = false
						card.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter, Inline: ui.ScrollCenter, Animation: &ui.Animation{Duration: assets.ChangeTime}})
					}
				}
				hint := n.Goal
				if n.Scope != "" {
					hint += " · " + n.Scope
				}
				if n.note != "" {
					hint += "\n" + n.note
				}
				card.Tooltip(hint)
				if edit {
					if card.Hovered() {
						border = p.brand
					}
					if x, y, ok := card.Dragged(); ok && f.linking == 0 {
						f.selected = i
						pos := &f.nodes[i].position
						pos.X = unit(pos.X + x/dx)
						pos.Y = unit(pos.Y + y/dy)
					}
					if card.Clicked() {
						if f.linking != 0 {
							m.finishLink(i)
						} else {
							f.selected = i
							m.teamError = ""
						}
					}
				}
				weight := float32(1)
				if active || n.status == "running" {
					weight = 1.5
				}
				number := n.number
				if number == 0 {
					number = i + 1
				}
				card.Border(weight, border).Children(func() { m.moduleCard(c, p, number, n, active) })
				for _, out := range []bool{false, true} {
					x := rect.X
					if out {
						x += cardWidth
					}
					y := rect.Y + cardHeight/2
					if edit {
						m.flowPort(c, p, boxes, i, out, x, y)
					} else {
						ui.Box(c).Absolute().Left(x-4).Top(y-4).Size(8, 8).Radius(4).Background(flowTone(p, n.status)).Border(1, p.elevated)
					}
				}
			}
		})
		link := 0
		if edit {
			link = f.linking
		}
		pointer, drag := f.pointer, f.dragging
		preview, selected := f.preview, f.selected
		plane.Draw(func(g *ui.Painter, r ui.Rect) {
			for x := r.X + 12; x < r.X+r.W; x += 20 {
				for y := r.Y + 12; y < r.Y+r.H; y += 20 {
					g.Fill(ui.Rect{X: x, Y: y, W: 1.8, H: 1.8}, p.lineStrong.Alpha(.4), 1)
				}
			}
			if edit && link == 0 && preview[0] > 0 && preview[1] > 0 && preview[0] <= len(boxes) && preview[1] <= len(boxes) {
				flowui.Suggestion(g, r, boxes[preview[0]-1], boxes[preview[1]-1], p.brand)
			}
			for i, n := range nodes {
				b := boxes[i]
				for _, up := range n.After {
					if up < 0 || up >= len(boxes) {
						continue
					}
					a := boxes[up]
					tone := p.brand
					if edit && link == 0 && up != selected && i != selected && !c.Preferences().HighContrast {
						tone = p.brand.Mix(p.subtle, .58)
					}
					if !edit {
						tone = flowTone(p, n.status)
					}
					flowui.Wire(g, r, cardHeight, a.X+a.W, a.Y+a.H/2, b.X, b.Y+b.H/2, tone, n.status == "running", phase)
				}
				if n.status == "running" {
					glow := float32(3 + 2*math.Sin(float64(phase)*math.Pi*2))
					g.Stroke(ui.Rect{X: r.X + b.X - glow, Y: r.Y + b.Y - glow, W: b.W + 2*glow, H: b.H + 2*glow}, p.brand.Alpha(.28), 15, 2)
				}
				if link == i+1 && drag {
					flowui.Wire(g, r, cardHeight, b.X+b.W, b.Y+b.H/2, pointer.X, pointer.Y, p.brand, false, 0)
				}
			}
		})
	})
}

func (m *Model) moduleCard(c *ui.Context, p paint, number int, n module, active bool) {
	ui.Column(c).Grow(1).Padding(11, 14).Gap(7).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			col := assets.StageIcon(c, []string{"实现", "规划", "复核"}[n.kind])
			if active {
				col = p.brand
			}
			p.fonts.Monospace(ui.Text(c, fmt.Sprintf("%02d", number))).FontSize(12).Bold().TextColor(col)
			ui.Box(c).Grow(1)
			state := locale.T(c, taskStatusLabel(n.status))
			tone := flowTone(p, n.status)
			if n.status == "" {
				state = locale.T(c, "可并行")
				if len(n.After) > 0 {
					state = fmt.Sprintf(locale.T(c, "%d 个上游"), len(n.After))
				}
				if n.kind == planning {
					state = locale.T(c, "只读规划")
				} else if n.kind == inspection {
					state = locale.T(c, "只读复核")
				}
			}
			if n.status != "" {
				statusDot(c, tone)
			}
			ui.Text(c, state).SingleLine().Shrink(1).FontSize(11).TextColor(tone)
		})
		title := n.Goal
		if title == "" {
			title = locale.T(c, "填写模块任务")
		}
		ui.Text(c, title).FontWeight(600).FontSize(14).SingleLine()
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			name := locale.T(c, "待分配")
			if n.Member != "" {
				name = m.agentDisplayName(n.Member)
			}
			cfg, _ := m.binding(n.Member)
			m.avatarBadge(c, p, cfg.AvatarID, n.Member, 22, avatarInitial(name), p.brand)
			ui.Text(c, name).TextColor(p.ink2).FontSize(12).SingleLine().Grow(1)
		})
	})
}

func (m *Model) finishLink(to int) {
	f := &m.flow
	m.teamError = ""
	if e := f.connect(f.linking-1, to); e != nil {
		m.teamError = e.Error()
	}
}

func (m *Model) flowPort(c *ui.Context, p paint, boxes []ui.Rect, i int, out bool, x, y float32) {
	f := &m.flow
	label := locale.T(c, "接入模块")
	if out {
		label = locale.T(c, "连接模块")
	}
	port := assets.Control(c).Label(fmt.Sprintf("%s %d", label, i+1)).Absolute().Left(x-11).Top(y-11).Size(22, 22).Center().Radius(11)
	tone, fill := p.lineStrong, p.elevated
	if out || f.linking != 0 {
		tone = p.brand
	}
	if port.Hovered() || out && f.linking == i+1 {
		fill = p.brand
	}
	port.Children(func() { ui.Box(c).Size(11, 11).Radius(6).Border(2, tone).Background(fill) })
	if out {
		port.Tooltip(locale.T(c, "拖到下游模块，或点击后选择下游"))
		if dx, dy, dragged := port.Dragged(); dragged && (dx != 0 || dy != 0) {
			f.linking = i + 1
			f.dragging = true
			m.teamError = ""
			px, py, _ := port.PointerPosition()
			f.pointer = ui.Point{X: x - 11 + px, Y: y - 11 + py}
		}
		if _, _, end := port.DragEnded(); end && f.dragging {
			for k, b := range boxes {
				if f.pointer.X >= b.X-12 && f.pointer.X <= b.X+b.W+12 && f.pointer.Y >= b.Y && f.pointer.Y <= b.Y+b.H {
					m.finishLink(k)
					return
				}
			}
			f.linking = 0
			f.dragging = false
		}
	}
	if port.Clicked() {
		f.dragging = false
		m.teamError = ""
		if f.linking != 0 && f.linking != i+1 {
			m.finishLink(i)
		} else if out && f.linking == 0 {
			f.linking = i + 1
			f.selected = i
		} else {
			f.linking = 0
			f.selected = i
		}
	}
}

// A cubic curve with horizontal tangents keeps arrows aligned with ports.
// The travelling marker uses the same samples as the visible stroke.
