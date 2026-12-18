package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/agent"
	"woody/internal/app/assets"
	"woody/internal/locale"
)

// providerPage is the models.dev catalog beside the prompt editor.
func (m *Model) providerPage(c *ui.Context, p paint) {
	w, _ := c.Size()
	_, _, ratio := frameFor(w)
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
		bar := &m.panels().Left
		width := bar.Extent(min(416, w*ratio), 300, w-418)
		if w < 740 || bar.Hidden {
			if m.compactCatalog {
				ui.Column(c).Grow(1).Background(p.canvas).Children(func() { m.catalogPane(c, p, w) })
				return
			}
			width = 0
		} else {
			m.compactCatalog = false
		}
		if width > 0 {
			ui.Column(c).Width(width).Background(p.canvas).
				BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() {
				m.catalogPane(c, p, width)
				bar.Grip(c, locale.T(c, "成员与目录"), true, 1, width, 300, w-418, m.saveLayout)
			})
		}
		ui.Column(c).Grow(1).Basis(0).Background(p.canvas).Padding(0, max(0, (w-width-820)/2)).Children(func() { m.promptPane(c, p, min(820, w-width), width == 0) })
	})
}

func (m *Model) catalogPane(c *ui.Context, p paint, width float32) {
	modelCount := fmt.Sprintf(locale.T(c, "共 %d 个模型"), len(m.filtered))
	m.subHeader(c, p, false, func() {
		if m.compactCatalog {
			if glyph(c, p, iconBack, locale.T(c, "返回"), locale.T(c, "返回")+" · Esc", false, false, true) {
				m.compactCatalog = false
			}
		} else if glyph(c, p, iconBack, locale.T(c, "返回工作区"), locale.T(c, "返回工作区 · Esc"), false, false, true) {
			m.page = pageDM
		}
		pickTab := func(ic *ui.SVG, key string, active bool) bool {
			name := locale.T(c, key)
			if width < 398 {
				return glyph(c, p, ic, name, name, active, false, true)
			}
			return tab(c, p, ic, name, active)
		}
		if pickTab(iconRepo, "模型目录", !m.palPane && !m.accounts) {
			m.palPane, m.accounts = false, false
		}
		if tab(c, p, iconKey, locale.T(c, "订阅"), m.accounts) {
			m.palPane, m.accounts = false, true
		}
		if pickTab(iconGroup, "我的 Pal", m.palPane) {
			m.accounts = false
			m.palPane = true
		}
	})
	if m.accounts && !m.palPane {
		m.accountPane(c, p)
		return
	}
	if m.palPane {
		m.accounts = false
		m.palList(c, p)
		return
	}
	ui.Column(c).Padding(16, columnPadX, 0, columnPadX).Gap(p.spacing * 1.5).Children(func() {
		formField(c, p, locale.T(c, "搜索模型"), "", func() {
			if singleInput(c, &m.modelQuery, m.currentDensity(), p).Placeholder(locale.T(c, "例如 claude / gemini")).Changed() {
				m.refilter()
			}
		})
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			opts := []option{{"", locale.T(c, "全部供应商")}}
			for _, id := range m.ProviderIDs() {
				opts = append(opts, option{id, id})
			}
			choose(c, m.providerPick, opts, func(id string) { m.providerPick = id; m.refilter() })
			if m.expandedSlots {
				for _, mode := range modalities {
					m.modalityChip(c, p, mode)
				}
			}
		})
		if len(m.filtered) == 0 {
			ui.Text(c, locale.T(c, "没有匹配项，可在接入页手填模型 ID。")).FontSize(12).TextColor(p.ink2)
		}
	})
	m.modelList(c, p)
	m.footer(c, p, func() {
		ui.Text(c, locale.T(c, m.catalogNote)).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
		ui.Text(c, modelCount).FontSize(12).TextColor(p.ink3).SingleLine()
	})
}

func (m *Model) modalityToggle(c *ui.Context, p paint, mode string) {
	btn := assets.Control(c)
	btn.Height(26).Padding(0, 8).Center().Radius(7)
	if m.editMods[mode] {
		btn.Background(p.primaryBg)
		btn.Children(func() { ui.Text(c, locale.T(c, mode)).FontSize(12).TextColor(p.onPrimary).SingleLine() })
	} else {
		btn.Border(1, p.lineStrong)
		btn.Children(func() { ui.Text(c, locale.T(c, mode)).FontSize(12).SingleLine() })
	}
	if btn.Clicked() {
		if m.editMods == nil {
			m.editMods = map[string]bool{}
		}
		m.editMods[mode] = !m.editMods[mode]
	}
}

