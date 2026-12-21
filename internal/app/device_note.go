package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

// Each trusted editor has one inbox slot. No note text is projected into a
// snapshot or a saved conversation until the desktop user accepts it.
type deviceNote struct {
	from               *link.Device
	member, name, text string
}

func (d *hostPanel) notes() []*deviceNote {
	if d.note == nil {
		return nil
	}
	return append([]*deviceNote{d.note}, d.moreNotes...)
}
func (d *hostPanel) addNote(n *deviceNote) {
	if d.note == nil {
		d.note = n
	} else {
		d.moreNotes = append(d.moreNotes, n)
	}
}
func (d *hostPanel) inbox(device *link.Device) string {
	for _, n := range d.notes() {
		if n.from == device {
			return "pending"
		}
	}
	if d.note != nil && device.ContinuityID() == "" {
		return "occupied"
	}
	return "ready"
}
func (d *hostPanel) removeNote(n *deviceNote) {
	keep := d.notes()
	d.note = nil
	d.moreNotes = nil
	for _, other := range keep {
		if other != n {
			d.addNote(other)
		}
	}
	d.serial++
}
func (m *Model) finishNote(n *deviceNote, appendText bool) {
	d := &m.sharing
	if !slices.Contains(d.notes(), n) || appendText && !m.canAppendNote(n) {
		return
	}
	old, team := m.draft, m.dispatchWorkgroup
	if appendText {
		m.dispatchWorkgroup = false
	}
	if appendText && old != n.text {
		m.appendDraft(n.text)
	}
	d.removeNote(n)
	if n.from.ContinuityID() != "" && !m.saveContinuity() {
		m.draft, m.dispatchWorkgroup = old, team
		d.addNote(n)
		return
	}
	if d.focusNote == n {
		d.focusNote = nil
		d.open = false
	}
	if appendText {
		m.page = pageDM
		m.dispatchWorkgroup = false
		m.focusMode = false
		m.panels().Editor.Hidden = false
		d.open = false
	}
}

func (m *Model) canAppendNote(n *deviceNote) bool {
	if n == nil || !slices.Contains(m.sharing.notes(), n) || !time.Now().Before(n.from.Expires) || m.selectedID != n.member || m.inRoom {
		return false
	}
	// A team draft must keep its original destination.
	t := m.thread()
	return (!m.dispatchWorkgroup || m.draft == "") && m.canSwitchRepo() && !m.blockRemoteDraft() && t.proposal == "" && t.reply == "" && t.extraText == "" && t.input == nil && len(t.attachments) == 0 && (n.from.ContinuityID() == "" || safeLocalText(m.draft+"\n"+n.text))
}

func (m *Model) noteCard(c *ui.Context, p paint, n *deviceNote) {
	assets.Enter(c, ui.Column(c).Key(n).Padding(12).Radius(10).Gap(9).Background(p.active)).Children(func() {
		ui.Text(c, locale.T(c, "设备草稿")+" · "+deviceLabel(n.from)+" → "+locale.T(c, "项目对话")+" · "+n.name).FontSize(13).Bold()
		ui.Scroll(c).Key(n).MaxHeight(130).Children(func() {
			ui.Text(c, n.text).FontSize(14).Selectable().LineHeight(1.4)
		})
		if m.selectedID == n.member && m.draft != "" && m.draft != n.text {
			ui.Text(c, locale.T(c, "两端都有编辑，追加会保留两份内容")).FontSize(13).TextColor(p.amber)
			ui.Column(c).Padding(9).Background(p.subtle).Radius(8).Children(func() {
				ui.Text(c, locale.T(c, "会话草稿")).FontSize(12).Bold().TextColor(p.ink2)
				ui.Scroll(c).MaxHeight(92).Children(func() { ui.Text(c, m.draft).FontSize(13).Selectable().TextColor(p.ink2) })
			})
		}
		enabled := m.canAppendNote(n)
		if !enabled {
			reason := "先处理当前任务"
			if m.selectedID != n.member || m.inRoom || m.dispatchWorkgroup {
				reason = "选择成员"
			}
			ui.Text(c, locale.T(c, reason)+" · "+n.name).FontSize(12).TextColor(p.ink2)
		}
		ui.Row(c).Gap(8).Wrap().Children(func() {
			m.actionButton(c, p, locale.T(c, "追加到草稿"), iconDM, true, !enabled, func() {
				m.finishNote(n, true)
			})
			m.actionButton(c, p, locale.T(c, "删除"), iconTrash, false, false, func() { m.finishNote(n, false) })
		})
	})
}
