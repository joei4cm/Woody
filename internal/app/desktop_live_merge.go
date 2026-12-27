package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// All decisions are scoped to one immutable pair of snapshots. The host
// independently checks both heads and rebuilds the proposed graph.
type branchReview struct {
	pair                                 *link.CanvasComparison
	choices                              map[int]bool
	result                               workflow.Canvas
	ready, preview, armed, stale, merged bool
}

func (m *Model) beginBranchReview() {
	d := &m.director
	if d.live == nil || !m.canLeaveBoard() {
		d.problem = "主机状态已更新，请重新核对"
		return
	}
	pair, err := m.compareLive(d.live.room)
	if err != nil || pair == nil {
		d.problem = "任务或权限已变化，请刷新后重新核对"
		return
	}
	x := &branchReview{pair: pair, choices: map[int]bool{}}
	x.result, x.ready = pair.Result(nil)
	d.transfer = canvasTransfer{comparison: x}
	d.problem, d.armed = "", ""
}

func (m *Model) branchCurrent(x *branchReview) bool {
	d := &m.director
	if x == nil || x.pair == nil || x.stale || x.merged || x != d.transfer.comparison || d.live == nil || d.live.room != x.pair.BranchID {
		return false
	}
	pair := x.pair
	b, o := m.liveRoom(), m.liveByID(pair.OriginID)
	return b != nil && b.ID == pair.BranchID && b.OriginID == pair.OriginID && b.Version == pair.BranchVersion && b.Meta == pair.BranchMeta &&
		o != nil && o.Version == pair.OriginVersion && o.Meta == pair.OriginMeta && m.canLeaveBoard()
}

func (m *Model) commitBranch(x *branchReview) error {
	if !m.branchCurrent(x) || !x.armed || !x.preview || !x.ready {
		return changed
	}
	x.armed = false
	g, ok := x.pair.Result(x.choices)
	if !ok || !workflow.EqualContent(x.result, g) || workflow.EqualContent(x.pair.Origin, g) {
		return changed
	}
	id, err := m.editLiveBoard(x.pair.Operation(x.choices))
	if err != nil {
		return err
	}
	if id != x.pair.OriginID {
		return changed
	}
	x.merged = true
	return nil
}

func (m *Model) backFromBranch() {
	d := &m.director
	x := d.transfer.comparison
	switch {
	case x == nil:
		return
	case x.armed:
		x.armed = false
	case x.preview && !x.merged && !x.stale:
		x.preview = false
	default:
		d.transfer = canvasTransfer{}
		d.problem = ""
	}
}

func (m *Model) compareBoardTrigger(c *ui.Context, p paint) {
	r := m.liveRoom()
	if r == nil || r.OriginID == "" {
		return
	}
	o := m.liveByID(r.OriginID)
	if o == nil {
		return
	}
	label := locale.T(c, "与源画布比较")
	hint := label + " · " + o.Name
	w, _ := c.Size()
	if w < 1120 {
		if glyph(c, p, iconBranch, label, hint, false, false, true) {
			m.beginBranchReview()
		}
		return
	}
	b := assets.Control(c).Label(label).Tooltip(hint).AlignItems(ui.Center).Gap(5).Height(30).MaxWidth(148).Padding(0, 8).Radius(7)
	if b.Hovered() || b.Focused() {
		b.Background(p.active)
	}
	b.Children(func() {
		assets.PressIcon(c, b, iconBranch).TextColor(p.brand)
		ui.Text(c, label).SingleLine().Shrink(1).FontSize(12).TextColor(p.brand).FontWeight(550)
	})
	if b.Clicked() {
		m.beginBranchReview()
	}
}

