package app

import (
	"embed"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/landscape.svg assets/ocean.svg assets/dunes.svg assets/stars.svg
var scenes embed.FS

func illustration(name string) *ui.SVG {
	b, err := scenes.ReadFile("assets/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG(b)
}

type scenery struct {
	id, name    string
	art         *ui.SVG
	light, dark colors
}

type colors struct {
	accent, hover, ink, muted, secondary                      string
	chrome, canvas, elevated, subtle, selected, line, control string
}

// Keep warning, error, success and diff colors semantic across landscapes.
var landscapes = []scenery{
	{"forest", "山林", illustration("landscape"),
		colors{"#11755e", "#095942", "#162f2b", "#405e55", "#58716a", "#f4f8f6", "#ffffff", "#ffffff", "#eaf3ef", "#d7efe6", "#dce6e2", "#9ab7ad"},
		colors{"#65ddbc", "#90efd1", "#e6f5f0", "#aecac3", "#96b5ae", "#101d1d", "#162625", "#1d3130", "#223836", "#204e45", "#2e4846", "#547672"}},
	{"ocean", "大海", illustration("ocean"),
		colors{"#1765b5", "#10529c", "#152e4d", "#425d7b", "#596e88", "#f2f7fc", "#ffffff", "#ffffff", "#e9f2fc", "#d9eeff", "#dce5ef", "#a2b7d0"},
		colors{"#7fc5ff", "#a6d7ff", "#edf5ff", "#bdcfe9", "#9eafc9", "#0d1726", "#121f32", "#1a2b41", "#20344d", "#1b4369", "#2a4059", "#567899"}},
	{"dunes", "沙丘", illustration("dunes"),
		colors{"#ae4f28", "#843315", "#392b26", "#694e41", "#7d6558", "#fbf6f1", "#fffefd", "#ffffff", "#f8ede3", "#ffe5cb", "#ebddd2", "#c39f88"},
		colors{"#ffac78", "#ffc998", "#fff1e8", "#dfc1ae", "#c2a696", "#231a18", "#2c211e", "#382b25", "#46322b", "#5a3829", "#513b32", "#956c54"}},
	{"stars", "星夜", illustration("stars"),
		colors{"#6852bb", "#4b389c", "#262341", "#574f76", "#6e658c", "#f6f5fc", "#ffffff", "#ffffff", "#efedfb", "#e6e2ff", "#e2dff1", "#afa6ca"},
		colors{"#b9a8ff", "#d2c7ff", "#f2eeff", "#d2cbe9", "#b0a8ce", "#151627", "#1e1e33", "#282740", "#302f4b", "#40376b", "#3b3959", "#7268a1"}},
}

type appearance struct {
	Scene string `json:"scene"`
	Mode  string `json:"mode"`
}

func (a appearance) landscape() scenery {
	for _, s := range landscapes {
		if a.Scene == s.id {
			return s
		}
	}
	return landscapes[0]
}

func (s scenery) palette(dark bool) colors {
	if dark {
		return s.dark
	}
	return s.light
}

func (s scenery) tokens(dark bool) themeTokens {
	t := design.Themes.Light
	if dark {
		t = design.Themes.Dark
	}
	v := s.palette(dark)
	t.Surface.Chrome, t.Surface.Canvas, t.Surface.Elevated = v.chrome, v.canvas, v.elevated
	t.Surface.Hover, t.Surface.Subtle, t.Surface.Active = v.subtle, v.subtle, v.selected
	t.Text.Primary, t.Text.Description, t.Text.Secondary = v.ink, v.muted, v.muted
	t.Text.Tertiary, t.Text.Placeholder = v.secondary, v.secondary
	t.Border.Default, t.Border.Subtle, t.Border.Control, t.Border.Strong = v.line, v.line, v.control, v.control
	t.Action.PrimaryBg, t.Action.BrandBg, t.Action.PrimaryHover = v.accent, v.accent, v.hover
	if dark {
		t.Action.PrimaryText, t.Action.BrandText, t.Text.Inverse = v.chrome, v.chrome, v.chrome
	}
	t.Focus.RingColor = v.accent
	return t
}

func (m *Model) loadAppearance(path string) {
	m.appearancePath = path
	var a appearance
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &a) == nil {
		m.appearance.Scene = a.landscape().id
		if a.Mode == "light" || a.Mode == "dark" {
			m.appearance.Mode = a.Mode
		}
	}
}

func saveAppearance(path string, a appearance) error {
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
		if err := saveAppearance(m.appearancePath, a); err != nil {
			m.appearanceErr = "无法保存外观，仅在当前窗口生效"
		}
	}
}