func (m *Model) modalityChip(c *ui.Context, p paint, mode string) {
	btn := assets.Control(c)
	btn.Height(26).Padding(0, 8).Center().Radius(7)
	label := locale.T(c, mode)
	if m.route[mode] != "" {
		label = locale.T(c, mode) + locale.T(c, " 已设")
	}
	if m.routeFocus == mode {
		btn.Background(p.primaryBg)
		btn.Children(func() { ui.Text(c, label).FontSize(12).TextColor(p.onPrimary).SingleLine() })
	} else {
		btn.Border(1, p.lineStrong)
		btn.Children(func() { ui.Text(c, label).FontSize(12).SingleLine() })
	}
	if btn.Clicked() {
		m.routeFocus = mode
	}
}

// modelList virtualizes the catalog. The cache holds ten thousand models;
// only the rows in view are built.
func (m *Model) modelList(c *ui.Context, p paint) {
	rows := m.filtered
	m.modelState.Key = func(i int) any { return rows[i].ProviderID + "/" + rows[i].ModelID }
	ui.List(c, &m.modelState, len(rows)).Grow(1).Padding(0, 0, 16, 0).Rows(func(row ui.ListRow) {
		r := rows[row.Index]
		chosen := m.editExecKind != "cli" && r.ProviderID == m.editProvider && r.ModelID == m.editModel
		line := assets.Control(row.Context)
		line.MarginX(8).Padding(6, 9).Gap(8).Radius(7).AlignItems(ui.Center)
		if chosen {
			line.Background(p.active)
		} else if line.Hovered() {
			line.Background(p.hover)
		}
		line.Children(func() {
			if chosen {
				ui.Box(row.Context).Width(2.5).Radius(999).Background(p.brand).Absolute().Left(0).Top(0).Bottom(0)
			}
			assets.ProviderMark(row.Context, r.ProviderID, false, 28)
			ui.Column(row.Context).Gap(1).Grow(1).Children(func() {
				ui.Row(row.Context).Gap(6).Children(func() {
					ui.Text(row.Context, r.ModelName).FontSize(13).Bold().SingleLine().Shrink(1)
					ui.Text(row.Context, r.ProviderName).FontSize(12).TextColor(p.ink3).SingleLine()
				})
				p.fonts.Monospace(ui.Text(row.Context, r.ModelID)).FontSize(11).TextColor(p.ink2).SingleLine()
			})
			if chosen {
				assets.Symbol(row.Context, iconReady).TextColor(p.brand)
			}
		})
		if line.Clicked() {
			m.PickModel(r)
			m.compactCatalog = false
		}
	})
}

