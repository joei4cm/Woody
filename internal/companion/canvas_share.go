package companion

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// A decision is valid for one preview only. A peer leaving, a newer offer
// or an unsaved stroke must never silently change the meaning of Confirm.
func (s *canvasSession) shareCommand(v *link.StudioView, mode string) (link.Operation, bool) {
	if !s.share || v == nil || v.Canvas == nil || s.shareVersion != v.Canvas.Version {
		return link.Operation{}, false
	}
	clean := !s.dirty && s.base == v.Canvas.Version && sameCanvas(s.editor.graph, v.Canvas.Graph)
	switch mode {
	case "canvas-share":
		if clean && s.peer != "" && s.base != "" && len(v.Canvas.Graph.Nodes) > 0 {
			for _, p := range v.CanvasPeers {
				if p.ID == s.peer {
					return link.Operation{Mode: mode, Target: s.base, Peer: p.ID}, true
				}
			}
		}
	case "canvas-accept", "canvas-decline":
		if v.Incoming != nil && s.offerID != "" && s.offerID == v.Incoming.ID {
			if mode == "canvas-decline" {
				return link.Operation{Mode: mode, Target: s.offerID}, true
			}
			if clean {
				return link.Operation{Mode: mode, Target: s.offerID, Peer: s.base}, true
			}
		}
	}
	return link.Operation{}, false
}

func canvasFrames(g workflow.Canvas) int {
	frames := map[string]bool{}
	for _, n := range g.Nodes {
		if n.Frame != "" {
			frames[n.Frame] = true
		}
	}
	return len(frames)
}

func canvasShareStats(c *ui.Context, g workflow.Canvas) {
	ui.Row(c).Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
		muted(c, fmt.Sprintf("%s · %d", locale.T(c, "步骤"), len(g.Nodes)))
		tag(c, fmt.Sprintf("PNG × %d", canvasFrames(g)), c.Theme().Accent)
	})
}

func (m *Model) canvasHandoff(c *ui.Context, h *host, v *link.StudioView, busy bool) {
	s := &h.studio.canvas
	tr := func(k string) string { return locale.T(c, k) }
	if !s.share || v == nil || v.Canvas == nil || !fullAccess(h) {
		return
	}
	busy = busy || h.outstanding != nil || m.suspended || h.busy || v.Active != "" || h.view.Receipt == nil
	submit := func(mode string) {
		if op, ok := s.shareCommand(v, mode); ok && !busy {
			m.studioSend(h, op)
			s.share, s.peer = false, ""
		}
	}
	peer := ""
	for _, p := range v.CanvasPeers {
		if p.ID == s.peer && p.ID != "" {
			peer = p.Name
			break
		}
	}
	if peer == "" {
		s.peer = ""
	}
	incoming := v.Incoming
	if peer != "" {
		section(c, "canvas-send-"+s.peer, func() {
			title(c, tr("预览"))
			muted(c, hostIdentity(h))
			canvasSummary(c, v.Canvas.Graph)
		})
		line(c)
		ui.Column(c).Gap(2).Padding(6, 12, 0, 12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				assets.Inline(c, devices).TextColor(c.Theme().Accent)
				ui.Text(c, peer).Basis(0).Grow(1).FontSize(15).FontWeight(600)
				tag(c, fmt.Sprintf("PNG × %d", canvasFrames(v.Canvas.Graph)), c.Theme().Accent)
			})
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				if m.button(c, tr("取消"), false, false) {
					s.peer = ""
					return
				}
				ui.Spacer(c)
				_, ok := s.shareCommand(v, "canvas-share")
				if m.action(c, tr("确认交接"), send, true, busy || !ok) {
					submit("canvas-share")
				}
			})
		})
		return
	}
	panel := ui.Column(c).Grow(1).Basis(0)
	armed := ui.Local(panel, "incoming-decision-"+s.offerID+"/"+s.shareVersion, func() string { return "" })
	panel.Children(func() {
		section(c, "canvas-share-"+s.offerID, func() {
			if s.dirty || s.base != v.Canvas.Version {
				ui.Text(c, tr("未同步")+" · "+tr("保存到主机")).FontSize(13).TextColor(c.Theme().Warning)
			}
			if incoming != nil {
				title(c, tr("接收画布"))
				ui.Text(c, incoming.From).FontSize(15).FontWeight(550).TextColor(c.Theme().Accent)
				canvasShareStats(c, incoming.Graph)
				canvasSummary(c, incoming.Graph)
				if len(v.Canvas.Graph.Nodes) > 0 {
					muted(c, tr("覆盖存档")+" · "+tr("草稿"))
					canvasShareStats(c, v.Canvas.Graph)
				}
				line(c)
			}
			if len(v.CanvasPeers) == 0 && incoming != nil {
				return
			}
			title(c, tr("交给设备继续"))
			if len(v.CanvasPeers) == 0 {
				muted(c, tr("设备连接")+" · 0")
				return
			}
			canvasShareStats(c, v.Canvas.Graph)
			for _, p := range v.CanvasPeers {
				if p.ID == "" || p.Name == "" {
					continue
				}
				disabled := busy || s.dirty || s.base == "" || s.base != v.Canvas.Version || len(v.Canvas.Graph.Nodes) == 0 || *armed != ""
				row := assets.Control(c).Key(p.ID).Label(p.Name).MinHeight(52).Padding(8, 12).Radius(10).Gap(10).AlignItems(ui.Center).Background(c.Theme().Background).Disabled(disabled)
				row.Children(func() {
					assets.PressIcon(c, row, devices).TextColor(c.Theme().Accent)
					ui.Text(c, p.Name).FontSize(15).Grow(1).Basis(0)
					assets.Inline(c, nextIcon).TextColor(c.Theme().TextMuted)
				})
				if row.Clicked() && !disabled {
					s.peer = p.ID
				}
			}
		})
	})
	if incoming == nil {
		return
	}
	line(c)
	ui.Column(c).Gap(2).Padding(6, 12, 0, 12).Children(func() {
		ui.Text(c, incoming.From).FontWeight(550).FontSize(14)
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if *armed != "" {
				if m.button(c, tr("取消"), false, false) {
					*armed = ""
					return
				}
				ui.Spacer(c)
				_, ok := s.shareCommand(v, *armed)
				label := tr("确认") + " · " + tr("拒绝")
				if *armed == "canvas-accept" {
					label = tr("确认交接")
					if len(v.Canvas.Graph.Nodes) > 0 {
						label = tr("覆盖存档")
					}
				}
				if m.button(c, label, true, busy || !ok) {
					submit(*armed)
				}
				return
			}
			_, decline := s.shareCommand(v, "canvas-decline")
			if m.button(c, tr("拒绝"), false, busy || !decline) {
				*armed = "canvas-decline"
			}
			ui.Spacer(c)
			_, ok := s.shareCommand(v, "canvas-accept")
			if m.button(c, tr("接收画布"), true, busy || !ok) {
				*armed = "canvas-accept"
			}
		})
	})
}
