package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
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
	scroll := ui.ScrollBoth(c).Basis(0).Grow(1).Radius(14).Clip().Border(1, p.line).Background(p.subtle)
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
	phase := float32(.5)
	if moving && !c.Preferences().ReduceMotion {
		const period = 1500 * time.Millisecond
		phase = float32(c.Now().UnixNano()%int64(period)) / float32(period)
		c.After(time.Second / 30)
	}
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
				card := ui.ButtonBase(c).Key(i).Label(fmt.Sprintf("模块 %d", i+1)).Absolute().Left(rect.X).Top(rect.Y).Size(cardWidth, cardHeight).Radius(13).Background(p.elevated).Shadow(0, 3, 8, 0, ui.RGBA(20, 42, 68, .07))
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
					weight = 2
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
		plane.Draw(func(g *ui.Painter, r ui.Rect) {
			for x := r.X + 12; x < r.X+r.W; x += 20 {
				for y := r.Y + 12; y < r.Y+r.H; y += 20 {
					g.Fill(ui.Rect{X: x, Y: y, W: 1.8, H: 1.8}, p.lineStrong.Alpha(.68), 1)
				}
			}
			for i, n := range nodes {
				b := boxes[i]
				for _, up := range n.After {
					if up < 0 || up >= len(boxes) {
						continue
					}
					a := boxes[up]
					tone := p.brand
					if !edit {
						tone = flowTone(p, n.status)
					}
					wire(g, r, a.X+a.W, a.Y+a.H/2, b.X, b.Y+b.H/2, tone, n.status == "running", phase)
				}
				if n.status == "running" {
					glow := float32(3 + 2*math.Sin(float64(phase)*math.Pi*2))
					g.Stroke(ui.Rect{X: r.X + b.X - glow, Y: r.Y + b.Y - glow, W: b.W + 2*glow, H: b.H + 2*glow}, p.brand.Alpha(.28), 15, 2)
				}
				if link == i+1 && drag {
					wire(g, r, b.X+b.W, b.Y+b.H/2, pointer.X, pointer.Y, p.brand, false, 0)
				}
			}
		})
	})
}

func (m *Model) moduleCard(c *ui.Context, p paint, number int, n module, active bool) {
	ui.Column(c).Grow(1).Padding(11, 14).Gap(7).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			col := p.ink3
			if active {
				col = p.brand
			}
			ui.Text(c, fmt.Sprintf("%02d", number)).Font(fontMono).FontSize(12).Bold().TextColor(col)
			ui.Box(c).Grow(1)
			state := taskStatusLabel(n.status)
			tone := flowTone(p, n.status)
			if n.status == "" {
				state = "可并行"
				if len(n.After) > 0 {
					state = fmt.Sprintf("%d 个上游", len(n.After))
				}
				if n.kind == planning {
					state = "只读规划"
				} else if n.kind == inspection {
					state = "只读复核"
				}
			}
			if n.status != "" {
				statusDot(c, tone)
			}
			ui.Text(c, state).FontSize(11).TextColor(tone)
		})
		title := n.Goal
		if title == "" {
			title = "填写模块任务"
		}
		ui.Text(c, title).Bold().FontSize(14).SingleLine()
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			name := "待分配"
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
	label := "接入模块"
	if out {
		label = "连接模块"
	}
	port := ui.ButtonBase(c).Label(fmt.Sprintf("%s %d", label, i+1)).Absolute().Left(x-11).Top(y-11).Size(22, 22).Center().Radius(11)
	tone, fill := p.lineStrong, p.elevated
	if out || f.linking != 0 {
		tone = p.brand
	}
	if port.Hovered() || out && f.linking == i+1 {
		fill = p.brand
	}
	port.Children(func() { ui.Box(c).Size(11, 11).Radius(6).Border(2, tone).Background(fill) })
	if out {
		port.Tooltip("拖到下游模块，或点击后选择下游")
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
func wire(g *ui.Painter, r ui.Rect, x, y, u, v float32, col ui.Color, live bool, phase float32) {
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
		t := phase * float32(len(points)-1)
		i := min(int(t), len(points)-2)
		a, b := points[i], points[i+1]
		t -= float32(i)
		dot := [2]float32{a[0] + t*(b[0]-a[0]), a[1] + t*(b[1]-a[1])}
		for _, size := range []float32{8, 4} {
			color := col
			if size > 4 {
				color = col.Alpha(.22)
			}
			g.Fill(ui.Rect{X: dot[0] - size, Y: dot[1] - size, W: 2 * size, H: 2 * size}, color, size)
		}
	}
}