func (m *Model) promptPane(c *ui.Context, p paint, width float32, compact bool) {
	m.subHeader(c, p, false, func() {
		if compact {
			name := locale.T(c, "成员与目录")
			if tab(c, p, iconRepo, name, false) {
				m.compactCatalog = true
			}
			tw, _ := c.MeasureText(640, ui.Span{Font: c.Theme().Font, Size: 12, Text: name})
			width -= tw + 44
		}
		tabs := []struct {
			title string
			ic    *ui.SVG
		}{{locale.T(c, "成员资料"), iconGroup}, {locale.T(c, "接入"), iconKey}, {locale.T(c, "提示词"), iconPrompt}, {locale.T(c, "外观"), iconPalette}}
		needed := float32(2*columnPadX + 40)
		for _, item := range tabs {
			tw, _ := c.MeasureText(640, ui.Span{Font: c.Theme().Font, Size: 12, Text: item.title})
			needed += tw + 44
		}
		for i, item := range tabs {
			active := m.settingsTab == i
			clicked := false
			if needed > width && !active {
				clicked = glyph(c, p, item.ic, item.title, item.title, false, false, true)
			} else {
				clicked = tab(c, p, item.ic, item.title, active)
			}
			if clicked {
				m.settingsTab = i
			}
		}
		ui.Box(c).Grow(1)
		if glyph(c, p, iconPlus, locale.T(c, "新建成员"), locale.T(c, "新建 Pal"), false, false, true) {
			m.NewProvider()
		}
	})
	ui.Scroll(c).Grow(1).Children(func() {
		assets.Change(c, ui.Column(c).Padding(columnPadX, columnPadX).Gap(formFieldGroupGap), struct {
			Tab                         int
			Member, Provider, CLI, Kind string
		}{m.settingsTab, m.editingID, m.editProvider, m.editExecCLI, m.editExecKind}).Children(func() {
			if m.saveNotice != "" {
				tone := "good"
				if m.saveFailed {
					tone = "bad"
				}
				banner(c, p, tone, m.saveNotice, "")
			}
			if m.settingsTab != 0 {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					name := m.editName
					if name == "" {
						name = locale.T(c, "新成员")
					}
					m.avatarBadge(c, p, m.editAvatarID, m.editingID, 26, avatarInitial(name), p.brand)
					ui.Text(c, name).Bold().Grow(1).SingleLine()
					if m.editExecKind == "cli" {
						pill(c, "CLI · "+m.editExecCLI, p.brand, p.active, p.active)
					} else {
						pill(c, "API · "+m.editProvider, p.brand, p.active, p.active)
					}
				})
			}
			switch m.settingsTab {
			case 1:
				m.gateway(c, p)
				return
			case 3:
				m.appearanceSection(c, p)
				return
			case 0:
				ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						ui.Text(c, locale.T(c, "成员名称")).FontSize(12.5).Bold()
						singleInput(c, &m.editName, m.currentDensity(), p).Placeholder(locale.T(c, "例如 reviewer"))
					})
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						ui.Text(c, locale.T(c, "角色 · 选填")).FontSize(12.5).Bold()
						singleInput(c, &m.editRole, m.currentDensity(), p).Placeholder(locale.T(c, "例如 代码审查"))
					})
				})
				m.palSource(c, p)
				ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
					m.avatarBadge(c, p, m.editAvatarID, m.editingID, 36, avatarInitial(m.editName), p.brand)
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						name := m.editName
						if name == "" {
							name = locale.T(c, "新 Pal")
						}
						ui.Text(c, name).Bold().SingleLine()
						role := m.editRole
						if role == "" {
							role = locale.T(c, "通用工程成员")
						}
						ui.Text(c, role).FontSize(12).TextColor(p.ink2).SingleLine()
					})
					choose(c, "", templateOptions(c, locale.T(c, "快速设置角色…")), func(role string) { m.quickRole(c, role) })
				})
				if m.editPrompt != "" {
					ui.Column(c).Padding(14).Radius(12).Border(1, p.line).Gap(6).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
							ui.Text(c, locale.T(c, "工作方式")).Bold().FontSize(12).TextColor(p.ink2).Grow(1)
							if glyph(c, p, iconPrompt, locale.T(c, "编辑提示词"), locale.T(c, "编辑提示词"), false, false, true) {
								m.settingsTab = 2
							}
						})
						ui.Text(c, limited(m.editPrompt, 126)).FontSize(13).TextColor(p.ink)
					})
				}
				disclosure(c, p, iconTune, locale.T(c, "个性、技能与头像"), &m.details)
				if !m.details {
					return
				}
				ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						ui.Text(c, locale.T(c, "人格 / 行为说明")).FontSize(12.5).Bold()
						singleInput(c, &m.editPersonality, m.currentDensity(), p).Placeholder(locale.T(c, "例如 严谨、直接、先验证再下结论"))
					})
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						ui.Text(c, locale.T(c, "技能标签（逗号分隔）")).FontSize(12.5).Bold()
						singleInput(c, &m.editSkills, m.currentDensity(), p).Placeholder(locale.T(c, "例如 go, review, tests"))
					})
				})
				ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						ui.Text(c, locale.T(c, "头像")).FontSize(12.5).Bold()
						// Collapsed by default: one 48dp preview strip. The
						// always-open 30-piece grid pushed 绑定模型 and the
						// system prompt off the first screen at 1280 (Peter's
						// settings audit, P0-3).
						ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
							m.avatarBadge(c, p, m.editAvatarID, m.editingID, 44, avatarInitial(m.editName), p.brand)
							ui.Column(c).Gap(2).Children(func() {
								label := locale.T(c, m.avatarPickLabel())
								ui.Text(c, label).FontSize(12).TextColor(p.ink).SingleLine()
								if id := m.editAvatarID; id != "" {
									if meta, ok := AvatarMeta(id); ok {
										ui.Text(c, meta.Pack+" / "+meta.Slug).FontSize(11).TextColor(p.ink3).SingleLine()
									} else {
										ui.Text(c, locale.T(c, "未知 ID")).FontSize(11).TextColor(p.ink3).SingleLine()
									}
								} else {
									ui.Text(c, locale.T(c, "各设备显示相同图标")).FontSize(11).TextColor(p.ink3).SingleLine()
								}
							})
							ui.Box(c).Grow(1)
							pick := assets.Control(c)
							pick.Height(30).Padding(0, 10).Radius(p.radius).Gap(6).Border(1, p.lineStrong).AlignItems(ui.Center)
							if m.avatarPickerOpen {
								pick.Background(p.subtle)
							}
							pick.Children(func() {
								ui.Text(c, locale.T(c, "更换头像")).FontSize(12).SingleLine()
								assets.Inline(c, iconDown).TextColor(p.ink3)
							})
							if pick.Clicked() {
								m.avatarPickerOpen = !m.avatarPickerOpen
							}
							if m.editAvatarID != "" {
								reset := assets.Control(c)
								reset.Height(30).Padding(0, 10).Radius(p.radius).Border(1, p.lineStrong).AlignItems(ui.Center)
								reset.Children(func() { ui.Text(c, locale.T(c, "恢复自动")).FontSize(12).SingleLine() })
								if reset.Clicked() {
									m.editAvatarID = ""
								}
							}
						})
						if m.avatarPickerOpen {
							ui.Column(c).Gap(8).Padding(8).Radius(8).Background(p.subtle).Children(func() {
								ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
									m.avatarPackChip(c, p, "", locale.T(c, "全部"))
									packs := avatarPacks()
									for _, pack := range packs {
										m.avatarPackChip(c, p, pack, pack)
									}
								})
								for i := 0; i < len(AvatarIDs()); i += 6 {
									ui.Row(c).Gap(6).Children(func() {
										for j := 0; j < 6 && i+j < len(AvatarIDs()); j++ {
											id := AvatarIDs()[i+j]
											if m.avatarPackFilter != "" {
												if meta, ok := AvatarMeta(id); !ok || meta.Pack != m.avatarPackFilter {
													continue
												}
											}
											pick := assets.Control(c)
											pick.Size(32, 32).Radius(8).Padding(2).Center()
											if m.editAvatarID == id {
												pick.Background(p.active).Border(2, p.brand)
											}
											pick.Children(func() {
												m.avatarBadge(c, p, id, id, 28, "?", p.ink2)
											})
											if pick.Clicked() {
												m.editAvatarID = id
											}
										}
									})
								}
							})
						}
						ui.Text(c, locale.T(c, "30 款离线头像（Winkfold，MIT，随项目附带 LICENSE/NOTICE）。未知 ID 显示通用首字母头像。")).FontSize(11).TextColor(p.ink3)
					})
				})
				if m.editExecKind != "cli" {
					m.dispatchChip(c, p, locale.T(c, "更多模态设置"), m.expandedSlots, func() { m.expandedSlots = !m.expandedSlots; m.routeFocus = "LLM" })
					if m.expandedSlots {
						ui.Row(c).Gap(p.spacing).Wrap().Children(func() {
							for _, mode := range modalities {
								m.modalityToggle(c, p, mode)
							}
						})
						m.routeSlots(c, p)
					}
				}
				return
			}
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				sectionLabel(c, p, locale.T(c, "系统提示词"))
				ui.Box(c).Grow(1)
				m.actionButton(c, p, locale.T(c, "预览提示词"), iconPrompt, false, false, func() { m.previewMode = 0; m.promptPreview = true })
			})
			ui.Text(c, locale.T(c, "保存后应用于询问、规划、群聊与执行。Woody 会根据阶段附加权限与交付要求。")).FontSize(12).TextColor(p.ink3)
			ui.Row(c).Children(func() {
				choose(c, "", templateOptions(c, locale.T(c, "追加职责模板…")), func(label string) {
					body := locale.T(c, templateBody(label))
					if !strings.Contains(m.editPrompt, body) {
						m.editPrompt = strings.TrimSpace(m.editPrompt + "\n" + body)
					}
				})
			})
			ui.TextArea(c, &m.editPrompt).MinHeight(140).Placeholder(locale.T(c, "点击上方职责追加到现有内容，或写下你的项目约定与验收标准"))
			if m.editExecKind != "cli" {
				disclosure(c, p, iconTest, locale.T(c, "对比提示词效果"), &m.showCompare)
				if m.showCompare {
					m.comparison(c, p)
				}
			}
		})
	})
	m.footer(c, p, func() {
		if glyph(c, p, iconTrash, locale.T(c, "删除"), locale.T(c, "删除 Pal"), false, m.editingID == "", true) {
			m.AskDelete()
		}
		if m.editingID != "" {
			label := locale.T(c, "停用")
			if m.editDisabled {
				label = locale.T(c, "启用")
			}
			enable := label
			if glyph(c, p, iconStop, enable, enable+" Pal", m.editDisabled, false, true) {
				m.SetAgentDisabled(!m.editDisabled)
			}
		}
		ui.Box(c).Grow(1)
		m.actionButton(c, p, locale.T(c, "仅保存"), iconSave, false, false, m.SaveProvider)
		m.brandButton(c, p, locale.T(c, "保存并开启对话"), !m.canSwitchRepo(), func() {
			m.SaveProvider()
			if m.editingID != "" && !m.saveFailed {
				m.SelectAgent("provider:" + m.editingID)
				m.page = pageDM
			}
		})
	})
}

