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
	DNSName, HostName           string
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

func candidates(raw []byte) ([]link.Peer, bool) {
	var status struct {
		BackendState, MagicDNSSuffix string
		Self                         statusNode
		Peer                         map[string]statusNode
	}
	if json.Unmarshal(raw, &status) != nil || status.BackendState != "Running" || status.Peer == nil {
		return nil, false
	}
	suffix := strings.TrimSuffix(strings.ToLower(status.MagicDNSSuffix), ".")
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
	return out, true
}

func localPeers(ctx context.Context) ([]link.Peer, bool) {
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		return nil, false
	}
	cli, err := exec.LookPath("tailscale")
	if err != nil {
		switch runtime.GOOS {
		case "darwin":
			cli = "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
		case "windows":
			cli = `C:\Program Files\Tailscale\tailscale.exe`
		default:
			return nil, false
		}
	}
	if !filepath.IsAbs(cli) {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli, "status", "--json")
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, false
	}
	const limit = 16 << 20
	data, err := io.ReadAll(io.LimitReader(pipe, limit+1))
	if err != nil || len(data) > limit {
		cancel()
	}
	if cmd.Wait() != nil || ctx.Err() != nil {
		return nil, false
	}
	return candidates(data)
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
