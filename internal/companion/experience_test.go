package companion

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
)

func TestPasteInvitation(t *testing.T) {
	m := New()
	addr, code := "https://studio.example.ts.net", rand.Text()
	tt := ui.NewTester(m.View, 390, 844)
	tt.SetClipboard(link.Invitation(addr, code))
	tt.Frame()
	if m.endpoint != "" || m.code != "" {
		t.Fatal("implicit clipboard import")
	}
	if err := tt.Click("手动输入"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("粘贴配对信息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if m.endpoint != addr || m.code != code || m.waiting || len(m.hosts) != 0 || tt.HasText(code) {
		t.Fatal("paste must fill without pairing or exposing the secret")
	}
	m.endpoint = "https://other.example.ts.net"
	m.pasteInvitation(link.Invitation(addr, rand.Text()))
	if m.endpoint == addr || m.problem == "" {
		t.Fatal("overwrote a different host")
	}
	m.pair()
	if m.code != "" || m.waiting {
		t.Fatal("must discard imported code after endpoint change")
	}
}

func TestPendingHandoffs(t *testing.T) {
	m, a, b := pairedTask()
	m.selected = nil
	a.view.CanConfirm = false
	w := b.view.Work
	w.SupportsPositions = true
	w.PositionID = "new"
	w.Position = &link.Position{Kind: "chat", Target: w.Conversation()}
	if !b.pendingItem() || b.attention() {
		t.Fatal("a position belongs in pending without being an approval")
	}
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	if err := tt.Click("待处理 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(a.view.Project) || !tt.HasText(b.view.Project) {
		t.Fatal("filtered out handoff")
	}
	b.seenPosition = "new"
	if b.pendingItem() {
		t.Fatal("seen position still counted")
	}
	w.Offer = &link.DraftOffer{ID: "inbox", Member: w.Member, Text: "private draft"}
	if !b.pendingItem() {
		t.Fatal("draft omitted")
	}
	tt.Frame()
	if tt.HasText(w.Offer.Text) {
		t.Fatal("draft exposed in list")
	}
	m.selectHost(b)
	m.openPending(b)
	if b.tab != chat || b.claim != nil || b.pending != nil || b.formFor().text != "" {
		t.Fatal("navigation must not import or send")
	}
	b.view.Control = false
	if b.pendingItem() {
		t.Fatal("read-only handoff")
	}
	b.view.Control = true
	b.rechecking = true
	if b.pendingItem() {
		t.Fatal("unverified handoff")
	}
	b.rechecking = false
	b.client.Expires = time.Now().Add(-time.Minute)
	if b.pendingItem() {
		t.Fatal("expired handoff")
	}
}

func TestPhoneIdentityWidth(t *testing.T) {
	m, _, b := pairedTask()
	m.selected = b
	b.view.Work.Members[0].Name = "实现工程师"
	b.view.Work.Members[0].Model = "qwen3-coder"
	b.view.Project = "payments-api"
	tt := ui.NewTester(m.View, 390, 844)
	for _, width := range []int{320, 360, 390, 412} {
		tt.SetSize(width, 844)
		tt.Frame()
		member, found := tt.AccessByRole(ui.RoleButton, "切换会话")
		model, ok := tt.AccessByRole(ui.RoleButton, "当前模型")
		if !found || !ok || member.Bounds.W < 80 || model.Bounds.W < 90 || member.Bounds.X+member.Bounds.W > model.Bounds.X || !tt.HasText("payments-api") {
			t.Errorf("%d member %v model %v", width, member.Bounds, model.Bounds)
		}
	}
}
