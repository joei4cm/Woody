package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/flowui"
	"woody/internal/locale"
	"woody/internal/workflow"
)

type cutCard struct {
	index                      int
	kind, title, caption, meta string
	inputs                     []int
	in, out                    bool
	col, row                   int
}

func (n cutCard) tone(p paint) ui.Color {
	switch n.kind {
	case "video":
		return p.vid
	case "shot":
		return p.img
	case "join":
		return p.green
	default:
		return p.brand
	}
}

func (d *personalDirector) nodes(image string) [cutNode + 1]cutCard {
	var cards [cutNode + 1]cutCard
	shots := 0
	for _, s := range d.proposal.Steps {
		if s.Tool == "shot" {
			shots++
		}
	}
	shot, other := 0, shots
	for i, s := range d.proposal.Steps {
		n := cutCard{index: i + 1, kind: s.Tool, title: planTools[s.Tool].name, caption: s.Text, meta: strings.ToUpper(s.Tool)}
		if s.Tool == "shot" {
			n.row, n.meta, n.out = shot, "PNG", true
			if image != "" {
				n.meta += "  ·  " + image
			}
			shot++
		} else {
			n.row = other
			other++
		}
		cards[i] = n
	}
	col := 0
	if len(d.proposal.Steps) > 0 {
		col++
	}
	for i, clip := range d.Clips {
		profile := workflow.VideoProfile(clip.Model)
		n := cutCard{index: len(d.proposal.Steps) + i + 1, kind: "video", title: "图生视频", caption: profile.Name, meta: "MP4", in: !profile.TextOnly, out: true, col: col, row: i}
		if profile.TextOnly {
			n.title = "文生视频"
		}
		if workflow.IsCloud(clip.Model) {
			n.meta = d.sample[firstClip+i].Sampling.Summary(clip.Model, d.aspect)
		} else if profile.Name != "" {
			n.meta = fmt.Sprintf("MP4  ·  %d f  ·  %d fps", profile.Frames, profile.FPS)
		}
		if clip.Source >= 0 {
			n.inputs = []int{clip.Source}
			if clip.End != 0 {
				n.inputs = append(n.inputs, clip.End-1)
			}
		}
		cards[firstClip+i] = n
	}
	if d.Cut != nil {
		n := cutCard{index: d.nodeCount(), kind: "join", title: "合成短片", in: true, col: col + 1, meta: "FFmpeg  ·  MP4"}
		var nums []string
		for _, k := range d.Cut {
			n.inputs = append(n.inputs, firstClip+k)
			nums = append(nums, fmt.Sprintf("%02d", cards[firstClip+k].index))
		}
		n.caption = strings.Join(nums, " → ")
		cards[cutNode] = n
	}
	return cards
}

const cardW, cardH, colGap, rowGap = 184, 102, 68, 40

