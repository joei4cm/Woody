package companion

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/flowui"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// Viewport and incomplete gestures belong to this device. Only world
// coordinates and completed graph edits travel with a draft.
type canvasPlane struct {
	comments          []link.CanvasComment
	editors           []link.CanvasEditor
	flight            *boardFocus
	holding, moving   bool
	changed           map[int]ui.Point
	animationStart    time.Time
	center            ui.Point
	zoom              float32
	manual, mapOpen   bool
	reveal            int
	source, unlink    int
	dragging, invalid bool
	finger            ui.Point
}

const canvasW, canvasH = 170, 92

var planeOut = assets.Icon("collapse")
var planeIn = assets.Icon("expand")

func (p *canvasPlane) cancel() {
	p.flight = nil
	p.source, p.unlink, p.dragging, p.invalid = 0, 0, false, false
}

func (p *canvasPlane) focus(id int) {
	p.cancel()
	p.reveal = id
}

func (p *canvasPlane) magnify(factor, dx, dy float32) {
	p.flight = nil
	if p.zoom <= 0 || factor <= 0 || math.IsNaN(float64(factor)) {
		return
	}
	z := max(.12, min(2, p.zoom*factor))
	// Keep the world point under the pinch fixed on screen.
	p.center.X += dx * (1/p.zoom - 1/z)
	p.center.Y += dy * (1/p.zoom - 1/z)
	p.zoom, p.manual = z, true
}

func (p *canvasPlane) frame(graph *workflow.Canvas, w, h float32) {
	if len(graph.Nodes) == 0 || w <= 0 || h <= 0 {
		p.zoom = 1
		return
	}
	if !p.manual || p.zoom <= 0 {
		a := graph.Nodes[0]
		x, y, r, b := a.X, a.Y, a.X+canvasW, a.Y+canvasH
		for _, n := range graph.Nodes {
			x, y = min(x, n.X), min(y, n.Y)
			r, b = max(r, n.X+canvasW), max(b, n.Y+canvasH)
		}
		p.center = ui.Point{X: (x + r) / 2, Y: (y + b) / 2}
		p.zoom = max(.12, min(1, (w-48)/(r-x), (h-48)/(b-y)))
	}
	if p.reveal != 0 {
		if n := graph.Node(p.reveal); n != nil {
			p.center = ui.Point{X: n.X + canvasW/2, Y: n.Y + canvasH/2}
			p.zoom, p.manual = max(p.zoom, 1), true
		}
		p.reveal = 0
	}
}

func (p *canvasPlane) box(n workflow.CanvasNode, w, h float32) ui.Rect {
	bw, bh := max(48, canvasW*p.zoom), max(48, canvasH*p.zoom)
	return ui.Rect{X: (n.X+canvasW/2-p.center.X)*p.zoom + (w-bw)/2, Y: (n.Y+canvasH/2-p.center.Y)*p.zoom + (h-bh)/2, W: bw, H: bh}
}

func planeTone(c *ui.Context, tool string) ui.Color {
	t := c.Theme()
	var col ui.Color
	switch tool {
	case "shot":
		col = ui.Hex("#7447bc")
	case "video":
		col = ui.Hex("#b24c26")
	case "join":
		return t.Success
	default:
		return t.Accent
	}
	if t.Dark {
		return col.Mix(t.Text, .45)
	}
	return col
}

// Touch slop prevents a slightly unsteady tap from moving a node or
// starting a wire. Keep the entire distance once a drag is intentional.
type planeGesture struct {
	dist, initial ui.Point
	moved         bool
}

func planeMotion(e ui.Element) (*planeGesture, float32, float32, bool, bool) {
	g := ui.Local(e, "motion", func() planeGesture { return planeGesture{} })
	dx, dy, held := e.Dragged()
	if !held {
		if g.moved {
			prev := *g
			*g = planeGesture{}
			return &prev, 0, 0, false, false
		}
		*g = planeGesture{}
		return g, 0, 0, false, false
	}
	if g.moved {
		return g, dx, dy, held, false
	}
	g.dist.X += dx
	g.dist.Y += dy
	if g.dist.X*g.dist.X+g.dist.Y*g.dist.Y < 36 {
		return g, 0, 0, held, false
	}
	g.moved = true
	return g, g.dist.X, g.dist.Y, held, true
}

