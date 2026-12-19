package companion

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

// Text is held locally while the acknowledgement is in flight. Only the
// opaque offer ID goes back to the host, not either device's draft.
type draftClaim struct {
	offer link.DraftOffer
	local string
}

func plainComposer(f *compose) bool {
	return f != nil && f.saved == nil && f.route.Node == "" && f.consult == nil && f.quote == "" && f.attachment == "" && f.path == "" && f.target == "" && (f.mode == "ask" || f.mode == "plan" || f.mode == "execute")
}

func (h *host) canTakeDraft(id string) bool {
	if !fullAccess(h) || h.busy || h.claim != nil || h.recovery.variant != nil {
		return false
	}
	w := h.view.Work
	a := w.Offer
	if h.recovery.store != nil && a != nil && !checkpointText(appendGoal(h.formFor().text, a.Text)) {
		return false
	}
	return id != "" && a != nil && a.ID == id && a.Member != "" && a.Member == w.Member && !w.InRoom && w.Ready && !w.Waiting && !w.Conflict && len(a.Text) <= link.DraftLimit && strings.TrimSpace(a.Text) != "" && plainComposer(h.formFor())
}

func (m *Model) receiveDraft(h *host) {
	claim := h.claim
	h.claim = nil
	f := h.forms["dm/"+claim.offer.Member]
	if !plainComposer(f) || f.text != claim.local {
		if h.recovery.store != nil {
			h.recovery.variant = &claim.offer
			h.notice = "两端都有编辑，追加会保留两份内容"
		} else {
			h.notice = "草稿已变化，请在桌面恢复副本"
		}
		return
	}
	if f.text != claim.offer.Text {
		f.text = appendGoal(f.text, claim.offer.Text)
	}
	f.options = ""
	h.notice = ""
	if m.selected == h && h.tab == chat && scope(h.view.Work) == "dm/"+claim.offer.Member {
		m.panels.Input.Hidden = false
	}
}

func (m *Model) incomingDraft(c *ui.Context, h *host, f *compose) {
	a := h.view.Work.Offer
	ui.Column(c).Padding(4, 12).Gap(3).Children(func() {
		if gitActionRow(c, monitor, locale.T(c, "接收桌面草稿"), !h.canTakeDraft(a.ID)) {
			h.confirm(link.Operation{Kind: "takeDraft", Target: a.ID})
		}
		if !plainComposer(f) {
			muted(c, locale.T(c, "请先退出独立模式、移除引用并切回本机"))
		}
	})
}

func (m *Model) previewIncoming(c *ui.Context, h *host) {
	t := c.Theme()
	a := h.view.Work.Offer
	if a == nil {
		return
	}
	muted(c, hostIdentity(h))
	ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
		assets.Symbol(c, monitor).TextColor(t.Accent)
		ui.Text(c, h.view.Agent).FontWeight(600).Basis(0).Grow(1)
	})
	if h.recovery.store != nil {
		muted(c, locale.T(c, "追加到草稿"))
		if text := h.formFor().text; text != "" && text != a.Text {
			ui.Text(c, locale.T(c, "两端都有编辑，追加会保留两份内容")).FontSize(13).TextColor(t.Warning)
			ui.Text(c, text).MaxLines(3).FontSize(13).TextColor(t.TextMuted)
		}
	} else {
		muted(c, locale.T(c, "追加到本机草稿，不会发送。桌面保留临时副本。"))
	}
	ui.Column(c).Background(t.Surface).Radius(9).Padding(11).Children(func() {
		ui.Text(c, a.Text).FontSize(14).LineHeight(1.4).Selectable()
	})
}
