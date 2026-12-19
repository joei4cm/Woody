package link

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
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

func TestLookupScope(t *testing.T) {
	var mu sync.Mutex
	pin := strings.Repeat("a", 64)
	endpoint := "https://100.78.1.2:47731"
	h := &Host{lock: &mu, tailnet: &nearbyServer{address: endpoint, pin: pin}, notify: func() {}, Discover: func(context.Context) ([]Peer, bool) { return []Peer{{Name: "builder"}}, true }}
	code, _ := h.NewLookup()
	c, ok := ParseLookup(code)
	if !ok || c.Endpoint != endpoint || c.pin != pin {
		t.Fatal("invalid lookup")
	}
	for _, bad := range []string{strings.Replace(code, "100.78", "192.168", 1), strings.Replace(code, "47731", "80", 1), strings.Replace(code, pin, "bad", 1), code + " extra"} {
		if _, ok := ParseLookup(bad); ok {
			t.Fatal("accepted malformed lookup")
		}
	}
	run := func(client Client, op, source, listener string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", endpoint+path+op, nil)
		r.RemoteAddr = source
		r.Header.Set("Authorization", "Bearer "+client.token)
		h.serveHTTP(w, r, listener)
		return w
	}
	src := "100.80.1.2:4333"
	get := func(c Client) *httptest.ResponseRecorder { return run(c, "directory", src, pin) }
	if run(c, "snapshot", src, pin).Code != 401 || run(c, "directory", "192.168.1.5:4444", pin).Code != 403 || run(c, "directory", src, "").Code != 403 {
		t.Fatal("lookup crossed trust boundary")
	}
	w := get(c)
	if w.Code != 200 || !strings.Contains(w.Body.String(), endpoint) || !strings.Contains(w.Body.String(), "builder") || strings.Contains(w.Body.String(), c.token) || h.LookupActive() || h.DirectoryEnabled() || len(h.Devices()) != 0 || get(c).Code != 403 {
		t.Fatal("lookup was not single-use and directory-only", w.Code)
	}
	issue := func() Client { code, _ := h.NewLookup(); c, _ := ParseLookup(code); return c }
	old := issue()
	expired := issue()
	if get(old).Code != 403 {
		t.Fatal("replaced lookup still active")
	}
	h.directory.expires = time.Now().Add(-time.Second)
	if get(expired).Code != 403 {
		t.Fatal("cached entry exposed after expiry")
	}
	h.directory.until = time.Time{}
	started := make(chan struct{})
	h.Discover = func(ctx context.Context) ([]Peer, bool) {
		close(started)
		<-ctx.Done()
		return []Peer{{Name: "private"}}, true
	}
	pending := issue()
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- get(pending) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("lookup failed to start")
	}
	mu.Lock()
	h.CancelLookup()
	mu.Unlock()
	select {
	case w := <-done:
		if w.Code != 403 || w.Body.Len() != 0 {
			t.Fatal("disclosed revoked search")
		}
	case <-time.After(time.Second):
		t.Fatal("revocation did not cancel lookup")
	}
}
