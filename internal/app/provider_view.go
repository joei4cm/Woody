package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/agent"
	"woody/internal/provider"
)

// providerPage is the models.dev catalog beside the prompt editor.
func (m *Model) providerPage(c *ui.Context, p paint) {
	w, _ := c.Size()
	_, _, ratio := frameFor(w)
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(w*ratio).Background(p.canvas).
			BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.catalogPane(c, p) })
		ui.Column(c).Grow(1).Background(p.canvas).Children(func() { m.promptPane(c, p) })
	})
}

func (m *Model) catalogPane(c *ui.Context, p paint) {
	if m.modelCountLabel == "" || m.modelCountValue != len(m.filtered) {
		m.modelCountValue = len(m.filtered)
		m.modelCountLabel = fmt.Sprintf("共 %d 个模型", m.modelCountValue)
	}
	m.subHeader(c, p, true, func() {
		back := ui.ButtonBase(c)
		back.Padding(2, 4).Radius(6).Gap(4).AlignItems(ui.Center)
		back.Children(func() {
			ui.Text(c, "← 返回工作区").FontSize(12).TextColor(p.ink2).SingleLine()
		})
		if back.Clicked() {
			m.page = pageDM
		}
		ui.Text(c, "(Esc)").FontSize(11).TextColor(p.ink3).SingleLine()
		ui.Box(c).Width(1).Height(16).Background(p.line)
		ui.Text(c, "模型目录").Bold().SingleLine()
	})
	ui.Column(c).Padding(16, columnPadX, 0, columnPadX).Gap(p.spacing * 1.5).Children(func() {
		formField(c, p, "搜索模型", "", func() {
			if singleInput(c, &m.modelQuery, m.currentDensity(), p).Placeholder("例如 claude / gemini").Changed() {
				m.refilter()
			}
		})
		ui.Row(c).Gap(p.spacing).Wrap().Children(func() {
			m.filterChip(c, p, "", "全部")
			for _, id := range m.ProviderIDs() {
				if id == "anthropic" || id == "openai" || id == "google" || id == "deepseek" {
					m.filterChip(c, p, id, id)
				}
			}
			ui.Box(c).Grow(1)
			countText(c, fmt.Sprintf("%d", len(m.filtered)), p.ink3)
		})
		ui.Text(c, "选择模型后核对协议与密钥。当前仅支持文本与文件工具。").FontSize(11).TextColor(p.ink3)
		ui.Row(c).Gap(p.spacing).Wrap().Children(func() {
			for _, mode := range modalities {
				m.modalityChip(c, p, mode)
			}
		})
	})
	m.modelList(c, p)
	m.footer(c, p, func() {
		ui.Text(c, m.catalogNote).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
		ui.Text(c, m.modelCountLabel).FontSize(12).TextColor(p.ink3).SingleLine()
	})
}

func (m *Model) modalityToggle(c *ui.Context, p paint, mode string) {
	btn := ui.ButtonBase(c)
	btn.Height(26).Padding(0, 8).Center().Radius(7)
	if m.editMods[mode] {
		btn.Background(p.primaryBg)
		btn.Children(func() { ui.Text(c, mode).FontSize(12).TextColor(p.onPrimary).SingleLine() })
	} else {
		btn.Border(1, p.lineStrong)
		btn.Children(func() { ui.Text(c, mode).FontSize(12).SingleLine() })
	}
	if btn.Clicked() {
		if m.editMods == nil {
			m.editMods = map[string]bool{}
		}
		m.editMods[mode] = !m.editMods[mode]
	}
}