func (m *Model) cutSurface(c *ui.Context, p paint, h float32) {
	d := &m.director
	image := m.canvasModel()
	current := -1
	var done, running [cutNode + 2]bool
	// With an empty editor the active graph occupies the same surface.
	// Its connections are immutable, so dragging cannot change an approved job.
	if i := d.index(d.active); d.live == nil && i >= 0 && d.nodeCount() == 0 && d.Tasks[i].Wired {
		run := d.Tasks[i]
		current = run.Cursor() + 1
		for j, s := range run.Steps {
			done[j+1] = s.Output != ""
			running[j+1] = !done[j+1] && (current == j+1 || s.Submitting || s.Pending != nil)
		}
		p, b := run.Draft()
		d = &personalDirector{proposal: p, cuttingRoom: cuttingRoom{Board: b, zoom: d.zoom, pan: d.pan, manualView: d.manualView, viewCenter: d.viewCenter}}
		image = run.Image
		defer func() {
			m.director.zoom, m.director.pan, m.director.viewCenter, m.director.manualView = d.zoom, d.pan, d.viewCenter, d.manualView
		}()
	}
	m.preparePosters(current > 0)
	cards := d.nodes(image)
	tr := func(k string) string { return locale.T(c, k) }
	plane := ui.Box(c).Direction(ui.LeftToRight).Height(h).Radius(12).Clip().Background(p.subtle).Border(1, p.line)
	width := plane.Bounds().W
	if width <= 0 {
		c.After(time.Millisecond)
	}
	boxes := d.positionNodes(cards, width, h)
	scale := d.zoom
	origin := d.pan
	if dx, dy, held := plane.Dragged(); held && !d.dragging && (dx != 0 || dy != 0) {
		d.manualView = true
		d.pan.X += dx
		d.pan.Y += dy
	}
	if plane.Clicked() {
		d.linking, d.dragging = 0, false
		d.problem = ""
	}
	partial := d.partial && current < 0 && d.nodeCount() > 0 && !d.draft && d.linking == 0
	var path [cutNode + 1]bool
	if partial {
		path = executionPath(&cards, d.selected)
	}
	phase := assets.WirePhase(c, plane, d.dragging || current > 0)
	plane.Children(func() {
		if d.nodeCount() == 0 {
			m.canvasStart(c, p, h)
			return
		}
		for id, n := range cards {
			if n.kind == "" {
				continue
			}
			box := boxes[id]
			tone := n.tone(p)
			active := d.selected == id && !d.draft
			if current > 0 {
				active = running[n.index]
				if done[n.index] {
					tone = p.green
				}
			}
			label := fmt.Sprintf("%02d %s", n.index, tr(n.title))
			card := assets.Control(c).Key(id).Label(label).Absolute().Left(box.X).Top(box.Y).Size(cardW, cardH).TransformOrigin(0, 0).Scale(scale, scale).Background(p.elevated).Radius(10).Shadow(0, 3, 9, 0, ui.RGBA(15, 31, 49, .09))
			if active || d.canConnect(d.linking-1, id) || d.linking == id+1 {
				card.Border(2, tone).Background(p.elevated.Mix(tone, .04))
				if active {
					card.Shadow(0, 0, 0, 4, tone.Alpha(.13))
				}
			} else if card.Hovered() {
				card.Border(1, tone)
			} else {
				card.Border(1, p.lineStrong)
			}
			if partial {
				if path[id] {
					card.Background(p.elevated.Mix(p.brand, .055)).Border(2, p.brand)
					if active {
						card.Shadow(0, 0, 0, 4, p.brand.Alpha(.13))
					}
				} else if !card.Hovered() && !card.Focused() {
					card.Background(p.elevated.Mix(p.subtle, .58)).Border(1, p.line)
				}
			}
			if d.live != nil {
				if card.Pressed() {
					d.live.hold = true
				}
				d.live.accent(c, p, card, d.canvasIDs[id])
				d.live.boardMarker(c, p, card, d.canvasIDs[id], box, scale)
			}
			if dx, dy, held := card.Dragged(); current < 0 && held && d.linking == 0 && (dx != 0 || dy != 0) {
				d.selectNode(id)
				d.manualView = true
				d.offset[id].X += dx
				d.offset[id].Y += dy
			}
			if card.Clicked() && current < 0 {
				if d.linking > 0 && d.linking != id+1 {
					d.connect(d.linking-1, id)
				} else {
					d.selectNode(id)
					d.problem = ""
				}
			}
			key := d.canvasIDs[id]
			if current > 0 {
				key = n.index
			}
			picture := m.poster(key, c.WindowActive() && card.InView() && plane.InView() && !d.dragging && !card.Pressed() && !plane.Pressed())
			card.Children(func() {
				if picture != nil {
					if assets.NodePoster(c, picture, n.index, tr(n.title), n.kind != "shot", false, current < 0 && d.linking == 0 && d.transfer.device == nil && scale >= .72, cardW, cardH) {
						d.selectNode(id)
						d.closeNodeResults()
						d.transfer = canvasTransfer{results: &nodeResults{}}
						if d.live != nil {
							d.live.discussion.open = false
						}
					}
					return
				}
				if scale < .78 {
					ui.Column(c).Size(cardW-4, cardH-4).Padding(10, 15).Gap(5).Justify(ui.Center).Children(func() {
						ui.Text(c, label).SingleLine().FontWeight(600).FontSize(20).TextColor(tone)
						if running[n.index] {
							ui.Text(c, assets.NodeStatus(c, m.director.gpu.meters[n.index-1])).SingleLine().FontSize(16).TextColor(tone)
						} else {
							ui.Text(c, strings.SplitN(n.meta, " ", 2)[0]).FontSize(16).TextColor(p.ink2)
						}
					})
					return
				}
				ui.Column(c).Size(cardW-4, cardH-4).Gap(5).Clip().Radius(8).Children(func() {
					ui.Row(c).Height(29).Background(tone.Alpha(.075)).Padding(0, 11).AlignItems(ui.Center).Gap(6).Children(func() {
						if done[n.index] {
							assets.Symbol(c, iconCheck).TextColor(tone)
						} else {
							assets.Symbol(c, planTools[n.kind].icon).TextColor(tone)
						}
						ui.Text(c, tr(n.title)).FontSize(13).FontWeight(600).SingleLine().Grow(1).Basis(0)
						if partial && path[id] {
							icon, tip := iconFlow, tr("包含上游节点")
							if active {
								icon, tip = iconPlay, tr("运行到此节点")
							}
							assets.Enter(c, ui.Row(c)).Gap(3).AlignItems(ui.Center).Padding(2, 5).Radius(5).Background(p.active).Tooltip(tip).Children(func() {
								assets.Inline(c, icon).TextColor(p.brand)
								p.fonts.Monospace(ui.Text(c, fmt.Sprintf("%02d", n.index))).FontSize(11).FontWeight(600).TextColor(p.brand)
							})
						} else {
							p.fonts.Monospace(ui.Text(c, fmt.Sprintf("%02d", n.index))).FontSize(11).TextColor(p.ink3)
						}
					})
					caption := strings.TrimSpace(n.caption)
					if caption == "" {
						caption = tr("编辑")
						if n.kind == "video" {
							caption = tr("选择模型")
						} else if n.kind == "join" {
							caption = tr("请连接至少两个视频")
						}
					}
					ui.Column(c).Gap(3).Padding(0, 12).Children(func() {
						if running[n.index] {
							progress := m.director.gpu.meters[n.index-1]
							ui.Text(c, caption).FontSize(13).SingleLine().TextColor(p.ink2).Tooltip(limited(caption, 250))
							ui.Text(c, assets.NodeStatus(c, progress)).FontSize(12).FontFeatures("tnum").SingleLine().TextColor(tone)
							assets.NodeTrack(c, progress)
							return
						}
						ui.Text(c, caption).FontSize(13).MaxLines(2).LineHeight(1.3).Height(35).Clip().TextColor(p.ink2).Tooltip(limited(caption, 250))
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							format, detail, _ := strings.Cut(n.meta, "  ·  ")
							if format == "PNG" || format == "MP4" || format == "FFmpeg" {
								ui.Box(c).Radius(4).Background(tone.Alpha(.09)).Padding(1, 4).Children(func() {
									ui.Text(c, format).FontSize(10).FontWeight(600).TextColor(tone)
								})
							} else {
								detail = n.meta
							}
							ui.Text(c, detail).SingleLine().Grow(1).Basis(0).FontSize(11).TextColor(p.ink2).Tooltip(n.meta)
							if f := d.forecast; f != nil && f.hit[id] && (!partial || path[id]) {
								label := tr("预计复用")
								assets.Enter(c, ui.Row(c)).Gap(4).AlignItems(ui.Center).Tooltip(label).Children(func() {
									assets.Inline(c, iconHistory).TextColor(p.brand)
									ui.Text(c, label).SingleLine().MaxWidth(78).FontSize(11).FontWeight(550).TextColor(p.brand)
								})
							}
						})
					})
				})
			})
			if d.live != nil && card.InView() {
				d.commentMarker(c, p, box, id, n.index)
			}
		}
		if current < 0 {
			for id, n := range cards {
				if n.in {
					m.cutPort(c, p, &cards, &boxes, id, false)
				}
				if n.out {
					m.cutPort(c, p, &cards, &boxes, id, true)
				}
			}
		}
		if m.director.mapOpen && d.linking == 0 {
			mini := make(map[int]assets.MiniNode)
			for id, n := range cards {
				if n.kind != "" {
					mini[id] = assets.MiniNode{Box: boxes[id], Tone: n.tone(p), Parents: n.inputs, Selected: current > 0 && running[n.index] || current < 0 && d.selected == id && !d.draft}
				}
			}
			assets.MiniMap(c, width, h, mini, func(dx, dy float32, snap bool) {
				d.pan.X -= dx
				d.pan.Y -= dy
				d.manualView = true
				if snap && d.zoom < 1 {
					d.scaleView(1 - d.zoom)
				}
			})
		}
	})
	highContrast := c.Preferences().HighContrast
	link, drag, ptr := d.linking, d.dragging, d.pointer
	plane.Draw(func(g *ui.Painter, r ui.Rect) {
		if d.nodeCount() == 0 {
			return
		}
		step := float32(24) * scale
		// Do not multiply the number of draw calls as the user zooms out.
		for step < 18 {
			step *= 2
		}
		x0 := float32(math.Mod(float64(origin.X), float64(step)))
		y0 := float32(math.Mod(float64(origin.Y), float64(step)))
		for x := x0; x < r.W; x += step {
			for y := y0; y < r.H; y += step {
				g.Fill(ui.Rect{X: r.X + x, Y: r.Y + y, W: 1.4, H: 1.4}, p.lineStrong.Alpha(.35), 1)
			}
		}
		for id, n := range cards {
			b := boxes[id]
			for _, in := range n.inputs {
				a := boxes[in]
				wire := cards[in].tone(p)
				if partial {
					if path[id] {
						wire = p.brand
					} else if !highContrast {
						wire = p.lineStrong
					}
				}
				flowui.Wire(g, r, a.H, a.X+a.W, a.Y+a.H/2, b.X, b.Y+b.H/2, wire, running[n.index], phase)
			}
			if drag && link == id+1 {
				flowui.Wire(g, r, b.H, b.X+b.W, b.Y+b.H/2, ptr.X, ptr.Y, n.tone(p), true, phase)
			}
		}
	})
}

