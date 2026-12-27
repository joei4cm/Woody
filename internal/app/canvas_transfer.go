package app

import (
	"context"
	"fmt"
	"reflect"
	"strconv"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// The desktop has its own working copy. Exchanging a draft is explicit in
// either direction. Keep the exact version visible when the choice was made.
type canvasTransfer struct {
	results       *nodeResults
	boards        *boardMenu
	history       *boardTimeline
	comparison    *branchReview
	estimate      []bool
	open, pulling bool
	endVersion    string
	device        *link.Device
	version       string
	local         workflow.Canvas
	frames        map[int]workflow.Reference
}

func (d *personalDirector) canvasOrigin(id int, n cutCard) ui.Point {
	y := float32(n.row * (cardH + rowGap))
	if id == cutNode {
		y = float32(max(0, len(d.Clips)-1)) * (cardH + rowGap) / 2
	}
	return ui.Point{X: float32(n.col * (cardW + colGap)), Y: y}
}

func (m *Model) desktopCanvas() (workflow.Canvas, map[int]workflow.Reference, error) {
	d := &m.director
	g := workflow.CanvasFromDraft(d.proposal, d.Board)
	g.Aspect = d.aspect
	if d.live != nil {
		g.Image = d.live.image
	}
	frames := map[int]workflow.Reference{}
	cards := d.nodes(m.canvasModel())
	// Desktop indexes are sparse by node kind. Preserve incoming stable IDs
	// across reordering and remap the generated ordinal input references.
	for i := range g.Nodes {
		id := d.stepID(i)
		if d.canvasIDs[id] == 0 {
			d.canvasIDs[id] = workflow.NewCanvasID(d.canvasIDs[:])
		}
	}
	for i := range g.Nodes {
		n := &g.Nodes[i]
		id := d.stepID(i)
		n.ID = d.canvasIDs[id]
		for j, ordinal := range n.Inputs {
			if ordinal < 1 || ordinal > len(g.Nodes) {
				return workflow.Canvas{}, nil, changed
			}
			n.Inputs[j] = d.canvasIDs[d.stepID(ordinal-1)]
		}
		if id == d.selected {
			g.Selected = n.ID
		}
		pos := d.canvasOrigin(id, cards[id])
		n.X = (pos.X + d.offset[id].X) * 240 / (cardW + colGap)
		n.Y = (pos.Y + d.offset[id].Y) * 144 / (cardH + rowGap)
		if n.Tool == "shot" {
			g.Image = m.canvasModel()
		}
		if n.Tool != "shot" && n.Tool != "video" {
			continue
		}
		f := d.sample[id]
		n.Sampling = f.Sampling
		if f.seed != "" {
			seed, err := strconv.ParseInt(f.seed, 10, 64)
			if err != nil || seed <= 0 {
				return workflow.Canvas{}, nil, changed
			}
			n.Sampling.Seed = seed
		} else {
			n.Sampling.Seed = 0
		}
		if n.Tool == "shot" && f.reference.Valid() {
			frames[i] = f.reference
		}
	}
	if !g.ValidDraft() {
		return workflow.Canvas{}, nil, changed
	}
	return g, frames, nil
}

func (m *Model) takeCanvas(s *deviceStudio) error {
	g := s.canvas.Graph
	if len(g.Nodes) == 0 || !s.acceptsCanvas(g) {
		return changed
	}
	d := &m.director
	if d.live != nil {
		return changed
	}
	m.restoreCanvas(g, s.canvasReference)
	d.trigger, d.recipient, d.title = "now", "", ""
	return nil
}

func (m *Model) restoreCanvas(g workflow.Canvas, lookup func(string) (workflow.Reference, bool)) {
	d := &m.director
	d.resetBoard()
	d.proposal, d.Board = g.Draft()
	d.aspect = g.Aspect
	cards := d.nodes(g.Image)
	for i, n := range g.Nodes {
		id := d.stepID(i)
		d.canvasIDs[id] = n.ID
		if n.ID == g.Selected {
			d.selectNode(id)
		}
		pos := d.canvasOrigin(id, cards[id])
		d.offset[id] = ui.Point{X: n.X*(cardW+colGap)/240 - pos.X, Y: n.Y*(cardH+rowGap)/144 - pos.Y}
		if n.Tool == "shot" {
			m.setCanvasModel(g.Image)
		}
		if n.Tool != "shot" && n.Tool != "video" {
			continue
		}
		f := &d.sample[id]
		f.Sampling = n.Sampling
		if n.Sampling.Seed > 0 {
			f.seed = fmt.Sprint(n.Sampling.Seed)
		}
		if n.Frame != "" {
			f.reference, _ = lookup(n.Frame)
		}
	}
	if g.Selected == 0 && len(g.Nodes) > 0 {
		d.selectNode(d.stepID(0))
	}
	d.reveal = false
}

func (m *Model) transferCanvas(x canvasTransfer) {
	d := &m.director
	d.transfer = canvasTransfer{}
	d.problem = "任务或权限已变化，请刷新后重新核对"
	s := m.studioFor(x.device)
	g, frames, err := m.desktopCanvas()
	if s == nil || s.canvas.Version != x.version || m.creative.cancel != nil || d.planning || err != nil || !reflect.DeepEqual(x.local, g) || !reflect.DeepEqual(x.frames, frames) {
		return
	}
	if x.pulling {
		if m.takeCanvas(s) == nil {
			d.problem = ""
		}
		return
	}
	if len(g.Nodes) == 0 {
		return
	}
	d.problem = ""
	apply := func(ready map[int]studioContent) {
		if !x.device.CanReceiveDraft() || m.sharing.studios[x.device] != s || s.canvas.Version != x.version {
			d.problem = "任务或权限已变化，请刷新后重新核对"
			return
		}
		draft := deviceStudio{items: s.items}
		for i, ref := range frames {
			for _, entry := range draft.items {
				if entry.Name == ref.Name && entry.Output.Digest == ref.Digest {
					g.Nodes[i].Frame = entry.Output.ID
					break
				}
			}
			if g.Nodes[i].Frame == "" {
				if draft.add(ref.Name, ready[i], "") != nil {
					d.problem = "保存失败，请检查目录权限"
					return
				}
				g.Nodes[i].Frame = draft.items[0].Output.ID
			}
		}
		if !draft.acceptsCanvas(g) {
			d.problem = "请检查工作流"
			return
		}
		if len(frames) > 0 && s.save(draft.items) != nil || s.publishCanvas(x.version, g) != nil {
			d.problem = "保存失败，请检查目录权限"
			return
		}
		m.creative.status = "已同步"
	}
	if len(frames) == 0 {
		apply(nil)
		return
	}
	dir, err := m.outputRoot(false)
	if err != nil {
		d.problem = "无效的媒体文件"
		return
	}
	m.startCreative("交给设备继续", func(ctx context.Context) (func(), error) {
		defer dir.Close()
		ready := map[int]studioContent{}
		for i, ref := range frames {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			data, err := ref.Read(dir)
			if err != nil {
				return nil, err
			}
			ready[i] = describeStudio(data)
		}
		return func() {
			if ctx.Err() == nil {
				apply(ready)
			}
		}, nil
	})
}

func (m *Model) canvasTransfers(c *ui.Context, p paint) {
	d := &m.director
	x := &d.transfer
	tr := func(k string) string { return locale.T(c, k) }
	if m.sharing.host == nil || m.opening || m.repoPath == "" {
		*x = canvasTransfer{}
		return
	}
	assets.Enter(c, ui.Column(c)).Gap(6).Radius(10).Background(p.subtle).Padding(8, 12).Children(func() {
		if x.boards != nil {
			m.boardPicker(c, p, x.boards)
			return
		}
		m.liveControls(c, p)
		if d.live != nil {
			return
		}
		for _, dev := range m.sharing.host.Devices() {
			if !dev.CanReceiveDraft() {
				continue
			}
			s := m.studioFor(dev)
			if s == nil {
				continue
			}
			ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
				assets.Inline(c, iconDevices).TextColor(p.ink2)
				ui.Text(c, deviceLabel(dev)).FontSize(13).FontWeight(550).SingleLine().Shrink(1)
				ui.Text(c, fmt.Sprintf("%02d", len(s.canvas.Graph.Nodes))).TextColor(p.ink2).FontSize(12)
				ui.Spacer(c)
				if x.device == dev {
					if x.version != s.canvas.Version {
						*x = canvasTransfer{open: true}
						d.problem = "主机状态已更新，请重新核对"
						return
					}
					label := tr("交给设备继续")
					if x.pulling {
						label = tr("接收画布")
					}
					if len(x.frames) > 0 && !x.pulling {
						label += fmt.Sprintf(" · %d PNG", len(x.frames))
					}
					if x.pulling && d.nodeCount() > 0 || !x.pulling && len(s.canvas.Graph.Nodes) > 0 {
						label += " · " + tr("覆盖存档")
					}
					ui.Text(c, label).FontSize(12).TextColor(p.amber)
					m.actionButton(c, p, tr("取消"), iconClose, false, false, func() { *x = canvasTransfer{open: true} })
					m.actionButton(c, p, tr("确认"), iconForward, true, m.creative.cancel != nil || d.planning, func() { m.transferCanvas(*x) })
					return
				}
				arm := func(pull bool) {
					g, refs, err := m.desktopCanvas()
					if err != nil {
						d.problem = "请检查工作流"
						return
					}
					*x = canvasTransfer{open: true, pulling: pull, device: dev, version: s.canvas.Version, local: g, frames: refs}
				}
				m.actionButton(c, p, tr("接收画布"), iconDown, false, len(s.canvas.Graph.Nodes) == 0, func() { arm(true) })
				m.actionButton(c, p, tr("交给设备继续"), iconSend, false, d.nodeCount() == 0, func() { arm(false) })
			})
		}
	})
}
