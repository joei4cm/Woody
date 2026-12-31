package app

import (
	"os"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/discover"
	"woody/internal/learning"
	"woody/internal/locale"
	"woody/internal/provider"
)

const (
	settingsHome = iota
	settingsCLI
	settingsAPI
	settingsApps
	settingsLearning
	settingsVersion
)

type settingsPanel struct {
	lesson   assets.LearningPanel
	open     bool
	section  int
	query    string
	apps     []discover.Desktop
	scanning bool
	notice   string
	updates  assets.Updates
}

func (m *Model) openPreferences(section int) {
	m.commandOpen, m.projectMenuOpen = false, false
	m.prefs.open = true
	m.settingsSection(section)
}

func (m *Model) settingsSection(section int) {
	d := &m.prefs
	d.lesson = assets.LearningPanel{}
	d.section, d.query, d.notice = section, "", ""
	if section == settingsCLI && len(m.agents) == 0 && !m.fixture {
		m.ScanAgents()
	}
	if section == settingsApps {
		m.findApps()
	}
}

func (m *Model) findApps() {
	if m.prefs.scanning {
		return
	}
	m.prefs.scanning = true
	go func() {
		found := discover.Desktops()
		m.mu.Lock()
		m.prefs.apps, m.prefs.scanning = found, false
		m.mu.Unlock()
		m.poke()
	}()
}

// Opening a connection always starts from a fresh route, never the last
// member's endpoint, approvals, system prompt or modality bindings.
func (m *Model) setupSource(id, name string, cli bool) {
	m.NewProvider()
	m.editName = name
	m.page, m.settingsTab, m.compactCatalog = pageProvider, 1, false
	m.palPane, m.accounts = false, false
	m.prefs.open = false
	m.providerPick, m.modelQuery = "", ""
	if cli {
		m.accounts = true
		m.useAccount(id)
	} else {
		m.preset(id)
		m.providerPick = id
		m.advanced = provider.Preset(id).Base == ""
	}
	m.refilter()
}

func (m *Model) preferencesDialog(c *ui.Context, p paint) {
	d := &m.prefs
	if !d.open {
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	w, h := c.Size()
	items := []struct {
		title string
		icon  *ui.SVG
	}{
		{"成员与模型", iconGroup},
		{"本机 CLI", iconAgentLocal},
		{"模型 API", iconKey},
		{"桌面应用", iconPanels},
		{"项目经验", assets.Experiment},
		{"关于与更新", iconRetry},
	}
	ui.DialogBase(c, &d.open, func(bg, panel ui.Element) {
		bg.Background(ui.RGBA(10, 18, 24, .32))
		assets.Enter(c, panel).Width(min(758, w-24)).Height(min(542, h-28)).Radius(14).Clip().Background(p.canvas).Border(1, p.line)
		ui.Row(c).Padding(9, 14).AlignItems(ui.Center).Gap(8).Children(func() {
			brandMark(c, 24)
			ui.Text(c, "Woody").FontWeight(600).FontSize(15)
			ui.Text(c, " / "+tr("设置")).FontSize(14).TextColor(p.ink2)
			ui.Spacer(c)
			if glyph(c, p, iconClose, tr("关闭"), "Esc", false, false, true) {
				d.open = false
			}
		})
		ui.Box(c).Height(1).Background(p.line)
		body := ui.Row(c).Grow(1).AlignItems(ui.Stretch)
		if w < 670 {
			body.Column()
		}
		body.Children(func() {
			if w >= 670 {
				ui.Column(c).Width(188).Padding(12, 9).Gap(3).Background(p.subtle).Children(func() {
					for i, item := range items {
						label := tr(item.title)
						b := assets.Control(c).Label(label).Justify(ui.Start).Gap(9).Height(34).Radius(7).Padding(0, 10).AlignItems(ui.Center)
						fg := p.ink2
						if i == d.section {
							b.Background(p.active)
							fg = p.brand
						} else if b.Hovered() {
							b.Background(p.hover)
						}
						b.Children(func() {
							assets.Inline(c, item.icon).TextColor(fg)
							ui.Text(c, label).FontSize(13).TextColor(fg).SingleLine().Shrink(1).Tooltip(label)
						})
						if b.Clicked() {
							m.settingsSection(i)
						}
					}
				})
			} else {
				ui.Row(c).Padding(6, 12).Children(func() {
					var opts []option
					for _, item := range items {
						opts = append(opts, option{item.title, tr(item.title)})
					}
					choose(c, items[d.section].title, opts, func(key string) {
						for i := range items {
							if items[i].title == key {
								m.settingsSection(i)
							}
						}
					})
				})
			}
			ui.Column(c).Grow(1).Basis(0).Padding(14, 16).Gap(10).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, tr(items[d.section].title)).FontSize(16).FontWeight(600).Grow(1)
					switch d.section {
					case settingsCLI:
						m.actionButton(c, p, tr("重新扫描"), iconScan, false, m.scanning, m.ScanAgents)
					case settingsApps:
						m.actionButton(c, p, tr("重新扫描"), iconScan, false, d.scanning, m.findApps)
					case settingsHome:
						m.actionButton(c, p, tr("成员与设置"), iconForward, false, false, func() {
							d.open, m.palPane, m.accounts = false, false, false
							m.page, m.compactCatalog = pageProvider, w < 740
						})
					}
				})
				if d.section == settingsCLI || d.section == settingsAPI {
					singleInput(c.Key(items[d.section].title), &d.query, m.currentDensity(), p).Placeholder(tr("选择供应商或成员连接")).Label(tr("选择供应商或成员连接"))
				}
				ui.Scroll(c.Key(d.section)).Grow(1).Children(func() {
					assets.Enter(c, ui.Column(c)).Gap(6).Children(func() {
						m.settingsContent(c, p)
					})
				})
			})
		})
	})
}

