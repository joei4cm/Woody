package nearby

import (
	"context"
	"sync"
	"testing"
	"woody/internal/link"
)

func TestTailnetInventory(t *testing.T) {
	raw := []byte(`{"BackendState":"Running","MagicDNSSuffix":"team.ts.net","Self":{"TailscaleIPs":["100.90.1.1"]},"Peer":{
 "a":{"Online":true,"DNSName":"design-mac.team.ts.net.","TailscaleIPs":["fd7a:115c:a1e0::1","100.90.1.2"]},
 "b":{"Online":true,"HostName":"studio","TailscaleIPs":["100.90.1.3"]},
 "c":{"Online":false,"TailscaleIPs":["100.90.1.4"]},
 "d":{"Online":true,"TailscaleIPs":["100.90.1.1"]},
 "e":{"Online":true,"TailscaleIPs":["100.90.1.2"],"HostName":"design-mac"},
 "f":{"Online":true,"TailscaleIPs":["192.168.0.2","100.100.100.100","1.2.3.4"]},
 "g":{"Online":true,"Expired":true,"TailscaleIPs":["100.90.1.5"]},
 "h":{"Online":true,"DNSName":"foreign.other.ts.net.","TailscaleIPs":["100.90.1.6"]}
 }}`)
	peers, ok := candidates(raw)
	if !ok || len(peers) != 2 {
		t.Fatal(peers)
	}
	peers = append(peers, peers[0], link.Peer{Address: "https://home.example.org"})
	var mu sync.Mutex
	var hits []link.Peer
	calls := 0
	checkPeers(t.Context(), peers, func(ctx context.Context, addr string) string {
		mu.Lock()
		calls++
		mu.Unlock()
		if addr == "https://100.90.1.2:47731" {
			return "known"
		}
		return ""
	}, func(p link.Peer) { mu.Lock(); hits = append(hits, p); mu.Unlock() })
	if calls != 2 || len(hits) != 1 || hits[0].Name != "design-mac" {
		t.Fatal("non-Woody or duplicate", hits)
	}
	if _, ok = candidates([]byte(`{"BackendState":"Stopped","Peer":{}}`)); ok {
		t.Fatal("inactive daemon")
	}
}