func planeOutput(n *workflow.CanvasNode) bool {
	return n != nil && (n.Tool == "video" || n.Tool == "shot")
}

func (p *canvasPlane) link(graph *workflow.Canvas, id int) {
	if p.source == id {
		p.cancel()
		return
	}
	if n := graph.Node(id); n != nil && slices.Contains(n.Inputs, p.source) {
		// A tap must never sever a wire. Ask which edge to remove and
		// require an explicit second action in the toolbar.
		graph.Selected, p.unlink = id, id
		p.dragging, p.invalid = false, false
		return
	}
	if graph.Connect(p.source, id) {
		p.cancel()
		return
	}
	p.invalid, p.dragging = true, false
}

// A short settling motion keeps moved cards, sockets and wires aligned.
// The model contains final coordinates throughout. No timer runs at rest.
func (p *canvasPlane) animateRemote(before, after workflow.Canvas) {
	p.changed = nil
	p.animationStart = time.Time{}
	for _, n := range after.Nodes {
		point := ui.Point{X: n.X, Y: n.Y}
		if old := before.Node(n.ID); old != nil {
			if workflow.EqualContent(workflow.Canvas{Nodes: []workflow.CanvasNode{*old}}, workflow.Canvas{Nodes: []workflow.CanvasNode{n}}) {
				continue
			}
			point = ui.Point{X: old.X, Y: old.Y}
		}
		if p.changed == nil {
			p.changed = map[int]ui.Point{}
		}
		p.changed[n.ID] = point
	}
}

func (p *canvasPlane) transition(c *ui.Context) float32 {
	if len(p.changed) == 0 {
		return 0
	}
	if p.animationStart.IsZero() {
		p.animationStart = c.Now()
	}
	f := float32(c.Now().Sub(p.animationStart)) / float32(260*time.Millisecond)
	if f >= 1 || c.Preferences().ReduceMotion || c.Preferences().HighContrast || !c.WindowActive() || p.holding || p.source != 0 {
		p.changed = nil
		return 0
	}
	c.After(time.Second / 60)
	return 1 - f
}

