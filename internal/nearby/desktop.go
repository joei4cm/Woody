//go:build !ios && !android

package nearby

import (
	"context"

	"github.com/libp2p/zeroconf/v2"
	"woody/internal/link"
)

func browse(ctx context.Context, found func(string)) {
	entries := make(chan *zeroconf.ServiceEntry, 16)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = zeroconf.Browse(ctx, link.Service, "local", entries, zeroconf.SelectIPTraffic(zeroconf.IPv4))
	}()
	for {
		select {
		case e, ok := <-entries:
			if !ok {
				return
			}
			if e.Port == link.NearbyPort {
				found(e.Instance)
			}
		case <-done:
			return
		}
	}
}

func tunnelPeers(context.Context) []link.Peer { return nil }
func WatchNetwork(func())                     {}
