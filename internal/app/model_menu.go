package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/provider"
)

var modelCheck = assets.Icon("check")

// Menus own pointer aiming, the arrow keys and Escape. Only a click or
// keyboard selection changes the route. Hovering merely exposes choices.
func (m *Model) chatModelMenu(c *ui.Context, p paint, d *modelPicker, box ui.Element, menu ui.MenuParts) {
	_, h := c.Size()
	r := box.Bounds()
	style := func(panel ui.Element, w float32) {
		assets.Enter(c, panel).Width(w).Padding(7).Radius(13).Background(p.elevated).Border(1, p.line).Shadow(0, 8, 28, 0, ui.RGBA(0, 0, 0, .13))
	}
	item := func(b ui.Element, label, name, detail string, arrow, selected bool) {
		b.Label(label).Height(30).Shrink(0).AlignItems(ui.Center).Padding(0, 8).Gap(6).Radius(6)
		fg := p.ink
		if b.Highlighted() {
			b.Background(p.hover)
		}
		if selected {
			b.Background(p.elevated.Mix(p.brand, .09))
			fg = p.brand
		}
		b.Children(func() {
			if selected {
				assets.Inline(c, modelCheck).TextColor(fg)
			} else {
				ui.Box(c).Width(14)
			}
			ui.Text(c, name).SingleLine().Grow(1).Basis(0).FontSize(13).TextColor(fg)
			if detail != "" {
				ui.Text(c, detail).SingleLine().MaxWidth(100).FontSize(12).FontWeight(500).TextColor(fg)
			}
			if arrow && (selected || b.Highlighted()) {
				assets.Inline(c, iconForward).TextColor(p.ink2)
			}
		})
	}
	var root ui.Element
	choices := func(parent ui.Element, title string, values []assets.Choice, current string, selectValue func(string)) {
		menu.Submenu(parent, func(panel ui.Element) {
			style(panel, 164)
			if len(values) > 5 {
				// Keep long effort lists clear of the composer even on a flipped menu.
				panel.AttachTo(root, ui.AnchorBottomEnd, ui.AnchorBottomStart).MarginLeft(4)
			}
			panel.Label(locale.T(c, title))
			ui.Text(c, locale.T(c, title)).Margin(4, 8).SingleLine().FontSize(11).TextColor(p.ink2)
			for _, v := range values {
				if v.Value == "max" || v.Value == "low" && len(values) > 4 {
					ui.Box(c).Height(1).Margin(4, 6).Background(p.line)
				}
				name := locale.T(c, v.Label)
				b := menu.RadioItem(v.Value == current).KeepOpen()
				item(b, name, name, "", false, v.Value == current)
				if b.Clicked() {
					selectValue(v.Value)
					m.applyModel(d)
				}
			}
		})
	}
	menu.Popup(func(panel ui.Element) {
		root = panel
		style(panel, 326)
		panel.Label(locale.T(c, "切换私聊模型")).AttachTo(box, ui.AnchorTopEnd, ui.AnchorBottomEnd).
			MarginBottom(6).MaxHeight(max(90, min(h-20, max(r.Y, h-r.Y-r.H)-20)))
		ui.Row(c).AlignItems(ui.Center).Gap(4).Shrink(0).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(func() { m.pickConnection(c, d) })
			if len(d.ids) > 5 || d.cli == "codex" {
				label := locale.T(c, "搜索模型")
				if glyph(c, p, iconSearch, label, label, d.searching, false, true) {
					d.searching = !d.searching
					d.query = ""
				}
			}
			if d.cli == "" {
				r := d.cfg.Connection()
				label := locale.T(c, "获取模型")
				if d.loading {
					label = locale.T(c, "正在获取…")
				}
				if glyph(c, p, iconScan, label, label+" · "+r.Base, d.loading, d.loading || r.Validate() != nil, true) {
					m.fetchModels(d)
				}
			}
			if glyph(c, p, iconRevert, locale.T(c, "跟随成员"), locale.T(c, "跟随成员"), false, false, true) {
				d.owner.resetModel()
				d.open = false
			}
		})
		if m.picker != d || !d.open {
			return
		}
		ui.Box(c).Height(1).Margin(5, 5).Background(p.line)
		before, options := d.id, d.options
		configFor := func(id string) provider.ConfiguredAgent {
			a := d.cfg
			if d.cli != "" {
				a.CLIModel = id
			} else {
				a.ModelID = id
			}
			return a
		}
		if d.cli == "" && (d.options.Source != "" || d.more) {
			r := d.cfg.Connection()
			if r.Validate() == nil {
				ui.Text(c, r.Base).Margin(2, 8).SingleLine().Tooltip(r.Base).FontSize(11).TextColor(p.ink2)
			}
		}
		if d.searching {
			singleInput(c, &d.query, m.currentDensity(), p).FontSize(13).Label(locale.T(c, "搜索模型")).Placeholder(locale.T(c, "搜索模型")).Margin(4).Shrink(0)
		}
		match := strings.ToLower(strings.TrimSpace(d.query))
		var rows []string
		for _, id := range d.ids {
			if strings.Contains(strings.ToLower(id), match) {
				rows = append(rows, id)
			}
		}
		manual := len(rows) == 0 || d.more || d.cli != "" && d.cli != "codex"
		if d.cli == "codex" && d.searching && match != "" && len(rows) == 0 {
			rows = []string{strings.TrimSpace(d.query)}
			manual = false
		}
		if d.id != "" && !slices.Contains(d.ids, d.id) && match == "" {
			rows = append([]string{d.id}, rows...)
		}
		if len(rows) > 0 {
			ui.Scroll(c).Height(min(float32(len(rows))*30, 120)).Shrink(0).Children(func() {
				for _, id := range rows {
					name := id
					if id == "" {
						name = locale.T(c, "跟随 CLI")
					}
					var b ui.Element
					if d.cli == "pi" {
						b = menu.Item().KeepOpen()
					} else {
						b = menu.SubmenuItem()
					}
					detail := ""
					if id == d.id && d.cli != "pi" {
						effort := d.options.Effort
						if effort == "" {
							effort = d.cfg.Route.Reasoning
							if d.cli != "" {
								effort = d.cfg.Effort
							}
						}
						detail = assets.ChoiceName(c, assets.Efforts, effort)
					}
					item(b, locale.T(c, "选择 ")+name, assets.ModelName(name), detail, d.cli != "pi", id == d.id)
					if b.Clicked() && d.id != id {
						d.id = id
						d.options.Effort = ""
					}
					if d.cli != "pi" {
						current := ""
						if d.id == id {
							current = d.options.Effort
						}
						choices(b, "推理强度", assets.EffortChoices(m.controls(configFor(id), d.cli)), current, func(value string) {
							if d.id != id {
								d.options.Window = 0
							}
							d.id = id
							d.options.Effort = value
							if value != "" {
								d.options.Temperature = ""
							}
						})
					}
				}
			})
		}
		if manual {
			singleInput(c, &d.id, m.currentDensity(), p).Label(locale.T(c, "模型 ID")).Placeholder(locale.T(c, "模型 ID")).Margin(4).Shrink(0)
		}
		if d.options.Source != "" {
			ui.Text(c, locale.T(c, "历史消息和引用将发送到所选接入。")).Margin(4, 7).FontSize(11).TextColor(p.amber)
		}
		ui.Box(c).Height(1).Margin(5, 6).Background(p.line)
		if d.id != before {
			d.options.Window = 0
			if manual && !slices.Contains(d.ids, d.id) {
				d.options.Effort = ""
			}
		}
		cfg := configFor(d.id)
		caps := m.controls(cfg, d.cli)
		if caps.NoTemperature {
			d.options.Temperature = ""
		}
		cfg.Route.Window = d.options.Window
		window := m.chatWindow(cfg, d.cli)
		ui.Column(c).Padding(6, 9, 8, 9).Shrink(0).Children(func() { assets.WindowControls(c, window, caps, &d.options.Window, false) })
		if d.cli == "" {
			label := locale.T(c, "更多参数")
			more := menu.Item().KeepOpen()
			more.Label(label).AlignItems(ui.Center).Height(30).Shrink(0).Radius(6).Padding(0, 8)
			if more.Highlighted() {
				more.Background(p.hover)
			}
			more.Children(func() {
				assets.Inline(c, iconTune).TextColor(p.ink2)
				ui.Text(c, label).Margin(0, 6).Grow(1).SingleLine().FontSize(12).TextColor(p.ink2)
				angle := float32(0)
				if d.more {
					angle = 180
				}
				assets.Inline(c, iconDown).TextColor(p.ink2).Rotate(more.Animate("details", angle, assets.ChangeTime))
			})
			if more.Clicked() {
				d.more = !d.more
			}
			if d.more {
				cfg.Route.Context = window.Size
				r := cfg.Connection()
				ui.Column(c).Gap(6).Padding(6).Shrink(0).Children(func() {
					assets.GenerationDetails(c, &d.options, 28, fmt.Sprint(r.MaxOutput), caps.NoTemperature)
				})
			}
		}
		if d.id != before || d.options != options {
			m.applyModel(d)
		}
		if d.notice != "" {
			ui.Text(c, locale.T(c, d.notice)).Margin(4, 7).FontSize(12).TextColor(p.amber).MaxLines(2).Tooltip(d.notice)
		}
	})
}