func (p *canvasPlane) view(c *ui.Context, graph *workflow.Canvas, height float32) bool {
	return p.viewCards(c, graph, height, nil)
}
func (p *canvasPlane) viewCards(c *ui.Context, graph *workflow.Canvas, height float32, posters *phonePosters) (edit bool) {
	t := c.Theme()
	h := max(1, height-48)
	plane := ui.Box(c).Key(p).Height(h).Shrink(0).Clip().Radius(12).Direction(ui.LeftToRight).Background(t.Surface.Mix(t.TextMuted, .055)).Border(1, t.Border)
	w := plane.Bounds().W
	p.frame(graph, w, h)
	p.travel(c, w, h)
	if dest := graph.Node(p.unlink); (p.source != 0 && graph.Node(p.source) == nil) || (p.unlink != 0 && (dest == nil || !slices.Contains(dest.Inputs, p.source))) {
		p.cancel()
	}
	plane.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputZoom {
			return false
		}
		p.dragging = false
		p.magnify(ev.Scale, ev.X-w/2, ev.Y-h/2)
		return true
	})
	pan, dx, dy, held, _ := planeMotion(plane)
	if held && !p.dragging && pan.moved {
		p.flight = nil
		p.center.X -= dx / p.zoom
		p.center.Y -= dy / p.zoom
		p.manual = true
	}
	if plane.Clicked() && !pan.moved {
		p.cancel()
	}
	p.holding, p.moving = held, false
	rest := p.transition(c)
	boxes := make(map[int]ui.Rect, len(graph.Nodes))
	colors := make(map[int]ui.Color, len(graph.Nodes))
	for _, n := range graph.Nodes {
		if from, ok := p.changed[n.ID]; ok {
			n.X += (from.X - n.X) * rest * rest * rest
			n.Y += (from.Y - n.Y) * rest * rest * rest
		}
		boxes[n.ID] = p.box(n, w, h)
		colors[n.ID] = planeTone(c, n.Tool)
	}
	// At overview scale adjacent 48dp sockets would overlap. Use whole
	// cards as targets and offer the selected output in the toolbar.
	sockets := p.zoom >= .72
	plane.Children(func() {
		for i := range graph.Nodes {
			n := &graph.Nodes[i]
			b := boxes[n.ID]
			tone := colors[n.ID]
			name := editorTitle(c, n.Tool)
			icon, format := nodes, ""
			for _, kind := range editorTools {
				if kind.key == n.Tool {
					icon, format = kind.icon, kind.short
					break
				}
			}
			num := fmt.Sprintf("%02d", i+1)
			active := n.ID == graph.Selected
			target := p.source != 0 && (graph.CanConnect(p.source, n.ID) || slices.Contains(n.Inputs, p.source))
			card := assets.Control(c).Key(n.ID).Label(num+" "+name).Absolute().Left(b.X).Top(b.Y).Size(b.W, b.H).Radius(10).Clip().Shadow(0, 2, 6, 0, ui.RGBA(10, 22, 29, .09))
			card.Background(t.Surface).Border(1, t.Border)
			if active || target || n.ID == p.source {
				card.Border(2, tone).Background(t.Surface.Mix(tone, .06))
				if active {
					card.Shadow(0, 0, 0, 4, tone.Alpha(.14))
				}
			}
			if _, changed := p.changed[n.ID]; changed {
				card.Background(t.Background.Mix(tone, .16*rest+.04))
			}
			if p.source != 0 && !target && n.ID != p.source {
				card.Opacity(.48)
			}
			// A touch can end over the card even after a long drag because
			// the card follows the finger. Never open the inspector then.
			move, dx, dy, held, began := planeMotion(card)
			p.holding = p.holding || held
			if move.moved && p.source == 0 {
				p.moving = p.moving || held
				if began {
					p.flight = nil
					move.initial = ui.Point{X: n.X, Y: n.Y}
					graph.Selected = n.ID
					p.manual = true
				}
				if held {
					n.X = max(-32768, min(32768, n.X+dx/p.zoom))
					n.Y = max(-32768, min(32768, n.Y+dy/p.zoom))
				} else if _, _, released := card.DragEnded(); !released || card.PressCanceled() {
					n.X, n.Y = move.initial.X, move.initial.Y
				}
			}
			if planeOutput(n) && card.LongPressed() && !move.moved {
				p.cancel()
				graph.Selected, p.source = n.ID, n.ID
			}
			if card.Clicked() && !move.moved {
				if p.source == 0 {
					graph.Selected = n.ID
					edit = true
				} else {
					p.link(graph, n.ID)
				}
			}
			picture := posters.image(n.ID, c.WindowActive() && card.InView() && plane.InView() && !p.holding && p.source == 0)
			card.Children(func() {
				if picture != nil {
					if assets.NodePoster(c, picture, i+1, name, n.Tool != "shot", true, p.source == 0, b.W, b.H) {
						posters.open(n.ID)
					}
				} else {
					body := ui.Column(c).Fill().Gap(5)
					if b.H < 84 {
						body.Justify(ui.Center)
					}
					body.Children(func() {
						if b.W < 105 {
							ui.Row(c).Center().Gap(4).Children(func() {
								if b.W >= 56 {
									assets.Inline(c, icon).TextColor(tone)
								}
								ui.Text(c, num).FontFeatures("tnum").FontSize(13).FontWeight(600).TextColor(tone)
							})
							if b.W >= 55 {
								ui.Text(c, format).SingleLine().TextAlign(ui.Center).FontSize(11).TextColor(t.TextMuted)
							}
							return
						}
						head := ui.Row(c).Padding(0, 9).Gap(5).AlignItems(ui.Center)
						if b.H >= 84 {
							head.Height(27).Background(tone.Alpha(.08))
						}
						head.Children(func() {
							assets.Inline(c, icon).TextColor(tone)
							ui.Text(c, name).SingleLine().Basis(0).Grow(1).FontSize(13).FontWeight(600)
							ui.Text(c, num).FontSize(12).FontFeatures("tnum").TextColor(tone)
						})
						caption := strings.TrimSpace(n.Text)
						if n.Tool == "video" && n.Model != "" {
							caption = n.Model
						}
						if caption == "" {
							caption = format
						}
						ui.Text(c, caption).Margin(0, 9).SingleLine().FontSize(12).TextColor(t.TextMuted)
						if b.H >= 84 && caption != format {
							ui.Text(c, format).Margin(0, 9).SingleLine().FontSize(11).FontWeight(550).TextColor(tone)
						}
					})
				}
				p.presenceDots(c, n.ID, b)
				p.commentBadge(c, n.ID, b)
			})
		}
		if sockets {
			for i, n := range graph.Nodes {
				if n.Tool == "join" || n.Tool == "video" && !workflow.VideoProfile(n.Model).TextOnly {
					p.port(c, graph, n, i+1, boxes, false)
				}
				if planeOutput(&n) {
					p.port(c, graph, n, i+1, boxes, true)
				}
			}
		}
		if p.mapOpen && p.source == 0 {
			mini := make(map[int]assets.MiniNode, len(boxes))
			for _, n := range graph.Nodes {
				mini[n.ID] = assets.MiniNode{Box: boxes[n.ID], Tone: colors[n.ID], Parents: n.Inputs, Selected: n.ID == graph.Selected}
			}
			assets.MiniMap(c, w, h, mini, func(dx, dy float32, snap bool) {
				p.flight = nil
				p.center.X += dx / p.zoom
				p.center.Y += dy / p.zoom
				p.manual = true
				if snap {
					p.zoom = max(p.zoom, 1)
				}
			})
		}
	})
	// Never capture a mutable graph in a painter callback.
	type edge struct{ from, to int }
	var edges []edge
	for _, n := range graph.Nodes {
		for _, from := range n.Inputs {
			edges = append(edges, edge{from, n.ID})
		}
	}
	drag, source, ptr := p.dragging, p.source, p.finger
	phase := assets.WirePhase(c, plane, drag)
	step := 24 * p.zoom
	for step < 18 {
		step *= 2
	}
	x0 := float32(math.Mod(float64(w/2-p.center.X*p.zoom), float64(step)))
	y0 := float32(math.Mod(float64(h/2-p.center.Y*p.zoom), float64(step)))
	plane.Draw(func(g *ui.Painter, r ui.Rect) {
		for x := x0; x < r.W; x += step {
			for y := y0; y < r.H; y += step {
				g.Fill(ui.Rect{X: r.X + x, Y: r.Y + y, W: 1.5, H: 1.5}, t.TextMuted.Alpha(.24), 1)
			}
		}
		for _, e := range edges {
			a, b := boxes[e.from], boxes[e.to]
			if a.W > 0 && b.W > 0 {
				flowui.Wire(g, r, a.H, a.X+a.W, a.Y+a.H/2, b.X, b.Y+b.H/2, colors[e.from], false, phase)
			}
		}
		if a := boxes[source]; drag && a.W > 0 {
			flowui.Wire(g, r, a.H, a.X+a.W, a.Y+a.H/2, ptr.X, ptr.Y, colors[source], true, phase)
		}
	})
	p.toolbar(c, graph)
	return edit
}