func (m *Model) avatarPickLabel() string {
	if id := m.editAvatarID; id != "" {
		if meta, ok := AvatarMeta(id); ok {
			return meta.Pack + " / " + meta.Slug + " · " + meta.Name
		}
		return "未知的头像 ID，显示通用首字母头像"
	}
	return "自动图标"
}

// avatarPackChip is one Winkfold pack filter of the expanded avatar grid.
func (m *Model) avatarPackChip(c *ui.Context, p paint, pack, label string) {
	chip := assets.Control(c)
	chip.Padding(2, 8).Radius(999).AlignItems(ui.Center)
	if m.avatarPackFilter == pack {
		chip.Background(p.primaryBg)
		chip.Children(func() { ui.Text(c, label).FontSize(11).TextColor(p.onPrimary).SingleLine() })
	} else {
		chip.Border(1, p.lineStrong)
		chip.Children(func() { ui.Text(c, label).FontSize(11).TextColor(p.ink2).SingleLine() })
	}
	if chip.Clicked() {
		m.avatarPackFilter = pack
	}
}

func (m *Model) appearanceSection(c *ui.Context, p paint) {
	sectionLabel(c, p, locale.T(c, "外观与密度"))
	ui.Row(c).Children(func() {
		m.actionButton(c, p, locale.T(c, "自然主题"), iconPalette, false, false, func() { m.themeOpen = true })
	})
	ui.Row(c).Gap(8).Children(func() {
		for _, d := range []density{densityCompact, densityStandard, densityComfortable} {
			d := d
			btn := assets.Control(c)
			btn.Height(30).Padding(0, 12).Center().Radius(8)
			if m.density == d {
				btn.Background(p.primaryBg)
				btn.Children(func() { ui.Text(c, locale.T(c, d.label())).FontSize(12).TextColor(p.onPrimary) })
			} else {
				btn.Border(1, p.lineStrong)
				btn.Children(func() { ui.Text(c, locale.T(c, d.label())).FontSize(12) })
			}
			if btn.Clicked() {
				m.setDensity(d)
			}
		}
	})
}

