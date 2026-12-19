package link

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// Directory entries are hints for the pairing screen only. No invitation,
// device token, private project name or raw Tailscale status is forwarded.
type Peer struct{ Address, Name, Pin string }
type directoryState struct {
	searchingCode bool
	lookup        [32]byte
	expires       time.Time

	enabled    bool
	generation uint64
	cancel     context.CancelFunc
	until      time.Time
	cache      []Peer
}

func (h *Host) AllowDirectory(enable bool) {
	d := &h.directory
	if d.cancel != nil {
		d.cancel()
	}
	*d = directoryState{generation: d.generation + 1, enabled: enable && h.tailnet != nil}
}

func (h *Host) DirectoryEnabled() bool { return h.directory.enabled }

func (h *Host) directoryAllowed(digest [32]byte) bool {
	if h.closed || h.tailnet == nil || !h.directory.enabled || h.Discover == nil {
		return false
	}
	for _, d := range h.devices {
		if d.digest == digest && d.CanReceiveDraft() {
			return true
		}
	}
	return false
}

// NewLookup creates a short-lived, single-use directory capability. It is
// never a device grant and cannot be used to access a project or mint a grant.
func (h *Host) NewLookup() (string, time.Time) {
	if h.closed || h.tailnet == nil || h.Discover == nil {
		return "", time.Time{}
	}
	h.CancelLookup()
	token := rand.Text()
	d := &h.directory
	d.lookup = sha256.Sum256([]byte(token))
	d.expires = time.Now().Add(2 * time.Minute)
	return "Bullseye-Find/1 " + strings.TrimPrefix(h.tailnet.address, "https://") + " " + h.tailnet.pin + " " + token, d.expires
}
func (h *Host) LookupActive() bool { return time.Now().Before(h.directory.expires) }
func (h *Host) CancelLookup() {
	d := &h.directory
	if d.searchingCode && d.cancel != nil {
		d.cancel()
	}
	d.lookup = [32]byte{}
	d.expires = time.Time{}
}

// ParseLookup confines the capability to a single pinned Tailscale endpoint.
func ParseLookup(text string) (Client, bool) {
	if len(text) > 200 {
		return Client{}, false
	}
	parts := strings.Split(strings.TrimSpace(text), " ")
	if len(parts) != 4 || parts[0] != "Bullseye-Find/1" || len(parts[3]) != 26 || !inviteCode.MatchString(parts[3]) {
		return Client{}, false
	}
	p := Paths{Tailnet: "https://" + parts[1], Pin: parts[2]}
	if !p.valid() {
		return Client{}, false
	}
	return Client{Endpoint: p.Tailnet, token: parts[3], pin: p.Pin, httpClient: directHTTP(p.Pin, false)}, true
}

func (h *Host) lookupAllowed(r *http.Request, digest [32]byte, pin string) bool {
	if h.closed || h.tailnet == nil || h.Discover == nil || pin == "" || pin != h.tailnet.pin || r.TLS == nil || !h.LookupActive() || h.directory.lookup != digest {
		return false
	}
	addr, err := netip.ParseAddrPort(r.RemoteAddr)
	return err == nil && TailIP(addr.Addr())
}

// No command arguments or target IPs come from the client. A host permits
// at most one bounded search at a time, and checks the grant again on return.
func (h *Host) directoryRequest(w http.ResponseWriter, r *http.Request, token, pin string) {
	digest := sha256.Sum256([]byte(token))
	h.lock.Lock()
	lookup := h.lookupAllowed(r, digest, pin)
	if !lookup && !h.directoryAllowed(digest) {
		h.lock.Unlock()
		w.WriteHeader(403)
		return
	}
	d := &h.directory
	if d.cancel != nil {
		h.lock.Unlock()
		w.WriteHeader(429)
		return
	}
	respond := func(list []Peer) {
		if lookup {
			// Include the issuing host, which is not in its own peer list.
			list = append([]Peer{{Address: h.tailnet.address, Pin: h.tailnet.pin}}, list...)
			h.CancelLookup()
		}
		h.lock.Unlock()
		_ = json.NewEncoder(w).Encode(list)
		if lookup {
			h.notify()
		}
	}
	if time.Now().Before(d.until) {
		respond(d.cache)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	generation, search := d.generation, h.Discover
	d.cancel, d.searchingCode = cancel, lookup
	h.lock.Unlock()
	list, ok := search(ctx)
	cancel()
	h.lock.Lock()
	if generation != d.generation {
		h.lock.Unlock()
		w.WriteHeader(403)
		return
	}
	d.cancel, d.searchingCode = nil, false
	if lookup && !h.lookupAllowed(r, digest, pin) || !lookup && !h.directoryAllowed(digest) {
		h.lock.Unlock()
		w.WriteHeader(403)
		return
	}
	if !ok {
		h.lock.Unlock()
		w.WriteHeader(503)
		return
	}
	d.cache, d.until = list, time.Now().Add(10*time.Second)
	respond(list)
}

func (c Client) Directory(ctx context.Context) ([]Peer, error) {
	var list []Peer
	err := c.call(ctx, "directory", nil, &list)
	return list, err
}
