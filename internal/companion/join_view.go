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

var keyIcon = assets.Icon("key")
var qrIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M8 3H4a1 1 0 0 0-1 1v4m13-5h4a1 1 0 0 1 1 1v4M3 16v4a1 1 0 0 0 1 1h4m8 0h4a1 1 0 0 0 1-1v-4M3 12h18M8 8h2m4 0h2M8 16h2m4 0h2"/></svg>`))

func (m *Model) cameraContent(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Background(t.Surface).Padding(8, 16).Gap(10).AlignItems(ui.Center).Children(func() {
			assets.Symbol(c, qrIcon).TextColor(t.Accent)
			ui.Text(c, locale.T(c, "扫描配对码")).FontSize(16).FontWeight(600).Basis(0).Grow(1)
			if m.button(c, locale.T(c, "取消"), false, false) {
				m.cancelJoin()
			}
		})
		if cam := m.join.camera; cam != nil {
			ui.WebView(c, cam).Grow(1).Center().Children(func() {
				width, height := viewport(c)
				size := min(float32(300), width*.72, max(80, height-176))
				frame := ui.Box(c).Size(size, size).Radius(20).Border(2, ui.Hex("#ffffff").Alpha(.86))
				phase := assets.Cycle(c, frame, 2400*time.Millisecond, !c.Preferences().HighContrast)
				if !c.Preferences().ReduceMotion && !c.Preferences().HighContrast {
					frame.Draw(func(g *ui.Painter, r ui.Rect) {
						y := r.Y + 14 + (r.H-28)*phase
						g.Fill(ui.Rect{X: r.X + 16, Y: y, W: r.W - 32, H: 2}, ui.Hex("#a6ffdf").Alpha(.85), 1)
					})
				}
			})
		} else {
			assets.Activity(c, t.Accent)
			ui.Box(c).Grow(1)
		}
		ui.Column(c).Padding(16).Background(t.Surface).Gap(8).Children(func() {
			muted(c, locale.T(c, "配对二维码")+"  /  "+locale.T(c, "一次性查找码"))
			if m.problem != "" {
				ui.Text(c, locale.T(c, m.problem)).FontSize(13).TextColor(t.Danger)
			}
		})
	})
}

func (m *Model) joinRow(c *ui.Context, icon *ui.SVG, title, subtitle string, primary bool) bool {
	t := c.Theme()
	fg, sub := t.Text, t.TextMuted
	b := assets.Control(c).Label(title).MinHeight(56).Radius(12).Gap(12).Padding(10, 14).AlignItems(ui.Center).Background(t.Surface).Border(1, t.Border)
	if primary {
		b.Background(t.Accent).Border(0, t.Accent)
		if b.Hovered() {
			b.Background(t.AccentHover)
		}
		fg = t.AccentText
		sub = fg
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		tint := t.SurfacePressed
		if primary {
			tint = t.AccentText.Alpha(.14)
		}
		ui.Box(c).Size(32, 32).Radius(10).Center().Background(tint).Children(func() {
			assets.PressIcon(c, b, icon).TextColor(fg)
		})
		ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(15).FontWeight(600).TextColor(fg)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12).TextColor(sub)
			}
		})
		assets.Symbol(c, nextIcon).TextColor(fg)
	})
	return b.Clicked()
}