// comparison runs the same task twice, default prompt against the custom one,
// and shows the two answers side by side.
func (m *Model) comparison(c *ui.Context, p paint) {
	ui.Column(c).Gap(p.spacing).Padding(p.spacing * 2).Radius(10).
		Background(p.subtle).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			assets.Inline(c, iconPrompt)
			ui.Text(c, locale.T(c, "提示词对照")).Bold()
		})
		ui.Text(c, locale.T(c, "使用相同的只读询问对比默认规则和成员偏好。将发起两次模型请求，可能计费。")).
			FontSize(12).TextColor(p.ink2)
		running := m.compareOff.Running || m.compareOn.Running
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			singleInput(c, &m.compareTask, m.currentDensity(), p).Grow(1).Placeholder(locale.T(c, "例如，审查一个允许空密码的登录接口，说明风险与验证方法"))
			m.actionButton(c, p, locale.T(c, "运行对照"), nil, true, running, m.RunComparison)
		})
		ui.Row(c).Gap(p.spacing * 2).AlignItems(ui.Stretch).Children(func() {
			m.compareCard(c, p, locale.T(c, "默认提示词"), m.compareOff)
			m.compareCard(c, p, locale.T(c, "自定义提示词"), m.compareOn)
		})
	})
}

func (m *Model) compareCard(c *ui.Context, p paint, title string, r promptRun) {
	ui.Column(c).Grow(1).Gap(p.spacing / 2).Padding(p.spacing * 1.5).Radius(p.radius).
		Background(p.canvas).Children(func() {
		ui.Text(c, title).FontSize(12).Bold()
		switch {
		case r.Running:
			ui.Text(c, locale.T(c, "调用中…")).FontSize(12).TextColor(p.ink2)
		case r.Error != "":
			ui.Text(c, r.Error).FontSize(12).TextColor(p.red)
		case r.Text == "" && r.Millis == 0:
			ui.Text(c, locale.T(c, "还没跑过")).FontSize(12).TextColor(p.ink3)
		default:
			ui.Text(c, oneLine(r.Text)).FontSize(12)
			ui.Row(c).Gap(6).Children(func() {
				countText(c, fmt.Sprintf("%d ms", r.Millis), p.ink3)
				if r.Marker {
					pill(c, locale.T(c, "标记出现"), p.green, p.greenBg, p.greenEdge)
				}
			})
			if r.Endpoint != "" {
				ui.Text(c, r.Endpoint).FontSize(11).TextColor(p.ink3)
			}
		}
	})
}

