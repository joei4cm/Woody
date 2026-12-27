package app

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

// Only local view state and unsent comments are cached. A reopened board must
// always render from the authoritative room, including its current grants.
type boardCamera struct {
	selection       int
	zoom            float32
	center, pan     ui.Point
	manual, partial bool
	drafts          map[int]*commentDraft
}

type boardMenu struct {
	editing, focus, creating bool
	name, id, version        string
}

func (m *Model) canLeaveBoard() bool {
	d := &m.director
	if d.reviewing || d.dragging || d.linking != 0 || d.painting || d.planning || m.creative.cancel != nil || d.transfer.device != nil {
		return false
	}
	if l := d.live; l != nil {
		r := m.liveRoom()
		if r == nil || l.room != r.ID || l.version != r.Version || l.conflict != nil || l.hold || l.dirty || l.problem != "" {
			return false
		}
		g, refs, err := m.desktopCanvas()
		return err == nil && workflow.EqualContent(m.liveDesktopGraph(g, refs), r.Graph)
	}
	return true
}

// Changing the selection on Woody never moves a connected device. Do not
// detach until the target has been selected successfully. In particular, do
// not treat the previous shared board as a new private document.
func (m *Model) switchBoard(id, name string) error {
	d := &m.director
	if !m.canLeaveBoard() {
		return changed
	}
	previous := d.live
	if id == "" {
		if err := m.createBlankLive(name); err != nil {
			return err
		}
	} else if err := m.selectLive(id); err != nil {
		return err
	}
	if previous != nil {
		if previous.cameras == nil {
			previous.cameras = map[string]boardCamera{}
		}
		previous.cameras[previous.room] = boardCamera{d.canvasIDs[d.selected], d.zoom, d.viewCenter, d.pan, d.manualView, d.partial, previous.discussion.drafts}
		m.desktopFocus(previous.room, 0)
		d.live = nil
	}
	if err := m.enterDesktopLive(false); err != nil {
		d.live = previous
		if previous != nil {
			_ = m.selectLive(previous.room)
		}
		return err
	}
	if previous != nil {
		d.live.private = previous.private
		d.live.cameras = previous.cameras
		if v, ok := previous.cameras[id]; ok {
			d.live.discussion.drafts = v.drafts
			d.partial = v.partial
			if i := slices.Index(d.canvasIDs[:], v.selection); v.selection != 0 && i >= 0 {
				d.selectNode(i)
			}
			d.zoom, d.viewCenter, d.pan, d.manualView = v.zoom, v.center, v.pan, v.manual
		}
	}
	if id != "" {
		d.transfer = canvasTransfer{}
	}
	return nil
}

func (m *Model) boardTrigger(c *ui.Context, p paint) {
	d := &m.director
	tr := func(k string) string { return locale.T(c, k) }
	name := tr("画布")
	if r := m.liveRoom(); r != nil && d.live != nil {
		name = r.Name
	}
	b := assets.Control(c).Label(tr("切换画布")).Tooltip(tr("切换画布")+" · "+name).MaxWidth(200).Height(30).Padding(0, 9).Gap(6).AlignItems(ui.Center).Radius(8).Background(p.subtle)
	if b.Hovered() || d.transfer.boards != nil {
		b.Background(p.active)
	}
	b.Children(func() {
		assets.PressIcon(c, b, iconCanvas).TextColor(p.brand)
		assets.Change(c, ui.Row(c).Shrink(1), name).Children(func() { ui.Text(c, name).SingleLine().Shrink(1).FontWeight(600).FontSize(13) })
		assets.Inline(c, iconDown).TextColor(p.ink2)
	})
	if b.Clicked() {
		if d.transfer.boards != nil {
			d.transfer = canvasTransfer{}
		} else {
			d.transfer = canvasTransfer{open: true, boards: &boardMenu{}}
		}
	}
	if d.live != nil && glyph(c, p, iconHistory, tr("版本历史"), tr("版本历史"), false, false, true) {
		r := m.liveRoom()
		if r != nil {
			d.transfer = canvasTransfer{history: &boardTimeline{id: r.ID, base: r.Version}}
			d.linking, d.armed = 0, ""
		}
	}
	if d.live != nil {
		m.compareBoardTrigger(c, p)
	}
	ui.Box(c).Width(1).Height(18).Margin(0, 4).Background(p.line)
}