func (m *Model) modalityChip(c *ui.Context, p paint, mode string) {
	btn := ui.ButtonBase(c)
	btn.Height(26).Padding(0, 8).Center().Radius(7)
	label := mode
	if m.route[mode] != "" {
		label = mode + " 已设"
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

func (m *Model) filterChip(c *ui.Context, p paint, id, label string) {
	btn := ui.ButtonBase(c)
	btn.Height(26).Padding(0, 8).Center().Radius(7)
	if m.providerPick == id {
		btn.Background(p.primaryBg)
		btn.Children(func() { ui.Text(c, label).FontSize(12).TextColor(p.onPrimary) })
	} else {
		btn.Border(1, p.lineStrong)
		btn.Children(func() { ui.Text(c, label).FontSize(12) })
	}
	if btn.Clicked() {
		m.providerPick = id
		m.refilter()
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
		line := ui.ButtonBase(row.Context)
		line.MarginX(8).Padding(p.spacing, 8).Radius(6).AlignItems(ui.Center)
		if chosen {
			line.Background(p.active)
		}
		line.Children(func() {
			if chosen {
				ui.Box(row.Context).Width(2.5).Radius(999).Background(p.brand).Absolute().Left(0).Top(0).Bottom(0)
			}
			ui.Column(row.Context).Gap(1).Grow(1).Children(func() {
				ui.Row(row.Context).Gap(6).Children(func() {
					ui.Text(row.Context, r.ModelName).Bold().SingleLine()
					ui.Text(row.Context, r.ProviderName).FontSize(12).TextColor(p.ink3).SingleLine()
				})
				ui.Text(row.Context, r.ModelID).Font(fontMono).FontSize(11).TextColor(p.ink2).SingleLine()
			})
			if chosen {
				ui.Text(row.Context, "当前绑定").FontSize(11).TextColor(p.brand)
			}
		})
		if line.Clicked() {
			m.PickModel(r)
		}
	})
}

func (m *Model) promptPane(c *ui.Context, p paint) {
	m.subHeader(c, p, false, func() {
		for i, title := range []string{"成员资料", "接入", "提示词", "外观"} {
			m.dispatchChip(c, p, title, m.settingsTab == i, func() { m.settingsTab = i })
		}
		ui.Box(c).Grow(1)
		m.actionButton(c, p, "新建成员", iconAgentWoody, false, false, m.NewProvider)
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(columnPadX, columnPadX).Gap(formFieldGroupGap).Children(func() {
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
						name = "新成员"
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
						ui.Text(c, "成员名称").FontSize(12.5).Bold()
						singleInput(c, &m.editName, m.currentDensity(), p).Placeholder("例如 reviewer")
						ui.Text(c, "保存在本地 JSON。凭据本身不入库。").FontSize(11.5).TextColor(p.ink3)
					})
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						ui.Text(c, "角色 / 专长").FontSize(12.5).Bold()
						singleInput(c, &m.editRole, m.currentDensity(), p).Placeholder("例如 代码审查")
						ui.Text(c, "显示在左栏成员行。").FontSize(11.5).TextColor(p.ink3)
					})
				})
				ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						ui.Text(c, "人格 / 行为说明").FontSize(12.5).Bold()
						singleInput(c, &m.editPersonality, m.currentDensity(), p).Placeholder("例如 严谨、直接、先验证再下结论")
					})
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						ui.Text(c, "技能标签（逗号分隔）").FontSize(12.5).Bold()
						singleInput(c, &m.editSkills, m.currentDensity(), p).Placeholder("例如 go, review, tests")
					})
				})
				ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						ui.Text(c, "头像").FontSize(12.5).Bold()
						// Collapsed by default: one 48dp preview strip. The
						// always-open 30-piece grid pushed 绑定模型 and the
						// system prompt off the first screen at 1280 (Peter's
						// settings audit, P0-3).
						ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
							m.avatarBadge(c, p, m.editAvatarID, m.editingID, 44, avatarInitial(m.editName), p.brand)
							ui.Column(c).Gap(2).Children(func() {
								label := m.avatarPickLabel()
								ui.Text(c, label).FontSize(12).TextColor(p.ink).SingleLine()
								if id := m.editAvatarID; id != "" {
									if meta, ok := AvatarMeta(id); ok {
										ui.Text(c, meta.Pack+" / "+meta.Slug).FontSize(11).TextColor(p.ink3).SingleLine()
									} else {
										ui.Text(c, "未知 ID").FontSize(11).TextColor(p.ink3).SingleLine()
									}
								} else {
									ui.Text(c, "按成员 ID 稳定选择").FontSize(11).TextColor(p.ink3).SingleLine()
								}
							})
							ui.Box(c).Grow(1)
							pick := ui.ButtonBase(c)
							pick.Height(30).Padding(0, 10).Radius(p.radius).Gap(6).Border(1, p.lineStrong).AlignItems(ui.Center)
							if m.avatarPickerOpen {
								pick.Background(p.subtle)
							}
							pick.Children(func() {
								ui.Text(c, "更换头像").FontSize(12).SingleLine()
								ui.Text(c, "▾").FontSize(11).TextColor(p.ink3)
							})
							if pick.Clicked() {
								m.avatarPickerOpen = !m.avatarPickerOpen
							}
							if m.editAvatarID != "" {
								reset := ui.ButtonBase(c)
								reset.Height(30).Padding(0, 10).Radius(p.radius).Border(1, p.lineStrong).AlignItems(ui.Center)
								reset.Children(func() { ui.Text(c, "恢复自动").FontSize(12).SingleLine() })
								if reset.Clicked() {
									m.editAvatarID = ""
								}
							}
						})
						if m.avatarPickerOpen {
							ui.Column(c).Gap(8).Padding(8).Radius(8).Background(p.subtle).Children(func() {
								ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
									m.avatarPackChip(c, p, "", "全部")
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
											pick := ui.ButtonBase(c)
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
						ui.Text(c, "30 款离线头像（Winkfold，MIT，随项目附带 LICENSE/NOTICE）。未知 ID 显示通用首字母头像。").FontSize(11).TextColor(p.ink3)
					})
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						ui.Text(c, "执行来源").FontSize(12.5).Bold()
						m.actionButton(c, p, "设置接入", iconSettings, false, false, func() { m.settingsTab = 1 })
						source := m.editProvider + " / " + m.editModel
						if m.editExecKind == "cli" {
							source = "本机 CLI · " + m.editExecCLI
						} else if m.editModel == "" {
							source = "可从左侧直接选择模型"
						}
						ui.Text(c, source).SingleLine().FontSize(12).TextColor(p.ink2)
					})
				})
				if len(m.own) > 0 {
					ui.Text(c, "已保存成员（点击编辑）").FontSize(11).TextColor(p.ink3)
					ui.Row(c).Gap(p.spacing).Wrap().Children(func() {
						for _, a := range m.own {
							m.agentChip(c, p, a)
						}
					})
				} else {
					ui.Text(c, "还没有自管成员。新建后会出现在左栏成员列表。").FontSize(11).TextColor(p.ink3)
				}
				if m.editExecKind != "cli" {
					m.dispatchChip(c, p, "更多模态设置", m.expandedSlots, func() { m.expandedSlots = !m.expandedSlots })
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
				sectionLabel(c, p, "系统提示词")
				ui.Box(c).Grow(1)
				m.actionButton(c, p, "预览提示词", iconPrompt, false, false, func() { m.previewMode = 0; m.promptPreview = true })
			})
			ui.Text(c, "保存后应用于询问、规划、群聊与执行。Woody 会根据阶段附加权限与交付要求。").FontSize(12).TextColor(p.ink3)
			ui.Row(c).Gap(6).Wrap().Children(func() {
				for _, preset := range []struct{ label, body string }{
					{"实现开发", "先定位受影响的接口和调用者，沿用现有抽象。保持兼容，补充覆盖行为变化的最小测试。"},
					{"回归测试", "从可复现的失败出发，覆盖正常路径、边界和错误处理。说明断言能捕获哪种回归，不削弱已有检查。"},
					{"协作主持", "先界定需要决定的问题。把不同建议放在同一组验收条件下比较，标注尚无证据的结论。把共识整理成范围互不冲突、可以独立验证的任务。"},
					{"代码审查", "按影响排序，给出问题位置、触发条件、用户影响和最小修复建议。区分确认的问题和待验证的推断。"},
					{"交互设计", "逐步走查首次使用、等待、空状态、失败与恢复。关注键盘操作、窗口缩放、对比度和明确的操作反馈。"},
				} {
					m.dispatchChip(c, p, "＋ "+preset.label, false, func() {
						if !strings.Contains(m.editPrompt, preset.body) {
							m.editPrompt = strings.TrimSpace(m.editPrompt + "\n" + preset.body)
						}
					})
				}
			})
			ui.TextArea(c, &m.editPrompt).MinHeight(140).Placeholder("点击上方职责追加到现有内容，或写下你的项目约定与验收标准")
			if m.editExecKind != "cli" {
				m.comparison(c, p)
			}
		})
	})
	m.footer(c, p, func() {
		delete := ui.ButtonBase(c)
		delete.Height(m.currentDensity().controlHeight()).Center().Padding(0, 10).Radius(p.radius)
		// Neutral outline at rest; the border and the label turn red on
		// hover or press so the destructive action reads before it fires
		// (Peter's settings audit, P1-6).
		delete.Border(1, p.lineStrong)
		if m.editingID != "" && (delete.Hovered() || delete.Pressed()) {
			delete.Border(1, p.red)
		}
		if m.editingID == "" {
			delete.Disabled(true)
		}
		delete.Children(func() {
			txt := ui.Text(c, "删除").SingleLine()
			if m.editingID != "" && (delete.Hovered() || delete.Pressed()) {
				txt.TextColor(p.red)
			} else {
				txt.TextColor(p.ink2)
			}
		})
		if delete.Clicked() && m.editingID != "" {
			m.AskDelete()
		}
		if m.editingID != "" {
			label := "停用"
			if m.editDisabled {
				label = "启用"
			}
			enable := label
			m.actionButton(c, p, enable, nil, false, false, func() { m.SetAgentDisabled(!m.editDisabled) })
		}
		ui.Box(c).Grow(1)
		m.actionButton(c, p, "仅保存", nil, false, false, m.SaveProvider)
		m.brandButton(c, p, "保存并开启对话", !m.canSwitchRepo(), func() {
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
	return "自动（按成员 ID 稳定选择）"
}

// avatarPackChip is one Winkfold pack filter of the expanded avatar grid.
func (m *Model) avatarPackChip(c *ui.Context, p paint, pack, label string) {
	chip := ui.ButtonBase(c)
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

// execKindChip selects how the member executes: a bound provider/model or
// a local CLI. It replaces the static caption (Peter's settings audit,
// P1-6).
func (m *Model) execKindChip(c *ui.Context, p paint, kind, label string) {
	chip := ui.ButtonBase(c)
	chip.Padding(3, 10).Radius(999).AlignItems(ui.Center)
	if (m.editExecKind == "cli") == (kind == "cli") {
		chip.Background(p.primaryBg)
		chip.Children(func() { ui.Text(c, label).FontSize(11.5).TextColor(p.onPrimary).SingleLine() })
	} else {
		chip.Border(1, p.lineStrong)
		chip.Children(func() { ui.Text(c, label).FontSize(11.5).TextColor(p.ink2).SingleLine() })
	}
	if chip.Clicked() {
		m.editExecKind = kind
		if kind == "provider" {
			m.editExecCLI = ""
		} else if m.editExecCLI == "" && len(m.agents) > 0 {
			m.editExecCLI = m.agents[0].ID
		}
	}
}

func (m *Model) appearanceSection(c *ui.Context, p paint) {
	sectionLabel(c, p, "外观与密度")
	ui.Row(c).Children(func() { m.actionButton(c, p, "自然主题", iconPalette, false, false, func() { m.themeOpen = true }) })
	ui.Row(c).Gap(8).Children(func() {
		for _, d := range []density{densityCompact, densityStandard, densityComfortable} {
			d := d
			btn := ui.ButtonBase(c)
			btn.Height(30).Padding(0, 12).Center().Radius(8)
			if m.density == d {
				btn.Background(p.primaryBg)
				btn.Children(func() { ui.Text(c, d.label()).FontSize(12).TextColor(p.onPrimary) })
			} else {
				btn.Border(1, p.lineStrong)
				btn.Children(func() { ui.Text(c, d.label()).FontSize(12) })
			}
			if btn.Clicked() {
				m.density = d
			}
		}
	})
}

func (m *Model) agentChip(c *ui.Context, p paint, a provider.ConfiguredAgent) {
	btn := ui.ButtonBase(c)
	btn.Height(26).Padding(0, 8).Center().Radius(7)
	if a.ID == m.editingID {
		btn.Background(p.primaryBg)
		btn.Children(func() { ui.Text(c, a.Name()).FontSize(12).TextColor(p.onPrimary) })
	} else {
		btn.Border(1, p.line)
		btn.Children(func() { ui.Text(c, a.Name()).FontSize(12) })
	}
	if btn.Clicked() {
		m.loadEdit(a.ID)
		m.saveNotice = ""
	}
}

// comparison runs the same task twice, default prompt against the custom one,
// and shows the two answers side by side.
func (m *Model) comparison(c *ui.Context, p paint) {
	ui.Column(c).Gap(p.spacing).Padding(p.spacing * 2).Radius(10).
		Background(p.subtle).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconPrompt).FontSize(14)
			ui.Text(c, "提示词对照").Bold()
		})
		ui.Text(c, "使用相同的只读询问对比默认规则和成员偏好。将发起两次模型请求，可能计费。").
			FontSize(12).TextColor(p.ink2)
		running := m.compareOff.Running || m.compareOn.Running
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			singleInput(c, &m.compareTask, m.currentDensity(), p).Grow(1).Placeholder("例如，审查一个允许空密码的登录接口，说明风险与验证方法")
			m.actionButton(c, p, "运行对照", nil, true, running, m.RunComparison)
		})
		ui.Row(c).Gap(p.spacing * 2).AlignItems(ui.Stretch).Children(func() {
			m.compareCard(c, p, "默认提示词", m.compareOff)
			m.compareCard(c, p, "自定义提示词", m.compareOn)
		})
	})
}

