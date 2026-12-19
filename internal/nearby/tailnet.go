package nearby

import (
	"context"
	"encoding/json"
	"io"
	"net/netip"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"woody/internal/link"
)

// The local daemon has already applied tailnet visibility policy. Retain
// only a short display label and online peers' overlay addresses.
type statusNode struct {
	ID, DNSName, HostName       string
	TailscaleIPs                []netip.Addr
	Online, Expired, ShareeNode bool
}

func label(name string) string {
	name, _, _ = strings.Cut(name, ".")
	if len(name) > 63 {
		return ""
	}
	for _, c := range name {
		if !(c == '-' || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return ""
		}
	}
	return name
}

type inventory struct {
	BackendState, MagicDNSSuffix string
	CurrentTailnet               struct{ MagicDNSSuffix string }
	Self                         statusNode
	Peer                         map[string]statusNode
}

func parseStatus(raw []byte) *inventory {
	var status inventory
	if json.Unmarshal(raw, &status) != nil || status.BackendState != "Running" || status.Peer == nil {
		return nil
	}
	if suffix := status.CurrentTailnet.MagicDNSSuffix; suffix != "" {
		status.MagicDNSSuffix = suffix
	}
	status.MagicDNSSuffix = strings.TrimSuffix(strings.ToLower(status.MagicDNSSuffix), ".")
	return &status
}

func candidates(raw []byte) ([]link.Peer, bool) {
	status := parseStatus(raw)
	if status == nil {
		return nil, false
	}
	return status.peers(), true
}
func (status *inventory) peers() []link.Peer {
	suffix := status.MagicDNSSuffix
	var out []link.Peer
	seen := map[netip.Addr]bool{}
	for _, p := range status.Peer {
		if !p.Online || p.Expired || p.ShareeNode {
			continue
		}
		dns := strings.TrimSuffix(strings.ToLower(p.DNSName), ".")
		if dns != "" && suffix != "" && !strings.HasSuffix(dns, "."+suffix) {
			continue
		}
		name := label(dns)
		if name == "" {
			name = label(p.HostName)
		}
		for _, ip := range p.TailscaleIPs {
			if !ip.Is4() || !link.TailIP(ip) || slices.Contains(status.Self.TailscaleIPs, ip) || seen[ip] {
				continue
			}
			seen[ip] = true
			out = append(out, link.Peer{Name: name, Address: link.LocalAddress(ip)})
			break
		}
	}
	return out
}

func localPeers(ctx context.Context) ([]link.Peer, bool) {
	return candidates(localStatus(ctx))
}
func localStatus(ctx context.Context) []byte {
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		return nil
	}
	cli, err := exec.LookPath("tailscale")
	if err != nil {
		switch runtime.GOOS {
		case "darwin":
			cli = "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
		case "windows":
			cli = `C:\Program Files\Tailscale\tailscale.exe`
		default:
			return nil
		}
	}
	if !filepath.IsAbs(cli) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli, "status", "--json")
	quiet(cmd)
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	const limit = 16 << 20
	data, err := io.ReadAll(io.LimitReader(pipe, limit+1))
	if err != nil || len(data) > limit {
		cancel()
	}
	if cmd.Wait() != nil || ctx.Err() != nil {
		return nil
	}
	return data
}

// Only check the Woody marker at the app's dedicated TLS endpoint. No
// IP-range guessing, HTTP redirects, bearer tokens or client-supplied ports.
func checkPeers(ctx context.Context, peers []link.Peer, identify func(context.Context, string) string, found func(link.Peer)) {
	jobs := make(chan link.Peer)
	var workers sync.WaitGroup
	for range min(12, len(peers)) {
		workers.Go(func() {
			for p := range jobs {
				attempt, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
				pin := identify(attempt, p.Address)
				cancel()
				if pin != "" && (p.Pin == "" || pin == p.Pin) && ctx.Err() == nil {
					p.Name, p.Pin = label(p.Name), pin
					found(p)
				}
			}
		})
	}
	seen := make(map[string]bool)
loop:
	for _, p := range peers {
		if seen[p.Address] || !link.IsTailnet(p.Address) {
			continue
		}
		seen[p.Address] = true
		select {
		case <-ctx.Done():
			break loop
		case jobs <- p:
		}
	}
	close(jobs)
	workers.Wait()
}

func Directory(ctx context.Context) ([]link.Peer, bool) {
	peers, ok := localPeers(ctx)
	if !ok {
		return nil, false
	}
	var mu sync.Mutex
	var hits []link.Peer
	checkPeers(ctx, peers, link.Identify, func(p link.Peer) {
		mu.Lock()
		hits = append(hits, p)
		mu.Unlock()
	})
	return hits, true
}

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