func (m *Model) boardPicker(c *ui.Context, p paint, x *boardMenu) {
	d := &m.director
	tr := func(k string) string { return locale.T(c, k) }
	boards := m.liveBoards()
	blocked := !m.canLeaveBoard()
	choose := func(id, name string) {
		if err := m.switchBoard(id, name); err != nil {
			d.problem = "任务或权限已变化，请刷新后重新核对"
		}
	}
	if x.editing {
		label := tr("重命名")
		if x.creating {
			label = tr("新建画布")
		}
		ui.Row(c).Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
			assets.Inline(c, iconCanvas).TextColor(p.brand)
			ui.Text(c, label).FontSize(13).FontWeight(600)
			field := ui.TextInput(c.Key("board-title"), &x.name).Label(tr("画布名称")).Placeholder(tr("画布名称")).Height(30).MinWidth(145).Grow(1).Background(p.canvas).Padding(0, 9).Radius(6).Border(1, p.lineStrong)
			if x.focus {
				field.Focus()
				x.focus = false
			}
			name := strings.TrimSpace(x.name)
			n := utf8.RuneCountInString(name)
			_, err := m.liveName(name, x.id)
			invalid := err != nil || name == "" && !x.creating
			if invalid && !field.Composing() {
				warning := tr("画布名称无效或已存在")
				if name == "" {
					warning = tr("名称不能为空")
				}
				field.Border(1, p.red)
				ui.Text(c, warning).FontSize(12).TextColor(p.red)
			}
			if n > 32 {
				col := p.ink3
				if invalid {
					col = p.red
				}
				ui.Text(c, fmt.Sprintf("%d / 40", n)).FontSize(12).TextColor(col)
			}
			submit := func() {
				if x.creating {
					choose("", name)
					return
				}
				if err := m.renameLive(x.id, x.version, name); err != nil {
					d.problem = "主机状态已更新，请重新核对"
					x.editing = false
					return
				}
				d.problem = ""
				d.transfer = canvasTransfer{}
			}
			m.actionButton(c, p, tr("取消"), iconClose, false, false, func() { *x = boardMenu{} })
			disabled := invalid || blocked || field.Composing()
			m.actionButton(c, p, tr("确认"), iconCheck, true, disabled, submit)
			if field.Submitted() && !disabled && x.editing && d.transfer.boards == x {
				submit()
			}
		})
		return
	}
	ui.Row(c).AlignItems(ui.Center).Gap(7).Wrap().Children(func() {
		assets.Inline(c, iconCanvas).TextColor(p.brand)
		ui.Text(c, tr("切换画布")).FontSize(13).FontWeight(600)
		mutedCount(c, p, len(boards), maxLiveBoards)
		ui.Spacer(c)
		if d.live == nil && d.nodeCount() > 0 {
			m.actionButton(c, p, tr("开始协作"), iconDevices, false, blocked || len(boards) >= maxLiveBoards, func() {
				if err := m.enterDesktopLive(true); err != nil {
					d.problem = "请检查工作流"
				}
			})
		}
		m.actionButton(c, p, tr("新建画布"), iconPlus, true, blocked || len(boards) >= maxLiveBoards, func() { *x = boardMenu{creating: true, editing: true, focus: true} })
		if glyph(c, p, iconClose, tr("关闭"), tr("关闭"), false, false, true) {
			d.transfer = canvasTransfer{}
		}
	})
	if len(boards) == 0 {
		return
	}
	list := func() {
		for _, b := range boards {
			selected := d.live != nil && d.live.room == b.ID
			ui.Row(c).Key(b.ID).Gap(4).AlignItems(ui.Center).Height(36).Children(func() {
				row := assets.Control(c).Label(b.Name).Tooltip(b.Name).Height(34).Radius(7).Grow(1).Basis(0).AlignItems(ui.Center).Padding(0, 10).Gap(9).Disabled(blocked)
				tone := p.ink2
				if selected {
					row.Background(p.active)
					tone = p.brand
				} else if row.Hovered() || row.Focused() {
					row.Background(p.hover)
				}
				row.Children(func() {
					icon := iconCanvas
					if selected {
						icon = iconCheck
					}
					assets.PressIcon(c, row, icon).TextColor(tone)
					ui.Text(c, b.Name).FontSize(13).FontWeight(550).SingleLine().Grow(1).Basis(0)
					if b.Origin != "" {
						assets.Inline(c, iconBranch).TextColor(p.ink3)
						ui.Text(c, b.Origin).FontSize(12).TextColor(p.ink2).SingleLine().MaxWidth(130).Shrink(1).Tooltip(tr("来自") + " · " + b.Origin)
					}
					if b.Submitted {
						assets.Inline(c, iconReady).TextColor(p.green).Tooltip(tr("主机已接收操作"))
					}
					ui.Text(c, b.Author).TextColor(p.ink2).FontSize(12).SingleLine().MaxWidth(180).Shrink(1)
					assets.Inline(c, iconDevices).TextColor(p.ink3)
					ui.Text(c, fmt.Sprint(len(b.Members)+1)).FontSize(12).TextColor(p.ink2)
				})
				if row.Clicked() && !blocked {
					if selected {
						d.transfer = canvasTransfer{}
					} else {
						choose(b.ID, "")
					}
				}
				if glyph(c, p, iconComposeNote, tr("重命名")+" · "+b.Name, tr("重命名"), false, blocked, true) {
					*x = boardMenu{name: b.Name, id: b.ID, version: b.Version, editing: true, focus: true}
				}
			})
		}
	}
	if len(boards) > 4 {
		ui.Scroll(c).Height(154).Children(list)
	} else {
		list()
	}
}

