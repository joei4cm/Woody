package app

import (
	"crypto/rand"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

// Protected by the model lock. Only an explicit, grant-bound copy is persisted.
// The input stays editable until the intended recipient explicitly accepts.
// Afterwards the desktop retains a local recovery copy for a lost response.
type outgoingDraft struct {
	to                  *link.Device
	offer               link.DraftOffer
	name                string
	taken, recoveryOnly bool
}

func deviceLabel(d *link.Device) string {
	return d.Name + " · " + d.DisplayID()
}

func (m *Model) plainDraft() bool {
	if m.repoPath == "" || m.selectedID == "" || m.inRoom || m.dispatchWorkgroup || !m.canSwitchRepo() || m.previousGoal() {
		return false
	}
	t := m.thread()
	return t.input == nil && len(t.attachments) == 0 && t.proposal == "" && t.reply == "" && t.extraText == ""
}

func (m *Model) matchesDelivery(p *outgoingDraft) bool {
	return p != nil && p.to.CanReceiveDraft() && p.offer.Member == m.selectedID && p.offer.Text == m.draft && p.name == m.selectedTitle() && m.plainDraft()
}

func validDraftText(text string) bool {
	return len(text) <= link.DraftLimit && safeLocalText(text)
}
func safeLocalText(text string) bool {
	return len(text) <= 64<<10 && strings.TrimSpace(text) != "" && utf8.ValidString(text) && !strings.ContainsRune(text, 0) && scrub(text) == text
}

func (m *Model) publishDraft(p *outgoingDraft) bool {
	d := &m.sharing
	if d.host == nil || p == nil || p != d.preview || d.outgoing != nil || !slices.Contains(d.host.Devices(), p.to) || !m.matchesDelivery(p) || !validDraftText(p.offer.Text) {
		return false
	}
	p.offer.ID = rand.Text()
	d.outgoing, d.preview, d.choosing = p, nil, false
	d.serial++
	if p.to.ContinuityID() != "" && !m.saveContinuity() {
		d.outgoing, d.preview, d.choosing = nil, p, true
		d.problem = errContinuity.Error()
		return false
	}
	return true
}

func (m *Model) cancelDelivery() {
	p := m.sharing.outgoing
	m.sharing.outgoing = nil
	m.sharing.serial++
	if p != nil && p.to.ContinuityID() != "" && !m.saveContinuity() {
		m.sharing.problem = errContinuity.Error()
		if p.taken || m.matchesDelivery(p) {
			m.sharing.outgoing = p
		}
	}
}

func (m *Model) invalidateDelivery() {
	m.sharing.preview = nil
	m.sharing.choosing = false
	if p := m.sharing.outgoing; p != nil && !p.taken {
		m.cancelDelivery()
	}
}

func (m *Model) checkDelivery() {
	d := &m.sharing
	if d.preview != nil && !m.matchesDelivery(d.preview) {
		d.preview = nil
	}
	if p := d.outgoing; p != nil && !p.taken && !m.matchesDelivery(p) {
		m.cancelDelivery()
	}
}

// Called only when producing the authenticated, device-specific projection.
// A detached copy keeps response encoding safe after the model lock is released.
func (m *Model) offerToDevice(device *link.Device, w *link.Workbench) {
	if !device.CanReceiveDraft() {
		return
	}
	w.DeviceLabel = deviceLabel(device)
	p := m.sharing.outgoing
	if p == nil || p.to != device {
		return
	}
	if p.taken {
		if !p.recoveryOnly {
			w.TakenDraft = p.offer.ID
		}
	} else if m.matchesDelivery(p) && validDraftText(p.offer.Text) {
		offer := p.offer
		w.Offer = &offer
	}
}

func (m *Model) takeDraft(device *link.Device, o link.Operation) error {
	p := m.sharing.outgoing
	if p == nil || p.taken || p.to != device || !o.Confirmed || o.Target == "" || o.Target != p.offer.ID || !m.matchesDelivery(p) || !validDraftText(p.offer.Text) {
		return changed
	}
	old := m.thread().draft
	p.taken = true
	m.draft = ""
	m.thread().draft = ""
	if device.ContinuityID() != "" && !m.saveContinuity() {
		p.taken = false
		m.draft, m.thread().draft = p.offer.Text, old
		return errContinuity
	}
	return nil
}

func (m *Model) canChooseDevice(devices []*link.Device) bool {
	return m.page == pageDM && m.sharing.outgoing == nil && m.plainDraft() && strings.TrimSpace(m.draft) != "" && slices.ContainsFunc(devices, (*link.Device).CanReceiveDraft)
}

func (m *Model) draftPicker(c *ui.Context, p paint, devices []*link.Device) {
	d := &m.sharing
	item := d.preview
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		assets.Heading(c, iconDevices).TextColor(p.brand)
		ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
			ui.Text(c, locale.T(c, "交给设备继续")).FontSize(17).Bold()
			ui.Text(c, m.currentProjectName()+" · "+m.selectedTitle()).FontSize(13).TextColor(p.ink2).SingleLine()
		})
		if glyph(c, p, iconClose, locale.T(c, "关闭设备面板"), locale.T(c, "关闭"), false, false, true) {
			d.open = false
		}
	})
	_, h := c.Size()
	ui.Scroll(c).Key(item).Shrink(1).MaxHeight(max(50, h-215)).Children(func() {
		assets.Change(c, ui.Column(c).Padding(12).Gap(10).Radius(11).Background(p.subtle), item).Children(func() {
			if item != nil {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					assets.Symbol(c, iconDevices).TextColor(p.brand)
					ui.Text(c, item.to.Name).Basis(0).Grow(1).FontSize(14).Bold()
					p.fonts.Monospace(ui.Text(c, item.to.DisplayID())).FontSize(13).TextColor(p.ink2)
				})
				ui.Box(c).Height(1).Background(p.line)
				hint := "只交接正文。设备接收后，桌面输入框会清空并保留临时副本。"
				if item.to.ContinuityID() != "" {
					hint = "设备接收后，桌面会清空输入框并加密保留副本。"
				}
				ui.Text(c, locale.T(c, hint)).FontSize(13).LineHeight(1.4).TextColor(p.ink2)
				ui.Text(c, item.offer.Text).FontSize(14).LineHeight(1.45).Selectable()
				return
			}
			if m.sharing.resume.failed || m.sharing.resume.blocked {
				ui.Text(c, locale.T(c, "无法保存接续进度")).FontSize(13).TextColor(p.red)
			}
			if !validDraftText(m.draft) {
				ui.Text(c, locale.T(c, "请缩短内容并移除凭据")).FontSize(13).TextColor(p.amber)
				return
			}
			for _, dev := range devices {
				if !dev.CanReceiveDraft() {
					continue
				}
				if deviceChoice(c, p, dev) {
					d.preview = &outgoingDraft{to: dev, name: m.selectedTitle(), offer: link.DraftOffer{Member: m.selectedID, Text: m.draft}}
				}
			}
		})
	})
	ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
		m.actionButton(c, p, locale.T(c, "返回"), nil, false, false, func() {
			if item != nil {
				d.preview = nil
			} else {
				d.choosing = false
			}
		})
		if item != nil {
			m.actionButton(c, p, locale.T(c, "确认交接"), iconForward, true, false, func() { m.publishDraft(item) })
		}
	})
}