func (p *canvasPlane) port(c *ui.Context, graph *workflow.Canvas, n workflow.CanvasNode, number int, boxes map[int]ui.Rect, out bool) {
	b := boxes[n.ID]
	x, y := b.X, b.Y+b.H/2
	label := locale.T(c, "接入模块")
	tone := planeTone(c, n.Tool)
	if out {
		label = locale.T(c, "连接模块")
		x += b.W
	} else if n.Tool == "video" {
		tone = planeTone(c, "shot")
	} else {
		tone = planeTone(c, "video")
	}
	port := assets.Control(c).Label(fmt.Sprintf("%s %d", label, number)).Key(fmt.Sprintf("wire/%d/%t", n.ID, out)).Absolute().Left(x-24).Top(y-24).Size(48, 48).Center()
	port.Children(func() {
		fill := c.Theme().Background
		if out || len(n.Inputs) > 0 {
			fill = tone
		}
		if p.source != 0 && (p.source == n.ID && out || !out && graph.CanConnect(p.source, n.ID)) {
			ui.Box(c).Absolute().Size(28, 28).Radius(14).Background(tone.Alpha(.16))
		}
		ui.Box(c).Size(14, 14).Radius(7).Border(2, tone).Background(fill)
	})
	if out {
		gesture, _, _, held, _ := planeMotion(port)
		if held && gesture.moved {
			p.cancel()
			p.source, p.dragging = n.ID, true
			graph.Selected = n.ID
			px, py, _ := port.PointerPosition()
			p.finger = ui.Point{X: x - 24 + px, Y: y - 24 + py}
		}
		_, _, released := port.DragEnded()
		if (!held && !released || port.PressCanceled()) && p.dragging && p.source == n.ID {
			p.cancel()
			return
		}
		if released && p.dragging && p.source == n.ID {
			for _, target := range graph.Nodes {
				rect := boxes[target.ID]
				if target.ID != n.ID && p.finger.X >= rect.X-24 && p.finger.X <= rect.X+rect.W && p.finger.Y >= rect.Y && p.finger.Y <= rect.Y+rect.H {
					p.link(graph, target.ID)
					return
				}
			}
			p.cancel()
			return
		}
	}
	if !port.Clicked() {
		return
	}
	switch {
	case out:
		same := p.source == n.ID
		p.cancel()
		graph.Selected = n.ID
		if !same {
			p.source = n.ID
		}
	case p.source != 0:
		p.link(graph, n.ID)
	case len(n.Inputs) > 0:
		graph.Selected = n.ID
		p.source, p.unlink = n.Inputs[0], n.ID
	default:
		graph.Selected = n.ID
	}
}

