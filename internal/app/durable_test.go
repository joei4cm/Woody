package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"woody/internal/core"
	"woody/internal/link"
)

func TestDurableOfferAndPosition(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	m.page = pageDM
	m.draft = "host edits"
	for range 23 {
		m.thread().turns = append(m.thread().turns, turn{Question: "q", Answer: "a"})
	}
	phone := trustedPair(t, m, true)
	pad := trustedPair(t, m, true)
	m.mu.Lock()
	d := m.sharing.host.Devices()[0]
	m.sharing.chatPoint.Visible = 12
	m.sendPosition(d)
	p := &outgoingDraft{to: d, name: m.selectedTitle(), offer: link.DraftOffer{Member: m.selectedID, Text: m.draft}}
	m.sharing.preview = p
	ok := m.publishDraft(p)
	m.mu.Unlock()
	w := fetchWork(t, phone).Work
	if !ok || w.Offer == nil || w.Position == nil || w.Position.Stamp == "" {
		t.Fatalf("not offered %+v", w.Position)
	}
	if err := returnPosition(phone, t, w, *w.Position); err != nil {
		t.Fatal(err)
	}
	next := reopenPool(t, m)
	v := fetchWork(t, phone).Work
	if v.Offer == nil || v.Offer.ID != w.Offer.ID || v.Position == nil || v.PositionID != w.PositionID || !w.Position.Matches(v) || len(next.sharing.receivedPositions) != 1 {
		t.Fatalf("lost after restart %s %v %v %v", v.Member, v.Position, v.Offer, next.sharing.resume)
	}
	if v := fetchWork(t, pad).Work; v.Offer != nil || v.Position != nil {
		t.Fatal("cross-device leak")
	}
	op := link.Operation{Kind: "takeDraft", Confirmed: true, Target: v.Offer.ID}
	next.mu.Lock()
	next.sharing.resume.blocked = true
	next.mu.Unlock()
	if phone.Send(t.Context(), link.Command{Op: &op}) == nil || next.draft != "host edits" {
		t.Fatal("acknowledged on storage failure")
	}
	next.mu.Lock()
	next.sharing.resume.blocked = false
	next.mu.Unlock()
	operate(t, phone, op)
	last := reopenPool(t, next)
	if v := fetchWork(t, phone).Work; v.TakenDraft != op.Target || v.Offer != nil || last.draft != "" {
		t.Fatal("lost receipt")
	}
	if phone.Send(t.Context(), link.Command{Op: &op}) == nil {
		t.Fatal("duplicate acceptance")
	}
}

func TestDurableParallelEdits(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	m.page = pageDM
	m.draft = "original"
	a, b := trustedPair(t, m, true), trustedPair(t, m, true)
	w := fetchWork(t, a).Work
	send := func(c link.Client, text string) error {
		return c.Send(t.Context(), link.Command{Op: &link.Operation{Revision: w.Revision, Kind: "handoff", Target: w.Member, Text: text, Confirmed: true}})
	}
	done := make(chan error, 2)
	go func() { done <- send(a, "first") }()
	go func() { done <- send(b, "second") }()
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if send(a, "overwrite") == nil {
		t.Fatal("duplicate replaced pending note")
	}
	next := reopenPool(t, m)
	next.mu.Lock()
	notes := next.sharing.notes()
	if len(notes) != 2 || notes[0].from.DisplayID() == notes[1].from.DisplayID() || next.draft != "original" {
		next.mu.Unlock()
		t.Fatal("lost one of two editors or original text")
	}
	next.finishNote(notes[0], true)
	err := next.sharing.host.Revoke(notes[1].from)
	next.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	last := reopenPool(t, next)
	if len(last.sharing.notes()) != 0 || !strings.Contains(last.draft, "original") || !strings.Contains(last.draft, notes[0].text) || strings.Contains(last.draft, notes[1].text) {
		t.Fatalf("bad conflict resolution %q", last.draft)
	}
}

func TestDurableDiff(t *testing.T) {
	for _, change := range []bool{false, true} {
		m := savedReviewModel(t)
		c := trustedPair(t, m, true)
		m.mu.Lock()
		m.page = pageDM
		m.diffFile = m.session.Review().RoundFiles[0]
		m.roundOnly = true
		m.sendPosition(m.sharing.host.Devices()[0])
		m.mu.Unlock()
		w := fetchWork(t, c).Work
		if w.Position == nil || w.Position.Kind != "diff" {
			t.Fatalf("missing original diff %v", w.Position)
		}
		m.CloseSharing()
		if change {
			if err := os.WriteFile(filepath.Join(m.repoPath, m.diffFile), []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		next := reopenPool(t, m)
		v := fetchWork(t, c).Work
		if change {
			if next.sessionState() == core.StateReviewing || v.Position != nil {
				t.Fatal("stale diff resumed")
			}
		} else if v.Position == nil || !w.Position.Matches(v) || next.diffFile != m.diffFile {
			t.Fatalf("lost diff %v %s %s %v", next.sessionState(), next.selectedID, m.selectedID, next.sharing.resume.partial)
		}
	}
}

func TestDurableAutoSaveAndRevocation(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	m.page = pageDM
	m.draft = "keep this"
	reader := trustedPair(t, m, false)
	if m.sharing.resume.store != nil || fetchWorkReadOnly(t, reader) {
		t.Fatal("read-only grant enabled storage or workspace")
	}
	phone := trustedPair(t, m, true)
	m.mu.Lock()
	dev := m.sharing.host.Devices()[1]
	m.sharing.sentPositions = map[*link.Device]positionNote{dev: {id: "request", point: link.Position{Kind: "tool", Target: "expired"}}}
	m.sharing.receivedPositions = map[*link.Device]positionNote{dev: {id: "plan", point: link.Position{Kind: "plan", Target: "expired"}}}
	m.observeContinuity()
	store := m.sharing.resume.store
	m.mu.Unlock()
	var s hostCheckpoint
	waitFor(t, func() bool { return store.Load(&s) == nil })
	if s.Drafts["dm/fake"].Text != "keep this" || len(s.Sent)+len(s.Received) > 0 {
		t.Fatal("wrong checkpoint or persisted approval")
	}
	m.mu.Lock()
	m.draft = "sk-abcdefghijklmnopqrstuv12345678"
	m.observeContinuity()
	m.mu.Unlock()
	waitFor(t, func() bool { var v hostCheckpoint; return store.Load(&v) == nil && len(v.Drafts) == 0 })
	m.mu.Lock()
	err := m.sharing.host.Revoke(dev)
	m.mu.Unlock()
	if _, e := phone.Fetch(t.Context()); err != nil || e == nil || !os.IsNotExist(store.Load(&s)) || len(m.sharing.pool.ResumeKey) != 0 {
		t.Fatal("last trusted editor removal did not clear state")
	}
}
func fetchWorkReadOnly(t *testing.T, c link.Client) bool {
	t.Helper()
	v, err := c.Fetch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return v.Work != nil
}
