// Package nearby lists connection hints. A result cannot grant access.
package nearby

import (
	"context"
	"net"
	"net/netip"
	"strings"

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

func Search(ctx context.Context, found func(string)) {
	go func() {
		ips, _ := net.DefaultResolver.LookupNetIP(ctx, "ip4", "woody")
		for _, ip := range ips {
			if link.TailIP(ip) && link.IsNearby(ctx, ip) {
				found(link.LocalAddress(ip))
				return
			}
		}
	}()
	browse(ctx, func(name string) {
		if addr := serviceAddress(name); addr != "" {
			found(addr)
		}
	})
	<-ctx.Done()
}
