package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

// One transient note per shared checkout. No note text is projected into a
// snapshot or a saved conversation until the desktop user accepts it.
type deviceNote struct {
	from               *link.Device
	member, name, text string
}

func (m *Model) clearNote() {
	m.sharing.note = nil
	m.sharing.serial++
}

func (m *Model) canAppendNote(n *deviceNote) bool {
	if n == nil || n != m.sharing.note || !time.Now().Before(n.from.Expires) || m.selectedID != n.member || m.inRoom {
		return false
	}
	// A team draft must keep its original destination.
	return (!m.dispatchWorkgroup || m.draft == "") && m.canSwitchRepo() && !m.blockRemoteDraft() && m.thread().proposal == ""
}

func (m *Model) noteCard(c *ui.Context, p paint, n *deviceNote) {
	assets.Enter(c, ui.Column(c).Key(n).Padding(12).Radius(10).Gap(9).Background(p.active)).Children(func() {
		ui.Text(c, locale.T(c, "设备草稿")+" · "+n.from.Name+" → "+locale.T(c, "项目对话")+" · "+n.name).FontSize(13).Bold()
		ui.Text(c, n.text).FontSize(14).Selectable().LineHeight(1.4)
		enabled := m.canAppendNote(n)
		if !enabled {
			reason := "先处理当前任务"
			if m.selectedID != n.member || m.inRoom || m.dispatchWorkgroup {
				reason = "选择成员"
			}
			ui.Text(c, locale.T(c, reason)+" · "+n.name).FontSize(12).TextColor(p.ink2)
		}
		ui.Row(c).Gap(8).Children(func() {
			m.actionButton(c, p, locale.T(c, "追加到草稿"), iconDM, true, !enabled, func() {
				if !m.canAppendNote(n) {
					return
				}
				m.page = pageDM
				m.dispatchWorkgroup = false
				m.focusMode = false
				m.panels().Editor.Hidden = false
				m.appendDraft(n.text)
				m.clearNote()
				m.sharing.open = false
			})
			m.actionButton(c, p, locale.T(c, "删除"), iconTrash, false, false, m.clearNote)
		})
	})
}
