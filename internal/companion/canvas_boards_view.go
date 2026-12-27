package companion

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

func boardTone(c *ui.Context, n int) ui.Color {
	colors := []ui.Color{c.Theme().Accent, ui.Hex("#8751C4"), ui.Hex("#337AD7"), ui.Hex("#BC751A"), ui.Hex("#CF5354"), ui.Hex("#108998")}
	if n < 0 || n >= len(colors) || c.Preferences().HighContrast {
		return c.Theme().Accent
	}
	return colors[n]
}

// Paint inside the node. The indicator has no touch target of its own, so
// it cannot block the card, its sockets or the existing drag gesture.
func (p *canvasPlane) presenceDots(c *ui.Context, id int, b ui.Rect) {
	// Leave the central text, both sockets and the selection outline clear.
	// On tiny cards stack the dots vertically against the leading edge.
	count := 0
	for i, a := range p.editors {
		if a.Node != id {
			continue
		}
		color := boardTone(c, a.Color)
		if count == 3 {
			break
		}
		x, y := float32(2), float32(2)
		if b.W >= 100 {
			x += float32(count * 12)
		} else {
			y += float32(count * 13)
		}
		dot := ui.Box(c).Key(i).Absolute().Top(y).Left(x).Size(15, 15).Radius(8).Center()
		if !c.Preferences().ReduceTransparency && !c.Preferences().HighContrast {
			dot.Background(color.Alpha(.16))
		}
		assets.Enter(c, dot).Children(func() {
			ui.Box(c).Size(11, 11).Radius(6).Background(color).Border(1, c.Theme().Background)
		})
		count++
	}
}

func boardName(c *ui.Context, x *link.LiveCanvas) string {
	if x != nil && x.Name != "" {
		return x.Name
	}
	return locale.T(c, "共享画布")
}

func peerText(c *ui.Context, g workflow.Canvas, peer link.CanvasEditor) string {
	i := slices.IndexFunc(g.Nodes, func(n workflow.CanvasNode) bool { return n.ID == peer.Node })
	if i < 0 {
		return peer.Name
	}
	return fmt.Sprintf("%02d %s · %s", i+1, editorTitle(c, g.Nodes[i].Tool), peer.Name)
}

func (m *Model) boardStrip(c *ui.Context, h *host, v *link.StudioView, l *canvasLive) bool {
	tr := func(k string) string { return locale.T(c, k) }
	s := &h.studio
	t := c.Theme()
	tone := t.Accent
	title := fmt.Sprintf("%s · %d", tr("共享画布"), len(v.Boards))
	note := tr("自动同步修改和引用图片")
	if l != nil {
		title = boardName(c, boardFor(v, l.current.ID))
		note = tr("最新编辑") + " · " + l.current.Author
		if len(l.current.Editors) > 0 {
			peer := l.current.Editors[0]
			tone = boardTone(c, peer.Color)
			note = tr("正在编辑") + " · " + peerText(c, l.editor.graph, peer)
			if n := len(l.current.Editors) - 1; n > 0 {
				title += fmt.Sprintf("   +%d", n)
			}
		}
		if !fullAccess(h) || l.offline || l.rejected || len(l.conflicts) > 0 {
			tone = t.Warning
		}
	} else if len(v.Boards) == 1 {
		title = boardName(c, &v.Boards[0])
	} else if len(v.Boards) == 0 {
		note = tr("新建画布")
	}
	switched := false
	ui.Row(c).MinHeight(50).AlignItems(ui.Center).Padding(0, 6).Gap(2).Background(tone.Alpha(.055)).Children(func() {
		button := assets.Control(c).Label(tr("切换画布")).Basis(0).Grow(1).MinHeight(48).AlignItems(ui.Center).Gap(7).Padding(3, 4).Disabled(!fullAccess(h))
		button.Children(func() {
			icon := devices
			if l != nil && len(l.current.Editors) > 0 {
				icon = people
			}
			assets.PressIcon(c, button, icon).TextColor(tone)
			col := ui.Column(c).Basis(0).Grow(1)
			assets.Change(c, col, title+note).Children(func() {
				ui.Text(c, title).FontWeight(600).FontSize(14).SingleLine()
				ui.Text(c, note).FontSize(12).SingleLine().TextColor(t.TextMuted)
			})
			assets.Inline(c, down).TextColor(tone)
		})
		if button.Clicked() && fullAccess(h) {
			s.browseBoards()
			switched = true
		}
		if l == nil {
			if len(v.Boards) == 1 {
				if m.button(c, tr("加入协作"), false, !fullAccess(h)) {
					s.joinLive(&v.Boards[0])
					switched = true
				}
			} else if glyph(c, add, tr("新建画布"), false, !fullAccess(h) || len(v.Boards) >= 12) {
				s.browseBoards()
				s.browser.page = "new"
				switched = true
			}
			return
		}
		if glyph(c, historyIcon, tr("版本历史"), false, !fullAccess(h) || !l.initialized || l.offline || l.readFirst) {
			m.queryHistory(h, l, "")
			switched = true
		}
		if glyph(c, xmark, tr("退出协作"), false, false) {
			s.leaveLive()
			switched = true
		}
	})
	return switched
}