func (m *Model) compareBoardView(c *ui.Context, p paint, w float32, x *branchReview) {
	tr := func(s string) string { return locale.T(c, s) }
	d := &m.director
	pair := x.pair
	if d.live == nil || pair == nil || d.live.room != pair.BranchID {
		d.transfer = canvasTransfer{}
		return
	}
	origin := m.liveByID(pair.OriginID)
	if !x.merged && !m.branchCurrent(x) {
		x.stale, x.armed = true, false
	}
	openOrigin := func() {
		if err := m.switchBoard(pair.OriginID, ""); err != nil {
			d.problem = "主机状态已更新，请重新核对"
		}
	}
	ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
		if glyph(c, p, iconBack, tr("返回"), tr("返回"), false, false, true) {
			m.backFromBranch()
		}
		ui.Text(c, tr("与源画布比较")).FontSize(15).FontWeight(600)
		ui.Spacer(c)
		if origin != nil && !x.merged {
			m.actionButton(c, p, tr("打开源画布"), iconCanvas, false, !m.canLeaveBoard(), openOrigin)
		}
	})
	if d.transfer.comparison != x {
		return
	}
	_, height := c.Size()
	h := max(300, min(height-283, 850))
	if x.stale || x.merged {
		title, icon, tone := tr("主机状态已更新，请重新核对"), iconUnverified, p.amber
		if x.merged {
			title, icon, tone = tr("合并完成"), iconReady, p.green
		}
		assets.Enter(c, ui.Column(c)).Padding(18).Height(h).Radius(10).Background(p.subtle).Center().Gap(12).Children(func() {
			assets.Feature(c, icon).TextColor(tone)
			ui.Text(c, title).FontSize(16).FontWeight(600)
			if x.merged {
				ui.Text(c, pair.OriginName).SingleLine().FontSize(13).TextColor(p.ink2)
				if origin != nil {
					m.actionButton(c, p, tr("打开源画布"), iconForward, true, !m.canLeaveBoard(), openOrigin)
				}
			} else if origin != nil {
				m.actionButton(c, p, tr("刷新"), iconRetry, true, !m.canLeaveBoard(), m.beginBranchReview)
			}
		})
		return
	}
	branch := m.liveRoom()
	after := pair.Branch
	if x.preview {
		after = x.result
	}
	ids := boardDiffIDs(pair.Origin, after, true)
	if !x.preview && len(pair.Conflicts) > 0 {
		ids = append(slices.Clone(pair.Conflicts), slices.DeleteFunc(ids, func(id int) bool { return slices.Contains(pair.Conflicts, id) })...)
	}
	pending := len(pair.Conflicts) - len(x.choices)
	changedGraph := !workflow.EqualContent(x.result, pair.Origin)
	assets.Change(c, ui.Row(c), x.preview).Gap(9).Wrap().AlignItems(ui.Center).Children(func() {
		title := tr("差异")
		if x.preview {
			title = tr("合并预览")
		}
		assets.Inline(c, iconDiff).TextColor(p.brand)
		ui.Text(c, fmt.Sprintf("%s  %d", title, len(ids))).FontWeight(600).FontSize(13)
		if len(pair.Conflicts) > 0 && !pair.Blocked {
			label, col := tr("同步冲突"), p.amber
			if pending == 0 && x.ready {
				label, col = tr("已解决"), p.green
			}
			statusDot(c, col)
			ui.Text(c, fmt.Sprintf("%s  %d / %d", label, len(x.choices), len(pair.Conflicts))).FontSize(12).TextColor(col)
		}
		ui.Spacer(c)
		switch {
		case !pair.HasBase:
			ui.Text(c, tr("缺少共同版本，仅可比较。")).TextColor(p.ink2).FontSize(13)
		case pair.Blocked || pending == 0 && !x.ready:
			ui.Text(c, tr("请先在画布中解决结构冲突。")).TextColor(p.amber).FontSize(13)
		case x.armed:
			m.actionButton(c, p, tr("取消"), iconClose, false, false, func() { x.armed = false })
		case x.preview:
			m.actionButton(c, p, tr("差异"), iconDiff, false, false, func() { x.preview = false })
			m.actionButton(c, p, tr("合并到源画布"), iconBranch, true, !x.ready || !changedGraph, func() { x.armed = true })
		case len(ids) > 0:
			m.actionButton(c, p, tr("合并预览"), iconScan, true, !x.ready, func() { x.preview = true })
		}
	})
	if x.armed {
		h = max(260, h-60)
		assets.Enter(c, ui.Row(c)).Padding(8, 10).Radius(8).Gap(8).AlignItems(ui.Center).Background(p.amberBg).Children(func() {
			assets.Inline(c, iconUnverified).TextColor(p.amber)
			ui.Text(c, tr("合并将在源画布中创建新版本，分支仍保留。")).FontSize(13).TextColor(p.amber).Grow(1).Basis(0)
			m.actionButton(c, p, tr("确认合并"), iconCheck, true, false, func() {
				if m.commitBranch(x) != nil {
					x.stale, x.armed = true, false
				}
			})
		})
	}
	if x.merged || x.stale {
		return
	}
	ui.Row(c).Gap(10).Children(func() {
		for side, name := range []string{pair.OriginName, branch.Name} {
			icon, label, col := iconCanvas, tr("源画布"), p.ink2
			if side == 1 {
				icon, label, col = iconBranch, tr("分支画布"), p.brand
				if x.preview {
					icon, label, name = iconReady, tr("合并预览"), pair.OriginName
				}
			}
			ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(6).Padding(0, 4).Children(func() {
				assets.Inline(c, icon).TextColor(col)
				ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(col)
				ui.Text(c, name).FontSize(13).TextColor(p.ink2).SingleLine().Shrink(1).Tooltip(name)
			})
		}
	})
	if len(ids) == 0 {
		ui.Column(c).Height(h).Radius(10).Background(p.subtle).Center().Children(func() {
			ui.Text(c, tr("没有差异")).FontSize(14).TextColor(p.ink2)
		})
		return
	}
	assets.Enter(c, ui.Scroll(c).Key(fmt.Sprint("compare-", x.preview))).Height(h).Children(func() {
		for _, id := range ids {
			if !x.preview && pair.HasBase && !pair.Blocked && slices.Contains(pair.Conflicts, id) {
				x.conflictRow(c, p, id)
			} else {
				boardDiffRow(c, p, pair.Origin, after, id)
			}
		}
	})
}