func (m *Model) cutPort(c *ui.Context, p paint, cards *[cutNode + 1]cutCard, boxes *[cutNode + 1]ui.Rect, id int, out bool) {
	d := &m.director
	box, n := boxes[id], cards[id]
	x, y := box.X, box.Y+box.H/2
	label := locale.T(c, "接入模块")
	tone := p.img
	if id == cutNode {
		tone = p.vid
	}
	if out {
		x += box.W
		label = locale.T(c, "连接模块")
		tone = n.tone(p)
	}
	key := 1000 + 2*id
	if out {
		key++
	}
	port := assets.Control(c).Key(key).Label(fmt.Sprintf("%s %d", label, n.index)).Absolute().Left(x-11).Top(y-11).Size(22, 22).Center().Radius(11)
	fill := p.elevated
	if out || len(n.inputs) > 0 || port.Hovered() {
		fill = tone
	}
	port.Children(func() {
		ui.Box(c).Size(14, 14).Center().Radius(7).Background(p.elevated).Children(func() {
			ui.Box(c).Size(10, 10).Radius(5).Background(fill).Border(2, tone)
		})
	})
	if out {
		port.Tooltip(locale.T(c, "拖到下游模块，或点击后选择下游"))
		if dx, dy, drag := port.Dragged(); drag && (dx != 0 || dy != 0) {
			d.linking, d.dragging = id+1, true
			px, py, _ := port.PointerPosition()
			d.pointer = ui.Point{X: x - 11 + px, Y: y - 11 + py}
		}
		if _, _, end := port.DragEnded(); end && d.dragging && d.linking == id+1 {
			for target, r := range boxes {
				if target != id && r.W > 0 && d.pointer.X >= r.X-12 && d.pointer.X <= r.X+r.W+12 && d.pointer.Y >= r.Y && d.pointer.Y <= r.Y+r.H {
					d.connect(id, target)
					return
				}
			}
			d.linking, d.dragging = 0, false
			return
		}
	}
	if port.Clicked() {
		if out {
			if d.linking == id+1 {
				d.linking = 0
			} else {
				d.linking = id + 1
			}
			d.problem = ""
		} else if d.linking > 0 {
			d.connect(d.linking-1, id)
		} else {
			// Selecting a socket should not destroy its existing connection.
			// The first-frame selector offers an explicit disconnect.
			d.selectNode(id)
		}
	}
}