// A short-lived marker carries the edited node identity only. Do not
// announce a default selection on entry, private text or the camera.
type boardPresence struct {
	peers        []link.CanvasEditor
	active       bool
	node         int
	renew, until time.Time
	located      int
	locationTime time.Time
}

func (m *Model) boardFocus(c *ui.Context, l *desktopLive) {
	d := &m.director
	if l != d.live {
		return
	}
	now := c.Now()
	a := &l.activity
	node := 0
	if c.WindowActive() && d.transfer.history == nil && d.transfer.comparison == nil && !d.reviewing && !d.draft {
		if a.active || l.hold || d.dragging || d.painting || d.linking != 0 || now.Equal(l.changed) {
			a.until = now.Add(6 * time.Second)
		}
		if now.Before(a.until) {
			node = d.canvasIDs[d.selected]
		}
	} else {
		a.until = time.Time{}
	}
	if node != a.node || node != 0 && !now.Before(a.renew) {
		m.desktopFocus(l.room, node)
		a.node = node
		a.renew = now.Add(3 * time.Second)
	}
	if node != 0 {
		c.After(min(a.renew.Sub(now), a.until.Sub(now)))
	}
	if len(a.peers) > 0 && c.WindowActive() {
		c.After(3 * time.Second)
	}
}

func editorTone(p paint, color int) ui.Color {
	colors := [...]ui.Color{p.green, p.img, p.info, p.amber, p.red, p.omni}
	if color < 0 || color >= len(colors) {
		return p.brand
	}
	return colors[color]
}

func (d *personalDirector) boardEditors(c *ui.Context, p paint) bool {
	if d.live == nil {
		return false
	}
	shown := 0
	for _, a := range d.live.activity.peers {
		if d.boardEditorLink(c, p, a, false) {
			shown++
		}
		if shown == 2 {
			break
		}
	}
	return shown > 0
}

