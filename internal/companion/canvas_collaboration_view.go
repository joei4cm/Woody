package companion

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

var (
	boardPin  = assets.Icon("pin")
	boardNote = assets.Icon("compose-note")
)

func (m *Model) revisionTools(c *ui.Context, h *host, v *link.StudioView, l *canvasLive, current, busy bool) {
	b := &h.studio.browser
	tr := func(k string) string { return locale.T(c, k) }
	caption := tr("当前版本")
	label, pinned := l.current.Label, l.current.Pinned
	if !current && b.preview != nil {
		for _, r := range b.history {
			if r.Version == b.preview.Version {
				label, pinned = r.Label, r.Pinned
				caption = r.Created.Local().Format("01-02 15:04:05") + " · " + r.Author
				break
			}
		}
	}
	disabled := busy || b.failed || b.armed || b.request != nil || !l.readyForBoard() || b.meta != l.current.Meta
	ui.Row(c).Gap(2).Padding(3, 4, 3, 9).MinHeight(56).AlignItems(ui.Center).Radius(10).Background(c.Theme().Accent.Alpha(.055)).Children(func() {
		ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
			if label != "" {
				ui.Text(c, label).FontSize(15).FontWeight(600).MaxLines(3)
				ui.Text(c, caption).TextColor(c.Theme().TextMuted).FontSize(12).MaxLines(2)
			} else {
				ui.Text(c, caption).FontSize(14).FontWeight(550).MaxLines(3)
			}
		})
		if pinned {
			assets.Inline(c, boardPin).TextColor(c.Theme().Accent)
		}
		if glyph(c, boardNote, tr("命名版本"), false, disabled) {
			b.editRevision(l, "mark", current)
		}
		if glyph(c, branch, tr("新建分支"), false, disabled || len(v.Boards) >= 12) {
			b.editRevision(l, "fork", current)
		}
	})
}

func (m *Model) revisionForm(c *ui.Context, h *host, v *link.StudioView, l *canvasLive, busy bool) {
	b := &h.studio.browser
	tr := func(k string) string { return locale.T(c, k) }
	fork := b.page == "fork"
	label, action, icon := "版本名称", "仅保存", reviewSave
	if fork {
		label, action, icon = "画布名称", "新建分支", branch
	}
	section(c, "revision-form/"+b.source, func() {
		source := tr("当前版本")
		if b.source != b.version {
			for _, r := range b.history {
				if r.Version == b.source {
					source = r.Created.Local().Format("01-02 15:04:05") + " · " + r.Author
					break
				}
			}
		}
		if b.originalName != "" {
			source = b.originalName + " · " + source
		}
		muted(c, tr("来自")+"  "+source)
		title(c, tr(label))
		edit := ui.TextInput(c, &b.name).Label(tr(label)).Height(48).Border(1, assets.InputBorder(c)).Autocorrect(false)
		name := strings.TrimSpace(b.name)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if fork && !b.validName(v, name) || !validBoardText(name, 40, false) {
				ui.Text(c, tr("画布名称无效或已存在")).Grow(1).Basis(0).TextColor(c.Theme().Warning).FontSize(13)
			}
			ui.Spacer(c)
			muted(c, fmt.Sprintf("%d / 40", utf8.RuneCountInString(name)))
		})
		if fork {
			muted(c, tr("新分支独立保存，不会继承成员和评论。"))
		} else {
			text := tr("固定版本")
			if b.pin {
				text = tr("取消固定")
			}
			button := assets.Control(c).Label(text).MinHeight(48).Padding(7, 12).Gap(10).AlignItems(ui.Center).Background(c.Theme().Background).Radius(10).Disabled(b.pinLimit(l))
			button.Children(func() {
				assets.PressIcon(c, button, boardPin).TextColor(c.Theme().Accent)
				ui.Text(c, tr("固定版本")).Basis(0).Grow(1).FontSize(14).FontWeight(550)
				if b.pin {
					assets.Symbol(c, reviewKeep).TextColor(c.Theme().Accent)
				}
			})
			if button.Clicked() && !b.pinLimit(l) {
				b.pin = !b.pin
			}
			if b.pinLimit(l) {
				muted(c, tr("固定版本已达上限"))
			}
		}
		if b.meta != l.current.Meta || b.version != l.current.Version {
			muted(c, tr("主机状态已更新，请重新核对"))
		}
		op, ok := b.revisionOp(v, l)
		if m.action(c, tr(action), icon, true, busy || !ok || edit.Composing()) {
			m.studioSend(h, op)
		}
	})
}