func (m *Model) settingsContent(c *ui.Context, p paint) {
	d := &m.prefs
	tr := func(k string) string { return locale.T(c, k) }
	note := func(value string) {
		ui.Text(c, value).FontSize(12).LineHeight(1.4).TextColor(p.ink2)
	}
	row := func(label, detail, badge, providerID string, icon *ui.SVG, cli bool, action func()) {
		b := assets.Control(c).Label(label).Padding(9, 10).Gap(10).Radius(9).AlignItems(ui.Center).Border(1, p.line)
		if b.Hovered() {
			b.Background(p.hover)
		}
		b.Children(func() {
			if icon != nil {
				assets.Symbol(c, icon).TextColor(p.brand)
			} else {
				assets.ProviderMark(c, providerID, cli, 28)
			}
			ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
				ui.Text(c, label).FontSize(13).FontWeight(600).SingleLine().Tooltip(label)
				if detail != "" {
					ui.Text(c, detail).FontSize(12).SingleLine().Tooltip(detail).TextColor(p.ink2)
				}
			})
			if badge != "" {
				ui.Text(c, badge).FontSize(12).TextColor(p.brand).MaxWidth(118).SingleLine().Tooltip(badge)
			}
			assets.Inline(c, iconForward).TextColor(p.ink3)
		})
		if b.Clicked() {
			action()
		}
	}
	if d.notice != "" {
		note(tr(d.notice))
	}
	switch d.section {
	case settingsLearning:
		d.lesson.Show(c, m.learningView(), false, m.learningBusy(), func(a learning.Action) {
			d.notice = ""
			if err := m.learningAction(a, c.Locale()); err != nil {
				d.notice = err.Error()
			}
		})
	case settingsHome:
		m.connectionChoices(c, p)
		ui.Box(c).Height(1).Margin(7, 0).Background(p.line)
		scene := m.appearance.landscape()
		ui.Column(c).Radius(10).Border(1, p.line).Clip().Children(func() {
			for i, shortcut := range []struct {
				label, detail string
				icon          *ui.SVG
				open          *bool
			}{
				{"主题", scene.Name, iconPalette, &m.themeOpen},
				{"布局", m.currentDensity().label(), iconPanels, &m.layout.open},
				{"设备连接", "", iconDevices, &m.sharing.open},
			} {
				if i > 0 {
					ui.Box(c).Height(1).Background(p.line)
				}
				b := assets.Control(c).Label(tr(shortcut.label)).Height(38).Padding(0, 12).Gap(10).AlignItems(ui.Center)
				if b.Hovered() || b.FocusWithin() {
					b.Background(p.hover)
				}
				b.Children(func() {
					assets.PressIcon(c, b, shortcut.icon).TextColor(p.ink2)
					ui.Text(c, tr(shortcut.label)).FontSize(13).Grow(1).Basis(0).SingleLine()
					if i == 0 {
						ui.Image(c, scene.Art).Size(66, 23).Fit(ui.Contain)
					}
					if shortcut.detail != "" {
						ui.Text(c, tr(shortcut.detail)).FontSize(12).TextColor(p.ink2).MaxWidthPercent(34).SingleLine()
					}
					assets.Inline(c, iconForward).TextColor(p.ink3)
				})
				if b.Clicked() {
					d.open = false
					*shortcut.open = true
				}
			}
		})
		ui.Column(c).Padding(5, 10).Children(func() { m.habits.Controls(c, false) })
		if len(m.own) > 0 {
			note(tr("我的 Pal"))
		}
		for _, a := range m.own {
			id, detail, state := a.ProviderID, a.ModelID, tr("已配置")
			if a.ExecKind == "cli" {
				id, detail = a.ExecCLI, a.ExecCLI
			}
			if a.Disabled {
				state = tr("停用")
			}
			row(a.Name(), detail, state, id, nil, a.ExecKind == "cli", func() {
				m.loadEdit(a.ID)
				m.page, m.settingsTab, m.compactCatalog = pageProvider, 1, false
				d.open, m.accounts, m.palPane = false, false, true
			})
		}
	case settingsAPI:
		terms := assets.SearchTerms(d.query)
		count := 0
		for _, src := range sources {
			r := provider.Preset(src.key)
			name := tr(src.label)
			if !terms.Matches(name, src.key, r.Base, r.KeyEnv) {
				continue
			}
			count++
			badge := r.Protocol
			if r.KeyEnv != "" && os.Getenv(r.KeyEnv) != "" {
				badge = tr("已配置")
			}
			row(name, r.Base, badge, src.key, nil, false, func() { m.setupSource(src.key, name, false) })
		}
		if count == 0 {
			note(tr("没有匹配项，可在接入页手填模型 ID。"))
			m.actionButton(c, p, tr("自定义端点"), iconPlus, false, false, func() { m.setupSource("custom", tr("自定义端点"), false) })
		}
	case settingsCLI:
		if m.scanning {
			note(tr("检查中…"))
		}
		note(tr("在终端登录，订阅权限与费用由 CLI 决定。"))
		terms := assets.SearchTerms(d.query)
		matches := 0
		for _, installed := range []bool{true, false} {
			for _, spec := range discover.Known() {
				a, ok := m.local(spec.ID)
				present := ok && a.Status != discover.Missing
				if present != installed || !terms.Matches(spec.Name, spec.ID, a.BinaryPath) {
					continue
				}
				matches++
				badge, detail := tr("未安装"), spec.ID
				if present {
					badge, detail = tr(statusLabel(a.Status)), a.BinaryPath
				} else if m.scanning {
					badge = tr("检查中…")
				}
				row(spec.Name, detail, badge, spec.ID, nil, true, func() { m.setupSource(spec.ID, spec.Name, true) })
			}
		}
		if matches == 0 {
			note(tr("没有匹配项"))
		}
	case settingsApps:
		note(tr("仅打开应用，不传递对话或密钥。"))
		if d.scanning {
			note(tr("检查中…"))
		} else if len(d.apps) == 0 {
			note(tr("未安装") + " · Cursor / Visual Studio Code / Antigravity / Zed")
		}
		for _, app := range d.apps {
			row(app.Name, app.Path, tr("打开应用"), "", iconPanels, false, func() {
				d.notice = ""
				if app.Launch() != nil {
					d.notice = "找不到可执行文件"
				}
			})
		}
	case settingsVersion:
		d.updates.View(c, "woody", false, brandMark)
	}
}

