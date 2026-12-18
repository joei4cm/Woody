package link

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

func TestPushGrantScopeRotationAndRevoke(t *testing.T) {
	var mu sync.Mutex
	var records []TrustedDevice
	h, e := Listen(&mu, func() Snapshot { return Snapshot{} }, nil, func() {})
	if e != nil {
		t.Fatal(e)
	}
	defer func() { mu.Lock(); defer mu.Unlock(); h.Close() }()
	h.Push.FCM = true
	h.SaveTrusted = func(v []TrustedDevice) error { records = v; return nil }
	h.WorkView = func(Snapshot) *Workbench { return &Workbench{} }
	pair := func(trusted, full bool) Client {
		mu.Lock()
		if trusted {
			h.InviteTrusted(full)
		} else {
			h.InviteFull()
		}
		code := h.Code
		mu.Unlock()
		c, e := Pair(t.Context(), h.Address, code, "phone")
		if e != nil {
			t.Fatal(e)
		}
		return c
	}
	full, reader, temp := pair(true, true), pair(true, false), pair(false, true)
	want := Subscription{"fcm", strings.Repeat("a", 100), "en"}
	for _, c := range []Client{reader, temp} {
		if c.SetPush(t.Context(), want) == nil {
			t.Fatal("unauthorized push registration")
		}
	}
	for _, s := range []Subscription{{"fcm", "/topics/all", "en"}, {"apns", strings.Repeat("f", 64), "en"}, {"fcm", want.Token, "e/n"}} {
		if full.SetPush(t.Context(), s) == nil {
			t.Fatal("invalid registration accepted")
		}
	}
	if e := full.SetPush(t.Context(), want); e != nil {
		t.Fatal(e)
	}
	v, e := full.Fetch(t.Context())
	b, _ := json.Marshal(v)
	if e != nil || v.Work.Push.Platform != "fcm" || strings.Contains(string(b), want.Token) {
		t.Fatal("registration leaked")
	}
	mu.Lock()
	delivery := h.Deliveries()[0]
	if len(records) != 2 || records[0].Push != want || delivery.Route != full.PushRoute() {
		t.Error("lost route")
	}
	mu.Unlock()
	if err := full.SetPush(t.Context(), want); err != nil || delivery.Context.Err() != nil {
		t.Fatal("refresh cancelled a concurrent notification", err)
	}
	want.Token = strings.Repeat("b", 100)
	if e := full.SetPush(t.Context(), want); e != nil || delivery.Context.Err() == nil {
		t.Fatal("rotation did not cancel old push", e)
	}
	mu.Lock()
	h.PushResult(delivery, true, true)
	fresh := h.Deliveries()[0]
	if fresh.Token != want.Token {
		t.Error("stale result overwrote token")
	}
	mu.Unlock()
	if full.SetPush(t.Context(), Subscription{}) != nil || fresh.Context.Err() == nil {
		t.Fatal("unsubscribe failed")
	}
	if full.SetPush(t.Context(), want) != nil || full.Disconnect(t.Context()) != nil {
		t.Fatal("revoke")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(records) != 1 || len(h.Deliveries()) != 0 {
		t.Fatal("revoked grant survived")
	}
}