func (m *Model) boardPage(c *ui.Context, h *host, v *link.StudioView, l *canvasLive, busy bool) {
	s := &h.studio
	b := &s.browser
	tr := func(k string) string { return locale.T(c, k) }
	label := map[string]string{"merge": "与源画布比较", "boards": "切换画布", "history": "版本历史", "new": "新建画布", "rename": "重命名", "fork": "新建分支", "mark": "命名版本", "comments": "节点评论"}[b.page]
	w, _ := viewport(c)
	wide := w-m.sideWidth(w) > 740
	if (b.page == "merge" || b.page == "history" || b.page == "fork" || b.page == "mark" || b.page == "comments") && l == nil {
		b.close()
		c.After(time.Millisecond)
		return
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(0, 7).Children(func() {
		if glyph(c, back, tr("返回"), false, false) {
			b.back()
			c.After(time.Millisecond)
			return
		}
		ui.Column(c).Basis(0).Grow(1).Children(func() {
			ui.Text(c, tr(label)).FontSize(16).FontWeight(600).SingleLine()
			if b.merge != nil {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, boardName(c, boardFor(v, b.room))).FontSize(12).TextColor(c.Theme().TextMuted).Shrink(1).SingleLine()
					assets.Inline(c, nextIcon).TextColor(c.Theme().TextMuted)
					ui.Text(c, boardName(c, boardFor(v, b.merge.origin))).FontSize(12).TextColor(c.Theme().Accent).Shrink(1).SingleLine()
				})
			} else if b.room != "" {
				ui.Text(c, boardName(c, boardFor(v, b.room))).FontSize(12).TextColor(c.Theme().TextMuted).SingleLine()
			}
		})
		if b.page == "boards" {
			if glyph(c, add, tr("新建画布"), false, busy || len(v.Boards) >= 12) {
				b.page = "new"
			}
		} else if b.page == "merge" {
			if glyph(c, reload, tr("刷新"), false, busy || b.request != nil || !l.readyForBoard()) {
				m.compareBranch(h, l)
			}
		} else if b.page == "comments" && b.version != l.current.Version {
			if glyph(c, reload, tr("刷新"), false, !l.readyForBoard()) {
				h.studio.discuss(l)
			}
		} else if b.page == "history" {
			if glyph(c, reload, tr("刷新"), false, busy || b.request != nil || l.readFirst || l.offline) {
				m.queryHistory(h, l, "")
			}
		}
	})
	line(c)
	if b.page == "" {
		return
	}
	if h.notice != "" {
		muted(c, tr(h.notice))
	}
	root := ui.Column(c).Grow(1).Basis(0)
	assets.Change(c, root, b.page).Children(func() {
		switch b.page {
		case "merge":
			m.comparePage(c, h, v, l, busy, wide)
		case "boards":
			m.boardMenu(c, h, v, l, busy)
		case "new", "rename":
			m.boardForm(c, h, v, busy)
		case "history":
			// Refresh renamed or pinned versions in place. Never replace the
			// source of an open form or leave a restore confirmation armed.
			updated := b.version == l.current.Version && b.meta != l.current.Meta && b.requestedMeta != l.current.Meta
			if b.reload || updated && b.request == nil && !b.failed {
				b.reload = false
				target := ""
				if b.preview != nil {
					target = b.preview.Version
				}
				m.queryHistory(h, l, target)
			}
			m.revisions(c, h, v, l, busy, wide)
		case "mark", "fork":
			m.revisionForm(c, h, v, l, busy)
		case "comments":
			m.discussNode(c, h, l, busy)
		}
	})
}