// Keep drag offsets in world space. Fit includes manually moved cards;
// only Auto layout discards offsets. Resizing follows automatic fit until
// the user deliberately pans or zooms.
func (d *personalDirector) positionNodes(cards [cutNode + 1]cutCard, width, h float32) [cutNode + 1]ui.Rect {
	var boxes [cutNode + 1]ui.Rect
	left, top, right, bottom := float32(0), float32(0), float32(0), float32(0)
	first := true
	for id, n := range cards {
		if n.kind == "" {
			continue
		}
		x, y := float32(n.col*(cardW+colGap)), float32(n.row*(cardH+rowGap))
		if id == cutNode {
			y = float32(max(0, len(d.Clips)-1)) * (cardH + rowGap) / 2
		}
		x += d.offset[id].X
		y += d.offset[id].Y
		boxes[id] = ui.Rect{X: x, Y: y, W: cardW, H: cardH}
		if first {
			left, top, right, bottom = x, y, x+cardW, y+cardH
			first = false
		}
		left, top, right, bottom = min(left, x), min(top, y), max(right, x+cardW), max(bottom, y+cardH)
	}
	if first || width <= 0 {
		d.zoom = 1
		return boxes
	}
	if !d.manualView || d.zoom == 0 {
		d.pan = ui.Point{}
		d.viewCenter = ui.Point{X: (left + right) / 2, Y: (top + bottom) / 2}
		d.zoom = max(.24, min(1, (width-44)/(right-left), (h-44)/(bottom-top)))
	}
	centerX, centerY := d.viewCenter.X, d.viewCenter.Y
	if d.reveal {
		d.reveal = false
		d.manualView = true
		d.zoom = max(1, d.zoom)
		b := boxes[d.selected]
		d.pan = ui.Point{X: (centerX - b.X - cardW/2) * d.zoom, Y: (centerY - b.Y - cardH/2) * d.zoom}
	}
	for id, b := range boxes {
		if b.W == 0 {
			continue
		}
		b.X = (b.X-centerX)*d.zoom + width/2 + d.pan.X
		b.Y = (b.Y-centerY)*d.zoom + h/2 + d.pan.Y
		b.W, b.H = b.W*d.zoom, b.H*d.zoom
		boxes[id] = b
	}
	return boxes
}

