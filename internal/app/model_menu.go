package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
)

// Menus own pointer aiming, the arrow keys and Escape. Only a click or
// keyboard selection changes the route. Hovering merely exposes choices.
func (m *Model) chatModelMenu(c *ui.Context, p paint, d *modelPicker, box ui.Element, menu ui.MenuParts) {
	_, h := c.Size()
	r := box.Bounds()
	style := func(panel ui.Element, w float32) {
		assets.Enter(c, panel).Width(w).Padding(6).Radius(10).Background(p.elevated).Border(1, p.line).Shadow(0, 5, 18, 0, ui.RGBA(0, 0, 0, .13))
	}
	item := func(b ui.Element, label, name, detail string, arrow, selected bool) {
		b.Label(label).Height(30).Shrink(0).AlignItems(ui.Center).Padding(0, 8).Gap(6).Radius(6)
		fg := p.ink
		if b.Highlighted() {
			b.Background(p.hover)
		}
		if selected {
			fg = p.brand
		}
		b.Children(func() {
			ui.Text(c, name).SingleLine().Grow(1).Basis(0).FontSize(13).TextColor(fg)
			if detail != "" {
				ui.Text(c, detail).SingleLine().MaxWidth(100).FontSize(12).TextColor(p.ink2)
			}
			if selected {
				assets.Inline(c, iconReady).TextColor(fg)
			}
			if arrow {
				assets.Inline(c, iconForward).TextColor(p.ink2)
			}
		})
	}
	choices := func(parent ui.Element, title string, values []assets.Choice, current string, selectValue func(string)) {
		menu.Submenu(parent, func(panel ui.Element) {
			style(panel, 152)
			panel.Label(locale.T(c, title))
			ui.Text(c, locale.T(c, title)).Margin(4, 8).SingleLine().FontSize(11).TextColor(p.ink2)
			for _, v := range values {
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
		style(panel, 310)
		panel.Label(locale.T(c, "切换私聊模型")).AttachTo(box, ui.AnchorTopEnd, ui.AnchorBottomEnd).
			MarginBottom(6).MaxHeight(max(90, min(h-20, max(r.Y, h-r.Y-r.H)-20)))
		ui.Row(c).AlignItems(ui.Center).Gap(4).Shrink(0).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(func() { m.pickConnection(c, d) })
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
		before, options := d.id, d.options
		if d.cli == "" && (d.options.Source != "" || d.more) {
			r := d.cfg.Connection()
			if r.Validate() == nil {
				ui.Text(c, r.Base).Margin(2, 8).SingleLine().Tooltip(r.Base).FontSize(11).TextColor(p.ink2)
			}
		}
		if len(d.ids) > 5 {
			singleInput(c, &d.query, m.currentDensity(), p).Placeholder(locale.T(c, "搜索模型")).Margin(4).Shrink(0)
		}
		match := strings.ToLower(strings.TrimSpace(d.query))
		var rows []string
		for _, id := range d.ids {
			if strings.Contains(strings.ToLower(id), match) {
				rows = append(rows, id)
			}
		}
		manual := len(rows) == 0 || d.more || d.cli != ""
		if d.id != "" && !slices.Contains(d.ids, d.id) && match == "" {
			rows = append([]string{d.id}, rows...)
		}
		if len(rows) > 0 {
			ui.Scroll(c).Height(min(float32(len(rows))*30, 150)).Shrink(0).Children(func() {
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
					if id == d.id && d.options.Effort != "" {
						detail = assets.ChoiceName(c, assets.Efforts, d.options.Effort)
					}
					item(b, locale.T(c, "选择 ")+name, name, detail, d.cli != "pi", id == d.id)
					if b.Clicked() && d.id != id {
						d.id = id
						d.options.Effort = ""
					}
					if d.cli != "pi" {
						current := ""
						if d.id == id {
							current = d.options.Effort
						}
						choices(b, "推理强度", assets.Efforts, current, func(value string) {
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
		label := locale.T(c, "上下文预算")
		b := menu.SubmenuItem()
		item(b, label, label, assets.ChoiceName(c, assets.Budgets, d.options.Context), true, false)
		choices(b, "上下文预算", assets.Budgets, d.options.Context, func(value string) { d.options.Context = value })
		label = locale.T(c, "更多参数")
		more := menu.Item().KeepOpen()
		more.Label(label).AlignItems(ui.Center).Height(30).Shrink(0).Radius(6).Padding(0, 8)
		if more.Highlighted() {
			more.Background(p.hover)
		}
		more.Children(func() {
			ui.Text(c, label).Grow(1).SingleLine().FontSize(13).TextColor(p.ink2)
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
			r := d.cfg.Connection()
			budget := fmt.Sprint(r.Context)
			if d.cli != "" {
				budget = locale.T(c, "选填")
			}
			ui.Column(c).Gap(6).Padding(6).Shrink(0).Children(func() {
				assets.GenerationDetails(c, &d.options, d.cli, 28, budget, fmt.Sprint(r.MaxOutput))
			})
		}
		if d.id != before || d.options != options {
			m.applyModel(d)
		}
		if d.notice != "" {
			ui.Text(c, locale.T(c, d.notice)).Margin(4, 7).FontSize(12).TextColor(p.amber).MaxLines(2).Tooltip(d.notice)
		}
	})
}
