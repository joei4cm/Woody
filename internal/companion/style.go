package companion

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

// Appearance is independent of vault credentials and sealed draft checkpoints.
type appearance struct{ Scene, Mode string }

type panelSizes struct{ Side, Input, Nav assets.Pane }
type style struct {
	split           bool
	typePicker      assets.TypePicker
	panels          panelSizes
	preference      appearance
	path, saveError string
	landscape       int
	dark, open      bool
	about           bool
	prefs           ui.Preferences
	theme           *ui.Theme
	colors          assets.Tokens
}

// LoadAppearance restores this device’s palette and light/dark preference at startup.
func (m *Model) LoadAppearance(dir string) {
	m.preference = appearance{}
	if dir == "" {
		return
	}
	m.path = filepath.Join(dir, "companion-appearance.json")
	m.typePicker.Load(m.path)
	m.habits.Load(m.path)
	if data, err := os.ReadFile(m.path + ".read"); err == nil {
		_ = json.Unmarshal(data, &m.readAlerts)
	}
	m.panels = panelSizes{}
	if data, err := os.ReadFile(m.path + ".panels"); err == nil {
		_ = json.Unmarshal(data, &m.panels)
	}
	if data, err := os.ReadFile(m.path); err == nil {
		var a appearance
		if json.Unmarshal(data, &a) == nil {
			if a.Mode != "dark" && a.Mode != "light" {
				a.Mode = ""
			}
			for _, scene := range assets.Scenes {
				if scene.ID == a.Scene {
					m.preference.Scene = a.Scene
				}
			}
			m.preference.Mode = a.Mode
		}
	}
}

func (m *Model) setAppearance(a appearance) {
	m.preference = a
	if m.path == "" {
		return
	}
	data, _ := json.Marshal(a)
	m.saveError = ""
	if os.MkdirAll(filepath.Dir(m.path), 0700) != nil || os.WriteFile(m.path, data, 0600) != nil {
		m.saveError = "设置仅在本次打开时生效"
	}
}

func (m *Model) applyStyle(c *ui.Context) *ui.Theme {
	id := m.preference.Scene
	if id == "" && m.selected != nil && m.selected.view.Work != nil {
		id = m.selected.view.Work.Scene
	}
	index := 0
	for i, scene := range assets.Scenes {
		if scene.ID == id {
			index = i
			break
		}
	}
	dark := c.Theme().Dark
	switch m.preference.Mode {
	case "light":
		dark = false
	case "dark":
		dark = true
	}
	prefs := c.Preferences()
	family := m.typePicker.Active.Sans()
	if m.theme == nil || m.theme.Font != family || index != m.landscape || m.dark != dark || prefs != m.prefs {
		m.colors = assets.Scenes[index].Tokens(dark)
		m.theme = assets.Theme(m.colors, dark, prefs, 4)
		m.theme.Font = family
		m.prefs, m.dark, m.landscape = prefs, dark, index
	}
	c.SetTheme(m.theme)
	return m.theme
}

func (m *Model) appearancePanel(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		assets.Heading(c, palette).TextColor(t.Accent)
		title(c, locale.T(c, "自然主题"))
		ui.Box(c).Grow(1)
		if m.selected != nil && m.selected.view.Work != nil {
			b := assets.Control(c).Center().Height(48).Padding(0, 6).Label(locale.T(c, "跟随主机"))
			b.Children(func() {
				col := t.TextMuted
				if m.preference.Scene == "" {
					col = t.Accent
				}
				ui.Text(c, locale.T(c, "跟随主机")).TextColor(col).FontSize(13).Bold()
			})
			if b.Clicked() {
				m.setAppearance(appearance{Mode: m.preference.Mode})
			}
		}
	})
	for row := range 2 {
		ui.Row(c).Gap(12).Children(func() {
			for j := range 2 {
				i := row*2 + j
				scene := assets.Scenes[i]
				p := scene.Tokens(t.Dark)
				active := m.landscape == i
				b := assets.Control(c).Label(locale.T(c, scene.Name)).Basis(0).Grow(1).Radius(13).Clip().Background(t.Surface).Border(1, t.Border)
				if active {
					b.Border(2, ui.Hex(p.Action.BrandBg))
				}
				b.Children(func() {
					ui.Column(c).Grow(1).Children(func() {
						scene.Preview(c, ui.Box(c).Height(68).Clip(), active || b.Hovered() || b.Focused())
						ui.Row(c).Height(39).Gap(8).Padding(0, 12).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(10, 10).Radius(5).Background(ui.Hex(p.Action.BrandBg))
							ui.Text(c, locale.T(c, scene.Name)).FontSize(14).Bold().Grow(1)
							if active {
								assets.Symbol(c, ready).TextColor(t.Accent)
							}
						})
					})
				})
				if b.Clicked() {
					m.setAppearance(appearance{Scene: scene.ID, Mode: m.preference.Mode})
				}
			}
		})
	}
	ui.Row(c).Background(t.SurfaceHover).Padding(3).Radius(12).Gap(3).Children(func() {
		for _, mode := range [][2]string{{"", locale.T(c, "跟随系统")}, {"light", locale.T(c, "浅色")}, {"dark", locale.T(c, "深色")}} {
			if choice(c, mode[1], m.preference.Mode == mode[0]) {
				m.setAppearance(appearance{Scene: m.preference.Scene, Mode: mode[0]})
			}
		}
	})
	locale.Picker(c, assets.Language)
	if m.saveError != "" {
		muted(c, locale.T(c, m.saveError))
	}
}

