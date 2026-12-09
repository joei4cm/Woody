package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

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
		ui.Text(c, "设置 · Provider（models.dev）").Bold().SingleLine()
	})
	ui.Column(c).Padding(40, columnPadX, 0, columnPadX).Gap(p.spacing * 1.5).Children(func() {
		if singleInput(c, &m.modelQuery, m.currentDensity(), p).Placeholder("搜索模型，例如 claude / gemini").Changed() {
			m.refilter()
		}
		ui.Row(c).Gap(p.spacing).Children(func() {
			m.filterChip(c, p, "", "全部")
			for _, id := range m.ProviderIDs() {
				if id == "anthropic" || id == "openai" || id == "google" || id == "deepseek" {
					m.filterChip(c, p, id, id)
				}
			}
			ui.Box(c).Grow(1)
			countText(c, fmt.Sprintf("%d", len(m.filtered)), p.ink3)
		})
		ui.Text(c, "模态筛选只选择默认路由槽。目录没有模态字段。VLM、Omni、生图、生视频还不能真实调用。").FontSize(11).TextColor(p.ink3)
		ui.Row(c).Gap(p.spacing).Children(func() {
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
	btn.Padding(p.spacing/2, p.spacing*2).Radius(999)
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
	btn.Padding(p.spacing/2, p.spacing*2).Radius(999)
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
	btn.Padding(p.spacing/2, p.spacing*2).Radius(999)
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
		chosen := r.ProviderID == m.editProvider && r.ModelID == m.editModel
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
		ui.Text(c, "Woody 自管 Agent 与系统提示词").Bold().SingleLine().Grow(1)
		m.actionButton(c, p, "新建", iconAgentWoody, false, false, m.NewProvider)
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(columnPadX, columnPadX).Gap(formFieldGroupGap).Children(func() {
			formField(c, p, "代理名称", "保存在本地 JSON。凭据本身不入库。", func() {
				singleInput(c, &m.editName, m.currentDensity(), p).Placeholder("例如 reviewer")
			})
			formField(c, p, "角色", "显示在左栏副标题。", func() {
				singleInput(c, &m.editRole, m.currentDensity(), p).Placeholder("例如 全模态主程")
			})
			ui.Text(c, "这个 Agent 的模态。除 LLM 外，保存后也不能真实调用。").FontSize(11).TextColor(p.ink3)
			ui.Row(c).Gap(p.spacing).Children(func() {
				for _, mode := range modalities {
					m.modalityToggle(c, p, mode)
				}
			})
			if m.saveNotice != "" {
				banner(c, p, "good", m.saveNotice, "")
			}
			if len(m.own) > 0 {
				ui.Row(c).Gap(p.spacing).Children(func() {
					for _, a := range m.own {
						m.agentChip(c, p, a)
					}
				})
			}
			sectionLabel(c, p, "绑定模型（来自左侧目录）")
			m.boundModel(c, p)
			m.routeSlots(c, p)
			sectionLabel(c, p, "系统提示词")
			ui.Text(c, "对下一次任务生效，不影响正在跑的任务。").FontSize(12).TextColor(p.ink3)
			ui.TextArea(c, &m.editPrompt).MinHeight(140).Placeholder("给这个 Agent 的角色与输出要求")
			m.comparison(c, p)
		})
	})
	m.footer(c, p, func() {
		delete := ui.ButtonBase(c)
		delete.Height(m.currentDensity().controlHeight()).Padding(0, 8).Radius(p.radius)
		if m.editingID == "" {
			delete.Disabled(true)
		}
		delete.Children(func() { ui.Text(c, "删除").TextColor(p.ink2).SingleLine() })
		if delete.Clicked() && m.editingID != "" {
			m.DeleteProvider()
		}
		ui.Box(c).Grow(1)
		m.actionButton(c, p, "仅保存", nil, false, false, m.SaveProvider)
		m.brandButton(c, p, "保存并开启对话", false, func() {
			m.SaveProvider()
			if m.editingID != "" {
				m.SelectAgent("provider:" + m.editingID)
				m.page = pageDM
			}
		})
	})
}

func (m *Model) agentChip(c *ui.Context, p paint, a provider.ConfiguredAgent) {
	btn := ui.ButtonBase(c)
	btn.Padding(p.spacing/2, p.spacing*2).Radius(999)
	if a.ID == m.editingID {
		btn.Background(p.primaryBg)
		btn.Children(func() { ui.Text(c, a.ID).FontSize(12).TextColor(p.onPrimary) })
	} else {
		btn.Border(1, p.line)
		btn.Children(func() { ui.Text(c, a.ID).FontSize(12) })
	}
	if btn.Clicked() {
		m.loadEdit(a.ID)
		m.saveNotice = ""
	}
}

func (m *Model) boundModel(c *ui.Context, p paint) {
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		if m.editModel == "" {
			ui.Text(c, "还没选模型。在左侧点一行。").TextColor(p.ink2).Grow(1)
			return
		}
		ui.Text(c, m.editProvider+" / "+m.editModel).Font(fontMono).FontSize(12).Grow(1)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if provider.CredentialFound() {
				statusDot(c, p.greenDot)
				ui.Text(c, "已找到凭据").FontSize(12).Bold().TextColor(p.green)
			} else {
				statusDot(c, p.amberDot)
				ui.Text(c, "未找到凭据").FontSize(12).Bold().TextColor(p.amber)
			}
		})
	})
	note := "端点：默认"
	if provider.EndpointConfigured() {
		note = "端点：自定义端点已配置"
	}
	ui.Text(c, note+"。连通与否只有真实调用才知道。").FontSize(11).TextColor(p.ink3)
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
		ui.Text(c, "同一个任务跑两遍：一遍不带系统提示词，一遍用上面的自定义提示词。自定义提示词里放 WOODY-PROMPT-ON 就能看出它有没有生效。").
			FontSize(12).TextColor(p.ink2)
		running := m.compareOff.Running || m.compareOn.Running
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			singleInput(c, &m.compareTask, m.currentDensity(), p).Grow(1).Placeholder("要对照的任务，例如：用两个词回复 PINE CONE")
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
				} else {
					pill(c, "无标记", p.ink3, p.canvas, p.line)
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
	for _, mode := range modalities {
		value := "未设置"
		if got := m.route[mode]; got != "" {
			value = got
		}
		ui.Text(c, mode+"  "+value).Font(fontMono).FontFeatures("tnum").FontSize(12).SingleLine()
	}
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 240 {
		return s[:240]
	}
	return s
}
