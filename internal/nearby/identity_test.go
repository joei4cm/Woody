package nearby

import (
	"net"
	"net/netip"
	"testing"

	"woody/internal/link"
)

func TestTailNetworkIdentity(t *testing.T) {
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
	if peers := s.peers(); len(peers) != 3 {
		t.Fatal(peers)
	}
	s.Self.Online = false
	if s.identity(ip) != "" {
		t.Fatal("offline node")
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
