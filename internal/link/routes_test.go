package link

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Keep both transports local while exercising real TLS, auth headers and
// request paths. The two certificates are issued for different IPs.
func TestDualPathContinuity(t *testing.T) {
	ctx := t.Context()
	lan, tail := netip.MustParseAddr("192.168.1.20"), netip.MustParseAddr("100.82.45.67")
	_, key, _ := ed25519.GenerateKey(nil)
	a, pin, _ := nearbyCertificate(lan, key)
	b, _, _ := nearbyCertificate(tail, key)
	p := Paths{LAN: LocalAddress(lan), Tailnet: LocalAddress(tail), Pin: pin}
	c := Client{Endpoint: p.LAN, token: rand.Text(), pin: pin, Expires: permanent, httpClient: directHTTP(pin, false)}
	c.initRoutes(&p)
	worker := c
	var offline, unauthorized atomic.Bool
	var reads, writes, otherWrites atomic.Int32
	serve := func(cert tls.Certificate, local bool) string {
		s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+c.token {
				t.Error("lost authorization")
			}
			switch r.URL.Path {
			case path + "snapshot":
				if !local {
					reads.Add(1)
				}
				if unauthorized.Load() && local {
					w.WriteHeader(401)
					return
				}
				_ = json.NewEncoder(w).Encode(Snapshot{Project: "studio", State: "running", Paths: &p, Version: "job-7"})
			case path + "control":
				writes.Add(1)
				if local {
					// The command was received, but its acknowledgment was lost.
					offline.Store(true)
					panic(http.ErrAbortHandler)
				}
				otherWrites.Add(1)
				w.WriteHeader(204)
			default:
				t.Error(r.URL.Path)
			}
		}))
		s.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
		s.StartTLS()
		t.Cleanup(s.Close)
		return s.Listener.Addr().String()
	}
	al, bt := serve(a, true), serve(b, false)
	redirect := func(c Client) {
		tr := c.httpClient.Transport.(*http.Transport)
		tr.DisableKeepAlives = true
		tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			var target string
			switch "https://" + addr {
			case p.LAN:
				if offline.Load() {
					return nil, errors.New("link down")
				}
				target = al
			case p.Tailnet:
				target = bt
			default:
				return nil, errors.New("unexpected address")
			}
			return (&net.Dialer{}).DialContext(ctx, network, target)
		}
	}
	redirect(c)
	if _, err := c.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	// A device paired before route discovery learns both paths from its
	// first authenticated snapshot without changing the grant.
	legacy, _ := json.Marshal([]credential{{Endpoint: p.LAN, Token: c.token, Pin: pin}})
	clients, err := DecodeCredentials(legacy)
	if err != nil || len(clients) != 1 {
		t.Fatal("legacy credential", err)
	}
	redirect(clients[0])
	if _, err = clients[0].Fetch(ctx); err != nil || clients[0].Routes() != p {
		t.Fatal("legacy upgrade", err)
	}
	if err := worker.Send(ctx, Command{Action: Confirm}); !errors.Is(err, ErrNetwork) {
		t.Fatal("expected lost receipt", err)
	}
	s, err := c.Fetch(ctx)
	if err != nil || s.Version != "job-7" || worker.ActiveEndpoint() != p.Tailnet || writes.Load() != 1 || otherWrites.Load() != 0 {
		t.Fatal("lost state or replayed command", err)
	}
	if err = worker.Send(ctx, Command{Action: Cancel}); err != nil || otherWrites.Load() != 1 {
		t.Fatal("worker did not follow route", err)
	}
	if c.Endpoint != p.LAN {
		t.Fatal("changed draft namespace")
	}
	restored, err := DecodeCredentials(EncodeCredentials([]Client{c}))
	if err != nil || len(restored) != 1 || restored[0].Routes() != p {
		t.Fatal("lost vault routes", err)
	}
	redirect(restored[0])
	if _, err = restored[0].Fetch(ctx); err != nil || restored[0].ActiveEndpoint() != p.Tailnet {
		t.Fatal("cold start fallback failed", err)
	}
	offline.Store(false)
	if _, err = c.Fetch(ctx); err != nil || c.ActiveEndpoint() != p.Tailnet {
		t.Fatal("flapping", err)
	}
	c.routes.retryLAN = time.Time{}
	if _, err = c.Fetch(ctx); err != nil || c.ActiveEndpoint() != p.LAN {
		t.Fatal("LAN did not recover", err)
	}
	unauthorized.Store(true)
	before := reads.Load()
	if _, err = c.Fetch(ctx); !errors.Is(err, ErrAccess) || reads.Load() != before {
		t.Fatal("access rejection tried another endpoint", err)
	}
}

func TestPathValidation(t *testing.T) {
	pin := strings.Repeat("a", 64)
	p := Paths{Pin: pin, LAN: "https://192.168.2.4:47731", Tailnet: "https://100.89.76.54:47731"}
	c := Client{Endpoint: p.LAN, pin: pin, Expires: permanent, token: rand.Text()}
	c.initRoutes(nil)
	c.remember(&p)
	for _, bad := range []Paths{
		{LAN: p.LAN, Pin: strings.Repeat("b", 64)},
		{LAN: p.Tailnet, Pin: pin},
		{LAN: p.LAN, Directory: true, Pin: pin},
		{Tailnet: "https://100.100.100.100:47731", Pin: pin},
		{LAN: "http://127.0.0.1:80", Pin: pin},
		{LAN: "https://192.168.1.4:8080", Pin: pin},
		{LAN: "https://example.com", Pin: pin},
	} {
		c.remember(&bad)
		if c.Routes() != p {
			t.Fatal("unverified candidate accepted")
		}
		data, _ := json.Marshal([]credential{{Endpoint: p.LAN, Token: c.token, Pin: pin, Paths: &bad}})
		if _, err := DecodeCredentials(data); err == nil {
			t.Fatal("bad route restored")
		}
	}
	if !c.Matches(p.Tailnet, "") || !c.Matches("", pin) || c.Matches("", "") {
		t.Fatal("incorrect duplicate check")
	}
}

func TestIndependentDirectListeners(t *testing.T) {
	pin := strings.Repeat("d", 64)
	h := Host{
		nearby:  &nearbyServer{address: "https://10.0.0.1:47731", pin: pin, server: &http.Server{}},
		tailnet: &nearbyServer{address: "https://100.82.3.4:47731", pin: pin, server: &http.Server{}},
	}
	h.AllowDirectory(true)
	both := h.paths()
	h.StopDirect(true)
	lan := h.paths()
	if !both.valid() || !both.Directory || !lan.valid() || lan.Directory || lan.Tailnet != "" || lan.LAN != both.LAN {
		t.Fatal("closing Tailnet should preserve LAN alone")
	}
	h.StopNearby()
	if h.paths() != nil || h.DirectoryEnabled() {
		t.Fatal("retained connection after stop")
	}
}