func (m *Model) boardMenu(c *ui.Context, h *host, v *link.StudioView, l *canvasLive, busy bool) {
	s := &h.studio
	t := c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	section(c, "board-menu", func() {
		if m.compareEntry(c, h, v, l) {
			return
		}
		if l != nil && len(l.current.Editors) > 0 {
			title(c, tr("正在编辑"))
			for i, a := range l.current.Editors {
				if l.editor.graph.Node(a.Node) == nil {
					continue
				}
				caption := peerText(c, l.editor.graph, a)
				button := assets.Control(c).Key(i).Label(tr("定位节点")+" · "+a.Name).MinHeight(48).Gap(8).AlignItems(ui.Center).Padding(6, 10).Radius(10).Background(t.Background)
				button.Children(func() {
					ui.Box(c).Size(10, 10).Radius(5).Background(boardTone(c, a.Color))
					ui.Text(c, caption).Basis(0).Grow(1).FontSize(14).MaxLines(2)
					assets.Inline(c, nextIcon).TextColor(t.TextMuted)
				})
				if button.Clicked() {
					l.locate(a.Node)
					s.browser.close()
					return
				}
			}
			line(c)
		}
		title(c, fmt.Sprintf("%s · %d", tr("共享画布"), len(v.Boards)))
		muted(c, tr("自动同步修改和引用图片"))
		for i := range v.Boards {
			x := &v.Boards[i]
			active := l != nil && x.ID == l.current.ID
			name := boardName(c, x)
			tone, bg := t.TextMuted, t.Background
			if active {
				tone, bg = t.Accent, t.Accent.Alpha(.07)
			}
			note := tr("最新编辑") + " · " + x.Author
			if x.Origin != "" {
				note = tr("来自") + " · " + x.Origin
			}
			cached := s.parked[x.ID]
			if s.live != nil && s.live.current.ID == x.ID {
				cached = s.live
			}
			if cached != nil && cached.dirty {
				note = tr("未同步") + " · " + note
			}
			ui.Row(c).Key(x.ID).AlignItems(ui.Center).Gap(4).Radius(11).Background(bg).Children(func() {
				button := assets.Control(c).Label(name).Basis(0).Grow(1).MinHeight(54).Gap(10).Padding(7, 10).AlignItems(ui.Center).Disabled(!fullAccess(h))
				button.Children(func() {
					icon := editorJoin
					if x.Origin != "" {
						icon = branch
					}
					if active {
						icon = reviewKeep
					}
					assets.PressIcon(c, button, icon).TextColor(tone)
					ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
						ui.Text(c, name).FontSize(15).FontWeight(550).MaxLines(3)
						ui.Text(c, note).FontSize(12).TextColor(t.TextMuted).SingleLine()
					})
				})
				if button.Clicked() && fullAccess(h) {
					if active {
						s.browser.close()
					} else {
						s.joinLive(x)
					}
					return
				}
				if glyph(c, editQuestion, tr("重命名"), false, busy) {
					s.browser = boardBrowser{page: "rename", room: x.ID, name: x.Name, originalName: x.Name, version: x.Version}
				}
			})
			if s.browser.page != "boards" {
				return
			}
		}
		if len(v.Boards) == 0 && m.action(c, tr("新建画布"), add, true, busy) {
			s.browser.page = "new"
		}
	})
}

