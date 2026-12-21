package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
)

var landscapes = assets.Scenes

type appearance struct {
	Scene string `json:"scene"`
	Mode  string `json:"mode"`
}

func (a appearance) landscape() assets.Scene {
	for _, s := range landscapes {
		if a.Scene == s.ID {
			return s
		}
	}
	return landscapes[0]
}

func (m *Model) loadAppearance(path string) {
	m.appearancePath = path
	m.typePicker.Load(path)
	m.habits.Load(path)
	var d density
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "density.json")); err == nil && json.Unmarshal(data, &d) == nil && d >= densityCompact && d <= densityComfortable {
		m.density = d
	}
	var a appearance
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &a) == nil {
		m.appearance.Scene = a.landscape().ID
		if a.Mode == "light" || a.Mode == "dark" {
			m.appearance.Mode = a.Mode
		}
	}
}

func savePreference(path string, a any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "appearance-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(a)
	if closeErr := f.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (m *Model) setAppearance(a appearance) {
	m.appearance = a
	m.forced = false
	m.appearanceErr = ""
	if m.demo == demoNone {
		if err := savePreference(m.appearancePath, a); err != nil {
			m.appearanceErr = "无法保存外观，仅在当前窗口生效"
		}
	}
}

func (m *Model) themeDialog(c *ui.Context, p paint) {
	ui.DialogBase(c, &m.themeOpen, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		back.Background(ui.RGBA(10, 20, 36, .34))
		_, height := c.Size()
		panel.Width(584).Padding(24).Radius(18).Background(p.elevated).Border(1, p.line).Shadow(0, 12, 42, 0, ui.RGBA(8, 12, 26, .18))
		if m.typePicker.Open {
			panel.Height(min(height-24, 632))
			ui.Scroll(c).Grow(1).Children(func() { ui.Column(c).Padding(0, 8).Gap(12).Children(func() { m.typePicker.View(c) }) })
			return
		}
		ui.Column(c).Gap(14).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				assets.Heading(c, iconPalette).TextColor(p.brand)
				ui.Text(c, locale.T(c, "自然主题")).Bold().FontSize(19).Grow(1)
				m.typePicker.Entry(c)
				close := assets.Control(c).Label(locale.T(c, "关闭主题")).Center().Size(30, 30).Radius(8).Background(p.subtle)
				close.Children(func() { assets.PressIcon(c, close, iconClose).TextColor(p.ink2) })
				if close.Clicked() {
					m.themeOpen = false
				}
			})
			for row := 0; row < 2; row++ {
				ui.Row(c).Gap(14).Children(func() {
					for _, s := range landscapes[row*2 : row*2+2] {
						selected := m.appearance.landscape().ID == s.ID
						pal := s.Tokens(c.Theme().Dark)
						b := assets.Control(c).Basis(0).Grow(1).Padding(0).Radius(12).Clip().Border(2, p.line).Label(locale.T(c, s.Name))
						if selected || b.Hovered() {
							b.Border(2, ui.Hex(pal.Action.BrandBg))
						}
						b.Children(func() {
							ui.Column(c).Grow(1).Children(func() {
								s.Preview(c, ui.Box(c).Height(84).Clip(), selected || b.Hovered() || b.Focused())
								ui.Row(c).Height(40).Padding(0, 14).Gap(8).AlignItems(ui.Center).Children(func() {
									ui.Box(c).Size(12, 12).Radius(6).Background(ui.Hex(pal.Action.BrandBg))
									ui.Text(c, locale.T(c, s.Name)).FontSize(13).Bold().Grow(1)
									if selected {
										assets.Symbol(c, iconReady).TextColor(p.brand)
									}
								})
							})
						})
						if b.Clicked() {
							m.setAppearance(appearance{Scene: s.ID, Mode: m.appearance.Mode})
						}
					}
				})
			}
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locale.T(c, "显示模式")).Bold().FontSize(13)
				ui.Row(c).Padding(3).Gap(2).Radius(10).Background(p.subtle).Children(func() {
					for _, mode := range []struct{ id, label string }{{"", locale.T(c, "跟随系统")}, {"light", locale.T(c, "浅色")}, {"dark", locale.T(c, "深色")}} {
						b := assets.Control(c).Center().Height(28).Padding(0, 13).Radius(8)
						fg := p.ink2
						if m.appearance.Mode == mode.id {
							b.Background(p.elevated)
							fg = p.brand
						}
						b.Children(func() { ui.Text(c, mode.label).TextColor(fg).FontSize(13).SingleLine() })
						if b.Clicked() {
							m.setAppearance(appearance{Scene: m.appearance.landscape().ID, Mode: mode.id})
						}
					}
				})
				ui.Box(c).Grow(1)
				m.actionButton(c, p, locale.T(c, "完成"), nil, true, false, func() { m.themeOpen = false })
			})
			locale.Picker(c, assets.Language)
			if m.appearanceErr != "" {
				ui.Text(c, locale.T(c, m.appearanceErr)).FontSize(12).TextColor(p.red)
			}
		})
	})
}

func (m *Model) setDensity(d density) {
	m.density = d
	if m.demo == demoNone && m.appearancePath != "" {
		if err := savePreference(filepath.Join(filepath.Dir(m.appearancePath), "density.json"), d); err != nil {
			m.appearanceErr = "无法保存外观，仅在当前窗口生效"
		}
	}
}