func (p *canvasPlane) toolbar(c *ui.Context, graph *workflow.Canvas) {
	t := c.Theme()
	tr := func(s string) string { return locale.T(c, s) }
	ui.Row(c).Height(48).Shrink(0).AlignItems(ui.Center).Children(func() {
		if p.source != 0 {
			idx := slices.IndexFunc(graph.Nodes, func(n workflow.CanvasNode) bool { return n.ID == p.source }) + 1
			if dest := graph.Node(p.unlink); dest != nil {
				if len(dest.Inputs) > 1 && glyph(c, nextIcon, tr("下一步"), false, false) {
					p.source = dest.Inputs[(slices.Index(dest.Inputs, p.source)+1)%len(dest.Inputs)]
				}
				label := fmt.Sprintf(tr("断开上游 %d"), idx)
				remove := assets.Control(c).Height(48).Grow(1).Basis(0).Center().Label(label)
				remove.Children(func() { ui.Text(c, label).SingleLine().FontSize(14).TextColor(t.Danger) })
				if remove.Clicked() {
					graph.Disconnect(p.source, p.unlink)
					p.cancel()
				}
			} else {
				color, label := t.Accent, tr("拖到下游模块，或点击后选择下游")
				if p.invalid {
					color, label = t.Danger, tr("无法连接这些端口")
				}
				ui.Text(c, fmt.Sprintf("%02d →", idx)).FontSize(13).TextColor(color).Padding(0, 6)
				ui.Text(c, label).FontSize(13).MaxLines(2).TextColor(color).Grow(1).Basis(0)
			}
			if glyph(c, xmark, tr("取消"), false, false) {
				p.cancel()
			}
			return
		}
		if glyph(c, planeOut, tr("缩小"), false, p.zoom <= .12) {
			p.magnify(.8, 0, 0)
		}
		fit := assets.Control(c).Size(56, 48).Center().Label(tr("适应画布")).Tooltip(tr("适应画布"))
		fit.Children(func() {
			ui.Text(c, fmt.Sprintf("%.0f%%", 100*p.zoom)).FontFeatures("tnum").FontSize(13).TextColor(t.TextMuted)
		})
		if fit.Clicked() {
			p.flight = nil
			p.manual = false
		}
		if glyph(c, planeIn, tr("放大"), false, p.zoom >= 2) {
			p.magnify(1.25, 0, 0)
		}
		assets.MapButton(c, &p.mapOpen, true)
		ui.Spacer(c)
		if glyph(c, nodes, tr("连接模块"), false, !planeOutput(graph.Node(graph.Selected))) {
			p.source = graph.Selected
		}
		if glyph(c, editorJoin, tr("自动布局"), false, false) {
			graph.Layout()
			p.flight = nil
			p.manual = false
		}
	})
}
