//go:build ios || android

package nearby

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/netip"
	"runtime"
	"time"

	"github.com/egoist/mygo"

	"woody/internal/link"
)

// Use system DNS-SD on phones. Raw multicast on iOS would require an
// additional entitlement. Ignore delayed callbacks from previous searches.
func browse(ctx context.Context, found func(string)) {
	p := mygo.Native("woodyNearby")
	id := rand.Text()
	args := map[string]string{"session": id}
	off := p.On("found", func(data []byte) {
		var e struct{ Session, Name string }
		if json.Unmarshal(data, &e) == nil && e.Session == id && ctx.Err() == nil {
			found(e.Name)
		}
	})
	defer off()
	if p.Call(ctx, "start", args, nil) == nil {
		<-ctx.Done()
	}
	stop, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = p.Call(stop, "stop", args, nil)
}

// Android may expose individual peer routes on the VPN. An aggregate
// prefix is never expanded. iOS provides no public equivalent.
func tunnelPeers(ctx context.Context) []link.Peer {
	if runtime.GOOS != "android" {
		return nil
	}
	var reply struct{ Peers []string }
	if mygo.Native("woodyNearby").Call(ctx, "routes", nil, &reply) != nil {
		return nil
	}
	var peers []link.Peer
	for _, s := range reply.Peers {
		if ip, err := netip.ParseAddr(s); err == nil && link.TailIP(ip) {
			peers = append(peers, link.Peer{Address: link.LocalAddress(ip)})
		}
	}
	return peers
}

// Register once per application. The native callback has no timer or
// discovery side effects and reports no addresses or SSIDs.
func WatchNetwork(changed func()) {
	p := mygo.Native("woodyNearby")
	p.On("network", func([]byte) { changed() })
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = p.Call(ctx, "watch", nil, nil)
	}()
}
