package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workspace"
)

// A brief is private to the local host. Shipping notes are user records,
// never inferred from a green test or a kept diff.
type projectBrief struct {
	Goal, Acceptance, Version, Artifact, Release string
	tab                                          int
	note                                         string
}

func (m *Model) briefPath() string {
	return filepath.Join(filepath.Dir(m.appearancePath), "briefs", fmt.Sprintf("%x.json", sha256.Sum256([]byte(m.currentProjectID+"\x00"+m.repoPath))))
}

func (m *Model) brief() *projectBrief {
	k := m.briefPath()
	if m.briefs == nil {
		m.briefs = map[string]*projectBrief{}
	}
	if m.briefs[k] == nil {
		b := &projectBrief{}
		data, err := os.ReadFile(k)
		if !os.IsNotExist(err) && (err != nil || json.Unmarshal(data, b) != nil) {
			b = &projectBrief{note: "本机记录不可读"}
		}
		m.briefs[k] = b
	}
	return m.briefs[k]
}

func (b *projectBrief) description(c *ui.Context) string {
	s := strings.TrimSpace(b.Goal)
	if strings.TrimSpace(b.Acceptance) != "" {
		s += "\n" + locale.T(c, "验收标准") + "\n" + strings.TrimSpace(b.Acceptance)
	}
	return s
}

func (m *Model) overviewPage(c *ui.Context, p paint) {
	if m.repoPath == "" || m.opening || m.repoError != "" {
		m.openPage(c, p)
		return
	}
	w, _ := c.Size()
	bar := &m.panels().Left
	width := bar.Extent(218, 174, w*.34)
	b := m.brief()
	ready := m.canSwitchRepo()
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
		if width > 0 {
			ui.Column(c).Width(width).Children(func() {
				m.subHeader(c, p, false, func() {
					ui.Text(c, locale.T(c, "我的项目")).FontSize(12).TextColor(p.ink2).Grow(1)
					if glyph(c, p, iconPlus, locale.T(c, "导入仓库"), locale.T(c, "导入 Git 仓库"), false, !ready, true) {
						m.pickRepo()
					}
				})
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Column(c).Padding(8).Gap(4).Children(func() {
						for _, proj := range m.projects {
							if proj.Kind != workspace.KindGitRepo {
								continue
							}
							row := ui.ButtonBase(c).Label(locale.T(c, "打开 ")+proj.Name).Height(35).Padding(0, 9).Gap(8).Radius(7).Tooltip(proj.RootPath).AlignItems(ui.Center).Disabled(!ready)
							if proj.ID == m.currentProjectID {
								row.Background(p.ink.Alpha(.065))
							} else if row.Hovered() {
								row.Background(p.hover)
							}
							row.Children(func() {
								ui.Icon(c, iconRepo).FontSize(16).TextColor(assets.Tint(c, proj.Name))
								ui.Text(c, proj.Name).FontSize(13).SingleLine().Basis(0).Grow(1)
							})
							if row.Clicked() && proj.ID != m.currentProjectID && ready {
								m.SelectProject(proj.ID)
							}
						}
					})
				})
				bar.Grip(c, locale.T(c, "项目列表"), true, 1, width, 174, w*.34, m.saveLayout)
			})
		}
		insetPanel(ui.Column(c).Basis(0).Grow(1), p, width).Children(func() {
			panelHeader(c, p, func() {
				ui.Icon(c, iconRepo).FontSize(15).TextColor(p.ink3)
				ui.Text(c, locale.T(c, "项目")).FontSize(13).TextColor(p.ink2)
				ui.Icon(c, iconForward).FontSize(12).TextColor(p.ink3)
				ui.Text(c, locale.T(c, "项目概览")).FontSize(13).FontWeight(500).Grow(1)
				if glyph(c, p, iconSettings, locale.T(c, "成员与设置"), locale.T(c, "成员与设置"), false, false, true) {
					m.page = pageProvider
				}
			})
			ui.Scroll(c).Key(b).Grow(1).Children(func() {
				pad := max(float32(24), (w-width-724)/2)
				ui.Column(c).Padding(35, pad).Gap(20).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
						tint := assets.Tint(c, m.currentProjectName())
						ui.Box(c).Size(46, 46).Radius(12).Background(tint.Alpha(.11)).Center().Children(func() { ui.Icon(c, iconCanvas).FontSize(26).TextColor(tint) })
						ui.Column(c).Gap(5).Basis(0).Grow(1).Children(func() {
							ui.Text(c, m.currentProjectName()).FontWeight(600).FontSize(24).SingleLine()
							ui.Row(c).Gap(6).AlignItems(ui.Center).FontSize(12).TextColor(p.ink2).Tooltip(m.repoPath).Children(func() {
								_, info := m.session.Repo()
								if info.Branch != "" {
									ui.Icon(c, iconBranch).FontSize(14)
									p.fonts.Monospace(ui.Text(c, info.Branch)).MaxWidth(150).SingleLine()
									ui.Text(c, "  ·  ")
								}
								ui.Icon(c, iconGroup).FontSize(14)
								ui.Text(c, fmt.Sprintf(locale.T(c, "%d 个工作组"), len(m.workgroups)))
								ui.Text(c, "  ·  ")
								ui.Icon(c, iconBoard).FontSize(14)
								ui.Text(c, fmt.Sprintf(locale.T(c, "%d 项任务"), len(m.projectTasks())))
							})
						})
						if !ready && b.tab < 2 {
							m.actionButton(c, p, locale.T(c, "回到当前任务"), iconPlay, true, false, m.resumeProjectTask)
						}
					})
					ui.Row(c).Gap(4).Children(func() {

						for i, x := range []struct {
							name string
							icon *ui.SVG
						}{{locale.T(c, "需求定义"), iconPrompt}, {locale.T(c, "团队协作"), iconGroup}, {locale.T(c, "开发与验收"), iconTest}, {locale.T(c, "封装与发布"), iconCanvas}} {
							if p.fonts.SectionTab(c, x.icon, x.name, b.tab == i, false, 0, 34) {
								b.tab = i
							}
						}
					})

					ui.Box(c).Height(1).Background(p.line)
					m.projectStages(c, p, b, ready)
				})
			})
		})
	})
}

