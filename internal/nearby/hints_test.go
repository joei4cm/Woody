package nearby

import (
	"context"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"woody/internal/link"
)

func TestMobileInventory(t *testing.T) {
	s := parseStatus([]byte(`{"BackendState":"Running","CurrentTailnet":{"MagicDNSSuffix":"test.ts.net."},
 "Self":{"Online":true,"ID":"n1","TailscaleIPs":["100.74.1.7"]},
 "Peer":{
 "a":{"OS":"iOS","DNSName":"a.test.ts.net.","Online":true,"TailscaleIPs":["100.74.1.1"]},
 "b":{"OS":"android","DNSName":"b.test.ts.net.","Online":true,"TailscaleIPs":["100.74.1.2"]},
 "c":{"OS":"Windows","DNSName":"c.test.ts.net.","Online":true,"TailscaleIPs":["100.74.1.3"]},
 "d":{"OS":"iOS","DNSName":"d.other.ts.net.","Online":true,"TailscaleIPs":["100.74.1.4"]},
 "e":{"OS":"android","DNSName":"e.test.ts.net.","ShareeNode":true,"Online":true,"TailscaleIPs":["100.74.1.5"]},
 "f":{"OS":"android","DNSName":"f.test.ts.net.","Online":false,"TailscaleIPs":["100.74.1.6"]}
 }}`))
	ip := netip.MustParseAddr("100.74.1.7")
	if s.identity(ip) != "test.ts.net/n1" || s.identity(netip.MustParseAddr("100.74.1.9")) != "" {
		t.Fatal("node identity")
	}
	peers := s.peers(true)
	if len(peers) != 2 || peers[0].Name == peers[1].Name {
		t.Fatal(peers)
	}
	for _, p := range peers {
		if p.Name != "a" && p.Name != "b" {
			t.Fatal("wrong recipient", p)
		}
	}
	s.Self.Online = false
	if s.identity(ip) != "" {
		t.Fatal("offline node")
	}
	s.MagicDNSSuffix = ""
	if len(s.peers(true)) != 0 {
		t.Fatal("announced to unknown network")
	}
}
func TestRejectUntrustedHints(t *testing.T) {
	self := netip.MustParseAddr("100.83.1.2")
	for _, ip := range []string{"192.168.1.3", "100.100.100.100", "8.8.8.8", "100.83.1.2", "::1"} {
		if _, ok := parseHint(self, netip.MustParseAddr(ip), hintPrefix+"desktop"); ok {
			t.Fatal(ip)
		}
	}
	for _, data := range []string{"Woody/2 jan", "Woody/1 100.65.0.7:80", "Woody/1 a.b", "Woody/1 \n", "Woody/1 a/b"} {
		if _, ok := parseHint(self, netip.MustParseAddr("100.90.2.3"), data); ok {
			t.Fatal(data)
		}
	}
}

// Keep the datagrams on loopback. Substitute only the source IP as
// delivered by the tunnel, never the destination or payload.
type testTunnel struct{ *net.UDPConn }

func (t testTunnel) ReadFromUDPAddrPort(b []byte) (int, netip.AddrPort, error) {
	n, from, e := t.UDPConn.ReadFromUDPAddrPort(b)
	return n, netip.AddrPortFrom(netip.MustParseAddr("100.77.2.9"), from.Port()), e
}
func TestFirstDiscovery(t *testing.T) {
	socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	sender, err := net.DialUDP("udp4", nil, socket.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var count atomic.Int32
	hits := make(chan link.Peer, 3)
	done := make(chan struct{})
	go func() {
		defer close(done)
		receiveHints(ctx, testTunnel{socket}, netip.MustParseAddr("100.85.1.2"), func(_ context.Context, addr string) string {
			count.Add(1)
			if addr != "https://100.77.2.9:47731" {
				return ""
			}
			return "verified"
		}, func(p link.Peer) { hits <- p })
	}()
	for _, msg := range []string{"other", "Woody/1 studio-mac", "Woody/1 duplicate"} {
		if _, err = sender.Write([]byte(msg)); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case p := <-hits:
		if p.Pin != "verified" || p.Name != "studio-mac" {
			t.Fatal(p)
		}
	case <-time.After(time.Second):
		t.Fatal("no result without pairing")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("socket did not close on cancel")
	}
	if count.Load() != 1 {
		t.Fatal("duplicate marker request")
	}
}
func TestNetworkIdentity(t *testing.T) {
	routes := "en0 00000000 0101A8C0 0003 0 0 5 00000000"
	arp := "192.168.1.1 0x1 0x2 12:34:56:78:90:ab * en0"
	gateway := linuxGateway("en0", routes, arp)
	if gateway != "12:34:56:78:90:ab" || linuxGateway("en1", routes, arp) != "" {
		t.Fatal(gateway)
	}
	n := link.Network{IP: netip.MustParseAddr("192.168.1.2"), Iface: net.Interface{Name: "en0", HardwareAddr: net.HardwareAddr{2, 3, 4, 5, 6, 7}}}
	id := lanID(n, gateway)
	if len(id) != 64 || lanID(n, "") != "" || lanID(n, "00:00:00:00:00:00") != "" || lanID(n, "12-34-56-78-90-ff") == id {
		t.Fatal("gateway mismatch")
	}
	n.Iface.Name = "en1"
	if lanID(n, gateway) == id {
		t.Fatal("wrong interface")
	}
}