// Starters produce an editable draft only. No agent or GPU job can run
// before the user inspects the graph and confirms the separate preview.
func (m *Model) canvasStart(c *ui.Context, p paint, height float32) {
	tr := func(k string) string { return locale.T(c, k) }
	d := &m.director
	ui.Column(c).Grow(1).Center().Gap(15).Padding(16).Children(func() {
		ui.Column(c).WidthPercent(100).MaxWidth(395).Gap(10).Children(func() {
			title := tr("添加步骤，或让 Agent 根据草稿规划")
			if d.live != nil {
				title = tr("新建画布")
			}
			ui.Text(c, title).FontWeight(550).FontSize(15).TextAlign(ui.Center)
			for _, count := range []int{1, 2} {
				title := tr("分镜") + "  →  " + tr("图生视频")
				detail := "PNG   →   MP4"
				if count == 2 {
					title = tr("分镜") + "  →  MP4  →  " + tr("合成短片")
					detail = "2 × PNG   →   2 × MP4   →   FFmpeg"
				}
				b := assets.Control(c).Label(title).Tooltip(title).Padding(13).Gap(12).Radius(12).AlignItems(ui.Center).Background(p.canvas).Border(1, p.line).Disabled(d.planning)
				if b.Hovered() || b.FocusWithin() {
					b.Border(1, p.brand).Background(p.active)
				}
				b.Children(func() {
					tone, icon := p.img, iconPalette
					if count == 2 {
						tone, icon = p.vid, iconCanvas
					}
					ui.Box(c).Size(35, 35).Radius(10).Center().Background(tone.Alpha(.1)).Children(func() { assets.PressIcon(c, b, icon).TextColor(tone) })
					ui.Column(c).Basis(0).Grow(1).Gap(5).Children(func() {
						ui.Text(c, title).FontSize(14).FontWeight(550).SingleLine()
						ui.Text(c, detail).FontSize(12).TextColor(p.ink2).SingleLine()
					})
					assets.Inline(c, iconForward).TextColor(p.ink2)
				})
				if b.Clicked() && !d.planning {
					for range count {
						d.addNode("shot", m.canvasSeedText())
						d.addNode("video", "")
					}
					if count == 2 {
						d.addNode("join", "")
					}
					d.selectNode(0)
				}
			}
		})
	})
}