func (x *branchReview) conflictRow(c *ui.Context, p paint, id int) {
	tr := func(s string) string { return locale.T(c, s) }
	take, chosen := x.choices[id]
	tone := p.amber
	if chosen {
		tone = p.brand
	}
	order := func(g workflow.Canvas) int {
		return slices.IndexFunc(g.Nodes, func(n workflow.CanvasNode) bool { return n.ID == id }) + 1
	}
	ordinal := order(x.pair.Origin)
	if ordinal == 0 {
		ordinal = order(x.pair.Branch)
	}
	title := tr("画布")
	if ordinal > 0 {
		title = fmt.Sprintf("%02d", ordinal)
	}
	ui.Column(c).Key(id).Gap(5).Padding(8).Radius(10).Margin(0, 0, 10, 0).Border(1, tone).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			icon, label := iconConflict, tr("同步冲突")
			if chosen {
				icon, label = iconReady, tr("已解决")
			}
			assets.Inline(c, icon).TextColor(tone)
			ui.Text(c, label).TextColor(tone).FontSize(12).FontWeight(550)
		})
		boardDiffRow(c, p, x.pair.Origin, x.pair.Branch, id)
		ui.Row(c).Gap(8).Children(func() {
			for i, key := range []string{"保留源画布", "采用分支"} {
				selected := chosen && take == (i == 1)
				label := tr(key)
				b := assets.Control(c).Label(label+" · "+title).Tooltip(label).Grow(1).Basis(0).Height(30).Padding(0, 8).Gap(6).Center().Radius(7)
				col := p.ink2
				if selected {
					col = p.brand
					b.Background(p.active).Border(1, p.brand)
				} else if b.Hovered() || b.Focused() {
					b.Background(p.hover)
				} else {
					b.Border(1, p.line)
				}
				b.Children(func() {
					icon := iconCanvas
					if i == 1 {
						icon = iconBranch
					}
					if selected {
						icon = iconCheck
					}
					assets.PressIcon(c, b, icon).TextColor(col)
					ui.Text(c, label).FontSize(13).FontWeight(550).TextColor(col).SingleLine().Shrink(1)
				})
				if b.Clicked() {
					x.choices[id] = i == 1
					x.result, x.ready = x.pair.Result(x.choices)
				}
			}
		})
	})
}
