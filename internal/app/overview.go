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

func (b *projectBrief) description() string {
	s := strings.TrimSpace(b.Goal)
	if strings.TrimSpace(b.Acceptance) != "" {
		s += "\n验收标准\n" + strings.TrimSpace(b.Acceptance)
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
					ui.Text(c, "我的项目").FontSize(12).TextColor(p.ink2).Grow(1)
					if glyph(c, p, iconPlus, "导入仓库", "导入 Git 仓库", false, !ready, true) {
						m.pickRepo()
					}
				})
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Column(c).Padding(8).Gap(4).Children(func() {
						for _, proj := range m.projects {
							if proj.Kind != workspace.KindGitRepo {
								continue
							}
							row := ui.ButtonBase(c).Label("打开 "+proj.Name).Height(35).Padding(0, 9).Gap(8).Radius(7).Tooltip(proj.RootPath).AlignItems(ui.Center).Disabled(!ready)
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
				bar.Grip(c, "项目列表", true, 1, width, 174, w*.34, m.saveLayout)
			})
		}
		insetPanel(ui.Column(c).Basis(0).Grow(1), p, width).Children(func() {
			panelHeader(c, p, func() {
				ui.Icon(c, iconRepo).FontSize(15).TextColor(p.ink3)
				ui.Text(c, "项目").FontSize(13).TextColor(p.ink2)
				ui.Icon(c, iconForward).FontSize(12).TextColor(p.ink3)
				ui.Text(c, "项目概览").FontSize(13).FontWeight(500).Grow(1)
				if glyph(c, p, iconSettings, "成员与设置", "成员与设置", false, false, true) {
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
									ui.Text(c, info.Branch).Font(fontMono).MaxWidth(150).SingleLine()
									ui.Text(c, "  ·  ")
								}
								ui.Icon(c, iconGroup).FontSize(14)
								ui.Text(c, fmt.Sprintf("%d 个工作组", len(m.workgroups)))
								ui.Text(c, "  ·  ")
								ui.Icon(c, iconBoard).FontSize(14)
								ui.Text(c, fmt.Sprintf("%d 项任务", len(m.projectTasks())))
							})
						})
						if !ready {
							m.actionButton(c, p, "回到当前任务", iconPlay, true, false, func() { m.page = pageDM })
						}
					})
					ui.Row(c).Gap(4).Children(func() {
						tabWidth := float32(0)
						if w-width > 570 {
							tabWidth = 110
						}
						for i, x := range []struct {
							name string
							icon *ui.SVG
						}{{"需求定义", iconPrompt}, {"团队协作", iconGroup}, {"开发与验收", iconTest}, {"封装与发布", iconCanvas}} {
							if assets.SectionTab(c, x.icon, x.name, b.tab == i, false, tabWidth, 34) {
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
				ui.Text(c, name).FontSize(14).FontWeight(500)
			})
			area := ui.TextAreaBase(c, value).Padding(12, 14).Radius(9).Background(p.chrome).Border(1, p.chrome).FontSize(14).LineHeight(1.55).Height(height).Label(name).Placeholder(hint)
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
			ui.Text(c, b.note).SingleLine().FontSize(12).TextColor(p.ink2).Grow(1)
			m.actionButton(c, p, "保存到本机", iconKeep, false, false, func() {
				if savePreference(m.briefPath(), b) != nil {
					b.note = "保存失败，请检查目录权限"
				} else {
					b.note = "已保存到本机"
				}
			})
		})
	}
	switch b.tab {
	case 0:
		field("项目目标", "本轮要解决什么问题？哪些内容不在范围内？", &b.Goal, 76)
		field("验收标准", "写下可验证的结果和边界条件…", &b.Acceptance, 76)
		save(func() {
			m.actionButton(c, p, "交给成员", iconDM, true, !ready || strings.TrimSpace(b.Goal) == "", func() {
				m.finishTransfer(projectTransfer{m.currentProjectID, b.description()})
			})
			m.actionButton(c, p, "选择工作组", iconGroup, false, false, func() { b.tab = 1 })
		})
	case 1:
		m.teamStage(c, p, b, ready)
	case 2:
		ui.Row(c).Gap(9).Children(func() {
			m.actionButton(c, p, "进入工作区", iconDM, true, false, func() { m.page = pageDM })
			m.actionButton(c, p, "协作板", iconBoard, false, false, func() { m.page = pageBoard })
			m.actionButton(c, p, "测试设置", iconTest, false, !ready, func() { m.editVerify = m.verify; m.testsOpen = true })
		})
		ui.Text(c, "最近任务").Bold()
		m.recentTasks(c, p, nil)
	case 3:
		ui.Text(c, "手动记录构建与发布结果。保存只更新本机记录，不会上传产物或触发部署。").FontSize(13).TextColor(p.ink2)
		field("版本", "版本号或提交 ID", &b.Version, 50)
		field("封装产物", "产物路径、校验值或构建记录", &b.Artifact, 62)
		field("发布记录", "发布环境、链接和回退说明", &b.Release, 68)
		save(func() {
			m.actionButton(c, p, "查看交付物", iconCanvas, false, false, func() { m.page = pageDelivery })
		})
	}

}

func (m *Model) teamStage(c *ui.Context, p paint, b *projectBrief, ready bool) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "项目工作组").Bold().Grow(1)
		m.actionButton(c, p, "创建工作组", iconPlus, false, !ready, m.OpenWorkgroupDialog)
	})
	if len(m.workgroups) == 0 {
		ui.Text(c, "先创建工作组，邀请至少两位可发言的成员参与头脑风暴。").TextColor(p.ink2)
	}
	for _, g := range m.workgroups {
		ui.Column(c).Padding(14).Gap(10).Radius(9).Border(1, p.line).Children(func() {
			ui.Text(c, g.Name).Bold()
			ui.Text(c, m.workgroupMembersLabel(g)).FontSize(13).TextColor(p.ink2)
			ui.Row(c).Gap(8).Children(func() {
				m.actionButton(c, p, "进入群聊", iconDM, false, !ready, func() { m.selectWorkgroup(g.ID); m.page = pageDM })
				m.actionButton(c, p, "头脑风暴", iconGroup, false, !ready, func() {
					m.selectWorkgroup(g.ID)
					r := m.groupRoom()
					r.mode = "ideas"
					clear(r.targets)
					if r.draft == "" {
						r.draft = b.description()
					}
					m.page = pageDM
					m.panels().Editor.Hidden = false
				})
				m.actionButton(c, p, "画布分工", iconFlow, true, !ready, func() {
					m.selectWorkgroup(g.ID)
					m.openTeam()
					if m.teamOpen {
						m.goal = b.Goal
						m.splitGoal()
						m.goal = b.description()
						m.openFlow()
					}
				})
			})
		})
	}
}
