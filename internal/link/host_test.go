package link

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPairAccessExpiryAndRevoke(t *testing.T) {
	var mu sync.Mutex
	var calls atomic.Int32
	h, e := Listen(&mu, func() Snapshot { return Snapshot{Project: "demo", CanConfirm: true} }, func(Command) bool { calls.Add(1); return true }, func() {})
	if e != nil {
		t.Fatal(e)
	}
	defer func() { mu.Lock(); defer mu.Unlock(); h.Close() }()
	invite := func(control bool) string { mu.Lock(); defer mu.Unlock(); h.Invite(control); return h.Code }
	code := invite(false)
	reader, e := Pair(t.Context(), h.Address, code, "phone")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Pair(t.Context(), h.Address, code, "copy"); !errors.Is(e, ErrAccess) {
		t.Fatal("reused invite")
	}
	v, e := reader.Fetch(t.Context())
	if e != nil || v.CanConfirm || v.Control || v.Project != "demo" {
		t.Fatalf("%v %+v", e, v)
	}
	cmd := Command{Action: Confirm, Version: "v1"}
	if e = reader.Send(t.Context(), cmd); !errors.Is(e, ErrAccess) || calls.Load() != 0 {
		t.Fatal("reader wrote")
	}
	editor, e := Pair(t.Context(), h.Address, invite(true), "tablet")
	if e != nil {
		t.Fatal(e)
	}
	if e = editor.Send(t.Context(), cmd); e != nil || calls.Load() != 1 {
		t.Fatal(e)
	}
	mu.Lock()
	h.Revoke(h.Devices()[1])
	h.Devices()[0].Expires = time.Now().Add(-time.Minute)
	mu.Unlock()
	if e = editor.Send(t.Context(), cmd); !errors.Is(e, ErrAccess) || calls.Load() != 1 {
		t.Fatal("revoked client wrote")
	}
	if _, e = reader.Fetch(t.Context()); !errors.Is(e, ErrAccess) {
		t.Fatal("expired device read")
	}
	code = invite(true)
	mu.Lock()
	h.Until = time.Now().Add(-time.Second)
	mu.Unlock()
	if _, e = Pair(t.Context(), h.Address, code, "late"); !errors.Is(e, ErrAccess) {
		t.Fatal("expired invitation")
	}
}

func TestRejectUnsafeEndpointsAndRedirects(t *testing.T) {
	for _, u := range []string{"http://100.100.100.100", "https://user:pass@example.com", "https://example.com?token=x", "https://example.com/api", "http://localhost:8989", "ftp://127.0.0.1"} {
		if _, e := Endpoint(u); e == nil {
			t.Fatal(u)
		}
	}
	if _, e := Endpoint("https://studio.example.ts.net/"); e != nil {
		t.Fatal(e)
	}
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); http.Redirect(w, r, "/other", 307) }))
	defer s.Close()
	_, e := Pair(t.Context(), s.URL, strings.Repeat("a", 26), "device")
	if e == nil || hits.Load() != 1 {
		t.Fatal("redirect followed")
	}
}

func TestTrustedInviteRequiresPersistence(t *testing.T) {
	var mu sync.Mutex
	h, e := Listen(&mu, func() Snapshot { return Snapshot{} }, nil, func() {})
	if e != nil {
		t.Fatal(e)
	}
	defer func() { mu.Lock(); defer mu.Unlock(); h.Close() }()
	invite := func() string { mu.Lock(); defer mu.Unlock(); h.InviteTrusted(true); return h.Code }
	if _, e = Pair(t.Context(), h.Address, invite(), "pad"); e == nil {
		t.Fatal("trusted pairing without storage")
	}
	mu.Lock()
	if len(h.Devices()) != 0 {
		t.Error("grant survived save failure")
	}
	h.SaveTrusted = func(d []TrustedDevice) error {
		if len(d) == 0 {
			return errors.New("read only disk")
		}
		return nil
	}
	mu.Unlock()
	c, e := Pair(t.Context(), h.Address, invite(), "pad")
	if e != nil {
		t.Fatal(e)
	}
	if e = c.Disconnect(t.Context()); e == nil {
		t.Fatal("reported successful durable revoke")
	}
	if _, e = c.Fetch(t.Context()); !errors.Is(e, ErrAccess) {
		t.Fatal("still authorized in memory")
	}
	mu.Lock()
	h.InviteFull()
	code := h.Code
	mu.Unlock()
	temp, e := Pair(t.Context(), h.Address, code, "temporary")
	if e != nil || len(EncodeCredentials([]Client{temp})) != 0 {
		t.Fatal("temporary grant persisted", e)
	}
}
