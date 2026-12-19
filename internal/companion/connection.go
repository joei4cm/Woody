package companion

import (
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
		fallback = h.switchedFrom + " → " + networkName(active)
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