func (m *Model) deliveryReceipt(c *ui.Context, p paint, item *outgoingDraft) {
	d := &m.sharing
	assets.Change(c, ui.Column(c).Padding(12).Gap(9).Radius(11).Background(p.subtle), item.taken).Children(func() {
		status := "等待确认"
		if item.taken {
			status = "设备已接收"
			if item.recoveryOnly {
				status = "恢复副本"
			}
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			assets.Heading(c, iconDevices).TextColor(p.brand)
			ui.Text(c, locale.T(c, status)).FontSize(14).Bold().Grow(1)
		})
		ui.Text(c, item.name+"  →  "+deviceLabel(item.to)).FontSize(13)
		ui.Text(c, item.offer.Text).FontSize(14).LineHeight(1.4).Selectable().MaxLines(3)
		ui.Row(c).Gap(7).Wrap().Children(func() {
			if !item.taken {
				m.actionButton(c, p, locale.T(c, "取消交接"), iconClose, false, false, m.cancelDelivery)
				return
			}
			enabled := m.plainDraft() && m.selectedID == item.offer.Member && m.draft == "" && !m.blockRemoteDraft()
			m.actionButton(c, p, locale.T(c, "恢复副本"), iconDM, false, !enabled, func() {
				if enabled && d.outgoing == item {
					m.page = pageDM
					m.panels().Editor.Hidden = false
					m.appendDraft(item.offer.Text)
					m.cancelDelivery()
					d.open = false
				}
			})
			m.actionButton(c, p, locale.T(c, "删除"), iconTrash, false, false, m.cancelDelivery)
		})
	})
}

func deviceChoice(c *ui.Context, p paint, dev *link.Device) bool {
	b := assets.Control(c).Key(dev).Height(38).Radius(7).Gap(9).AlignItems(ui.Center).Padding(0, 10).Background(p.canvas).Label(deviceLabel(dev))
	if b.Hovered() {
		b.Background(p.active)
	}
	b.Children(func() {
		assets.PressIcon(c, b, iconDevices).TextColor(p.brand)
		ui.Text(c, dev.Name).SingleLine().Grow(1).Basis(0).FontSize(14)
		p.fonts.Monospace(ui.Text(c, dev.DisplayID())).FontSize(13).TextColor(p.ink2)
		assets.Inline(c, iconForward).TextColor(p.ink2)
	})

	return b.Clicked()
}