func boardNodeName(c *ui.Context, l *canvasLive, id int) string {
	i := l.editor.index(id)
	if i < 0 {
		return locale.T(c, "已删除")
	}
	return fmt.Sprintf("%02d  %s", i+1, editorTitle(c, l.editor.graph.Nodes[i].Tool))
}

func unresolved(comments []link.CanvasComment, node int) int {
	n := 0
	for _, x := range comments {
		if !x.Resolved && (x.Node == node || node == 0) {
			n++
		}
	}
	return n
}

// Visual only. Tiny node cards keep their entire touch area for gestures.
// The 48dp comments control opens the same thread at every zoom level.
func (p *canvasPlane) commentBadge(c *ui.Context, id int, b ui.Rect) {
	n := unresolved(p.comments, id)
	if n == 0 {
		return
	}
	tone := c.Theme().Accent
	if b.W < 74 {
		assets.Enter(c, ui.Box(c).Absolute().Right(3).Bottom(3).Size(9, 9).Radius(4).Background(tone).Border(1, c.Theme().Background))
		return
	}
	if b.H < 70 {
		assets.Enter(c, ui.Box(c).Absolute().Right(2).Bottom(2).Size(15, 15).Radius(5).Center().Background(c.Theme().Background)).Children(func() { assets.Inline(c, dm).TextColor(tone) })
		return
	}
	assets.Enter(c, ui.Row(c).Absolute().Right(4).Bottom(2).Gap(2).Center().Padding(1, 3).Radius(6).Background(c.Theme().Background)).Children(func() {
		assets.Inline(c, dm).TextColor(tone)
		ui.Text(c, fmt.Sprint(n)).FontSize(11).FontWeight(600).TextColor(tone)
	})
}

