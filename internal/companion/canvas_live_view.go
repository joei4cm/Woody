package companion

import (
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

// After a transport loss, keep only the already open editor. Never reveal a
// cached host after suspension, expiry, a permission failure or a cold launch.
func (h *host) offlineCanvas() bool {
	return h != nil && h.problem == link.ErrNetwork.Error() && !h.rechecking && !h.expired &&
		(h.client.Expires.IsZero() || time.Now().Before(h.client.Expires)) && h.view.Control &&
		h.view.Work != nil && h.view.Work.Studio != nil &&
		h.panel == "studio" && h.studio.canvas.open && h.studio.activeLive() != nil && h.studio.live.initialized && boardFor(h.view.Work.Studio, h.studio.live.current.ID) != nil
}

func (l *canvasLive) projection(v *link.StudioView) *link.StudioView {
	copy := *v
	copy.Canvas = l.current.Slot
	copy.NodeCache = l.current.NodeCache
	copy.Cached, copy.AutoSeeds = l.current.Cached, l.current.AutoSeeds
	if copy.Canvas == nil {
		copy.Canvas = &link.CanvasSlot{}
	}
	copy.Incoming, copy.CanvasPeers = nil, nil
	copy.Items = append(slices.Clone(v.Items), l.current.Items...)
	return &copy
}

func (l *canvasLive) label(h *host) string {
	switch {
	case l.offline || !fullAccess(h):
		return "离线"
	case l.readFirst || !l.initialized:
		return "连接中"
	case len(l.conflicts) > 0:
		return "同步冲突"
	case l.rejected:
		return "未同步"
	case l.dirty:
		return "正在同步"
	case l.current.Submitted:
		return "主机已接收操作"
	default:
		return "已同步"
	}
}

func (m *Model) liveStrip(c *ui.Context, h *host, v *link.StudioView, l *canvasLive) bool {
	if v.MultiCanvas {
		return m.boardStrip(c, h, v, l)
	}
	tr := func(s string) string { return locale.T(c, s) }
	t := c.Theme()
	active := l != nil
	tone := t.Accent
	if active && (l.offline || !fullAccess(h) || l.rejected || len(l.conflicts) > 0) {
		tone = t.Warning
	}
	switched := false
	ui.Row(c).MinHeight(48).Padding(0, 10).Gap(8).AlignItems(ui.Center).Background(tone.Alpha(.06)).Children(func() {
		assets.Inline(c, devices).TextColor(tone)
		col := ui.Column(c).Basis(0).Grow(1)
		if !active {
			col.Children(func() {
				label := tr("实时协作")
				if h.studio.live != nil && h.studio.live.dirty {
					label += " · " + tr("未同步")
				}
				ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(tone)
				ui.Text(c, tr("自动同步修改和引用图片")).FontSize(12).TextColor(t.TextMuted).MaxLines(3)
			})
			if m.button(c, tr("加入协作"), false, !fullAccess(h)) {
				h.studio.joinLive(v.Live)
				switched = true
			}
			return
		}
		author := l.current.Author
		if author == "" {
			author = hostIdentity(h)
		}
		assets.Change(c, col, l.current.Version).Children(func() {
			ui.Text(c, fmt.Sprintf("%s · %d", tr("实时协作"), len(l.current.Members)+1)).FontSize(13).FontWeight(600).TextColor(tone).SingleLine()
			ui.Text(c, tr("最新编辑")+" · "+author).FontSize(12).TextColor(t.TextMuted).SingleLine().Tooltip(author)
		})
		if m.button(c, tr("退出协作"), false, false) {
			h.studio.leaveLive()
			switched = true
		}
	})
	return switched
}

func (l *canvasLive) compareView(c *ui.Context) {
	tr := func(s string) string { return locale.T(c, s) }
	title(c, l.conflictLabel(c))
	for _, mine := range []bool{true, false} {
		label := "共享画布"
		if mine {
			label = "本机修改"
		}
		g := l.resolution(mine)
		title(c, tr(label))
		if slices.Contains(l.conflicts, 0) {
			aspect := g.Aspect
			if aspect == "" {
				aspect = "16:9"
			}
			muted(c, aspect+"  "+g.Image)
			if len(g.Nodes) == 0 {
				muted(c, tr("步骤")+" · 0")
			}
			canvasSummary(c, g)
			continue
		}
		for _, id := range l.conflicts {
			if g.Node(id) == nil {
				muted(c, tr("已删除"))
				continue
			}
			canvasSummaryWhere(c, g, id)
		}
	}
}

func (l *canvasLive) conflictLabel(c *ui.Context) string {
	label := locale.T(c, "同步冲突")
	for i, n := range l.editor.graph.Nodes {
		if slices.Contains(l.conflicts, n.ID) {
			label += fmt.Sprintf(" · %02d", i+1)
		}
	}
	return label
}

func (l *canvasLive) canReview() bool {
	return !l.rejected && !l.offline && !l.readFirst && !l.dirty && l.pending == nil && !l.current.Submitted && len(l.conflicts) == 0
}

func (l *canvasLive) canResolve(mine bool) bool {
	return l.pending == nil && !l.readFirst && !l.offline && l.resolution(mine).ValidDraft()
}

func (l *canvasLive) afterBody(c *ui.Context, m *Model, h *host, stamp uint64) {
	if h.studio.activeLive() != l || !h.studio.canvas.open {
		m.blurBoard(h, l)
		return
	}
	l.noteEdit(stamp, time.Now())
	l.schedule(c, h, m)
}