func (m *Model) compareCard(c *ui.Context, p paint, title string, r promptRun) {
	ui.Column(c).Grow(1).Gap(p.spacing / 2).Padding(p.spacing * 1.5).Radius(p.radius).
		Background(p.canvas).Children(func() {
		ui.Text(c, title).FontSize(12).Bold()
		switch {
		case r.Running:
			ui.Text(c, "调用中…").FontSize(12).TextColor(p.ink2)
		case r.Error != "":
			ui.Text(c, r.Error).FontSize(12).TextColor(p.red)
		case r.Text == "" && r.Millis == 0:
			ui.Text(c, "还没跑过").FontSize(12).TextColor(p.ink3)
		default:
			ui.Text(c, oneLine(r.Text)).FontSize(12)
			ui.Row(c).Gap(6).Children(func() {
				countText(c, fmt.Sprintf("%d ms", r.Millis), p.ink3)
				if r.Marker {
					pill(c, "标记出现", p.green, p.greenBg, p.greenEdge)
				}
			})
			if r.Endpoint != "" {
				ui.Text(c, r.Endpoint).FontSize(11).TextColor(p.ink3)
			}
		}
	})
}

func (m *Model) routeSlots(c *ui.Context, p paint) {
	sectionLabel(c, p, "五模态默认路由")
	ui.Text(c, "点左侧模态后再点模型即可写入。VLM、Omni、生图、生视频只保存槽位，真实调用尚未实现。").FontSize(11).TextColor(p.ink3)
	// 2-column compact grid to save vertical space (v5.1 audit fix).
	for i := 0; i < len(modalities); i += 2 {
		ui.Row(c).Gap(8).Children(func() {
			for j := 0; j < 2 && i+j < len(modalities); j++ {
				mode := modalities[i+j]
				value := "未设置"
				if got := m.route[mode]; got != "" {
					value = got
				}
				modeCopy, valueCopy := mode, value
				ui.Column(c).Grow(1).Padding(8, 10).Gap(2).Radius(8).Background(p.subtle).Border(1, p.line).Children(func() {
					ui.Text(c, modeCopy).FontSize(11).Bold().TextColor(p.ink2).SingleLine()
					ui.Text(c, valueCopy).Font(fontMono).FontFeatures("tnum").FontSize(11).SingleLine()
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
		styleToolPanel(back, panel, p, 656)
		ui.Text(c, "提示词预览").Bold().FontSize(18)
		ui.Row(c).Gap(6).Children(func() {
			for i, label := range []string{"询问", "规划", "执行", "审查返修", "协作交接", "群聊", "主持总结"} {
				m.dispatchChip(c, p, label, m.previewMode == i, func() { m.previewMode = i })
			}
		})
		ui.Text(c, "本地预览使用当前编辑内容。任务与引用以占位文字显示，不会调用模型。").FontSize(12).TextColor(p.ink2)
		_, h := c.Size()
		ui.Scroll(c).MaxHeight(min(380, h-280)).Children(func() {
			ui.Column(c).Padding(14).Radius(10).Background(p.subtle).Children(func() {
				ui.Text(c, m.promptSample()).FontSize(14)
			})
		})
		m.actionButton(c, p, "关闭", nil, true, false, func() { m.promptPreview = false })
	})
}