func (m *Model) themeDialog(c *ui.Context) {
	if !m.open {
		return
	}
	ui.DialogBase(c, &m.open, func(bg, panel ui.Element) {
		if bg.OverlayShortcut(0, ui.KeyBack) {
			m.open = false
			return
		}
		assets.Enter(c, panel)
		width, height := dialogArea(c, bg)
		bg.Background(ui.RGBA(8, 20, 24, .36))
		target := float32(502)
		if m.selected != nil && m.selected.view.Work != nil {
			target = 646
		}
		if m.typePicker.Open {
			target = 680
		}
		panel.Width(min(518, width-24)).Height(min(height-24, target)).Radius(18).Padding(16).Gap(10).Background(c.Theme().Surface)
		if !m.typePicker.Open && (m.selected == nil || m.selected.view.Work == nil || m.selected.problem != "") {
			ui.Row(c).AlignItems(ui.Center).Wrap().Gap(6).Children(func() {
				if m.button(c, locale.T(c, "主题"), !m.about, false) {
					m.about = false
				}
				if m.button(c, locale.T(c, "关于与更新"), m.about, false) {
					m.about = true
				}
			})
			line(c)
		}
		ui.Scroll(c.Key(m.about)).Grow(1).Children(func() {
			ui.Column(c).Gap(12).Children(func() {
				if m.about {
					m.updates.View(c, "bullseye", true, assets.BullseyeMark)
				} else if m.typePicker.Open {
					ui.Column(c).Gap(12).Padding(0, 7).Children(func() { m.typePicker.View(c) })
				} else {
					m.typePicker.Entry(c)
					m.appearancePanel(c)
					m.layoutControls(c)
				}
			})
		})
		if m.button(c, locale.T(c, "完成"), true, false) {
			m.open = false
		}
	})
}

func avatar(c *ui.Context, p link.Member, size float32) {
	id := p.AvatarID
	if _, ok := assets.AvatarMeta(id); !ok {
		assets.MemberMark(c, p.ID, size)
		return
	}
	if svg, ok := assets.AvatarSVG(id); ok {
		meta, _ := assets.AvatarMeta(id)
		ui.Box(c).Size(size, size).Radius(size / 4).Clip().Center().Background(ui.Hex(meta.DefaultBg)).Children(func() {
			ui.Image(c, svg).Size(size, size)
		})
	} else {
		initial(c, p.Name)
	}
}

func findMember(w *link.Workbench, id string) link.Member {
	for _, p := range w.Members {
		if p.ID == id {
			return p
		}
	}
	return link.Member{ID: id}
}

func (m *Model) landscapeBanner(c *ui.Context, icon *ui.SVG, heading string) {
	ui.Column(c).Radius(12).Clip().Children(func() {
		assets.PanoramaActive(c, ui.Column(c).MinHeight(82), assets.Scenes[m.landscape].ID, !m.open && (m.selected == nil || m.selected.pending == nil)).Children(func() {
			ui.Row(c).Padding(16).Gap(8).AlignItems(ui.Center).Children(func() {
				assets.Symbol(c, icon).TextColor(c.Theme().Accent)
				ui.Text(c, heading).FontSize(16).FontWeight(600).MaxWidthPercent(75).MaxLines(2).Shrink(1)
			})
		})
	})
}

func (m *Model) savePanels() {
	if m.path == "" {
		return
	}
	data, err := json.Marshal(m.panels)
	if err != nil || os.MkdirAll(filepath.Dir(m.path), 0700) != nil || os.WriteFile(m.path+".panels", data, 0600) != nil {
		m.saveError = "布局仅在当前窗口生效"
	}
}
func (m *Model) sideWidth(w float32) float32 {
	if w < 728 {
		return 0
	}
	return m.panels.Side.Extent(sidebarWidth(w), 168, min(400, w-508))
}
func (m *Model) layoutControls(c *ui.Context) {
	if m.selected == nil || m.selected.view.Work == nil {
		return
	}
	w, h := viewport(c)
	line(c)
	title(c, locale.T(c, "工作台布局"))
	if m.split {
		m.panels.Side.Controls(c, locale.T(c, "会话栏"), sidebarWidth(w), 168, min(400, w-508), 24, m.savePanels)
	} else if !landscapeTabs(c) {
		m.panels.Nav.Controls(c, locale.T(c, "导航栏"), 48, 48, 84, 8, m.savePanels)
	}
	m.habits.Controls(c, true)
	m.panels.Input.Controls(c, locale.T(c, "输入区"), 48, 48, min(h*.24, 230), 20, m.savePanels)
	if m.button(c, locale.T(c, "恢复默认布局"), false, false) {
		m.panels = panelSizes{}
		m.savePanels()
	}
}

// Store only opaque event IDs. No endpoint, credential, or issue content
// belongs in the device's appearance preferences.
func (m *Model) acknowledgeAlert(h *host) {
	if !h.newAlert || h.view.Work == nil || len(h.view.Work.Alerts) == 0 {
		return
	}
	h.newAlert = false
	id := h.view.Work.Alerts[0].ID
	if len(id) != 26 {
		return
	}
	m.readAlerts = append([]string{id}, m.readAlerts[:min(len(m.readAlerts), 63)]...)
	if m.path == "" {
		return
	}
	data, _ := json.Marshal(m.readAlerts)
	if os.MkdirAll(filepath.Dir(m.path), 0700) == nil {
		_ = os.WriteFile(m.path+".read", data, 0600)
	}
}