func (m *Model) boardForm(c *ui.Context, h *host, v *link.StudioView, busy bool) {
	tr := func(k string) string { return locale.T(c, k) }
	b := &h.studio.browser
	section(c, "board-name-"+b.room, func() {
		title(c, tr("画布名称"))
		e := ui.TextInput(c, &b.name).Label(tr("画布名称")).Height(48).Border(1, assets.InputBorder(c)).Autocorrect(false)
		name := strings.TrimSpace(b.name)
		size := utf8.RuneCountInString(name)
		valid := b.validName(v, name)
		ui.Row(c).AlignItems(ui.Center).Wrap().Children(func() {
			if !valid {
				ui.Text(c, tr("画布名称无效或已存在")).FontSize(12).TextColor(c.Theme().Warning)
			}
			ui.Spacer(c)
			muted(c, fmt.Sprintf("%d / 40", size))
		})
		op, ok := b.rename(v)
		if b.page == "rename" && boardFor(v, b.room) != nil && (boardFor(v, b.room).Version != b.version || boardFor(v, b.room).Name != b.originalName) {
			muted(c, tr("主机状态已更新，请重新核对"))
		}
		label := "新建画布"
		if b.page == "rename" {
			label = "重命名"
		}
		if m.button(c, tr(label), true, busy || !ok || !valid || e.Composing()) {
			m.studioSend(h, op)
		}
	})
}

func (m *Model) revisions(c *ui.Context, h *host, v *link.StudioView, l *canvasLive, busy, wide bool) {
	b := &h.studio.browser
	tr := func(k string) string { return locale.T(c, k) }
	stale := l.current.Version != b.version || boardFor(v, b.room) == nil || boardFor(v, b.room).Version != b.version || l.current.Enhanced && b.request == nil && b.meta != l.current.Meta
	if stale || b.failed {
		b.armed = false
		muted(c, tr("主机状态已更新，请重新核对"))
	}
	list := func() {
		section(c, "revisions/"+b.room, func() {
			if l.current.Enhanced && b.request == nil {
				m.revisionTools(c, h, v, l, true, busy || stale)
				if b.page == "history" && m.compareEntry(c, h, v, l) {
					return
				}
				if b.page != "history" {
					return
				}
			}
			if b.request != nil {
				muted(c, tr("正在同步"))
			}
			if len(b.history) == 0 && b.request == nil && !b.failed {
				muted(c, tr("暂无历史版本"))
			}
			for _, p := range b.history {
				active := b.preview != nil && b.preview.Version == p.Version
				bg, fg := c.Theme().Background, c.Theme().TextMuted
				if active {
					bg, fg = c.Theme().Accent.Alpha(.08), c.Theme().Accent
				}
				when := p.Created.Local().Format("01-02 15:04:05")
				row := assets.Control(c).Key(p.Version).Label(when+" · "+p.Author).MinHeight(58).Radius(10).Padding(8, 10).AlignItems(ui.Center).Gap(10).Background(bg).Disabled(b.request != nil || stale || !fullAccess(h))
				row.Children(func() {
					icon := historyIcon
					if p.RestoredFrom != "" {
						icon = reviewUndo
					}
					if p.Pinned {
						icon = boardPin
						fg = c.Theme().Accent
					}
					assets.PressIcon(c, row, icon).TextColor(fg)
					ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
						if p.Label != "" {
							ui.Text(c, p.Label).FontSize(15).FontWeight(600).MaxLines(2)
							ui.Text(c, when).FontSize(12).FontFeatures("tnum").SingleLine()
						} else {
							ui.Text(c, when).FontSize(15).FontWeight(550).FontFeatures("tnum").SingleLine()
						}
						ui.Text(c, fmt.Sprintf("%s · %d   %s", tr("步骤"), p.Nodes, p.Author)).FontSize(12).TextColor(c.Theme().TextMuted).MaxLines(2)
					})
					assets.Inline(c, nextIcon).TextColor(fg)
				})
				if row.Clicked() && !stale && b.request == nil {
					m.queryHistory(h, l, p.Version)
					return
				}
			}
		})
	}
	if !wide && b.preview == nil {
		list()
		return
	}
	preview := func() {
		if b.preview == nil {
			ui.Column(c).Grow(1).Center().Children(func() { muted(c, tr("预览")) })
			return
		}
		assets.Change(c, ui.Column(c).Grow(1).Basis(0), b.preview.Version).Children(func() {
			section(c, "preview/"+b.preview.Version, func() {
				if l.current.Enhanced {
					m.revisionTools(c, h, v, l, false, busy || stale)
				} else {
					for _, p := range b.history {
						if p.Version == b.preview.Version {
							title(c, p.Created.Local().Format("01-02 15:04:05")+" · "+p.Author)
							break
						}
					}
				}
				if l.current.Slot != nil {
					revisionDiff(c, l.current.Slot.Graph, b.preview.Graph)
				}
			})
			line(c)
			if l.dirty {
				muted(c, tr("未同步"))
			}
			op, ok := b.restore(v, l)
			if b.armed {
				assets.Enter(c, ui.Column(c).Padding(10, 14, 4, 14)).Children(func() {
					muted(c, tr("恢复会生成新版本，保留当前记录。"))
				})
			}
			ui.Row(c).Padding(2, 8).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				if b.armed && m.button(c, tr("取消"), false, false) {
					b.armed = false
					return
				}
				ui.Spacer(c)
				label := "恢复此版本"
				if b.armed {
					label = "确认恢复"
				}
				if m.action(c, tr(label), reviewUndo, true, !ok || busy || stale) {
					if !b.armed {
						b.armed = true
						return
					}
					b.armed = false
					m.studioSend(h, op)
				}
			})
		})
	}
	if !wide {
		preview()
		return
	}
	ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(300).Children(list)
		ui.Box(c).Width(1).Background(c.Theme().Border)
		ui.Column(c).Basis(0).Grow(1).Children(preview)
	})
}

