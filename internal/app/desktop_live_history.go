package app

import (
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// A timeline preview is read-only. Keep the original editing surface intact
// (including its camera) and pin both ends of a restore confirmation.
type boardTimeline struct {
	id, base string
	armed    bool
	preview  *link.CanvasSlot
	edit     *revisionEdit
}

func (m *Model) restoreBoard(t *boardTimeline, now time.Time) error {
	d := &m.director
	r := m.liveRoom()
	if d.transfer.history != t || t == nil || !t.armed || t.preview == nil || d.live == nil || r == nil || t.id != r.ID || t.base != r.Version || !m.canLeaveBoard() {
		return changed
	}
	t.armed = false
	if err := m.restoreLive(t.id, t.base, t.preview.Version, "Woody"); err != nil {
		return err
	}
	d.armed, d.reviewing, d.problem = "", false, ""
	d.approved = workflow.Routine{}
	d.transfer = canvasTransfer{}
	m.syncDesktopLive(now, false)
	return nil
}

func revisionLabel(v link.CanvasRevision) string {
	return v.Created.Local().Format("01-02 15:04:05") + " · " + v.Author
}

func (m *Model) boardHistory(c *ui.Context, p paint, w float32, t *boardTimeline) {
	d := &m.director
	r := m.liveRoom()
	if d.live == nil || r == nil || r.ID != t.id || d.live.room != r.ID {
		d.transfer = canvasTransfer{}
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	rows := m.liveHistory(r.ID)
	if r.Version != t.base || t.edit != nil && t.edit.op.Meta != r.Meta {
		t.edit = nil
		t.armed = false
		t.base = r.Version
		d.problem = "主机状态已更新，请重新核对"
	}
	if t.preview != nil && !slices.ContainsFunc(rows, func(v link.CanvasRevision) bool { return v.Version == t.preview.Version }) {
		t.preview = nil
		t.armed = false
	}
	if t.preview == nil && len(rows) > 0 {
		t.preview = m.livePreview(r.ID, rows[0].Version)
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if glyph(c, p, iconBack, tr("返回"), tr("返回"), false, false, true) {
			d.transfer = canvasTransfer{}
			d.problem = ""
		}
		ui.Text(c, tr("版本历史")).FontSize(15).FontWeight(600)
		ui.Text(c, r.Name).FontSize(13).SingleLine().Shrink(1).TextColor(p.ink2)
		ui.Spacer(c)
	})
	ui.Row(c).Gap(7).Wrap().AlignItems(ui.Center).Children(func() {
		assets.Inline(c, iconCanvas).TextColor(p.brand)
		ui.Text(c, tr("当前版本")).FontSize(13).FontWeight(600)
		if r.Label != "" {
			assets.Change(c, ui.Row(c).Shrink(1), r.Label).Children(func() { ui.Text(c, r.Label).FontSize(13).TextColor(p.brand).SingleLine().Shrink(1) })
		}
		ui.Spacer(c)
		ui.Text(c, r.Author).FontSize(12).TextColor(p.ink2).SingleLine().Shrink(1)
		m.revisionActions(c, p, t, r, link.CanvasRevision{Version: r.Version, Label: r.Label, Pinned: r.Pinned})
	})
	m.revisionForm(c, p, t)
	if d.transfer.history != t {
		return
	}
	_, h := c.Size()
	h = max(320, min(h-255, 850))
	if t.edit != nil {
		h = max(320, h-58)
	}
	if len(rows) == 0 {
		assets.Enter(c, ui.Column(c)).Height(h).Radius(10).Background(p.subtle).Gap(10).Center().Children(func() {
			assets.Symbol(c, iconHistory).TextColor(p.ink2)
			ui.Text(c, tr("暂无历史版本")).FontSize(14).TextColor(p.ink2)
		})
		return
	}
	narrow := w < 740
	list := func() {
		box := ui.Column(c).Background(p.subtle).Radius(10).Padding(7).Gap(4)
		if narrow {
			box.Height(152)
		} else {
			box.Width(min(w*.29, 306)).Height(h)
		}
		box.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(5, 8).Children(func() {
				assets.Inline(c, iconHistory).TextColor(p.ink2)
				ui.Text(c, tr("版本历史")).FontSize(13).FontWeight(550).TextColor(p.ink2).SingleLine().Shrink(1)
				ui.Spacer(c)
				mutedCount(c, p, len(rows), maxLiveHistory)
			})
			ui.Scroll(c).Grow(1).Children(func() {
				for _, rev := range rows {
					active := t.preview != nil && t.preview.Version == rev.Version
					label := revisionLabel(rev)
					row := assets.Control(c).Key(rev.Version).Label(label).Tooltip(label).Height(54).Radius(8).Gap(10).Padding(6, 10).AlignItems(ui.Center)
					tone := p.ink3
					if active {
						tone = p.brand
						row.Background(p.canvas).Border(1, p.line)
					}
					if !active && row.Hovered() {
						row.Background(p.hover)
					}
					row.Children(func() {
						if rev.Pinned {
							assets.Inline(c, iconCanvasPin).TextColor(p.brand).Tooltip(tr("固定版本"))
						} else {
							statusDot(c, tone)
						}
						ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
							ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
								title := rev.Label
								if title == "" {
									title = rev.Created.Local().Format("01-02   15:04:05")
								}
								ui.Text(c, title).FontFeatures("tnum").FontSize(13).FontWeight(550).SingleLine().Shrink(1)
								if rev.RestoredFrom != "" {
									assets.Inline(c, iconRevert).TextColor(p.ink2).Tooltip(tr("已回退"))
								}
							})
							sub := rev.Author
							if rev.Label != "" {
								sub = label
							}
							ui.Text(c, sub).FontSize(12).TextColor(p.ink2).SingleLine()
						})
						assets.Inline(c, iconFlow).TextColor(tone)
						ui.Text(c, fmt.Sprintf("%02d", rev.Nodes)).FontFeatures("tnum").FontSize(12).TextColor(tone)
					})
					if row.Clicked() && t.edit == nil {
						t.armed = false
						t.preview = m.livePreview(t.id, rev.Version)
						if t.preview == nil {
							d.problem = "任务或权限已变化，请刷新后重新核对"
						} else {
							d.problem = ""
						}
					}
				}
			})
		})
	}
	detail := func() {
		panel := ui.Column(c).Gap(10).Padding(12).Background(p.canvas).Border(1, p.line).Radius(10)
		if narrow {
			panel.Height(max(370, h-145))
		} else {
			panel.Height(h).Grow(1).Basis(0)
		}
		panel.Children(func() {
			if t.preview == nil {
				ui.Text(c, tr("任务或权限已变化，请刷新后重新核对")).FontSize(13).TextColor(p.amber)
				return
			}
			at := slices.IndexFunc(rows, func(v link.CanvasRevision) bool { return v.Version == t.preview.Version })
			if at < 0 {
				return
			}
			rev := rows[at]
			canRestore := t.edit == nil && m.canLeaveBoard() && !workflow.EqualContent(r.Graph, t.preview.Graph)
			ui.Row(c).AlignItems(ui.Center).Gap(7).Wrap().Children(func() {
				assets.Inline(c, iconDiff).TextColor(p.brand)
				ui.Text(c, revisionLabel(rev)).FontSize(13).FontWeight(600).SingleLine().Shrink(1)
				ui.Spacer(c)
				m.revisionActions(c, p, t, r, rev)
				if !t.armed {
					m.actionButton(c, p, tr("恢复此版本"), iconRevert, false, !canRestore, func() { t.armed = true })
				} else {
					m.actionButton(c, p, tr("取消"), iconClose, false, false, func() { t.armed = false })
				}
			})
			// Keep the commit target below the original action so a double
			// click cannot accidentally restore the selected revision.
			if t.armed {
				assets.Enter(c, ui.Row(c)).Gap(7).AlignItems(ui.Center).Padding(8, 10).Radius(7).Background(p.amberBg).Children(func() {
					assets.Inline(c, iconUnverified).TextColor(p.amber)
					ui.Text(c, tr("恢复会生成新版本，保留当前记录。")).FontSize(13).TextColor(p.amber).Grow(1).Basis(0)
					m.actionButton(c, p, tr("确认恢复"), iconRevert, true, !canRestore, func() {
						if err := m.restoreBoard(t, c.Now()); err != nil {
							t.armed = false
							d.problem = "任务或权限已变化，请刷新后重新核对"
						}
					})
				})
			}
			a, b := r.Graph, t.preview.Graph
			ui.Row(c).Gap(8).Children(func() {
				for i, g := range []workflow.Canvas{a, b} {
					title := tr("当前版本")
					if i > 0 {
						title = tr("预览")
					}
					ui.Row(c).Gap(6).Grow(1).Basis(0).AlignItems(ui.Center).Children(func() {
						ui.Text(c, title).FontSize(13).FontWeight(550).TextColor(p.ink2).SingleLine().Shrink(1)
						ui.Text(c, fmt.Sprintf("%02d", len(g.Nodes))).FontFeatures("tnum").FontSize(12).TextColor(p.ink3)
					})
				}
			})
			assets.Enter(c, ui.Scroll(c).Key(rev.Version).Grow(1)).Children(func() {
				boardDiff(c, p, a, b)
			})
		})
	}
	if narrow {
		list()
		detail()
	} else {
		ui.Row(c).Gap(12).AlignItems(ui.Stretch).Children(func() { list(); detail() })
	}
}

