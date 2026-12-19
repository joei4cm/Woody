package link

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPreviewRequiresConfirmation(t *testing.T) {
	var mu sync.Mutex
	h, e := Listen(&mu, func() Snapshot { return Snapshot{Project: "private project"} }, nil, func() {})
	if e != nil {
		t.Fatal(e)
	}
	defer func() { mu.Lock(); defer mu.Unlock(); h.Close() }()
	h.SaveTrusted = func([]TrustedDevice) error { return nil }
	h.InviteTrusted(true)
	code := h.Code
	if _, e = Inspect(t.Context(), h.Address, rand.Text()); !errors.Is(e, ErrAccess) {
		t.Fatal(e)
	}
	p, e := Inspect(t.Context(), h.Address, code)
	if e != nil || !p.Full || !p.Trusted || !p.Control {
		t.Fatal("missing grant", e)
	}
	mu.Lock()
	if len(h.devices) > 0 || h.Code != code {
		t.Error("inspection spent the invitation")
	}
	h.full = false
	mu.Unlock()
	if _, e = p.Confirm(t.Context(), "test"); !errors.Is(e, ErrConflict) {
		t.Fatal("grant changed", e)
	}
	mu.Lock()
	h.Invite(false)
	newCode := h.Code
	mu.Unlock()
	if _, e = p.Confirm(t.Context(), "test"); !errors.Is(e, ErrAccess) {
		t.Fatal("stale invitation", e)
	}
	reader, e := Inspect(t.Context(), h.Address, newCode)
	if e != nil || reader.Full || reader.Control || reader.Trusted {
		t.Fatal("incorrect permissions", e)
	}
	c, e := reader.Confirm(t.Context(), "phone")
	if e != nil {
		t.Fatal(e)
	}
	if v, e := c.Fetch(t.Context()); e != nil || v.Project != "private project" || v.Control {
		t.Fatal(e)
	}
	if _, e = reader.Confirm(t.Context(), "again"); !errors.Is(e, ErrAccess) {
		t.Fatal("reused invitation", e)
	}
	mu.Lock()
	h.InviteFull()
	code = h.Code
	h.Until = time.Now().Add(-time.Second)
	mu.Unlock()
	if _, e = Inspect(t.Context(), h.Address, code); !errors.Is(e, ErrAccess) {
		t.Fatal("expired", e)
	}
}

func TestPreviewHasNoSecretsOrRedirects(t *testing.T) {
	code := rand.Text()
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.URL.RequestURI() != path+"invite" || r.Header.Get("Authorization") != "" || r.ContentLength != 0 || r.Header.Get("Woody-Challenge") == code {
			t.Error("preview disclosed credentials")
		}
		http.Redirect(w, r, "/other", 307)
	}))
	defer s.Close()
	if _, e := Inspect(t.Context(), s.URL, code); e == nil || calls.Load() != 1 {
		t.Fatal("redirect")
	}
}

func TestDirectPinAndVault(t *testing.T) {
	ip := netip.MustParseAddr("192.168.1.10")
	addr := LocalAddress(ip)
	_, k, _ := ed25519.GenerateKey(nil)
	cert, pin, e := nearbyCertificate(ip, k)
	if e != nil {
		t.Fatal(e)
	}
	_, renewed, e := nearbyCertificate(ip, k)
	if e != nil || renewed != pin {
		t.Fatal("renewal changed key")
	}
	c := Client{token: rand.Text(), pin: pin, Endpoint: addr, Expires: permanent}
	stored, e := DecodeCredentials(EncodeCredentials([]Client{c}))
	if e != nil || len(stored) != 1 || stored[0].pin != pin || stored[0].httpClient == nil {
		t.Fatal("vault lost TLS identity", e)
	}
	var seen atomic.Int32
	start := func(cert tls.Certificate) *httptest.Server {
		s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen.Add(1)
			w.WriteHeader(204)
		}))
		s.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
		s.StartTLS()
		t.Cleanup(s.Close)
		return s
	}
	ok := start(cert)
	stored[0].Endpoint = ok.URL
	if err := stored[0].Disconnect(t.Context()); err != nil {
		t.Fatal(err)
	}
	_, k, _ = ed25519.GenerateKey(nil)
	other, _, _ := nearbyCertificate(ip, k)
	stored[0].Endpoint = start(other).URL
	if err := stored[0].Disconnect(t.Context()); err == nil || seen.Load() != 1 {
		t.Fatal("sent token to a different host")
	}
}

func TestPrivateInviteTargets(t *testing.T) {
	for _, a := range []string{"https://10.23.1.2:47731", "https://100.73.1.2:47731", "https://192.168.1.22:47731"} {
		code := rand.Text()
		if got, key, ok := ParseInvitation(Invitation(a, code)); !ok || got != a || key != code {
			t.Fatal(a)
		}
	}
	for _, a := range []string{"https://1.2.3.4:47731", "https://127.0.0.1:47731", "https://100.100.100.100:47731", "https://169.254.169.254:47731", "https://localhost:47731", "https://192.168.1.2:445", "http://10.0.0.1:47731", "https://10.0.0.1:47731/path"} {
		if DirectAddress(a) || strings.TrimSpace(Invitation(a, rand.Text())) != "" {
			t.Fatal(a)
		}
	}
}
