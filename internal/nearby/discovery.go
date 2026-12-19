// Package nearby lists connection hints. A result cannot grant access.
package nearby

import (
	"context"
	"net"
	"net/netip"
	"regexp"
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

// Only run from an explicit foreground search. No unsolicited datagrams.
func Search(ctx context.Context, hosts []link.Client, found func(link.Peer)) bool {
	var wg sync.WaitGroup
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
		ok = directorySearch(ctx, hosts, found)
		if !ok && ctx.Err() == nil {
			peers := tunnelPeers(ctx)
			ok = len(peers) > 0
			checkPeers(ctx, peers, link.Identify, found)
		}
	}
	wg.Wait()
	return ok
}

// A single directory can cover the Tailnet. Avoid asking N paired hosts
// to each contact every peer on one tap. Fall back only on a failed lookup.
func directorySearch(ctx context.Context, hosts []link.Client, found func(link.Peer)) bool {
	for _, host := range hosts {
		if ctx.Err() != nil {
			return false
		}
		list, err := host.Directory(ctx)
		if err != nil {
			continue
		}
		var peers []link.Peer
		for _, p := range list {
			if len(p.Pin) == 64 && link.IsTailnet(p.Address) {
				peers = append(peers, p)
			}
			if len(peers) >= 256 {
				break
			}
		}
		checkPeers(ctx, peers, link.Identify, found)
		return true
	}
	return false
}

func FromCode(ctx context.Context, source link.Client, found func(link.Peer)) bool {
	return directorySearch(ctx, []link.Client{source}, found)
}

var magicName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.ts\.net)?$`)

// Only accept a single MagicDNS label, its full .ts.net form, or an
// overlay literal. Resolve once and use the filtered IP for TLS and pairing.
func byName(ctx context.Context, input string, resolve func(context.Context, string, string) ([]netip.Addr, error)) []link.Peer {
	name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(input), "."))
	if ip, err := netip.ParseAddr(name); err == nil {
		if link.TailIP(ip) {
			return []link.Peer{{Address: link.LocalAddress(ip)}}
		}
		return nil
	}
	if !magicName.MatchString(name) {
		return nil
	}
	ips, err := resolve(ctx, "ip4", name)
	if err != nil {
		return nil
	}
	var peers []link.Peer
	for _, ip := range ips {
		if link.TailIP(ip) {
			peers = append(peers, link.Peer{Address: link.LocalAddress(ip), Name: label(name)})
		}
		if len(peers) == 4 {
			break
		}
	}
	return peers
}

func FindHost(ctx context.Context, input string, found func(link.Peer)) {
	checkPeers(ctx, byName(ctx, input, net.DefaultResolver.LookupNetIP), link.Identify, found)
}
