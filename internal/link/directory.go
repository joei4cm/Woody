package link

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"time"
)

// Directory entries are hints for the pairing screen only. No invitation,
// device token, private project name or raw Tailscale status is forwarded.
type Peer struct{ Address, Name, Pin string }
type directoryState struct {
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

// No command arguments or target IPs come from the client. A host permits
// at most one bounded search at a time, and checks the grant again on return.
func (h *Host) directoryRequest(w http.ResponseWriter, r *http.Request, token string) {
	digest := sha256.Sum256([]byte(token))
	h.lock.Lock()
	if !h.directoryAllowed(digest) {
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
	if time.Now().Before(d.until) {
		list := d.cache
		h.lock.Unlock()
		_ = json.NewEncoder(w).Encode(list)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	generation, search := d.generation, h.Discover
	d.cancel = cancel
	h.lock.Unlock()
	list, ok := search(ctx)
	cancel()
	h.lock.Lock()
	if generation != d.generation {
		h.lock.Unlock()
		w.WriteHeader(403)
		return
	}
	d.cancel = nil
	if !h.directoryAllowed(digest) {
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
	h.lock.Unlock()
	_ = json.NewEncoder(w).Encode(list)
}

func (c Client) Directory(ctx context.Context) ([]Peer, error) {
	var list []Peer
	err := c.call(ctx, "directory", nil, &list)
	return list, err
}