func (m *Model) routeSlots(c *ui.Context, p paint) {
	sectionLabel(c, p, locale.T(c, "五模态默认路由"))
	ui.Text(c, locale.T(c, "点左侧模态后再点模型即可写入。VLM、Omni、生图、生视频只保存槽位，真实调用尚未实现。")).FontSize(11).TextColor(p.ink3)
	// 2-column compact grid to save vertical space (v5.1 audit fix).
	for i := 0; i < len(modalities); i += 2 {
		ui.Row(c).Gap(8).Children(func() {
			for j := 0; j < 2 && i+j < len(modalities); j++ {
				mode := modalities[i+j]
				value := locale.T(c, "未设置")
				if got := m.route[mode]; got != "" {
					value = got
				}
				modeCopy, valueCopy := mode, value
				ui.Column(c).Grow(1).Padding(8, 10).Gap(2).Radius(8).Background(p.subtle).Border(1, p.line).Children(func() {
					ui.Text(c, locale.T(c, modeCopy)).FontSize(11).Bold().TextColor(p.ink2).SingleLine()
					ui.Text(c, valueCopy).Font(p.fonts.Mono()).FontFeatures("tnum").FontSize(11).SingleLine()
				})
			}
			if i+1 >= len(modalities) {
				ui.Box(c).Grow(1)
			}
		})
	}
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 240 {
		return s[:240]
	}
	return s
}

func (m *Model) promptSample() string {
	role := m.editorPrompt()
	if m.previewMode >= 7 {
		return agent.RelayPrompt(role, m.previewMode == 8)
	}
	if m.previewMode == 5 {
		return agent.DiscussionPrompt(role, m.editName, "")
	}
	if m.previewMode == 6 {
		return agent.DiscussionPrompt(role, m.editName, "close")
	}
	if m.previewMode < 2 {
		return agent.ReadPrompt(role, m.previewMode == 1)
	}
	req := agent.Request{Role: role, Verification: m.verify, Description: "〈本轮用户请求〉", SystemPrompt: "〈经用户选择的参考资料〉", Revision: m.previewMode == 3}
	if m.previewMode == 4 {
		req.Assignment = "〈子任务编号及写入范围〉"
		req.SystemPrompt = "〈工作组目标、方案与依赖交接〉"
	}
	return agent.WorkPrompt(req)
}

func (m *Model) promptDialog(c *ui.Context, p paint) {
	if !m.promptPreview {
		return
	}
	ui.DialogBase(c, &m.promptPreview, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(back, panel, p, 656)
		ui.Text(c, locale.T(c, "提示词预览")).Bold().FontSize(18)
		ui.Row(c).Gap(6).Wrap().Children(func() {
			for i, label := range []string{locale.T(c, "询问"), locale.T(c, "规划"), locale.T(c, "执行"), locale.T(c, "审查返修"), locale.T(c, "协作交接"), locale.T(c, "群聊"), locale.T(c, "主持总结"), locale.T(c, "接力规划"), locale.T(c, "接力复核")} {
				m.dispatchChip(c, p, label, m.previewMode == i, func() { m.previewMode = i })
			}
		})
		ui.Text(c, locale.T(c, "本地预览使用当前编辑内容。任务与引用以占位文字显示，不会调用模型。")).FontSize(12).TextColor(p.ink2)
		_, h := c.Size()
		ui.Scroll(c).MaxHeight(min(380, h-280)).Children(func() {
			ui.Column(c).Padding(14).Radius(10).Background(p.subtle).Children(func() {
				ui.Text(c, m.promptSample()).FontSize(14)
			})
		})
		m.actionButton(c, p, locale.T(c, "关闭"), nil, true, false, func() { m.promptPreview = false })
	})
}
