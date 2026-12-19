package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/skip2/go-qrcode"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

// Keep sensitive QR pixels local to the visible panel, not preferences,
// log messages, command arguments or an external QR service.
func (m *Model) pairingQR(c *ui.Context, p paint, host *link.Host) {
	d := &m.sharing
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		assets.BrandSeal(c, 36, assets.BullseyeMark)
		ui.Text(c, locale.T(c, "配对二维码")).FontSize(18).FontWeight(600).SingleLine().Basis(0).Grow(1)
		assets.TimeLeft(c, host.Until)
		if glyph(c, p, iconClose, locale.T(c, "关闭设备面板"), locale.T(c, "关闭"), false, false, true) {
			d.open = false
		}
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		role := locale.T(c, "只读")
		if d.granted {
			role = locale.T(c, "完整工作台")
		}
		pill(c, role, p.brand, p.active, p.active)
		if d.longCode {
			ui.Text(c, locale.T(c, "信任至撤销")).FontSize(13).TextColor(p.amber)
		}
		ui.Text(c, m.currentProjectName()).FontSize(13).SingleLine().Shrink(1).TextColor(p.ink2)
	})
	_, height := c.Size()
	ui.Scroll(c).MaxHeight(max(140, height-232)).Children(func() {
		panel := ui.Column(c).Gap(8).Padding(12).Radius(10).Background(p.subtle)
		assets.Enter(c, panel).Children(func() {
			target := host.NearbyAddress()
			if host.DirectEndpoint(false) != "" && host.DirectEndpoint(true) != "" {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					m.actionButton(c, p, "LAN", nil, !d.qrTail, false, func() { d.qrTail = false })
					m.actionButton(c, p, "Tailscale", nil, d.qrTail, false, func() { d.qrTail = true })
					ui.Text(c, locale.T(c, "自动切换")).FontSize(12).TextColor(p.ink2)
				})
				target = host.DirectEndpoint(d.qrTail)
			}
			if target != "" {
				ui.Text(c, target).FontSize(14).FontWeight(600)
			} else {
				prompt := locale.T(c, "主机地址")
				ui.Text(c, "Tailscale Serve · "+prompt).FontSize(13).FontWeight(600)
				address := ui.Local(panel, "serve-url", func() string { return "" })
				singleInput(c, address, m.currentDensity(), p).Height(34).Label(prompt).Placeholder("https://studio.example.ts.net")
				target = *address
			}
			payload := link.Invitation(target, host.Code)
			if payload == "" {
				if target != "" {
					ui.Text(c, locale.T(c, "服务地址无效")+" · https://studio.example.ts.net").TextColor(p.amber).FontSize(12)
				}
				return
			}
			type qrPreview struct {
				text  string
				image ui.ImageSource
			}
			cached := ui.Local(panel, "invite", func() qrPreview { return qrPreview{} })
			if cached.text != payload {
				cached.text, cached.image = payload, nil
				if data, err := qrcode.Encode(payload, qrcode.Medium, 480); err == nil {
					cached.image, _ = ui.DecodeImage(data)
				}
			}
			if cached.image == nil {
				ui.Text(c, locale.T(c, "服务地址无效")).TextColor(p.red)
				return
			}
			ui.Row(c).AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Image(c, cached.image).Size(206, 206)
				ui.Column(c).Basis(0).Grow(1).Gap(10).Children(func() {
					assets.Heading(c, iconDevices).TextColor(p.brand)
					ui.Text(c, locale.T(c, "打开 Bullseye 扫描配对码，核对主机与权限。请勿分享截图。")).FontSize(13).LineHeight(1.5)
				})
			})
		})

	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		m.actionButton(c, p, locale.T(c, "返回"), iconBack, false, false, func() { d.showQR = false })
		ui.Box(c).Grow(1)
		m.actionButton(c, p, locale.T(c, "作废配对码"), iconTrash, false, false, func() { host.Code = ""; d.showQR = false })
	})
}

func (m *Model) closeLookup() {
	d := &m.sharing
	if d.host != nil {
		d.host.CancelLookup()
	}
	d.lookup = ""
}
func (m *Model) lookupQR(c *ui.Context, p paint) {
	d := &m.sharing
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		assets.BrandSeal(c, 32, assets.BullseyeMark)
		ui.Text(c, locale.T(c, "一次性查找码")).FontSize(17).Bold().Grow(1)
		assets.TimeLeft(c, d.lookupUntil)
	})
	_, height := c.Size()
	ui.Scroll(c).MaxHeight(max(140, height-220)).Children(func() {
		ui.Column(c).Gap(12).Children(func() {
			ui.Text(c, locale.T(c, "扫码仅查找 Tailnet 主机，不授予项目权限。请勿分享。")).FontSize(14).TextColor(p.ink2)
			area := ui.Row(c).Center()
			area.Children(func() {
				cached := ui.Local(area, "lookup", func() lookupPreview { return lookupPreview{} })
				if !cached.until.Equal(d.lookupUntil) {
					cached.until, cached.image = d.lookupUntil, nil
					if data, err := qrcode.Encode(d.lookup, qrcode.Medium, 512); err == nil {
						cached.image, _ = ui.DecodeImage(data)
					}
				}
				if cached.image != nil {
					ui.Image(c, cached.image).Size(240, 240)
				} else {
					ui.Text(c, locale.T(c, "服务地址无效")).TextColor(p.red)
				}
			})
			ui.Text(c, d.host.DirectEndpoint(true)).FontSize(12).TextColor(p.ink2)
		})
	})
	m.actionButton(c, p, locale.T(c, "关闭"), iconClose, false, false, m.closeLookup)
}

type lookupPreview struct {
	until time.Time
	image ui.ImageSource
}
