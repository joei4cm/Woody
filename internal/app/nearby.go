package app

import (
	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

func (m *Model) connectionOptions(c *ui.Context, p paint, host *link.Host) {
	d := &m.sharing
	ui.Column(c).Padding(12).Gap(9).Radius(12).Background(p.subtle).Children(func() {
		if address := host.NearbyAddress(); address != "" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				assets.Symbol(c, iconDevices).TextColor(p.brand)
				ui.Text(c, locale.T(c, "网络直连")+" · TLS").FontSize(14).FontWeight(600).Basis(0).Grow(1)
				m.actionButton(c, p, locale.T(c, "停止"), iconStop, false, false, func() { host.StopNearby(); d.adFailed = false })
			})
			p.fonts.Monospace(ui.Text(c, address)).FontSize(13).Selectable()
			if d.adFailed {
				ui.Text(c, locale.T(c, "无法广播，请扫码配对")).TextColor(p.amber).FontSize(13)
			}
			return
		}
		ui.Row(c).AlignItems(ui.Center).Wrap().Gap(8).Children(func() {
			m.actionButton(c, p, locale.T(c, "网络直连"), iconDevices, d.networks != nil, false, func() {
				d.serveHelp = false
				if d.networks != nil {
					d.networks = nil
				} else {
					d.networks = append([]link.Network{}, link.Networks()...)
				}
			})
			m.actionButton(c, p, "Tailscale Serve", iconForward, d.serveHelp, false, func() { d.serveHelp = !d.serveHelp; d.networks = nil })
		})
		if d.networks != nil {
			ui.Text(c, locale.T(c, "选择可信网络开启直连。局域网会公布本机地址，重启后关闭。")).FontSize(13).TextColor(p.ink2)
			if len(d.networks) == 0 {
				ui.Text(c, locale.T(c, "无法启动本机连接")).TextColor(p.amber).FontSize(13)
			}
			for _, n := range d.networks {
				name := "LAN"
				if link.TailIP(n.IP) {
					name = "Tailscale"
				}
				title := name + "  ·  " + n.IP.String() + "  ·  " + n.Iface.Name
				b := assets.Control(c).Label(title).Gap(10).Padding(10).Radius(8).Background(p.canvas).AlignItems(ui.Center)
				if b.Hovered() {
					b.Background(p.hover)
				}
				b.Children(func() {
					assets.Symbol(c, iconDevices).TextColor(p.brand)
					ui.Text(c, title).FontSize(13).Basis(0).Grow(1)
					assets.PressIcon(c, b, iconForward).TextColor(p.brand)
				})
				if b.Clicked() {
					ad, err := host.StartNearby(n, d.signer)
					if err != nil {
						d.problem = "无法启动本机连接"
					} else {
						d.networks = nil
						d.adFailed = !ad
						d.problem = ""
					}
				}
			}
		} else if d.serveHelp {
			ui.Text(c, locale.T(c, "1   在主机终端运行，保持终端开启")).FontSize(13).FontWeight(600)
			cmd := "tailscale serve " + host.Address
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				p.fonts.Monospace(ui.Text(c, cmd)).FontSize(13).Grow(1).Selectable()
				if glyph(c, p, iconDuplicate, locale.T(c, "复制连接命令"), locale.T(c, "复制命令"), false, false, true) {
					c.WriteClipboard(cmd)
				}
			})
			ui.Text(c, locale.T(c, "在 Bullseye 中输入终端显示的 HTTPS 地址。本机测试可使用 ")+host.Address).FontSize(12).TextColor(p.ink2)
		} else {
			ui.Text(c, locale.T(c, "仅限本机")+"  ·  "+host.Address).FontSize(13).TextColor(p.ink2).Selectable()
		}
	})
}