func (m *Model) discussNode(c *ui.Context, h *host, l *canvasLive, busy bool) {
	b := &h.studio.browser
	t := c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	id := b.node
	stale := b.version != l.current.Version || l.editor.graph.Node(id) == nil
	if stale {
		muted(c, tr("主机状态已更新，请重新核对"))
	}
	ui.Row(c).Padding(0, 8).AlignItems(ui.Center).Gap(2).Children(func() {
		if glyph(c, nodes, tr("定位节点"), false, stale) {
			l.locate(id)
			b.close()
			return
		}
		ui.Text(c, boardNodeName(c, l, id)).Basis(0).Grow(1).SingleLine().FontSize(15).FontWeight(600)
		if choice(c, tr("全部"), b.all) {
			b.all = !b.all
		}
	})
	if b.page == "" {
		return
	}
	line(c)
	key := fmt.Sprintf("threads/%s/%d/%t", b.room, id, b.all)
	assets.Change(c, ui.Column(c).Basis(0).Grow(1), key).Children(func() {
		section(c, key, func() {
			shown := 0
			for i := len(l.current.Comments) - 1; i >= 0; i-- {
				x := l.current.Comments[i]
				if !b.all && x.Node != id {
					continue
				}
				shown++
				card := ui.Column(c).Key(x.ID).Padding(5, 11, 12, 11).Gap(3).Background(t.Background).Radius(11)
				assets.Enter(c, card).Children(func() {
					ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Basis(0).Grow(1).Gap(2).Children(func() {
							ui.Text(c, x.Author).FontSize(14).FontWeight(600).SingleLine()
							status := x.Created.Local().Format("01-02 15:04")
							if x.Resolved {
								status += " · " + tr("已解决")
							}
							ui.Text(c, status).FontSize(12).TextColor(t.TextMuted).MaxLines(2)
						})
						if b.all {
							target := boardNodeName(c, l, x.Node)
							if m.button(c, target, false, stale) {
								b.node, b.all = x.Node, false
							}
						}
						label, icon := "标为已解决", reviewKeep
						if x.Resolved {
							label, icon = "重新打开", reviewUndo
						}
						op, ok := b.commentOp(l, &x)
						if glyph(c, icon, tr(label), x.Resolved, busy || stale || !ok) {
							m.studioSend(h, op)
						}
					})
					text := ui.Text(c, x.Text).FontSize(15).LineHeight(1.4).Selectable()
					if x.Resolved {
						text.TextColor(t.TextMuted)
					}
				})
			}
			if shown == 0 {
				muted(c, tr("暂无评论"))
			}
		})
	})
	if b.all || b.node != id {
		return
	}
	line(c)
	draft := l.draftComment(id)
	ui.Column(c).Key(key+"-input").Padding(6, 10).Gap(3).Children(func() {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			field := ui.TextArea(c, draft).Label(tr("添加评论")).Placeholder(tr("添加评论")).Basis(0).Grow(1).Height(64).Border(1, assets.InputBorder(c))
			op, ok := b.commentOp(l, nil)
			if glyph(c, send, tr("发送"), ok, busy || stale || !ok || field.Composing()) {
				m.studioSend(h, op)
			}
		})
		text := strings.TrimSpace(*draft)
		if text != "" {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				if !validBoardText(text, 500, true) {
					ui.Text(c, tr("请缩短内容并移除凭据")).FontSize(12).Basis(0).Grow(1).TextColor(t.Warning)
				}
				if commentsFull(l.current.Comments) {
					muted(c, tr("评论")+" 64 / 64")
				}
				ui.Spacer(c)
				muted(c, fmt.Sprintf("%d / 500", utf8.RuneCountInString(text)))
			})
		}
	})
}

func (m *Model) nodeActions(c *ui.Context, h *host, v *link.StudioView, l *canvasLive, busy, compact bool) {
	id := l.editor.graph.Selected
	if !l.current.Enhanced || l.editor.graph.Node(id) == nil {
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	if glyph(c, dm, tr("节点评论"), unresolved(l.current.Comments, id) > 0, !fullAccess(h) || l.offline || l.readFirst) {
		h.studio.discuss(l)
	}
	// A complete board has already passed compilation and asset validation
	// this frame. Only an unrelated unfinished branch requires a separate check.
	ready := l.readyForBoard() && !ranBoardNode(l.current, id)
	if compact && ready {
		_, ready = l.partial(id, v)
	}
	label, icon := "运行到此节点", play
	if ranBoardNode(l.current, id) {
		label, icon = "已提交", reviewKeep
	}
	caption := fmt.Sprintf("%02d", l.editor.index(id)+1)
	w, _ := viewport(c)
	if !compact && (w >= 370 && c.Preferences().TextScale <= 1.15 || w >= 620) {
		caption = tr(label) + " · " + caption
	}
	target := m.typePicker.Active.TouchAction(c, caption, icon, false, busy || !ready).Label(tr(label)).Tooltip(tr(label)).MinWidth(54)
	if target.Clicked() && ready && !busy {
		l.reviewPart(id, v, h.view.Work.Revision)
	}
}

func partialSummary(c *ui.Context, l *canvasLive, v *link.StudioView) {
	tr := func(k string) string { return locale.T(c, k) }
	title(c, tr("局部执行")+" · "+boardNodeName(c, l, l.reviewNode))
	muted(c, fmt.Sprintf("%s  ·  %s %d / %d", tr("包含上游节点"), tr("步骤"), len(l.review.Graph.Nodes), len(l.editor.graph.Nodes)))
	if v.Incremental {
		cacheEstimate(c, l.review.Graph, v.Cached)
	}
	// Preserve the canvas numbering in both labels and incoming edges.
	for _, n := range l.review.Graph.Nodes {
		canvasNodeSummary(c, l.current.Slot.Graph, n.ID, false, v.Cached)
	}
}
