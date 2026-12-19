package companion

import (
	"context"
	"crypto/rand"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"woody/internal/link"
)

func TestJoinFromNearby(t *testing.T) {
	m := New()
	done := make(chan struct{})
	m.join.search = func(ctx context.Context, _ []link.Client, report func(link.Peer)) bool {
		found := func(addr string) { report(link.Peer{Address: addr}) }
		found("http://example.org")
		found("https://192.168.0.8:47731")
		found("https://192.168.0.8:47731")
		close(done)
		<-ctx.Done()
		found("https://192.168.0.9:47731")
		return true
	}
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	if err := tt.Click("附近的主机"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("discovery did not start")
	}
	tt.Frame()
	if err := tt.Click("Woody  ·  192.168.0.8"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.join.manual || m.endpoint != "https://192.168.0.8:47731" || m.code != "" || m.waiting || m.join.stopSearch != nil || len(m.join.results) != 1 {
		t.Fatal("discovery must only fill a host")
	}
}

func TestScanReviewAndSuspend(t *testing.T) {
	m := New()
	m.join.window = &mygo.Window{}
	m.join.scanning = true
	m.scanResult(0, "https://invalid.example/")
	if !m.join.scanning || m.problem == "" || m.endpoint != "" {
		t.Fatal("foreign QR")
	}
	m.Suspend()
	m.Wake()
	m.scanResult(0, link.Invitation("https://test.one.ts.net", rand.Text()))
	if m.join.stopCheck != nil || m.endpoint != "" {
		t.Fatal("late scan")
	}
	var mu sync.Mutex
	server, err := link.Listen(&mu, func() link.Snapshot { return link.Snapshot{} }, nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { mu.Lock(); defer mu.Unlock(); server.Close() }()
	server.InviteFull()
	code := server.Code
	m.endpoint, m.code = server.Address, code
	m.pair()
	waitPreview(t, m)
	tt := ui.NewTester(m.View, 320, 700)
	tt.Frame()
	if !tt.HasText(server.Address) || !tt.HasText("完整工作台  ·  48 h") || tt.HasText(code) || len(m.hosts) > 0 {
		t.Fatal("review guard")
	}
	m.Suspend()
	m.Wake()
	m.confirmPair()
	if m.waiting || m.join.preview != nil || m.code != "" {
		t.Fatal("suspended grant survived")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(server.Devices()) != 0 || server.Code != code {
		t.Fatal("preview paired a device")
	}
}

func TestNamedTailnetHosts(t *testing.T) {
	m := New()
	done := make(chan struct{})
	m.join.search = func(ctx context.Context, _ []link.Client, found func(link.Peer)) bool {
		found(link.Peer{Address: "https://100.82.0.1:47731", Name: "studio", Pin: "one"})
		found(link.Peer{Address: "https://192.168.1.2:47731", Pin: "one"})
		found(link.Peer{Address: "https://192.168.1.3:47731", Pin: "two"})
		found(link.Peer{Address: "https://100.82.0.2:47731", Name: "studio", Pin: "two"})
		close(done)
		return true
	}
	m.discover()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("missing hosts")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	hits := m.join.results
	if len(hits) != 2 || hits[0].Name != "studio" || hits[1].Name != "studio" || hits[0].Address != "https://192.168.1.2:47731" || hits[1].Address != "https://192.168.1.3:47731" {
		t.Fatalf("lost host identity: %+v", hits)
	}
}