func boardDiff(c *ui.Context, p paint, a, b workflow.Canvas) {
	ids := boardDiffIDs(a, b, false)
	if len(ids) == 0 {
		ids = []int{0}
	}
	for _, id := range ids {
		boardDiffRow(c, p, a, b, id)
	}
}

// Stable IDs keep corresponding nodes aligned across inserts and moves.
func boardDiffIDs(a, b workflow.Canvas, changesOnly bool) []int {
	ids := make([]int, 0, len(a.Nodes)+len(b.Nodes)+1)
	if a.Aspect != b.Aspect || a.Image != b.Image {
		ids = append(ids, 0)
	}
	for _, n := range a.Nodes {
		ids = append(ids, n.ID)
	}
	for _, n := range b.Nodes {
		if a.Node(n.ID) == nil {
			ids = append(ids, n.ID)
		}
	}
	if changesOnly {
		ids = slices.DeleteFunc(ids, func(id int) bool { return sameBoardNode(a, b, id) })
	}
	return ids
}

func sameBoardNode(a, b workflow.Canvas, id int) bool {
	if id == 0 {
		return a.Aspect == b.Aspect && a.Image == b.Image
	}
	na, nb := a.Node(id), b.Node(id)
	if na == nil || nb == nil {
		return false
	}
	if slices.IndexFunc(a.Nodes, func(n workflow.CanvasNode) bool { return n.ID == id }) != slices.IndexFunc(b.Nodes, func(n workflow.CanvasNode) bool { return n.ID == id }) {
		return false
	}
	return workflow.EqualContent(workflow.Canvas{Nodes: []workflow.CanvasNode{*na}}, workflow.Canvas{Nodes: []workflow.CanvasNode{*nb}})
}

