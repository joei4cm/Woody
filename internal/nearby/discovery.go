// Package nearby lists connection hints. A result cannot grant access.
package nearby

import (
	"context"
	"net/netip"
	"strings"
	"sync"
	"time"

	"woody/internal/link"
)

// The DNS-SD instance label encodes the IPv4 address so even clients
// without TXT or SRV resolution can display the exact destination. Never
// accept a URL, hostname, user-supplied port or tailnet route from mDNS.
func serviceAddress(name string) string {
	raw, ok := strings.CutPrefix(name, "Woody-")
	ip, err := netip.ParseAddr(strings.ReplaceAll(raw, "-", "."))
	if !ok || err != nil || !ip.IsPrivate() {
		return ""
	}
	return link.LocalAddress(ip)
}

// Listen alongside LAN discovery. Neither mobile announcements nor the
// optional paired directory can grant access or proxy a connection.
func Search(ctx context.Context, hosts []link.Client, found func(link.Peer)) bool {
	var wg sync.WaitGroup
	var listening bool
	wg.Go(func() { listening = listenMobile(ctx, found) })
	wg.Go(func() {
		lan, stop := context.WithTimeout(ctx, 5*time.Second)
		defer stop()
		// Resolve only explicit Woody advertisements and verify the service
		// before presenting it. Keep network work off the OS callback thread.
		queue := make(chan string, 64)
		var checks sync.WaitGroup
		for range 4 {
			checks.Go(func() {
				for {
					select {
					case <-lan.Done():
						return
					case addr := <-queue:
						attempt, cancel := context.WithTimeout(lan, 1500*time.Millisecond)
						pin := link.Identify(attempt, addr)
						cancel()
						if pin != "" && lan.Err() == nil {
							found(link.Peer{Address: addr, Pin: pin})
						}
					}
				}
			})
		}
		var seen sync.Map
		browse(lan, func(name string) {
			addr := serviceAddress(name)
			if addr == "" || lan.Err() != nil {
				return
			}
			if _, dup := seen.LoadOrStore(addr, true); dup {
				return
			}
			select {
			case queue <- addr:
			default:
			}
		})
		stop()
		checks.Wait()
	})
	peers, ok := localPeers(ctx)
	if ok {
		checkPeers(ctx, peers, link.Identify, found)
	} else {
		responses := make(chan []link.Peer, len(hosts))
		for _, host := range hosts {
			wg.Go(func() {
				hits, err := host.Directory(ctx)
				if err == nil {
					responses <- append([]link.Peer{}, hits...)
				} else {
					responses <- nil
				}
			})
		}
		seen := map[string]bool{}
		for range hosts {
			hits := <-responses
			if hits == nil {
				continue
			}
			ok = true
			var unique []link.Peer
			for _, p := range hits {
				if len(p.Pin) != 64 || !link.IsTailnet(p.Address) || seen[p.Address] {
					continue
				}
				seen[p.Address] = true
				unique = append(unique, p)
			}
			checkPeers(ctx, unique, link.Identify, found)
		}
	}
	wg.Wait()
	return ok || listening
}
