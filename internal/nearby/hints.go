package nearby

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"woody/internal/link"
)

const hintPrefix = "Woody/1 "
const hintInterval = 10 * time.Second

// Identity is local to the Tailscale account and node. Do not restore a
// listener just because a different tunnel has the same 100.x address.
func (s *inventory) identity(ip netip.Addr) string {
	if s == nil || !link.TailIP(ip) || !s.Self.Online || s.Self.Expired || s.Self.ID == "" || s.MagicDNSSuffix == "" || !slices.Contains(s.Self.TailscaleIPs, ip) {
		return ""
	}
	return s.MagicDNSSuffix + "/" + s.Self.ID
}
func TailIdentity(ctx context.Context, ip netip.Addr) string {
	return parseStatus(localStatus(ctx)).identity(ip)
}

// Announcements have no target in the payload. Use only peer addresses
// supplied by the local daemon, never broadcast or enumerate an IP range.
func Announce(ctx context.Context, ip netip.Addr, report func(bool)) {
	ticker := time.NewTicker(hintInterval)
	defer ticker.Stop()
	var identity string
	for ctx.Err() == nil {
		status := parseStatus(localStatus(ctx))
		if identity == "" {
			identity = status.identity(ip)
		}
		ok := identity != "" && status.identity(ip) == identity && sendHints(ctx, ip, status)
		if ctx.Err() != nil {
			return
		}
		report(ok)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func sendHints(ctx context.Context, ip netip.Addr, s *inventory) bool {
	peers := s.peers(true)
	if len(peers) == 0 {
		return true
	}
	socket, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip, 0)))
	if err != nil {
		return false
	}
	defer socket.Close()
	_ = socket.SetWriteDeadline(time.Now().Add(time.Second))
	data := []byte(hintPrefix + label(s.Self.DNSName))
	sent := false
	for _, peer := range peers {
		if ctx.Err() != nil {
			return false
		}
		addr, err := netip.ParseAddrPort(strings.TrimPrefix(peer.Address, "https://"))
		if err == nil {
			if _, err = socket.WriteToUDPAddrPort(data, addr); err == nil {
				sent = true
			}
		}
	}
	return sent
}

// A packet is only a hint. Do not accept addresses, ports, or keys from
// the datagram. The TLS marker and pairing proof are checked independently.
func parseHint(self, src netip.Addr, packet string) (link.Peer, bool) {
	name, ok := strings.CutPrefix(packet, hintPrefix)
	if !ok || !link.TailIP(src) || src == self || label(name) != name {
		return link.Peer{}, false
	}
	return link.Peer{Address: link.LocalAddress(src), Name: name}, true
}
func listenHints(ctx context.Context, ip netip.Addr, found func(link.Peer)) bool {
	if !link.TailIP(ip) {
		return false
	}
	socket, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip, link.NearbyPort)))
	if err != nil {
		return false
	}
	defer socket.Close()
	receiveHints(ctx, socket, ip, link.Identify, found)
	return true
}

type hintSocket interface {
	ReadFromUDPAddrPort([]byte) (int, netip.AddrPort, error)
	SetReadDeadline(time.Time) error
	Close() error
}

func receiveHints(ctx context.Context, socket hintSocket, ip netip.Addr, identify func(context.Context, string) string, found func(link.Peer)) {
	// Leave time for the final TLS handshake before the search deadline.
	_ = socket.SetReadDeadline(time.Now().Add(12 * time.Second))
	stop := context.AfterFunc(ctx, func() { socket.Close() })
	defer stop()
	jobs := make(chan link.Peer, 128)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			for p := range jobs {
				if ctx.Err() != nil {
					return
				}
				attempt, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
				p.Pin = identify(attempt, p.Address)
				cancel()
				if p.Pin != "" && ctx.Err() == nil {
					found(p)
				}
			}
		})
	}
	var buf [96]byte
	seen := map[netip.Addr]bool{}
	for packets := 0; packets < 1024 && len(seen) < 256 && ctx.Err() == nil; packets++ {
		n, src, err := socket.ReadFromUDPAddrPort(buf[:])
		if err != nil {
			break
		}
		if seen[src.Addr()] {
			continue
		}
		p, ok := parseHint(ip, src.Addr(), string(buf[:n]))
		if !ok {
			continue
		}
		select {
		case jobs <- p:
			seen[src.Addr()] = true
		default:
		}
	}
	close(jobs)
	wg.Wait()
}