func (d *personalDirector) boardEditorLink(c *ui.Context, p paint, a link.CanvasEditor, compact bool) bool {
	id := slices.Index(d.canvasIDs[:], a.Node)
	if id < 0 || a.Node == 0 {
		return false
	}
	index := d.nodes(d.live.image)[id].index
	hint := fmt.Sprintf("%s · %s %02d", a.Name, locale.T(c, "正在编辑"), index)
	b := assets.Control(c).Key(a.Name).Label(locale.T(c, "定位节点")+" · "+a.Name).Tooltip(hint).MaxWidth(153).Shrink(1).Height(26).Padding(0, 7).Gap(5).AlignItems(ui.Center).Radius(7)
	col := editorTone(p, a.Color)
	b.Background(col.Alpha(.08))
	if b.Hovered() || b.Focused() {
		b.Background(col.Alpha(.17))
	}
	b.Children(func() {
		statusDot(c, col)
		if compact {
			ui.Text(c, locale.T(c, "正在编辑")).FontSize(12).SingleLine().Shrink(1)
		} else {
			ui.Text(c, a.Name).FontSize(12).SingleLine().Shrink(1)
		}
		ui.Text(c, fmt.Sprintf("%02d", index)).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(col)
	})
	if b.Clicked() {
		if compact {
			d.transfer = canvasTransfer{}
		}
		d.live.activity.located, d.live.activity.locationTime = a.Node, c.Now()
		d.revealNode(id)
	}
	return true
}

func (l *desktopLive) boardMarker(c *ui.Context, p paint, card ui.Element, id int, b ui.Rect, scale float32) {
	if id == 0 || len(l.activity.peers) == 0 || !card.InView() {
		return
	}
	var names []string
	var tone ui.Color
	for _, a := range l.activity.peers {
		if a.Node != id {
			continue
		}
		if len(names) == 0 {
			tone = editorTone(p, a.Color)
		}
		names = append(names, a.Name)
	}
	if len(names) == 0 {
		return
	}
	hint := locale.T(c, "正在编辑") + " · " + strings.Join(names, " · ")
	if l.conflict == nil || !slices.Contains(l.conflict.ids, id) {
		card.Border(2, tone)
		// A single, fading color wash identifies the destination. The card
		// and all of its ports stay still and retain their original hit areas.
		if l.activity.located == id && c.WindowActive() && !c.Preferences().ReduceMotion && !c.Preferences().HighContrast {
			const duration = 560 * time.Millisecond
			if elapsed := c.Now().Sub(l.activity.locationTime); elapsed >= 0 && elapsed < duration {
				k := 1 - float32(elapsed)/float32(duration)
				card.Background(p.elevated.Mix(tone, .18*k*k)).Shadow(0, 0, 0, 5, tone.Alpha(.19*k*k))
				c.After(time.Second / 30)
			}
		}
	}
	card.Tooltip(hint)
	if scale < .68 || b.Y < 20 {
		return
	}
	label := strings.SplitN(names[0], " · ", 2)[0]
	if len(names) > 1 {
		label += fmt.Sprintf(" +%d", len(names)-1)
	}
	labelWidth := b.W - 16
	if _, total := l.discussion.counts(id); total > 0 {
		labelWidth -= 42
	}
	e := ui.Row(c).Key(fmt.Sprintf("active-%d", id)).Absolute().Left(b.X+8).Top(b.Y-20).MaxWidth(labelWidth).Height(21).Padding(0, 7).Radius(6).Gap(5).AlignItems(ui.Center).Background(p.canvas.Mix(tone, .13)).Tooltip(hint)
	assets.Change(c, assets.Enter(c, e), label).Children(func() {
		statusDot(c, tone)
		ui.Text(c, label).SingleLine().Shrink(1).FontSize(11).FontWeight(600).TextColor(tone)
	})
}
