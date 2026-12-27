package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

// Neither draft text nor a node selection enters the project graph or the
// live editor feed. The draft belongs to one stable node on this board.
type nodeDiscussion struct {
	open     bool
	drafts   map[int]*commentDraft
	comments []link.CanvasComment
}
type commentDraft struct{ text, base string }

func (n *nodeDiscussion) counts(node int) (open, total int) {
	for _, item := range n.comments {
		if item.Node == node {
			total++
			if !item.Resolved {
				open++
			}
		}
	}
	return
}

func (d *personalDirector) commentMarker(c *ui.Context, p paint, b ui.Rect, id, index int) {
	if d.live == nil || b.W < 76 || id < 0 {
		return
	}
	node := d.canvasIDs[id]
	open, total := d.live.discussion.counts(node)
	if total == 0 {
		return
	}
	label := fmt.Sprintf("%s · %02d", locale.T(c, "节点评论"), index)
	tone := p.brand
	icon := iconDM
	if open == 0 {
		tone = p.ink2
		icon = iconCheck
	}
	btn := assets.Control(c).Key(fmt.Sprintf("thread-%d", node)).Absolute().Left(b.X+b.W-44).Top(max(0, b.Y-17)).Size(40, 22).Gap(3).Center().Radius(8).Label(label).Tooltip(label).Background(p.canvas).Border(1, tone)
	if btn.Hovered() || btn.Focused() {
		btn.Background(p.active)
	}
	assets.Change(c, btn, open).Children(func() {
		assets.Inline(c, icon).TextColor(tone)
		ui.Text(c, fmt.Sprint(total)).FontSize(11).FontWeight(600).TextColor(tone)
	})
	if btn.Clicked() {
		d.selectNode(id)
		d.closeNodeResults()
		d.live.discussion.open = true
	}
}

func (m *Model) nodeComments(c *ui.Context, p paint, split bool) {
	d := &m.director
	r := m.liveRoom()
	node := d.canvasIDs[d.selected]
	if r == nil || d.live == nil || node == 0 {
		return
	}
	thread := &d.live.discussion
	if thread.drafts == nil {
		thread.drafts = map[int]*commentDraft{}
	}
	draft := thread.drafts[node]
	if draft == nil {
		draft = &commentDraft{}
		thread.drafts[node] = draft
	}
	tr := func(k string) string { return locale.T(c, k) }
	blocked := !m.canLeaveBoard() || r.Graph.Node(node) == nil
	send := func(mode, text string) bool {
		if blocked {
			return false
		}
		_, err := m.editLiveBoard(link.Operation{Peer: r.ID, Target: r.Version, Meta: r.Meta, Mode: mode, CanvasNode: node, Text: text})
		if err != nil {
			d.problem = "任务或权限已变化，请刷新后重新核对"
			return false
		}
		d.problem = ""
		return true
	}
	header := d.nodes(m.canvasModel())[d.selected]
	open, total := thread.counts(node)
	assets.Enter(c, ui.Row(c).Key(node)).AlignItems(ui.Center).Gap(6).Children(func() {
		assets.Inline(c, iconDM).TextColor(p.brand)
		ui.Text(c, tr("节点评论")).FontSize(14).FontWeight(600)
		ui.Text(c, fmt.Sprintf("%02d · %s", header.index, tr(header.title))).FontSize(12).SingleLine().TextColor(p.ink2).Grow(1).Basis(0)
		if total > 0 {
			mutedCount(c, p, open, total)
		}
	})
	if header.caption != "" {
		ui.Text(c, header.caption).FontSize(12).TextColor(p.ink2).MaxLines(2).Tooltip(limited(header.caption, 250))
	}
	list := ui.Scroll(c.Key(fmt.Sprintf("comments-%d", node))).Gap(8)
	if split {
		list.Grow(1).Basis(0)
	} else {
		list.Height(min(245, float32(max(total, 1)*92)))
	}
	list.Children(func() {
		if total == 0 {
			ui.Text(c, tr("暂无评论")).FontSize(13).TextColor(p.ink3).Padding(14, 4)
			return
		}
		for i := len(thread.comments) - 1; i >= 0; i-- {
			item := thread.comments[i]
			if item.Node != node {
				continue
			}
			row := assets.Enter(c, ui.Column(c).Key(item.ID)).Gap(6).Padding(8, 10).Background(p.subtle).Radius(9)
			row.Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					tone := p.brand
					if item.Resolved {
						tone = p.ink3
					}
					statusDot(c, tone)
					ui.Text(c, item.Author).FontSize(12).FontWeight(600).SingleLine().Grow(1).Basis(0).Tooltip(item.Author)
					ui.Text(c, item.Created.Local().Format("01-02 15:04")).FontSize(11).TextColor(p.ink2)
					mode, action, icon := "canvas-live-resolve", tr("标为已解决"), iconCheck
					if item.Resolved {
						mode, action, icon = "canvas-live-reopen", tr("重新打开"), iconRevert
					}
					if glyph(c, p, icon, action, action, item.Resolved, blocked, true) {
						send(mode, item.ID)
					}
				})
				text := ui.Text(c, item.Text).FontSize(13).LineHeight(1.45).Selectable()
				if item.Resolved {
					text.TextColor(p.ink2)
					ui.Text(c, tr("已解决")).FontSize(11).TextColor(p.green)
				}
			})
		}
	})
	field := ui.TextAreaBase(c.Key(fmt.Sprintf("post-%s-%d", r.ID, node)), &draft.text).Label(tr("评论")).Placeholder(tr("添加评论")).Height(70).FontSize(13).LineHeight(1.4).Padding(8, 10).Radius(8).Background(p.canvas).Border(1, p.lineStrong)
	d.live.activity.active = d.live.activity.active || field.Focused()
	value := strings.TrimSpace(draft.text)
	if value == "" || draft.base == "" {
		draft.base = r.Version
	}
	bad := !validBoardText(value, 500, true)
	full := len(r.Comments) >= maxLiveComments && !slices.ContainsFunc(r.Comments, func(v link.CanvasComment) bool { return v.Resolved })
	if bad {
		field.Border(1, p.red)
		ui.Text(c, tr("请缩短内容并移除凭据")).TextColor(p.red).FontSize(12)
	}
	if full {
		mutedCount(c, p, len(r.Comments), maxLiveComments)
	}
	if draft.base != r.Version {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr("主机状态已更新，请重新核对")).FontSize(12).Grow(1).Basis(0).TextColor(p.amber)
			m.actionButton(c, p, tr("确认"), iconCheck, false, blocked, func() { draft.base = r.Version })
		})
		return
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		mutedCount(c, p, utf8.RuneCountInString(value), 500)
		ui.Spacer(c)
		m.actionButton(c, p, tr("添加评论"), iconSend, true, blocked || value == "" || field.Composing() || bad || full, func() {
			if send("canvas-live-comment", value) {
				draft.text = ""
			}
		})
	})
}
