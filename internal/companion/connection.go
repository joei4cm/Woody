package companion

import (
	"math/rand/v2"
	"net/netip"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

func networkName(address string) string {
	if link.IsTailnet(address) {
		return "Tailscale"
	}
	if link.DirectAddress(address) {
		return "LAN"
	}
	return "HTTPS"
}

// Use the paired endpoint for recognition even when the active route changes.
func (h *host) shortHost() string {
	host := strings.TrimPrefix(h.client.Endpoint, "https://")
	if host == "" {
		host = strings.TrimPrefix(h.client.ActiveEndpoint(), "https://")
	}
	host = strings.TrimSuffix(host, ".ts.net")
	if addr, err := netip.ParseAddrPort(host); err == nil {
		host = addr.Addr().String()
	}
	r := []rune(host)
	if len(r) > 16 {
		return string(r[:8]) + "…" + string(r[len(r)-6:])
	}
	return host
}

func routeLabel(address string) string {
	if !link.DirectAddress(address) {
		return strings.TrimPrefix(address, "https://")
	}
	target, _ := netip.ParseAddrPort(strings.TrimPrefix(address, "https://"))
	return networkName(address) + "  ·  " + target.Addr().String()
}

// A route change updates the existing subtitle in place. It must not push
// the transcript around or displace an approval or an uncertain receipt.
func (h *host) connectionLine(c *ui.Context, fallback string, size float32) {
	active := h.client.ActiveEndpoint()
	color := c.Theme().TextMuted
	if remain := time.Until(h.switchedUntil); remain > 0 && h.problem == "" && !h.expired && !h.rechecking {
		if h.switchedFrom == "" {
			fallback = locale.T(c, "连接已恢复") + " · " + networkName(active)
		} else {
			fallback = h.switchedFrom + " → " + networkName(active)
		}
		color = c.Theme().Accent
		c.After(remain)
	}
	assets.Change(c, ui.Text(c, fallback).FontSize(size).TextColor(color).SingleLine().Tooltip(active), active)
}

func (h *host) connectionDetails(c *ui.Context) {
	paths := h.client.Routes()
	active := h.client.ActiveEndpoint()
	if paths.LAN == "" || paths.Tailnet == "" {
		muted(c, active)
		return
	}
	ui.Column(c).Gap(7).Padding(11).Radius(10).Background(c.Theme().SurfaceHover).Children(func() {
		ui.Text(c, locale.T(c, "自动切换")).FontSize(12).FontWeight(600).TextColor(c.Theme().TextMuted)
		for _, addr := range []string{paths.LAN, paths.Tailnet} {
			on := addr == active && h.problem == "" && !h.expired && !h.rechecking
			col := c.Theme().TextMuted
			if on {
				col = c.Theme().Accent
			}
			ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Text(c, routeLabel(addr)).FontSize(13).Basis(0).Grow(1).TextColor(col).Tooltip(addr)
				if on {
					assets.Symbol(c, ready).TextColor(col)
				}
			})
		}
		if !link.DirectAddress(active) {
			muted(c, active)
		}
	})
}

func (h *host) cancelRead() {
	if h.readCancel != nil {
		h.readCancel()
		h.readCancel = nil
	}
}

// Bounded jitter spreads retries across a multi-host workspace. OS route
// changes, user refresh and foreground activation bypass the delay.
func retryDelay(failures int) time.Duration {
	delay := time.Second << min(max(0, failures-1), 6)
	return min(delay+rand.N(delay/4), time.Minute)
}

// A Wi-Fi handoff can emit a burst of VPN, path and capability events.
func (m *Model) networkChanged() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.suspended || len(m.hosts) == 0 {
		return
	}
	if m.networkTimer != nil {
		m.networkTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(400*time.Millisecond, func() {
		m.mu.Lock()
		if m.suspended || timer != m.networkTimer {
			m.mu.Unlock()
			return
		}
		m.networkTimer = nil
		m.networkRefresh()
		m.mu.Unlock()
		m.refresh()
	})
	m.networkTimer = timer
}

func (m *Model) networkRefresh() {
	m.networkEpoch++
	for _, h := range m.hosts {
		if h.expired {
			continue
		}
		h.cancelRead()
		h.client.NetworkChanged()
		h.studio.pauseCanvas()
		h.next = time.Time{}
		h.armed = ""
		if h.pending != nil {
			h.pending = nil
			h.notice = "主机状态已更新，请重新核对"
		}
	}
}