func boardDiffRow(c *ui.Context, p paint, a, b workflow.Canvas, id int) {
	na, nb := a.Node(id), b.Node(id)
	same := sameBoardNode(a, b, id)
	ui.Row(c).Key(id).Gap(8).AlignItems(ui.Stretch).Margin(0, 0, 8, 0).Children(func() {
		for side, g := range []workflow.Canvas{a, b} {
			color, bg := p.ink2, p.subtle
			if !same {
				color, bg = p.red, p.redBg
				if side == 1 {
					color, bg = p.green, p.greenBg
				}
			}
			ui.Column(c).Grow(1).Basis(0).Radius(8).Gap(5).Padding(10).Background(bg).Children(func() {
				n := g.Node(id)
				if id == 0 {
					aspect := g.Aspect
					if aspect == "" {
						aspect = "16:9"
					}
					ui.Text(c, aspect+" · "+g.Image).FontSize(13).TextColor(color)
					return
				}
				if n == nil {
					ui.Text(c, "—").FontSize(14).TextColor(p.ink3)
					return
				}
				i := slices.IndexFunc(g.Nodes, func(n workflow.CanvasNode) bool { return n.ID == id })
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					assets.Inline(c, planTools[n.Tool].icon).TextColor(color)
					ui.Text(c, fmt.Sprintf("%02d  %s", i+1, locale.T(c, planTools[n.Tool].name))).SingleLine().Shrink(1).FontWeight(600).FontSize(13).TextColor(color)
				})
				if text := n.Sampling.Continuity.Prompt(n.Text); text != "" {
					ui.Text(c, text).Selectable().FontSize(13).LineHeight(1.4)
				}
				if len(n.Inputs) > 0 {
					inputs := "←"
					for _, input := range n.Inputs {
						inputs += fmt.Sprintf("  %02d", slices.IndexFunc(g.Nodes, func(x workflow.CanvasNode) bool { return x.ID == input })+1)
					}
					ui.Text(c, inputs).TextColor(color).FontSize(12)
				}
				model := n.Model
				if n.Tool == "shot" {
					model = g.Image
				}
				if model != "" {
					ui.Text(c, model).FontSize(12).TextColor(p.ink2)
					if n.Sampling.Valid(model, g.Aspect) {
						ui.Text(c, n.Sampling.Summary(model, g.Aspect)).TextColor(p.ink2).FontSize(12)
					}
					if n.Trim != (workflow.Trim{}) {
						ui.Text(c, locale.T(c, "保留区间")+" · "+n.Trim.String()).TextColor(p.ink2).FontSize(12)
					}
					if n.Sampling.Negative != "" {
						ui.Text(c, "− "+n.Sampling.Negative).TextColor(p.ink2).FontSize(12)
					}
				}
				if n.Sampling.Mask != "" && (na == nil || nb == nil || na.Sampling.Mask != nb.Sampling.Mask) {
					width, height := float32(112), float32(63)
					switch g.Aspect {
					case "1:1":
						width = height
					case "9:16":
						width, height = height, width
					}
					ui.Box(c).Size(width, height).Radius(6).Clip().Background(p.canvas).Tooltip(locale.T(c, "局部重绘")).Draw(func(g *ui.Painter, b ui.Rect) {
						if mask, ok := workflow.DecodeMask(n.Sampling.Mask); ok {
							drawCanvasMask(g, b, mask, color)
						}
					})
				}
				if n.Frame != "" {
					ui.Text(c, "PNG · "+limited(n.Frame, 6)).TextColor(p.ink2).FontSize(12)
				}
				if na != nil && nb != nil && (na.X != nb.X || na.Y != nb.Y) {
					ui.Text(c, fmt.Sprintf("X %.1f  Y %.1f", n.X, n.Y)).TextColor(p.ink2).FontSize(12)
				}
			})
		}
	})
}