// Compare by stable identity, not display order. Preserve explicit membership
// changes even when the same ordinal is reused by a different node.
func revisionDiff(c *ui.Context, current, old workflow.Canvas) {
	tr := func(k string) string { return locale.T(c, k) }
	info := func(g workflow.Canvas) string {
		aspect := g.Aspect
		if aspect == "" {
			aspect = "16:9"
		}
		return strings.TrimSpace(fmt.Sprintf("%s · %d   %s  %s", tr("步骤"), len(g.Nodes), aspect, g.Image))
	}
	muted(c, info(old))
	var ids []int
	for i, n := range old.Nodes {
		if i >= len(current.Nodes) || !workflow.EqualContent(workflow.Canvas{Nodes: []workflow.CanvasNode{n}}, workflow.Canvas{Nodes: []workflow.CanvasNode{current.Nodes[i]}}) {
			ids = append(ids, n.ID)
		}
	}
	for _, n := range current.Nodes {
		if old.Node(n.ID) == nil {
			ids = append(ids, n.ID)
		}
	}
	title(c, tr("预览"))
	if len(ids) == 0 {
		canvasSummary(c, old)
	} else {
		for _, id := range ids {
			if old.Node(id) == nil {
				muted(c, tr("已删除"))
			} else {
				canvasSummaryWhere(c, old, id)
			}
		}
	}
	line(c)
	title(c, tr("当前版本"))
	muted(c, info(current))
	for _, id := range ids {
		if current.Node(id) == nil {
			muted(c, tr("已删除"))
		} else {
			canvasSummaryWhere(c, current, id)
		}
	}
}

// Moving to an editor is an explicit, one-shot camera action. Incoming
// changes never move the viewport, and the next gesture takes over instantly.
type boardFocus struct {
	from, to     ui.Point
	zoom, target float32
	start        time.Time
}

func (p *canvasPlane) follow(id int) {
	p.focus(id)
	if p.zoom > 0 {
		p.flight = &boardFocus{from: p.center, zoom: p.zoom}
	}
}
func (p *canvasPlane) travel(c *ui.Context, w, h float32) {
	f := p.flight
	if f == nil || w <= 0 || h <= 0 {
		return
	}
	if f.start.IsZero() {
		f.start = c.Now()
		f.to = p.center
		f.target = p.zoom
	}
	elapsed := c.Now().Sub(f.start)
	if elapsed >= 240*time.Millisecond || c.Preferences().ReduceMotion || c.Preferences().HighContrast || !c.WindowActive() {
		p.center, p.zoom, p.flight = f.to, f.target, nil
		return
	}
	t := 1 - float32(elapsed)/float32(240*time.Millisecond)
	t = t * t * t
	p.center.X = f.to.X + (f.from.X-f.to.X)*t
	p.center.Y = f.to.Y + (f.from.Y-f.to.Y)*t
	p.zoom = f.target + (f.zoom-f.target)*t
	c.After(time.Second / 60)
}