// Both entry points use the same names, examples and destination.
func (m *Model) connectionChoices(c *ui.Context, p paint) {
	ui.Row(c).Gap(9).Wrap().Children(func() {
		for _, choice := range []struct {
			section         int
			title, examples string
			icon            *ui.SVG
		}{
			{settingsCLI, "本机 CLI", "Codex · Claude Code · ACP", iconAgentLocal},
			{settingsAPI, "模型 API", "OpenAI · Anthropic · Ollama", iconKey},
		} {
			label := locale.T(c, choice.title)
			b := assets.Control(c).Label(label).Tooltip(choice.examples).Grow(1).Basis(206).Shrink(1).Padding(8, 10).AlignItems(ui.Center).Gap(9).Radius(10).Background(p.canvas).InsetShadow(0, 0, 0, 1, p.line)
			if b.Hovered() || b.FocusWithin() {
				b.Background(p.hover).InsetShadow(0, 0, 0, 1, p.brand.Alpha(.45))
			}
			b.Children(func() {
				ui.Box(c).Size(30, 30).Radius(8).Center().Background(p.active).Children(func() {
					assets.PressIcon(c, b, choice.icon).TextColor(p.brand)
				})
				ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
					ui.Text(c, label).FontSize(13).FontWeight(600).SingleLine()
					ui.Text(c, choice.examples).FontSize(12).TextColor(p.ink2).SingleLine()
				})
				assets.Inline(c, iconForward).TextColor(p.ink3)
			})
			if b.Clicked() {
				m.openPreferences(choice.section)
			}
		}
	})
}