func (m *Model) joinChoices(c *ui.Context) {
	j := &m.join
	if j.window != nil && m.joinRow(c, qrIcon, locale.T(c, "扫描配对码"), locale.T(c, "配对二维码")+"  /  "+locale.T(c, "一次性查找码"), true) {
		m.scan()
		return
	}
	if j.stopSearch != nil {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locale.T(c, "附近的主机")).FontSize(14).FontWeight(600).Grow(1)
			if m.button(c, locale.T(c, "停止"), false, false) {
				m.stopSearch()
			}
		})
		assets.Activity(c, c.Theme().Accent)
		if j.window != nil {
			muted(c, locale.T(c, "正在查找局域网和 Tailnet 主机，无需预先配对"))
		}
	} else if j.searched {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locale.T(c, "附近的主机")).FontSize(14).FontWeight(600).Basis(0).Grow(1)
			if glyph(c, reload, locale.T(c, "刷新"), false, false) {
				m.discover()
			}
		})
	} else if m.joinRow(c, devices, locale.T(c, "附近的主机"), "LAN  ·  Tailscale", false) {
		m.discover()
	}
	if j.searched {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &j.query).Basis(0).Grow(1).Height(46).Label("MagicDNS").Placeholder("MagicDNS  ·  studio-mac").Autocorrect(false).Capitalize(ui.CapitalizeNone)
			if m.button(c, locale.T(c, "查找"), false, strings.TrimSpace(j.query) == "") {
				m.findHost()
			}
		})
		if j.stopSearch == nil && len(j.results) == 0 && m.problem == "" {
			muted(c, locale.T(c, "未发现主机，请在 Woody 开启网络直连或扫码"))
		}
		if !j.tailReady && j.stopSearch == nil && m.problem == "" {
			muted(c, locale.T(c, "输入主机名，或扫描 Woody 的一次性查找码以查找多台主机。"))
		}
	}
	for _, peer := range j.results {
		addr := peer.Address
		ap, _ := netip.ParseAddrPort(strings.TrimPrefix(addr, "https://"))
		network := "LAN"
		if link.TailIP(ap.Addr()) {
			network = "Tailscale"
		}
		title, subtitle := "Woody  ·  "+ap.Addr().String(), network+"  ·  TLS"
		if peer.Name != "" {
			title = peer.Name
			subtitle = network + "  ·  " + ap.Addr().String() + "  ·  TLS"
		}
		if m.joinRow(c, monitor, title, subtitle, false) {
			m.cancelJoin()
			j.selectedPeer = peer
			m.endpoint = addr
			j.manual = true
			return
		}
	}
	if m.joinRow(c, keyIcon, locale.T(c, "手动输入"), "", false) {
		m.stopSearch()
		j.manual = true
	}
}

func (m *Model) joinReview(c *ui.Context, p *link.Preview) {
	t := c.Theme()
	assets.Enter(c, ui.Column(c).Gap(10).Background(t.SurfaceHover).Radius(14).Padding(16)).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			assets.Heading(c, monitor).TextColor(t.Accent)
			ui.Text(c, locale.T(c, "核对权限")).FontSize(15).FontWeight(600).Basis(0).Grow(1)
			assets.TimeLeft(c, p.Until)
		})
		if peer := m.join.selectedPeer; peer.Address == p.Address() && peer.Name != "" {
			ui.Text(c, peer.Name).FontWeight(600).FontSize(16)
		}
		ui.Text(c, p.Address()).FontSize(15).FontWeight(600).LineHeight(1.35)
		role := locale.T(c, "只读")
		if p.Full {
			role = locale.T(c, "完整工作台")
		} else if p.Control {
			role = locale.T(c, "任务控制")
		}
		trust := "48 h"
		if p.Trusted {
			trust = locale.T(c, "信任至撤销")
		}
		ui.Text(c, role+"  ·  "+trust).FontSize(14).FontWeight(600).TextColor(t.Accent)
		if p.Full {
			muted(c, locale.T(c, "完整工作台 · 可读会话、修改成员、调用工具、运行 Agent、验收及回退。可能产生费用并修改主机文件。"))
			muted(c, locale.T(c, "可使用主机的 GitHub 账号推送、审批和合并 PR。"))
		} else if !p.Control {
			muted(c, locale.T(c, "仅允许查看任务和变更"))
		}
	})
	ui.Text(c, locale.T(c, "本机设备名")).FontSize(13).FontWeight(600)
	ui.TextInput(c, &m.name).Height(48).Label(locale.T(c, "本机设备名")).Placeholder(locale.T(c, "我的平板")).Autocorrect(false)
	expired := !time.Now().Before(p.Until)
	if expired {
		ui.Text(c, locale.T(c, link.ErrAccess.Error())).TextColor(t.Danger).FontSize(13)
	}
	if m.button(c, locale.T(c, "配对并连接"), true, expired || strings.TrimSpace(m.name) == "" || len(strings.TrimSpace(m.name)) > 96) {
		m.confirmPair()
	}
	if m.button(c, locale.T(c, "取消"), false, m.waiting) {
		m.cancelJoin()
	}
}
