package app

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

var iconCanvasPin = assets.Icon("pin")

type revisionEdit struct {
	op     link.Operation
	focus  bool
	source string
}

func (m *Model) applyRevision(t *boardTimeline, o link.Operation) {
	d := &m.director
	if d.transfer.history != t || t == nil || t.id != o.Peer || t.base != o.Target || !m.canLeaveBoard() {
		d.problem = "主机状态已更新，请重新核对"
		return
	}
	id, err := m.editLiveBoard(o)
	if err == nil && o.Mode == "canvas-live-branch" {
		if id == "" {
			err = changed
		} else {
			err = m.switchBoard(id, "")
		}
	}
	if err != nil {
		d.problem = "任务或权限已变化，请刷新后重新核对"
		return
	}
	d.problem = ""
	t.edit = nil
	t.armed = false
}

func (m *Model) revisionActions(c *ui.Context, p paint, t *boardTimeline, r *liveRoom, v link.CanvasRevision) {
	tr := func(k string) string { return locale.T(c, k) }
	label := tr("预览")
	from := revisionLabel(v)
	if r.Version == v.Version {
		label = tr("当前版本")
		from = label
	}
	if v.Label != "" {
		from = v.Label
	}
	o := link.Operation{Peer: r.ID, Target: r.Version, Meta: r.Meta, CanvasVersion: v.Version, Mode: "canvas-live-label", Text: v.Label, Pinned: v.Pinned}
	busy := !m.canLeaveBoard() || t.edit != nil
	open := func() { t.armed = false; t.edit = &revisionEdit{op: o, focus: true, source: from} }
	action := func(icon *ui.SVG, key string, selected, blocked bool) bool {
		return glyph(c, p, icon, tr(key)+" · "+label, tr(key), selected, blocked || busy, true)
	}
	ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
		if action(iconComposeNote, "命名版本", false, false) {
			open()
		}
		pin := "固定版本"
		if v.Pinned {
			pin = "取消固定"
		}
		if action(iconCanvasPin, pin, v.Pinned, false) {
			if !v.Pinned && r.pinCount() >= maxLivePins {
				m.director.problem = "固定版本已达上限"
				return
			}
			o.Pinned = !v.Pinned
			m.applyRevision(t, o)
		}
		if action(iconBranch, "新建分支", false, len(m.sharing.live.order) >= maxLiveBoards) {
			o.Mode, o.Text, o.Pinned = "canvas-live-branch", "", false
			open()
		}
	})
}

func (m *Model) revisionForm(c *ui.Context, p paint, t *boardTimeline) {
	e := t.edit
	if e == nil {
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	branch := e.op.Mode == "canvas-live-branch"
	icon, action, field := iconComposeNote, tr("命名版本"), tr("版本名称")
	if branch {
		icon, action, field = iconBranch, tr("新建分支"), tr("画布名称")
	}
	assets.Enter(c, ui.Row(c).Key(e.op.CanvasVersion)).Gap(7).AlignItems(ui.Center).Wrap().Padding(7, 9).Background(p.subtle).Radius(9).Children(func() {
		assets.Inline(c, icon).TextColor(p.brand)
		ui.Text(c, action).FontWeight(600).FontSize(13)
		ui.Text(c, e.source).SingleLine().FontSize(12).MaxWidth(160).Shrink(1).TextColor(p.ink2)
		input := ui.TextInput(c.Key("version-name"), &e.op.Text).Label(field).Placeholder(field).Height(31).MinWidth(130).Grow(1).Background(p.canvas).Padding(0, 9).Border(1, p.lineStrong).Radius(6)
		if e.focus {
			input.Focus()
			e.focus = false
		}
		txt := strings.TrimSpace(e.op.Text)
		n := utf8.RuneCountInString(txt)
		bad := n > 40
		if branch && !bad {
			_, err := m.liveName(txt, "")
			if err != nil {
				bad = true
				ui.Text(c, tr("画布名称无效或已存在")).TextColor(p.red).FontSize(12)
			}
		}
		if bad {
			input.Border(1, p.red)
		}
		if n > 32 {
			ui.Text(c, fmt.Sprintf("%d / 40", n)).TextColor(p.ink2).FontSize(12)
		}
		disabled := bad || input.Composing() || !m.canLeaveBoard()
		commit := func() { o := e.op; o.Text = txt; m.applyRevision(t, o) }
		m.actionButton(c, p, tr("取消"), iconClose, false, false, func() { t.edit = nil })
		m.actionButton(c, p, tr("确认"), iconCheck, true, disabled, commit)
		if input.Submitted() && !disabled && t.edit == e {
			commit()
		}
	})
	if branch {
		ui.Text(c, tr("新分支独立保存，不会继承成员和评论。")).FontSize(12).TextColor(p.ink2)
	}
}
