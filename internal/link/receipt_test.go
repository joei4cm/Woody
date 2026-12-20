package link

import (
	"crypto/rand"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestDeviceReceipts(t *testing.T) {
	var mu sync.Mutex
	var applied atomic.Int32
	var saved []TrustedDevice
	start := func() *Host {
		h, e := Listen(&mu, func() Snapshot { return Snapshot{} }, func(Command) bool { applied.Add(1); return true }, func() {})
		if e != nil {
			t.Fatal(e)
		}
		h.SaveTrusted = func(records []TrustedDevice) error { saved = records; return nil }
		h.GitHub = func(*Device, GitHubRequest) (GitHubView, error) { applied.Add(1); return GitHubView{}, nil }
		h.RestoreTrusted(saved)
		return h
	}
	h := start()
	ctx := t.Context()
	h.InviteTrusted(true)
	c, e := Pair(ctx, h.Address, h.Code, "one")
	if e != nil {
		t.Fatal(e)
	}
	h.InviteTrusted(true)
	second, e := Pair(ctx, h.Address, h.Code, "two")
	if e != nil {
		t.Fatal(e)
	}
	t1 := &WriteTicket{1, rand.Text()}
	cmd := Command{Ticket: t1, Action: Confirm, Version: "v1"}
	if e := c.Send(ctx, cmd); e != nil {
		t.Fatal(e)
	}
	if e := c.Send(ctx, cmd); !errors.Is(e, ErrConflict) {
		t.Fatal("replayed", e)
	}
	v, e := second.Fetch(ctx)
	if e != nil || v.Receipt == nil || v.Receipt.Sequence != 0 {
		t.Fatal("cross device result")
	}
	mu.Lock()
	h.Close()
	mu.Unlock()
	h = start()
	defer func() { mu.Lock(); h.Close(); mu.Unlock() }()
	c.Endpoint = h.Address
	v, e = c.Fetch(ctx)
	if e != nil || v.Receipt == nil || v.Receipt.WriteTicket != *t1 || v.Receipt.State != Admitted {
		t.Fatalf("missing receipt after restart %v %+v", e, v.Receipt)
	}
	if e := c.Send(ctx, cmd); !errors.Is(e, ErrConflict) {
		t.Fatal("replayed on restart")
	}
	t2 := &WriteTicket{2, rand.Text()}
	if e := c.Send(ctx, Command{Action: CheckReceipt, Ticket: t2}); e != nil {
		t.Fatal(e)
	}
	v, e = c.Fetch(ctx)
	if e != nil || v.Receipt.State != NotAccepted {
		t.Fatal("missing fence")
	}
	if _, e := c.GitHub(ctx, GitHubRequest{Action: "confirm", Ticket: t2}); !errors.Is(e, ErrConflict) {
		t.Fatal("delayed request admitted")
	}
	gh := GitHubRequest{Action: "confirm", Ticket: &WriteTicket{3, rand.Text()}}
	if _, e := c.GitHub(ctx, gh); e != nil {
		t.Fatal(e)
	}
	if _, e := c.GitHub(ctx, gh); !errors.Is(e, ErrConflict) {
		t.Fatal("github replay")
	}
	if applied.Load() != 2 {
		t.Fatalf("applied %d", applied.Load())
	}
	mu.Lock()
	h.SaveTrusted = func([]TrustedDevice) error { return ErrAccess }
	mu.Unlock()
	cmd.Ticket = &WriteTicket{4, rand.Text()}
	if c.Send(ctx, cmd) == nil || applied.Load() != 2 {
		t.Fatal("ran without durable reservation")
	}
}
