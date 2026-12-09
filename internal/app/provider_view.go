package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/provider"
)

// providerPage is the models.dev catalog beside the prompt editor.
func (m *Model) providerPage(c *ui.Context, p paint) {
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Grow(1).Background(p.canvas).
			BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.catalogPane(c, p) })
		ui.Column(c).Grow(1).Background(p.canvas).Children(func() { m.promptPane(c, p) })
	})
}

func (m *Model) catalogPane(c *ui.Context, p paint) {
	ui.Row(c).Height(m.currentDensity().subHeaderHeight()).Padding(0, p.spacing*3).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).Border(1, p.line).Cache().Children(func() {
		ui.Text(c, "Provider 与模型目录（models.dev）").Bold().SingleLine()
	})
	ui.Column(c).Padding(p.spacing*2, p.spacing*3).Gap(p.spacing * 1.5).Children(func() {
		ui.Text(c, m.catalogNote).FontSize(12).TextColor(p.ink2).SingleLine()
		ui.Text(c, "「已找到凭据」只说明环境里有它，不代表端点已连通").FontSize(12).TextColor(p.ink3)
		if ui.TextInput(c, &m.modelQuery).Placeholder("搜索模型，例如 claude / gemini").Changed() {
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
	})
	m.modelList(c, p)
}

func (m *Model) filterChip(c *ui.Context, p paint, id, label string) {
	btn := ui.ButtonBase(c)
	btn.Padding(p.spacing/2, p.spacing*2).Radius(999)
	if m.providerPick == id {
		btn.Background(p.primaryBg)
		btn.Children(func() { ui.Text(c, label).FontSize(12).TextColor(p.onPrimary) })
	} else {
		btn.Border(1, p.line)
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
	ui.List(c, &m.modelState, len(rows)).Grow(1).Padding(0, 8, 16, 8).Rows(func(row ui.ListRow) {
		r := rows[row.Index]
		chosen := r.ProviderID == m.editProvider && r.ModelID == m.editModel
		line := ui.ButtonBase(row.Context)
		line.Padding(p.spacing, p.spacing*2).Radius(7).AlignItems(ui.Center)
		if chosen {
			line.Background(p.active)
		}
		line.Children(func() {
			ui.Column(row.Context).Gap(1).Grow(1).Children(func() {
				ui.Row(row.Context).Gap(6).Children(func() {
					ui.Text(row.Context, r.ModelName).Bold().SingleLine()
					ui.Text(row.Context, r.ProviderName).FontSize(12).TextColor(p.ink3).SingleLine()
				})
				ui.Text(row.Context, r.ModelID).Font("monospace").FontSize(11).TextColor(p.ink2).SingleLine()
			})
			if chosen {
				ui.Text(row.Context, "当前绑定").FontSize(11).TextColor(p.ink2)
			}
		})
		if line.Clicked() {
			m.PickModel(r)
		}
	})
}

func (m *Model) promptPane(c *ui.Context, p paint) {
	ui.Row(c).Height(m.currentDensity().subHeaderHeight()).Padding(0, p.spacing*3).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).Border(1, p.line).Children(func() {
		ui.Text(c, "Woody 自管 Agent 与系统提示词").Bold().SingleLine().Grow(1)
		m.actionButton(c, p, "新建", iconAgentWoody, false, false, m.NewProvider)
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(p.spacing * 3).Gap(p.spacing * 2).Children(func() {
			ui.Text(c, "保存在本地 JSON。凭据本身不入库。").FontSize(12).TextColor(p.ink2)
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
			sectionLabel(c, p, "AGENT 名称")
			ui.TextInput(c, &m.editName).Placeholder("例如 reviewer")
			sectionLabel(c, p, "绑定模型（来自左侧目录）")
			m.boundModel(c, p)
			sectionLabel(c, p, "系统提示词")
			ui.Text(c, "对下一次任务生效，不影响正在跑的任务。").FontSize(12).TextColor(p.ink3)
			ui.TextArea(c, &m.editPrompt).MinHeight(140).Placeholder("给这个 Agent 的角色与输出要求")
			m.comparison(c, p)
		})
	})
	m.footer(c, p, func() {
		// Neither action is a stop, and neither keeps code, so both stay
		// plain text: the shield is reserved for keeping a task's changes.
		m.actionButton(c, p, "删除", nil, false, m.editingID == "", m.DeleteProvider)
		ui.Box(c).Grow(1)
		m.actionButton(c, p, "仅保存", nil, false, false, m.SaveProvider)
		m.actionButton(c, p, "保存并开启 DM", iconDM, true, false, func() {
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
	ui.Row(c).Padding(p.spacing*1.5, p.spacing*2).Radius(p.radius).
		Background(p.subtle).Border(1, p.line).AlignItems(ui.Center).Children(func() {
		if m.editModel == "" {
			ui.Text(c, "还没选模型。在左侧点一行。").TextColor(p.ink2).Grow(1)
			return
		}
		ui.Text(c, m.editProvider+" / "+m.editModel).Font("monospace").FontSize(12).Grow(1)
		if provider.CredentialFound() {
			ui.Icon(c, iconKey).FontSize(13).TextColor(p.green)
			pill(c, "已找到凭据", p.green, p.greenBg, p.greenEdge)
		} else {
			ui.Icon(c, iconKey).FontSize(13).TextColor(p.amber)
			pill(c, "未找到凭据", p.amber, p.amberBg, p.amberEdge)
		}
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
	ui.Column(c).Gap(p.spacing).Padding(p.spacing*2).Radius(p.radius).
		Border(1, p.line).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconPrompt).FontSize(14)
			ui.Text(c, "提示词对照").Bold()
		})
		ui.Text(c, "同一个任务跑两遍：一遍不带系统提示词，一遍用上面的自定义提示词。自定义提示词里放 WOODY-PROMPT-ON 就能看出它有没有生效。").
			FontSize(12).TextColor(p.ink2)
		running := m.compareOff.Running || m.compareOn.Running
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &m.compareTask).Height(m.currentDensity().controlHeight()).Grow(1).Placeholder("要对照的任务，例如：用两个词回复 PINE CONE")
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
		Background(p.subtle).Children(func() {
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

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 240 {
		return s[:240]
	}
	return s
}
