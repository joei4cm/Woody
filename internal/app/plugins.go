package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/extensions/mux"
	"woody/internal/locale"
)

func (m *Model) multiplexerList(c *ui.Context, p paint, d *extensionPanel) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, mux.Directory()).SingleLine().Selectable().Grow(1).Basis(0).Tooltip(mux.Directory()).FontSize(12).TextColor(p.ink2)
		if glyph(c, p, iconDuplicate, locale.T(c, "复制"), mux.Directory(), false, false, true) {
			c.WriteClipboard(mux.Directory())
		}
	})
	ui.Scroll(c).Grow(1).Children(func() {
		for _, plug := range m.plugins {
			kind := locale.T(c, "内置")
			if strings.Contains(plug.Key, "@") {
				kind = locale.T(c, "社区")
			}
			status := locale.T(c, "已安装")
			if !plug.Available {
				status = locale.T(c, "未安装")
			}
			ui.Column(c).Gap(6).Padding(12).Radius(8).Background(p.subtle).Margin(0, 0, 8, 0).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					assets.Symbol(c, iconExtensions).TextColor(p.brand)
					ui.Text(c, plug.Name).SingleLine().Grow(1).Basis(0).FontSize(14).FontWeight(600)
					ui.Text(c, kind+"  ·  "+plug.Command+"  ·  "+status).FontSize(12).TextColor(p.ink2)
				})
				for _, args := range [][]string{plug.Create, plug.Run, plug.Close} {
					line := plug.Command + " " + strings.Join(args, " ")
					p.fonts.Monospace(ui.Text(c, line)).SingleLine().Tooltip(line).FontSize(12).TextColor(p.ink2)
				}
			})
		}
		if len(m.badPlugins) > 0 {
			ui.Text(c, strings.Join(m.badPlugins, ", ")).TextColor(p.red).FontSize(12)
		}
		ui.Text(c, locale.T(c, "多路复用器")+" · woody.multiplexer/v1").FontWeight(550).FontSize(13).Margin(10, 0, 4, 0)
		if ui.TextArea(c, &d.manifest).Label("Plugin JSON").Placeholder("Plugin JSON").Height(115).Changed() {
			d.trustPlugin = false
			d.pluginError = false
		}
		ui.Text(c, locale.T(c, "只安装可信插件。插件可运行本机命令。")).FontSize(12).TextColor(p.amber).Margin(8, 0)
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Checkbox(c, &d.trustPlugin, locale.T(c, "我信任此插件"))
			ui.Spacer(c)
			m.actionButton(c, p, locale.T(c, "安装插件"), iconPlus, true, !d.trustPlugin || strings.TrimSpace(d.manifest) == "", func() {
				_, err := mux.Install(d.manifest)
				d.pluginError = err != nil
				if err == nil {
					m.plugins, m.badPlugins = mux.Installed()
					d.trustPlugin = false
					d.manifest = ""
				}
			})
		})
		if d.pluginError {
			ui.Text(c, locale.T(c, "插件无效或已存在")).FontSize(13).TextColor(p.red)
		}
	})
}