func (m *Model) themeDialog(c *ui.Context, p paint) {
	ui.DialogBase(c, &m.themeOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(10, 20, 36, .34))
		panel.Width(584).Padding(24).Radius(18).Background(p.elevated).Border(1, p.line).Shadow(0, 12, 42, 0, ui.RGBA(8, 12, 26, .18))
		ui.Column(c).Gap(18).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Icon(c, iconPalette).FontSize(22).TextColor(p.brand)
				ui.Text(c, "自然主题").Bold().FontSize(19).Grow(1)
				close := ui.ButtonBase(c).Label("关闭主题").Center().Size(30, 30).Radius(8).Background(p.subtle)
				close.Children(func() { ui.Icon(c, iconClose).FontSize(16).TextColor(p.ink2) })
				if close.Clicked() {
					m.themeOpen = false
				}
			})
			for row := 0; row < 2; row++ {
				ui.Row(c).Gap(14).Children(func() {
					for _, s := range landscapes[row*2 : row*2+2] {
						selected := m.appearance.landscape().id == s.id
						pal := s.palette(c.Theme().Dark)
						b := ui.ButtonBase(c).Basis(0).Grow(1).Padding(0).Radius(12).Clip().Border(2, p.line).Label(s.name)
						if selected || b.Hovered() {
							b.Border(2, ui.Hex(pal.accent))
						}
						b.Children(func() {
							ui.Column(c).Grow(1).Children(func() {
								ui.Box(c).Height(84).Background(ui.Hex(pal.selected)).Children(func() {
									ui.Image(c, s.art).Size(245, 84).Absolute().Right(0).Bottom(0)
								})
								ui.Row(c).Height(40).Padding(0, 14).Gap(8).AlignItems(ui.Center).Children(func() {
									ui.Box(c).Size(12, 12).Radius(6).Background(ui.Hex(pal.accent))
									ui.Text(c, s.name).FontSize(13).Bold().Grow(1)
									if selected {
										ui.Icon(c, iconReady).FontSize(18).TextColor(p.brand)
									}
								})
							})
						})
						if b.Clicked() {
							m.setAppearance(appearance{Scene: s.id, Mode: m.appearance.Mode})
						}
					}
				})
			}
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "显示模式").Bold().FontSize(13)
				ui.Row(c).Padding(3).Gap(2).Radius(10).Background(p.subtle).Children(func() {
					for _, mode := range []struct{ id, label string }{{"", "跟随系统"}, {"light", "浅色"}, {"dark", "深色"}} {
						b := ui.ButtonBase(c).Center().Height(28).Padding(0, 13).Radius(8)
						fg := p.ink2
						if m.appearance.Mode == mode.id {
							b.Background(p.elevated)
							fg = p.brand
						}
						b.Children(func() { ui.Text(c, mode.label).TextColor(fg).FontSize(13).SingleLine() })
						if b.Clicked() {
							m.setAppearance(appearance{Scene: m.appearance.landscape().id, Mode: mode.id})
						}
					}
				})
				ui.Box(c).Grow(1)
				m.actionButton(c, p, "完成", nil, true, false, func() { m.themeOpen = false })
			})
			if m.appearanceErr != "" {
				ui.Text(c, m.appearanceErr).FontSize(12).TextColor(p.red)
			}
		})
	})
}