func (m *Model) resumeProjectTask() {
	m.page, m.inRoom = pageDM, false
}

func (m *Model) projectStages(c *ui.Context, p paint, b *projectBrief, ready bool) {
	field := func(name, hint string, value *string, height float32) {
		ui.Column(c).Gap(8).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				icon := iconPrompt
				switch name {
				case "验收标准":
					icon = iconKeep
				case "封装产物":
					icon = iconCanvas
				case "版本":
					icon = iconBranch
				}
				ui.Icon(c, icon).FontSize(16).TextColor(p.ink2)
				ui.Text(c, locale.T(c, name)).FontSize(14).FontWeight(500)
			})
			area := ui.TextAreaBase(c, value).Padding(12, 14).Radius(9).Background(p.chrome).Border(1, p.chrome).FontSize(14).LineHeight(1.55).Height(height).Label(locale.T(c, name)).Placeholder(locale.T(c, hint))
			if area.FocusWithin() || c.Preferences().HighContrast {
				area.Background(p.canvas).Border(1, p.brand)
			} else if area.Hovered() {
				area.Border(1, p.control)
			}
			if area.Changed() {
				b.note = "有未保存的修改"
			}
		})
	}
	save := func(extra func()) {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if extra != nil {
				extra()
			}
			ui.Text(c, locale.T(c, b.note)).SingleLine().FontSize(12).TextColor(p.ink2).Grow(1)
			m.actionButton(c, p, locale.T(c, "保存到本机"), iconSave, false, false, func() {
				if savePreference(m.briefPath(), b) != nil {
					b.note = "保存失败，请检查目录权限"
				} else {
					b.note = "已保存到本机"
				}
			})
		})
	}
	if !ready && b.tab >= 2 {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			text := "继续当前任务"
			if m.session.Review() != nil {
				text = "查看审查"
			}
			ui.Text(c, locale.T(c, "本轮尚未验收")).FontSize(13).TextColor(p.amber).Grow(1)
			m.actionButton(c, p, locale.T(c, text), iconPlay, true, false, m.resumeProjectTask)
		})
	}
	switch b.tab {
	case 0:
		field("项目目标", "本轮要解决什么问题？哪些内容不在范围内？", &b.Goal, 76)
		field("验收标准", "写下可验证的结果和边界条件…", &b.Acceptance, 76)
		save(func() {
			m.actionButton(c, p, locale.T(c, "交给成员"), iconDM, true, !ready || strings.TrimSpace(b.Goal) == "", func() {
				m.finishTransfer(projectTransfer{m.currentProjectID, b.description(c)})
			})
			m.actionButton(c, p, locale.T(c, "选择工作组"), iconGroup, false, false, func() { b.tab = 1 })
		})
	case 1:
		m.teamStage(c, p, b, ready)
	case 2:
		ui.Row(c).Gap(9).Wrap().Children(func() {
			if ready {
				m.actionButton(c, p, locale.T(c, "进入工作区"), iconDM, true, false, m.resumeProjectTask)
			}
			m.actionButton(c, p, locale.T(c, "协作板"), iconBoard, false, false, func() { m.page = pageBoard })
			m.actionButton(c, p, locale.T(c, "测试设置"), iconTest, false, !ready, func() { m.editVerify = m.verify; m.testsOpen = true })
		})
		ui.Text(c, locale.T(c, "最近任务")).Bold()
		m.recentTasks(c, p, nil)
	case 3:
		ui.Text(c, locale.T(c, "手动记录构建与发布结果。保存只更新本机记录，不会上传产物或触发部署。")).FontSize(13).TextColor(p.ink2)
		field("版本", "版本号或提交 ID", &b.Version, 50)
		field("封装产物", "产物路径、校验值或构建记录", &b.Artifact, 62)
		field("发布记录", "发布环境、链接和回退说明", &b.Release, 68)
		save(func() {
			m.actionButton(c, p, locale.T(c, "查看交付物"), iconCanvas, false, false, func() { m.page = pageDelivery })
		})
	}

}

