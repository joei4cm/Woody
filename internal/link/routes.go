package link

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

// Paths is sent only inside a grant or an authenticated snapshot, never
// by DNS-SD. Both direct listeners use the same project-specific TLS key.
type Paths struct {
	LAN, Tailnet, Pin string
	Directory         bool `json:",omitempty"`
}

func IsTailnet(address string) bool {
	a, err := netip.ParseAddrPort(strings.TrimPrefix(address, "https://"))
	return err == nil && DirectAddress(address) && TailIP(a.Addr())
}
func (p Paths) valid() bool {
	b, e := hex.DecodeString(p.Pin)
	return e == nil && len(b) == 32 && (!p.Directory || p.Tailnet != "") && (p.LAN != "" || p.Tailnet != "") &&
		(p.LAN == "" || DirectAddress(p.LAN) && !IsTailnet(p.LAN)) &&
		(p.Tailnet == "" || IsTailnet(p.Tailnet))
}

// Copies of a Client (including dispatch, delivery and push workers) share
// the live route. Endpoint remains the original vault and draft identity.
type routeState struct {
	mu       sync.Mutex
	paths    Paths
	active   string
	direct   *http.Client
	retryLAN time.Time
	network  uint64
	fetching sync.Mutex
}

func (c *Client) initRoutes(p *Paths) {
	if c.pin == "" && !strings.HasPrefix(c.Endpoint, "https://") {
		return
	}
	c.routes = &routeState{active: c.Endpoint, direct: c.httpClient}
	c.remember(p)
}
func (c Client) remember(p *Paths) {
	r := c.routes
	if r == nil || p == nil || !p.valid() {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if c.pin != "" && c.pin != p.Pin || r.paths.Pin != "" && r.paths.Pin != p.Pin {
		return
	}
	if r.direct == nil {
		r.direct = directHTTP(p.Pin, false)
	}
	r.paths = *p
}

func (c Client) Routes() Paths {
	if c.routes == nil {
		return Paths{}
	}
	c.routes.mu.Lock()
	defer c.routes.mu.Unlock()
	return c.routes.paths
}

func (c Client) ActiveEndpoint() string {
	if c.routes == nil {
		return c.Endpoint
	}
	c.routes.mu.Lock()
	defer c.routes.mu.Unlock()
	if c.routes.paths.Pin == "" {
		return c.Endpoint
	}
	return c.routes.active
}

func (c Client) Matches(address, pin string) bool {
	p := c.Routes()
	return address == c.Endpoint || address != "" && (address == p.LAN || address == p.Tailnet) || pin != "" && (pin == c.pin || pin == p.Pin)
}

func (c Client) clientFor(address string) *http.Client {
	if address != c.Endpoint && c.routes != nil {
		c.routes.mu.Lock()
		defer c.routes.mu.Unlock()
		return c.routes.direct
	}
	if c.httpClient != nil {
		return c.httpClient
	}
	return transport
}

// NetworkChanged invalidates only transport hints. Keep the last working
// route until a pinned, authenticated snapshot succeeds on a new one.
func (c Client) NetworkChanged() {
	r := c.routes
	if r == nil {
		return
	}
	r.mu.Lock()
	r.retryLAN = time.Time{}
	r.network++
	direct := r.direct
	r.mu.Unlock()
	if direct != nil {
		direct.CloseIdleConnections()
	}
}

func (c Client) Fetch(ctx context.Context) (Snapshot, error) {
	r := c.routes
	if r == nil {
		var s Snapshot
		err := c.call(ctx, "snapshot", nil, &s)
		return s, err
	}
	r.fetching.Lock()
	defer r.fetching.Unlock()
	r.mu.Lock()
	p, active, network := r.paths, r.active, r.network
	prefer := p.LAN != "" && active != p.LAN && time.Now().After(r.retryLAN)
	r.mu.Unlock()
	var targets []string
	if prefer {
		targets = append(targets, p.LAN)
	}
	for _, addr := range []string{active, p.LAN, p.Tailnet, c.Endpoint} {
		if addr != "" && !slices.Contains(targets, addr) {
			targets = append(targets, addr)
		}
	}
	for i, addr := range targets {
		if ctx.Err() != nil {
			return Snapshot{}, ErrNetwork
		}
		timeout := 8 * time.Second
		if i < len(targets)-1 {
			timeout = 2 * time.Second
		}
		if prefer && i == 0 {
			timeout = 900 * time.Millisecond
		}
		attempt, cancel := context.WithTimeout(ctx, timeout)
		var s Snapshot
		err := sendRequest(attempt, c.clientFor(addr), addr, "snapshot", c.token, nil, &s)
		cancel()
		if err == nil {
			if ctx.Err() != nil {
				return Snapshot{}, ErrNetwork
			}
			c.remember(s.Paths)
			r.mu.Lock()
			r.active = addr
			// Serve can remain available after the owner closes both direct
			// listeners. Retire stale routes on its authenticated response.
			if s.Paths == nil && !DirectAddress(addr) {
				r.paths, r.retryLAN = Paths{Pin: r.paths.Pin}, time.Time{}
			}
			if addr == r.paths.LAN {
				r.retryLAN = time.Time{}
			}
			r.mu.Unlock()
			return s, nil
		}
		// Authentication failures, expired grants and host responses are final.
		if !errors.Is(err, errTransport) {
			return Snapshot{}, err
		}
		if addr == p.LAN {
			r.mu.Lock()
			if network == r.network && ctx.Err() == nil {
				r.retryLAN = time.Now().Add(time.Minute)
			}
			r.mu.Unlock()
		}
	}
	return Snapshot{}, ErrNetwork
}
