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
		lan, tail := host.DirectEndpoint(false), host.DirectEndpoint(true)
		dual := lan != "" && tail != ""
		if dual {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				assets.Symbol(c, iconDevices).TextColor(p.brand)
				ui.Text(c, "LAN ↔ Tailscale").FontSize(14).FontWeight(600).Grow(1)
				pill(c, locale.T(c, "自动切换"), p.brand, p.active, p.active)
			})
		}
		saved := m.savedRoutes()
		for i, name := range []string{"LAN", "Tailscale"} {
			address := host.DirectEndpoint(i == 1)
			waiting := address == ""
			if waiting {
				if !saved[i].valid(i) {
					continue
				}
				address = saved[i].IP.String()
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				color := p.brand
				if waiting || d.unsaved[i] {
					color = p.amber
				}
				ui.Box(c).Size(7, 7).Radius(4).Background(color)
				ui.Text(c, name).FontSize(13).FontWeight(600)
				ui.Column(c).Basis(0).Grow(1).Gap(2).Children(func() {
					p.fonts.Monospace(ui.Text(c, address)).FontSize(12).Selectable()
					if waiting {
						ui.Text(c, locale.T(c, "等待原网络，恢复前保持关闭")).FontSize(12).TextColor(color)
					} else if d.unsaved[i] {
						ui.Text(c, locale.T(c, "无法核验网络，仅本次有效")).FontSize(12).TextColor(color)
					} else if d.jobs[i] != nil {
						assets.Activity(c, p.brand)
					}
				})
				if d.unsaved[i] && glyph(c, p, iconScan, locale.T(c, "请重试")+" "+name, locale.T(c, "请重试"), false, false, true) {
					m.rememberRoute(i)
				}
				if glyph(c, p, iconStop, locale.T(c, "停止")+" "+name, locale.T(c, "停止"), false, false, true) {
					m.stopDirect(i)
				}
			})
		}
		if d.adFailed {
			ui.Text(c, locale.T(c, "无法广播，请扫码配对")).TextColor(p.amber).FontSize(13)
		}
		hasLAN, hasTail := lan != "" || saved[0].valid(0), tail != "" || saved[1].valid(1)
		if hasLAN || hasTail {
			m.directPreferences(c, p, hasTail)
		}
		if hasLAN && hasTail {
			return
		}
		ui.Row(c).AlignItems(ui.Center).Wrap().Gap(8).Children(func() {
			label := locale.T(c, "网络直连")
			if hasLAN {
				label = "＋ Tailscale"
			} else if hasTail {
				label = "＋ LAN"
			}
			m.actionButton(c, p, label, iconDevices, d.networks != nil, false, func() {
				d.serveHelp = false
				if d.networks != nil {
					d.networks = nil
				} else {
					d.networks = []link.Network{}
					for _, n := range link.Networks() {
						if link.TailIP(n.IP) && !hasTail || !link.TailIP(n.IP) && !hasLAN {
							d.networks = append(d.networks, n)
						}
					}
				}
			})
			m.actionButton(c, p, "Tailscale Serve", iconForward, d.serveHelp, false, func() { d.serveHelp = !d.serveHelp; d.networks = nil })
		})
		if d.networks != nil {
			ui.Text(c, locale.T(c, "仅选择可信网络。局域网会公布本机地址。")).FontSize(13).TextColor(p.ink2)
			if len(d.networks) == 0 {
				ui.Text(c, locale.T(c, "无法启动本机连接")).TextColor(p.amber).FontSize(13)
			}
			offersTail := false
			for _, n := range d.networks {
				if link.TailIP(n.IP) {
					offersTail = true
					break
				}
			}
			if !hasLAN && !hasTail {
				m.directPreferences(c, p, offersTail)
			} else if offersTail {
				m.tailPreferences(c, p)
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
				if b.Clicked() && !m.startDirect(n, false) {
					d.problem = "无法启动本机连接"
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
		} else if !hasLAN && !hasTail {
			ui.Text(c, locale.T(c, "仅限本机")+"  ·  "+host.Address).FontSize(13).TextColor(p.ink2).Selectable()
		}
	})
}

func (m *Model) directPreferences(c *ui.Context, p paint, tail bool) {
	d := &m.sharing
	remember := d.autoRestore
	ui.Checkbox(c, &remember, locale.T(c, "重启后仅在原网络恢复直连"))
	if remember != d.autoRestore {
		m.setRemember(remember)
	}
	if tail {
		m.tailPreferences(c, p)
	}
}

func (m *Model) tailPreferences(c *ui.Context, p paint) {
	d := &m.sharing
	announce, dir := d.announceMobile, d.shareDirectory
	ui.Checkbox(c, &announce, locale.T(c, "向 Tailnet 内的手机和平板公布本机"))
	ui.Checkbox(c, &dir, locale.T(c, "允许完整权限设备查找其他 Tailnet 主机"))
	if announce != d.announceMobile || dir != d.shareDirectory {
		if announce != d.announceMobile {
			d.announceMobile = announce
			m.announce()
		}
		if dir != d.shareDirectory {
			d.shareDirectory = dir
			d.host.AllowDirectory(dir)
		}
		m.saveTailOptions()
	}
	if d.hintFailed {
		ui.Text(c, locale.T(c, "无法公布主机，请检查 Tailscale CLI")).FontSize(12).TextColor(p.amber)
	}
}
