package nearby

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"

	"woody/internal/link"
)

func TestServiceAddress(t *testing.T) {
	if serviceAddress("Woody-192-168-1-20") != "https://192.168.1.20:47731" {
		t.Fatal("valid service missing")
	}
	for _, s := range []string{"Woody-127-0-0-1", "Woody-100-64-0-2", "Woody-192-168-1-20:22", "Woody-8-8-8-8", "Other-10-0-0-1", "Woody-example-org", "Woody-169-254-169-254"} {
		if serviceAddress(s) != "" {
			t.Fatal(s)
		}
	}
}

func TestMagicDNSLookup(t *testing.T) {
	calls := 0
	lookup := func(_ context.Context, network, name string) ([]netip.Addr, error) {
		calls++
		if network != "ip4" || name != "build-pc" && name != "build-pc.home.ts.net" {
			t.Fatalf("unexpected DNS name %s", name)
		}
		return []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("192.168.1.2"), netip.MustParseAddr("100.78.2.1")}, nil
	}
	for _, v := range []string{"build-pc", "Build-PC.Home.ts.net.", "100.78.2.1"} {
		peers := byName(t.Context(), v, lookup)
		if len(peers) != 1 || peers[0].Address != "https://100.78.2.1:47731" {
			t.Fatal(peers)
		}
	}
	for _, v := range []string{"100.78.2.1:8080", "127.0.0.1", "192.168.1.1", "8.8.8.8", "example.org", "https://build-pc", "-host", "100.64.0.0/10"} {
		if len(byName(t.Context(), v, lookup)) != 0 {
			t.Fatal(v)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}

func TestOneDirectoryPerSearch(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte("[]"))
	}))
	defer s.Close()
	clients := []link.Client{{Endpoint: s.URL}, {Endpoint: s.URL}, {Endpoint: s.URL}}
	if !directorySearch(t.Context(), clients, nil) || calls.Load() != 2 {
		t.Fatal("should stop after first available directory")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if directorySearch(ctx, clients, nil) || calls.Load() != 2 {
		t.Fatal("query after stop")
	}
}
