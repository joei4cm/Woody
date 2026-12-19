package link

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDirectoryGates(t *testing.T) {
	var mu sync.Mutex
	var calls atomic.Int32
	ctx := t.Context()
	h, err := Listen(&mu, func() Snapshot { return Snapshot{} }, nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { mu.Lock(); h.tailnet = nil; h.Close(); mu.Unlock() }()
	h.tailnet = &nearbyServer{address: "https://100.90.80.70:47731"}
	h.Discover = func(context.Context) ([]Peer, bool) { calls.Add(1); return []Peer{{Name: "builder"}}, true }
	pair := func(full bool) Client {
		mu.Lock()
		if full {
			h.InviteFull()
		} else {
			h.Invite(false)
		}
		code := h.Code
		mu.Unlock()
		c, e := Pair(ctx, h.Address, code, "test")
		if e != nil {
			t.Fatal(e)
		}
		return c
	}
	reader, full := pair(false), pair(true)
	if _, err := full.Directory(ctx); !errors.Is(err, ErrAccess) {
		t.Fatal("directory was not opt-in")
	}
	mu.Lock()
	h.AllowDirectory(true)
	mu.Unlock()
	if _, err := reader.Directory(ctx); !errors.Is(err, ErrAccess) || calls.Load() != 0 {
		t.Fatal("reader discovery")
	}
	for range 2 {
		list, err := full.Directory(ctx)
		if err != nil || len(list) != 1 || list[0].Name != "builder" {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("directory cache missed")
	}
	started, resume := make(chan struct{}), make(chan struct{})
	mu.Lock()
	h.AllowDirectory(true)
	h.Discover = func(context.Context) ([]Peer, bool) { close(started); <-resume; return []Peer{{Name: "private"}}, true }
	mu.Unlock()
	done := make(chan error, 1)
	go func() { _, err := full.Directory(ctx); done <- err }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("search didn't start")
	}
	mu.Lock()
	_ = h.Revoke(h.Devices()[1])
	mu.Unlock()
	close(resume)
	if err := <-done; !errors.Is(err, ErrAccess) {
		t.Fatal("directory disclosed after revocation")
	}
}
