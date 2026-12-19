package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

func TestDraftDelivery(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	const body = "Compare the offline changes"
	m.draft = body
	mobile := grantWork(t, m, true)
	other := grantWork(t, m, true)
	reader := grantWork(t, m, false)
	dst := fetchWork(t, mobile).Work
	if dst.DeviceLabel == "" || dst.DeviceLabel == fetchWork(t, other).Work.DeviceLabel {
		t.Fatal("indistinguishable targets")
	}
	tt := ui.NewTester(m.View, 940, 710)
	tt.Frame()
	clickSave(t, tt, "设备连接", "交给设备继续", dst.DeviceLabel)
	tt.Frame()
	if !tt.HasText(body) || fetchWork(t, mobile).Work.Offer != nil {
		t.Fatal("preview must be local")
	}
	clickSave(t, tt, "确认交接")
	tt.Frame()
	w := fetchWork(t, mobile).Work
	if w.Offer == nil || w.Offer.Text != body || w.Offer.Member != "fake" || m.draft != body {
		t.Fatalf("bad offer %+v", w.Offer)
	}
	for _, c := range []link.Client{other, reader} {
		s, err := c.Fetch(t.Context())
		raw, _ := json.Marshal(s)
		if err != nil || strings.Contains(string(raw), body) || strings.Contains(string(raw), w.Offer.ID) {
			t.Fatal("offer leaked")
		}
	}
	take := link.Operation{Kind: "takeDraft", Confirmed: true, Target: w.Offer.ID, Revision: w.Revision}
	send := func(c link.Client, o link.Operation) error { return c.Send(t.Context(), link.Command{Op: &o}) }
	unconfirmed := take
	unconfirmed.Confirmed = false
	if send(reader, take) == nil || send(other, take) == nil || send(mobile, unconfirmed) == nil {
		t.Fatal("unauthorized or implicit claim")
	}
	clickSave(t, tt, "取消交接")
	if send(mobile, take) == nil || m.draft != body {
		t.Fatal("accepted cancelled offer")
	}
	tt.Frame()
	clickSave(t, tt, "交给设备继续", dst.DeviceLabel, "确认交接")
	w = fetchWork(t, mobile).Work
	take.Revision = w.Revision
	if w.Offer == nil || send(mobile, take) == nil {
		t.Fatal("prior id valid after republish")
	}
	take.Target = w.Offer.ID
	if err := send(mobile, take); err != nil {
		t.Fatal(err)
	}
	got := fetchWork(t, mobile).Work
	if got.Offer != nil || got.TakenDraft != take.Target || got.HasDraft || m.draft != "" || fetchWork(t, other).Work.TakenDraft != "" || m.waiting != nil || m.session.Task() != nil {
		t.Fatal("claim was not a private, draft-only operation")
	}
	take.Revision = got.Revision
	if send(mobile, take) == nil {
		t.Fatal("accepted same id twice")
	}
	m.draft = "changed"
	tt.Frame()
	if b, ok := tt.AccessByRole(ui.RoleButton, "恢复副本"); !ok || !b.Disabled {
		t.Fatal("recovery could overwrite a draft")
	}
	m.draft = ""
	tt.Frame()
	clickSave(t, tt, "恢复副本")
	if m.draft != body || m.sharing.open || m.sharing.outgoing != nil {
		t.Fatal("recovery failed")
	}
}

func TestDraftDeliveryGuards(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	c := grantWork(t, m, true)
	dev := m.sharing.host.Devices()[0]
	setup := func(s string) *outgoingDraft {
		m.draft = s
		p := &outgoingDraft{to: dev, name: m.selectedTitle(), offer: link.DraftOffer{Member: m.selectedID, Text: s}}
		m.sharing.preview = p
		return p
	}
	for _, bad := range []string{"  ", "sk-abcdef12345678901234567890123", strings.Repeat("汉", 2001), "x\x00"} {
		if m.publishDraft(setup(bad)) {
			t.Fatal("unsafe text published")
		}
	}
	p := setup("draft")
	m.thread().reply = "quoted text"
	if m.publishDraft(p) {
		t.Fatal("reply exposed")
	}
	m.thread().reply = ""
	if !m.publishDraft(p) {
		t.Fatal("valid draft refused")
	}
	old := fetchWork(t, c).Work
	m.draft = "edited on desktop"
	if fetchWork(t, c).Work.Offer != nil || m.sharing.outgoing != nil {
		t.Fatal("edited text offered")
	}
	if c.Send(t.Context(), link.Command{Op: &link.Operation{Kind: "takeDraft", Confirmed: true, Target: p.offer.ID, Revision: old.Revision}}) == nil || m.draft != "edited on desktop" {
		t.Fatal("stale acceptance lost edits")
	}
	if !m.publishDraft(setup("new text")) {
		t.Fatal("publish failed")
	}
	m.SelectAgent("codex")
	if m.sharing.outgoing != nil {
		t.Fatal("handoff followed a different agent")
	}
	m.SelectAgent("fake")
	if !m.publishDraft(setup("one more")) {
		t.Fatal("publish failed")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.sharing.host.Revoke(dev); err != nil || m.sharing.outgoing != nil || m.draft != "one more" {
		t.Fatal("revoke lost text or kept offer")
	}
}

func TestDraftDeliveryPalette(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	m.draft = strings.Repeat("offline delivery ", 300)
	c := grantWork(t, m, true)
	recipient := fetchWork(t, c).Work.DeviceLabel
	tt := ui.NewTester(m.View, 640, 480)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("交给设备")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if !m.sharing.choosing || m.commandOpen {
		t.Fatal("picker missing")
	}
	clickSave(t, tt, recipient)
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		}
		tt.Frame()
		for _, label := range []string{"确认交接", "返回"} {
			b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(tag, label))
			r := b.Bounds
			if !ok || b.Offscreen || r.X < 0 || r.Y < 0 || r.X+r.W > 641 || r.Y+r.H > 481 {
				t.Errorf("%s %s unreachable %v", tag, label, r)
			}
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if m.sharing.preview != nil || m.sharing.choosing || m.sharing.outgoing != nil || fetchWork(t, c).Work.Offer != nil {
		t.Fatal("Escape should discard the local preview")
	}
}
