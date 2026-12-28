package companion

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

func materialPublished(v *link.StudioView, item link.Output) bool {
	return slices.ContainsFunc(v.Materials, func(o link.Output) bool { return o.Digest == item.Digest })
}
func (m *Model) materialConfirm(c *ui.Context, h *host, item link.Output, busy bool) {
	t := c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	assets.Enter(c, ui.Column(c)).Padding(8).Radius(9).Background(t.Accent.Alpha(.06)).Gap(6).Children(func() {
		full := len(h.view.Work.Studio.Materials) >= 32
		note := "共享给所有完整权限设备，包括以后配对的设备。"
		if full {
			note = "共享素材已满"
		}
		ui.Text(c, tr(note)).FontSize(13).TextColor(t.TextMuted)
		ui.Row(c).Wrap().Gap(5).Children(func() {
			if m.button(c, tr("取消"), false, false) {
				h.studio.publish = ""
			}
			if m.button(c, tr("确认"), true, busy || full) {
				h.studio.publish = ""
				m.studioSend(h, link.Operation{Mode: "material-share", Target: item.ID})
			}
		})
	})
}
func (m *Model) materialOffer(c *ui.Context, h *host, item link.Output) {
	v := h.view.Work.Studio
	if v == nil || !v.MaterialSupport || materialPublished(v, item) {
		return
	}
	for _, authorized := range v.Items {
		if authorized.Format != item.Format || authorized.Digest != item.Digest || authorized.Size != item.Size {
			continue
		}
		busy := h.busy || h.outstanding != nil || v.Active != ""
		if h.studio.publish == authorized.ID {
			m.materialConfirm(c, h, authorized, busy)
		} else if m.action(c, locale.T(c, "收藏并共享"), assets.MaterialIcon, false, busy) {
			h.studio.publish = authorized.ID
		}
		return
	}
}
func (m *Model) materialPanel(c *ui.Context, h *host, e *canvasEditor, v *link.StudioView) {
	s := &h.studio
	panel := &s.album
	if v.Problem != "" {
		muted(c, locale.T(c, v.Problem))
	}
	if s.note != "" {
		muted(c, locale.T(c, s.note))
	}
	if v.Active == "material-frame" {
		muted(c, locale.T(c, "提取当前帧"))
	}
	closePanel := func() { s.stopDownload(); h.shelf.Open = false; e.page = ""; s.album = assets.MaterialPanel{} }
	panel.Panel(c, v.Materials, assets.MaterialActions{
		Touch: true, Busy: h.busy || h.outstanding != nil || v.Active != "" || s.transfer != nil, Cloud: workflow.IsCloud(e.graph.Image),
		Close: closePanel,
		Load: func(item link.Output) {
			s.stopDownload()
			panel.Select(item)
			if item.Format == "wav" {
				return
			}
			m.fetchOutput(h, item, true)
			panel.Pending = s.transfer != nil
		},
		Save:   func(item link.Output) { m.fetchOutput(h, item, false) },
		Remove: func(item link.Output) { m.studioSend(h, link.Operation{Mode: "material-remove", Target: item.ID}) },
		Extract: func(item link.Output, idx int) {
			m.studioSend(h, link.Operation{Mode: "material-frame", Target: item.ID, MaterialFrame: idx})
		},
		Use: func(item link.Output) {
			if !fullAccess(h) || !slices.Contains(v.Materials, item) || item.Format != "png" || panel.Picture == nil || panel.Selected != item || workflow.IsCloud(e.graph.Image) {
				return
			}
			n := e.graph.Node(e.graph.Selected)
			if n == nil || n.Tool != "shot" {
				id := e.graph.Add("shot")
				if id == 0 {
					panel.Note = "请检查工作流"
					return
				}
				n = e.graph.Node(id)
			}
			if n.Frame != item.ID {
				n.Frame, n.Sampling.Mask, n.Sampling.Denoise = item.ID, "", 0
			}
			e.guide = canvasBrush{node: n.ID, item: item, size: 5, picture: panel.Picture}
			closePanel()
			e.inspect(n.ID)
			e.page = "guide"
		},
	})
}