func (m *Model) teamStage(c *ui.Context, p paint, b *projectBrief, ready bool) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locale.T(c, "项目工作组")).Bold().Grow(1)
		m.actionButton(c, p, locale.T(c, "创建工作组"), iconPlus, false, !ready, m.OpenWorkgroupDialog)
	})
	if len(m.workgroups) == 0 {
		ui.Text(c, locale.T(c, "先创建工作组，邀请至少两位可发言的成员参与头脑风暴。")).TextColor(p.ink2)
	}
	for _, g := range m.workgroups {
		ui.Column(c).Padding(14).Gap(10).Radius(9).Border(1, p.line).Children(func() {
			ui.Text(c, g.Name).Bold()
			ui.Text(c, m.workgroupMembersLabel(c, g)).FontSize(13).TextColor(p.ink2)
			ui.Row(c).Gap(8).Wrap().Children(func() {
				m.actionButton(c, p, locale.T(c, "进入群聊"), iconDM, false, !ready, func() { m.selectWorkgroup(g.ID); m.page = pageDM; m.panels().Editor.Hidden = false })
				m.actionButton(c, p, locale.T(c, "头脑风暴"), iconGroup, false, !ready, func() {
					m.selectWorkgroup(g.ID)
					m.groupRoom().startIdeas(b.description(c))
					m.page = pageDM
					m.panels().Editor.Hidden = false
				})
				m.actionButton(c, p, locale.T(c, "画布分工"), iconFlow, true, !ready, func() {
					m.selectWorkgroup(g.ID)
					m.openBriefFlow(b.Goal, b.description(c))
				})
			})
		})
	}
}

// A project brief must never inherit a private message or split acceptance
// criteria into extra assignments. Keep the full brief for the final check.
func (m *Model) openBriefFlow(goal, brief string) {
	m.openTeamFor(goal, true)
	if !m.teamOpen {
		return
	}
	m.goal = brief
	warning := m.teamError
	m.openFlow()
	m.teamError = warning
}
