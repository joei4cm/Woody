package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/locale"
	"woody/internal/workspace"
)

// A brief is private to the local host. Shipping notes are user records,
// never inferred from a green test or a kept diff.
type projectBrief struct {
	Goal, Acceptance, Version, Artifact, Release string
	editing                                      bool
	tab                                          int
	filter                                       string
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
	w, h := c.Size()
	bar := &m.panels().Left
	width := bar.Extent(218, 174, w*.34)
	b, ready := m.brief(), m.canSwitchRepo()
	tasks := m.projectTasks()
	available := w - width - 16
	pad := max(float32(20), min(36, available*.035), (available-1130)/2)
	side := &m.panels().Secondary
	sideMax := max(214, min(375, available-2*pad-469))
	sideWidth := side.Extent(268, 214, sideMax)
	split := available-2*pad-sideWidth >= 465
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
		if width > 0 {
			m.projectRail(c, p, width, ready)
		}
		insetPanel(ui.Column(c).Basis(0).Grow(1), p, width).Children(func() {
			// Preserve the cover clock and tab focus across stage changes.
			scroll := ui.Scroll(c).Key(b).Grow(1)
			type stage struct {
				tab    int
				filter string
			}
			current := stage{b.tab, b.filter}
			type position struct {
				ui.ScrollState
				stage
			}
			state := ui.Local(scroll, "project-scroll", func() position { return position{stage: current} })
			if state.stage != current {
				state.stage = current
				if c.Preferences().ReduceMotion {
					state.ScrollTo(0, 0, ui.Animation{})
				} else {
					state.ScrollTo(0, 0, ui.Animation{Duration: assets.ChangeTime})
				}
			}
			scroll.TrackScroll(&state.ScrollState).Children(func() {
				m.projectCover(c, p, available, h, pad, len(tasks))
				m.projectTabs(c, p, b, pad, width == 0, side)
				assets.Change(c, ui.Column(c).Padding(18, pad, 26, pad).Gap(16), current).Children(func() {
					if !ready || m.sessionState() == core.StateFailed {
						m.currentWork(c, p)
					}
					if b.tab == 0 && m.sharing.host != nil && (len(m.sharing.receivedPositions) > 0 || m.sharing.note != nil) {
						m.continuityShortcut(c, p)
					}
					if split && sideWidth > 0 {
						ui.Row(c).AlignItems(ui.Stretch).Gap(24).Children(func() {
							ui.Column(c).Basis(0).Grow(1).Gap(18).Children(func() { m.projectStages(c, p, b, ready, tasks) })
							ui.Column(c).Width(sideWidth).Children(func() {
								rule := ui.Box(c).Absolute().Top(0).Bottom(0).Width(1).Background(p.line)
								if c.Direction() == ui.RightToLeft {
									rule.Right(0)
								} else {
									rule.Left(0)
								}
								ui.Column(c).Padding(0, 12, 0, 22).Gap(16).Children(func() { m.projectSummary(c, p, tasks, b) })
								side.Grip(c, locale.T(c, "任务摘要"), true, -1, sideWidth, 214, sideMax, m.saveLayout)
							})
						})
					} else {
						m.projectStages(c, p, b, ready, tasks)
						if sideWidth > 0 {
							ui.Box(c).Height(1).Background(p.line)
							m.projectSummary(c, p, tasks, b)
						}
					}
				})
			})
		})
	})
}

func (m *Model) projectCover(c *ui.Context, p paint, available, windowHeight, pad float32, total int) {
	height := min(float32(150), max(106, windowHeight*.185))
	assets.PanoramaActive(c, ui.Column(c).Height(height).Clip().Padding(0, pad).Justify(ui.Center).Gap(8), m.appearance.landscape().ID, !m.modalOpen() && !m.commandOpen).Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			assets.Symbol(c, iconRepo).TextColor(p.ink2)
			ui.Text(c, locale.T(c, "项目概览")).FontSize(12).FontWeight(500).TextColor(p.ink2)
			_, repo := m.session.Repo()
			if repo.Branch != "" {
				ui.Box(c).Size(1, 12).MarginX(3).Background(p.control)
				assets.Inline(c, iconBranch).TextColor(p.ink2)
				p.fonts.Monospace(ui.Text(c, repo.Branch)).MaxWidth(available * .24).SingleLine().FontSize(12).TextColor(p.ink2).Tooltip(repo.Branch)
			}
		})
		ui.Text(c, m.currentProjectName()).FontSize(min(30, height*.23)).FontWeight(600).MaxWidth(available * .55).SingleLine().Tooltip(m.repoPath)
		ui.Row(c).AlignItems(ui.Center).FontSize(12).TextColor(p.ink2).Gap(6).Children(func() {
			assets.Symbol(c, iconGroup)
			ui.Text(c, fmt.Sprintf(locale.T(c, "%d 个工作组"), len(m.workgroups)))
			ui.Box(c).Size(3, 3).Radius(2).Background(p.ink3).MarginX(4)
			assets.Inline(c, iconPlan)
			ui.Text(c, fmt.Sprintf(locale.T(c, "%d 项任务"), total))
		})
	})
}

func (m *Model) projectTabs(c *ui.Context, p paint, b *projectBrief, pad float32, railHidden bool, side *assets.Pane) {
	ui.Row(c).Padding(0, pad-6).Gap(4).AlignItems(ui.Center).Children(func() {
		for i, k := range []struct {
			name string
			icon *ui.SVG
		}{{"需求定义", iconPrompt}, {"团队协作", iconGroup}, {"开发与验收", iconTest}, {"封装与发布", iconCanvas}} {
			name := locale.T(c, k.name)
			active := b.tab == i
			tab := assets.Control(c).Height(47).Padding(0, 9).Center().Gap(7).Label(name).Tooltip(name).Shrink(1).MinWidth(40)
			fg := p.ink2
			if active || tab.Hovered() {
				fg = p.brand
			}
			tab.Children(func() {
				target := float32(0)
				if active {
					target = 1
				}
				if k := tab.Animate("underline", target, assets.ChangeTime); k > 0 {
					ui.Box(c).Absolute().Left(6).Right(6).Bottom(0).Height(2).Radius(1).Background(p.brand).TransformOrigin(.5, .5).Scale(k, 1).Opacity(k)
				}
				assets.PressIcon(c, tab, k.icon).TextColor(fg)
				ui.Text(c, name).SingleLine().Shrink(1).FontSize(13.5).TextColor(fg).FontWeight(500).LetterSpacing(p.fonts.Spacing(name))
			})
			if tab.Clicked() {
				b.tab, b.filter = i, ""
			}
		}
		ui.Box(c).Grow(1)
		action := "收起"
		if side.Hidden {
			action = "展开"
		}
		hint := locale.T(c, action) + " · " + locale.T(c, "任务摘要")
		if glyph(c, p, iconPanels, hint, hint, false, false, true) {
			side.Hidden = !side.Hidden
			m.saveLayout()
		}
		if railHidden && glyph(c, p, iconSettings, locale.T(c, "成员与设置"), locale.T(c, "成员与设置"), false, false, true) {
			m.openPreferences(settingsHome)
		}
	})
	ui.Box(c).Height(1).Background(p.line)
}

func (m *Model) projectRail(c *ui.Context, p paint, width float32, ready bool) {
	w, _ := c.Size()
	ui.Column(c).Width(width).Padding(4, 10, 10, 10).Children(func() {
		ui.Row(c).Height(38).Padding(0, 5).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locale.T(c, "我的项目")).FontSize(12).FontWeight(500).TextColor(p.ink2).Grow(1)
			if glyph(c, p, iconPlus, locale.T(c, "导入仓库"), locale.T(c, "导入 Git 仓库"), false, !ready, true) {
				m.pickRepo()
			}
		})
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				for _, proj := range m.projects {
					if proj.Kind != workspace.KindGitRepo {
						continue
					}
					active := proj.ID == m.currentProjectID
					row := assets.Control(c).Label(locale.T(c, "打开 ")+proj.Name).Height(38).Padding(0, 8).Gap(9).Radius(7).Tooltip(proj.RootPath).AlignItems(ui.Center).Disabled(!ready).DimDisabled(false)
					if active {
						row.Background(p.canvas).Border(1, p.line).Shadow(0, 1, 2, 0, p.ink.Alpha(.045))
					} else if row.Hovered() {
						row.Background(p.hover)
					}
					row.Children(func() {
						tint := assets.Tint(c, proj.Name)
						ui.Box(c).Size(22, 22).Radius(6).Background(tint.Alpha(.11)).Center().Children(func() { assets.Inline(c, iconRepo).TextColor(tint) })
						ui.Text(c, proj.Name).FontSize(13).SingleLine().Basis(0).Grow(1).FontWeight(500)
						if active {
							ui.Box(c).Size(6, 6).Radius(3).Background(p.brand)
						}
					})
					if row.Clicked() && !active && ready {
						m.SelectProject(proj.ID)
					}
				}
				ui.Box(c).Height(1).Background(p.line).Margin(13, 6)
				ui.Text(c, locale.T(c, "执行成员")).FontSize(12).TextColor(p.ink2).FontWeight(500).Padding(0, 6, 6, 6)
				members := 0
				member := func(id, detail string, disabled bool) {
					members++
					cfg, _ := m.binding(id)
					name := m.agentDisplayName(id)
					btn := assets.Control(c).Label(locale.T(c, "开始对话")+" · "+name).Tooltip(name+" · "+detail).Height(43).Radius(7).Gap(9).Padding(0, 7).AlignItems(ui.Center).Disabled(!ready || disabled)
					if btn.Hovered() {
						btn.Background(p.hover)
					}
					btn.Children(func() {
						m.avatarBadge(c, p, cfg.AvatarID, id, 26, avatarInitial(name), p.brand)
						ui.Column(c).Basis(0).Grow(1).Gap(2).Children(func() {
							ui.Text(c, name).FontSize(13).SingleLine()
							if detail != "" {
								ui.Text(c, detail).FontSize(11).TextColor(p.ink2).SingleLine()
							}
						})
						if btn.Hovered() {
							assets.Inline(c, iconDM).TextColor(p.brand)
						}
					})
					if btn.Clicked() && ready && !disabled {
						m.SelectAgent(id)
						m.dispatchWorkgroup = false
						m.page = pageDM
						m.panels().Editor.Hidden = false
					}
				}
				for _, a := range m.own {
					detail := a.ModelID
					if a.ExecKind == "cli" {
						detail = a.ExecCLI
					}
					if detail == "" {
						detail = locale.T(c, "未绑定模型")
					}
					member("provider:"+a.ID, detail, a.Disabled)
				}
				for _, a := range m.agents {
					if selectable(a.Status) {
						member(a.ID, locale.T(c, "本机 CLI"), false)
					}
				}
				if members == 0 {
					ui.Text(c, locale.T(c, "暂无可用成员")).FontSize(12).TextColor(p.ink3).Padding(8)
				}
			})
		})
		b := assets.Control(c).Height(36).Gap(8).Radius(7).AlignItems(ui.Center).Padding(0, 8)
		if b.Hovered() {
			b.Background(p.active)
		}
		b.Children(func() {
			assets.Symbol(c, iconSettings).TextColor(p.ink2)
			ui.Text(c, locale.T(c, "成员与模型")).SingleLine().FontSize(13).TextColor(p.ink2).Grow(1)
			assets.Inline(c, iconForward).TextColor(p.ink3)
		})
		if b.Clicked() {
			m.page = pageProvider
		}
		m.panelSet("项目概览").Left.Grip(c, locale.T(c, "项目列表"), true, 1, width, 174, w*.34, m.saveLayout)
	})
}

// Count parent tasks here. The kanban expands parallel parts separately.
func projectCounts(tasks []workspace.TaskRecord) []int {
	counts := make([]int, len(boardColumns))
	for _, t := range tasks {
		if i := boardColumnOf(t.Status); i >= 0 {
			counts[i]++
		}
	}
	return counts
}

func taskTone(p paint, i int) ui.Color {
	return []ui.Color{p.ink3, p.info, p.amberDot, p.brand, p.img, p.red}[i]
}

func (m *Model) projectSummary(c *ui.Context, p paint, tasks []workspace.TaskRecord, b *projectBrief) {
	counts := projectCounts(tasks)
	ui.Row(c).AlignItems(ui.Center).Height(26).Gap(8).Children(func() {
		assets.Symbol(c, iconBoard).TextColor(p.ink2)
		ui.Text(c, locale.T(c, "任务摘要")).FontWeight(600).FontSize(14).Grow(1)
		if glyph(c, p, iconForward, locale.T(c, "协作板"), locale.T(c, "协作板"), false, false, true) {
			m.showRecord("")
		}
	})
	if len(tasks) > 0 {
		ui.Row(c).Gap(3).Height(7).Radius(4).Clip().Children(func() {
			for i, n := range counts {
				if n > 0 {
					ui.Box(c).Height(7).Basis(0).Grow(float32(n)).Background(taskTone(p, i)).Tooltip(fmt.Sprintf("%s · %d", locale.T(c, boardColumns[i].label), n))
				}
			}
		})
		ui.Column(c).Gap(1).Children(func() {
			for i, n := range counts {
				if n == 0 {
					continue
				}
				key := boardColumns[i].label
				label := locale.T(c, key)
				active := b.tab == 2 && b.filter == key
				item := assets.Control(c).Label(label).Tooltip(label).Height(29).Gap(8).Padding(0, 6).Radius(5).AlignItems(ui.Center)
				if active {
					item.Background(p.active)
				} else if item.Hovered() {
					item.Background(p.hover)
				}
				item.Children(func() {
					statusDot(c, taskTone(p, i))
					ui.Text(c, label).FontSize(13).Grow(1).SingleLine().TextColor(p.ink2)
					ui.Text(c, fmt.Sprint(n)).FontSize(13).FontWeight(600).FontFeatures("tnum")
				})
				if item.Clicked() {
					b.tab, b.filter = 2, key
					if active {
						b.filter = ""
					}
				}
			}
		})

	} else {
		ui.Column(c).Gap(9).Children(func() {
			ui.Text(c, locale.T(c, "当前项目还没有任务")).FontSize(13).TextColor(p.ink2)
			ui.Text(c, locale.T(c, "在对话中派发第一个任务，回到这里查看进度。")).FontSize(12).TextColor(p.ink3).LineHeight(1.55)
			ui.Row(c).Children(func() { m.actionButton(c, p, locale.T(c, "开始对话"), iconDM, false, false, m.resumeProjectTask) })
		})
	}
	if b.tab != 1 {
		ui.Box(c).Height(1).Background(p.line)
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, locale.T(c, "项目工作组")).FontSize(14).FontWeight(600).Grow(1)
			if glyph(c, p, iconForward, locale.T(c, "工作组"), locale.T(c, "团队协作"), false, false, true) {
				b.tab = 1
			}
		})
		for i, g := range m.workgroups {
			if i == 3 {
				break
			}
			btn := assets.Control(c).Radius(7).Gap(8).AlignItems(ui.Center).Label(locale.T(c, "进入群聊") + " · " + g.Name).Tooltip(m.workgroupMembersLabel(c, g)).Height(34).Disabled(!m.canSwitchRepo())
			if btn.Hovered() {
				btn.Background(p.hover)
			}
			btn.Children(func() {
				m.teamFaces(c, p, g)
				ui.Text(c, g.Name).FontSize(13).SingleLine().Basis(0).Grow(1)
				assets.Inline(c, iconForward).TextColor(p.ink3)
			})
			if btn.Clicked() {
				m.openProjectRoom(g.ID)
			}
		}
		if len(m.workgroups) == 0 {
			ui.Row(c).Children(func() {
				m.actionButton(c, p, locale.T(c, "创建工作组"), iconPlus, false, !m.canSwitchRepo(), m.OpenWorkgroupDialog)
			})
		}
	}
	if b.tab != 3 && (b.Version != "" || b.Artifact != "") {
		ui.Box(c).Height(1).Background(p.line)
		row := assets.Control(c).Gap(8).AlignItems(ui.Center).Radius(6).Padding(3, 0).Label(locale.T(c, "发布记录"))
		if row.Hovered() {
			row.Background(p.hover)
		}
		row.Children(func() {
			assets.Symbol(c, iconCanvas).TextColor(p.brand)
			ui.Column(c).Gap(5).Basis(0).Grow(1).Children(func() {
				ui.Text(c, locale.T(c, "发布记录")).FontSize(14).FontWeight(600)
				if b.Version != "" {
					p.fonts.Monospace(ui.Text(c, b.Version)).SingleLine().FontSize(12).TextColor(p.ink2)
				}
				if b.Artifact != "" {
					ui.Text(c, b.Artifact).SingleLine().FontSize(12).TextColor(p.ink3).Tooltip(b.Artifact)
				}
			})
			assets.Inline(c, iconForward).TextColor(p.ink3)
		})
		if row.Clicked() {
			b.tab = 3
		}
	}
}

func (m *Model) openProjectRoom(id string) {
	if !m.canSwitchRepo() {
		return
	}
	m.selectWorkgroup(id)
	m.page = pageDM
	m.panels().Editor.Hidden = false
}

func (m *Model) teamFaces(c *ui.Context, p paint, g workspace.Workgroup) {
	if len(g.MemberAgentIDs) == 0 {
		assets.Heading(c, iconGroup).TextColor(p.ink2)
		return
	}
	ui.Row(c).Children(func() {
		for i, id := range g.MemberAgentIDs {
			if i >= 3 {
				break
			}
			cfg, _ := m.binding(id)
			face := ui.Box(c).Padding(2).Radius(9).Background(p.canvas)
			if i > 0 {
				face.MarginLeft(-7)
			}
			face.Children(func() { m.avatarBadge(c, p, cfg.AvatarID, id, 23, avatarInitial(m.agentDisplayName(id)), p.brand) })
		}
	})
}

func (m *Model) activity(c *ui.Context, p paint, tasks []workspace.TaskRecord) {
	ui.Column(c).Gap(3).Children(func() {
		for _, t := range tasks {
			btn := assets.Control(c).Key(t.ID).Height(55).Padding(0, 7).Gap(10).Radius(7).AlignItems(ui.Center).Label(t.Description).Tooltip(t.Description)
			if m.page == pageBoard && m.boardDetail == t.ID {
				btn.Background(p.active)
			} else if btn.Hovered() {
				btn.Background(p.hover)
			}
			btn.Children(func() {
				fg, _ := statusColors(p, t.Status)
				icon := iconPlan
				switch boardColumnOf(t.Status) {
				case 1:
					icon = iconPlay
				case 2:
					icon = iconDiff
				case 3:
					icon = iconReady
				case 4:
					icon = iconArchive
				case 5:
					icon = iconUnverified
				}
				ui.Box(c).Size(30, 30).Radius(9).Center().Background(fg.Alpha(.09)).Children(func() { assets.PressIcon(c, btn, icon).TextColor(fg) })
				ui.Column(c).Gap(4).Basis(0).Grow(1).Children(func() {
					ui.Text(c, t.Description).SingleLine().FontWeight(500).FontSize(13)
					ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Text(c, m.ownerLabel(c, t)).FontSize(11.5).TextColor(p.ink2).Shrink(1).SingleLine()
						if t.UpdatedAt != "" {
							ui.Text(c, shortDate(t.UpdatedAt)).FontSize(11.5).TextColor(p.ink3)
						}
					})
				})
				statusPill(c, p, t.Status)
			})
			if btn.Clicked() {
				if m.page == pageBoard {
					m.toggleTask(t.ID)
				} else {
					m.showRecord(t.ID)
					m.panels().Output.Hidden = false
				}
			}
		}
	})
}

func (m *Model) resumeProjectTask() {
	m.page, m.inRoom = pageDM, false
	m.panels().Editor.Hidden = false
	m.panels().Footer.Hidden = false
}

func (m *Model) projectStages(c *ui.Context, p paint, b *projectBrief, ready bool, tasks []workspace.TaskRecord) {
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
				assets.Symbol(c, icon).TextColor(p.brand)
				ui.Text(c, locale.T(c, name)).FontSize(14).FontWeight(600)
			})
			area := assets.Feedback(c, ui.TextAreaBase(c, value)).Padding(10, 12).Radius(9).Background(p.canvas.Mix(p.chrome, .55)).Border(1, p.line).FontSize(assets.ReadingSize(c, 14)).LineHeight(1.55).Height(height).Label(locale.T(c, name)).Placeholder(locale.T(c, hint))
			if area.FocusWithin() || c.Preferences().HighContrast {
				area.Background(p.canvas).Border(1, p.brand)
			} else if area.Hovered() {
				area.Border(1, p.ink2)
			}
			if area.Changed() {
				b.note = "有未保存的修改"
			}
		})
	}
	save := func(extra func()) {
		ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			if extra != nil {
				extra()
			}
			ui.Box(c).Grow(1)
			m.actionButton(c, p, locale.T(c, "保存到本机"), iconSave, false, false, func() {
				if savePreference(m.briefPath(), b) != nil {
					b.note = "保存失败，请检查目录权限"
				} else {
					b.note = "已保存到本机"
					if b.tab == 0 {
						b.editing = false
					}
				}
			})
		})
		if b.note != "" {
			ui.Text(c, locale.T(c, b.note)).FontSize(12).TextColor(p.ink2)
		}
	}
	switch b.tab {
	case 0:
		if len(tasks) > 0 && !b.editing {
			// Records open read-only details. Only the live session above can accept work.
			history := tasks
			if live := m.session.Task(); live != nil && (!ready || m.sessionState() == core.StateFailed) {
				history = slices.DeleteFunc(slices.Clone(tasks), func(t workspace.TaskRecord) bool { return t.ID == live.ID })
			}
			if ready && m.sessionState() != core.StateFailed {
				if i := attentionRecord(history); i >= 0 {
					m.attentionShortcut(c, p, history[i])
					history = slices.Delete(slices.Clone(history), i, i+1)
				}
			}
			if len(history) > 0 {
				m.recentActivity(c, p, history, 3)
			}
			ui.Box(c).Height(1).Background(p.line)
			ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
				assets.Symbol(c, iconPrompt).TextColor(p.brand)
				ui.Text(c, locale.T(c, "项目目标")).FontWeight(600).FontSize(14).Grow(1)
				m.actionButton(c, p, locale.T(c, "编辑"), iconPrompt, false, false, func() { b.editing = true })
			})
			assets.Change(c, ui.Column(c).Gap(10).Padding(14).Radius(10).Background(p.subtle), b.editing).Children(func() {
				goal := strings.TrimSpace(b.Goal)
				if goal == "" {
					goal = locale.T(c, "本轮要解决什么问题？哪些内容不在范围内？")
				}
				ui.Text(c, goal).FontSize(assets.ReadingSize(c, 14)).FontWeight(500).LineHeight(1.5).MaxLines(3)
				if criteria := strings.TrimSpace(b.Acceptance); criteria != "" {
					ui.Text(c, locale.T(c, "验收标准")).FontSize(12).TextColor(p.brand).FontWeight(600)
					ui.Text(c, criteria).FontSize(assets.ReadingSize(c, 13)).TextColor(p.ink2).LineHeight(1.5).MaxLines(3)
				}
			})
		} else {
			field("项目目标", "本轮要解决什么问题？哪些内容不在范围内？", &b.Goal, 76)
			field("验收标准", "写下可验证的结果和边界条件…", &b.Acceptance, 88)
			if len(tasks) > 0 {
				m.actionButton(c, p, locale.T(c, "收起"), iconCollapse, false, false, func() { b.editing = false })
			}
		}
		save(func() {
			m.actionButton(c, p, locale.T(c, "交给成员"), iconDM, true, !ready || strings.TrimSpace(b.Goal) == "", func() {
				m.finishTransfer(projectTransfer{id: m.currentProjectID, text: b.description(c)})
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
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locale.T(c, "最近任务")).FontSize(15).FontWeight(600).Grow(1)
			if b.filter != "" {
				filtered := make([]workspace.TaskRecord, 0)
				for _, task := range tasks {
					if i := boardColumnOf(task.Status); i >= 0 && boardColumns[i].label == b.filter {
						filtered = append(filtered, task)
					}
				}
				tasks = filtered
				m.actionButton(c, p, locale.T(c, b.filter), iconClose, false, false, func() { b.filter = "" })
			}
		})
		if len(tasks) > 0 {
			m.activity(c, p, tasks)
		} else if b.filter != "" {
			ui.Text(c, locale.T(c, "没有匹配的任务")).FontSize(13).TextColor(p.ink2)
		} else {
			ui.Text(c, locale.T(c, "当前项目还没有任务")).FontSize(13).TextColor(p.ink2)
		}
	case 3:
		ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() { m.pullButton(c, p); ui.Text(c, locale.T(c, "代码审查")).TextColor(p.ink2).FontSize(12) })
		ui.Text(c, locale.T(c, "手动记录构建与发布结果。保存只更新本机记录，不会上传产物或触发部署。")).FontSize(13).TextColor(p.ink2)
		field("版本", "版本号或提交 ID", &b.Version, 50)
		field("封装产物", "产物路径、校验值或构建记录", &b.Artifact, 62)
		field("发布记录", "发布环境、链接和回退说明", &b.Release, 68)
		save(func() {
			m.actionButton(c, p, locale.T(c, "查看交付物"), iconCanvas, false, false, func() { m.page = pageDelivery })
		})
	}
	if b.tab == 1 && (!ready || m.sessionState() == core.StateFailed) {
		if live := m.session.Task(); live != nil {
			tasks = slices.DeleteFunc(slices.Clone(tasks), func(r workspace.TaskRecord) bool { return r.ID == live.ID })
		}
	}
	if len(tasks) > 0 && b.tab == 1 {
		m.recentActivity(c, p, tasks, 3)
	}
}

func (m *Model) recentActivity(c *ui.Context, p paint, tasks []workspace.TaskRecord, limit int) {
	if m.page != pageOverview || m.brief().tab == 1 {
		ui.Box(c).Height(1).Background(p.line).MarginTop(6)
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		assets.Symbol(c, iconHistory).TextColor(p.ink2)
		ui.Text(c, locale.T(c, "最近任务")).FontSize(14).FontWeight(600).Grow(1)
		if glyph(c, p, iconForward, locale.T(c, "查看全部 →"), locale.T(c, "协作板"), false, false, true) {
			m.showRecord("")
		}
	})
	m.activity(c, p, tasks[:min(limit, len(tasks))])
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
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				m.teamFaces(c, p, g)
				ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
					ui.Text(c, g.Name).FontWeight(600).FontSize(15)
					ui.Text(c, m.workgroupMembersLabel(c, g)).FontSize(12).TextColor(p.ink2)
				})
			})
			ui.Box(c).Height(1).Background(p.line)
			ui.Row(c).Gap(8).Wrap().Children(func() {
				m.actionButton(c, p, locale.T(c, "进入群聊"), iconDM, false, !ready, func() { m.openProjectRoom(g.ID) })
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

// Switching projects can be blocked by several different operations. Only
// a live review can lead to acceptance, never a historical board entry.
func (m *Model) currentWork(c *ui.Context, p paint) {
	st, cancelling := m.session.State()
	status, action, live := locale.T(c, "当前任务"), locale.T(c, "回到当前任务"), false
	tone, icon := p.brand, iconPrompt
	jump := m.resumeProjectTask
	switch {
	case m.session.ConflictGate():
		status, tone, icon = locale.T(c, "工作区存在冲突，请先核对并处理文件。"), p.red, iconUnverified
	case cancelling:
		status, tone, icon = locale.T(c, "正在安全停止…"), p.amber, iconStop
	case len(m.permissions) > 0:
		status, tone, icon = locale.T(c, "工具审批"), p.amber, iconUnverified
	case m.gitWriter != nil || m.github != nil && m.github.writing:
		status, live, icon = "GitHub · "+locale.T(c, "执行中"), true, iconBranch
		jump = nil
	case m.waiting != nil:
		status, live, icon = locale.T(c, "正在回复…"), true, iconDM
	case st == core.StatePlanning:
		status, live, icon = locale.T(c, "正在生成计划…"), true, iconPlan
	case st == core.StatePlanned:
		status, icon = locale.T(c, "计划已就绪。请核对步骤，确认后开始执行。"), iconPlan
	case st == core.StateRunning:
		status, live, icon = locale.T(c, "正在执行计划，可以随时取消。"), true, iconPlay
	case st == core.StateReviewing && m.session.Review() != nil:
		status, action, icon = locale.T(c, "待验收"), locale.T(c, "查看审查"), iconDiff
		rev := m.session.Review()
		switch {
		case rev.Stale:
			status, tone = locale.T(c, "保护外部编辑"), p.amber
		case rev.TestStatus == core.TestFailed:
			status, tone = locale.T(c, "仍有测试失败"), p.red
		case rev.TestStatus == core.TestRunning:
			status, live = locale.T(c, "运行测试"), true
		case m.riskAck():
			status, tone = locale.T(c, "待复核"), p.amber
		case rev.TestStatus != core.TestPassed:
			status, tone = locale.T(c, "未验证"), p.amber
		}
	case st == core.StateFailed:
		status, tone, icon = locale.T(c, "失败"), p.red, iconUnverified
	}
	assets.Change(c, ui.Column(c).Radius(10).Clip().Background(tone.Alpha(.065)), status).Children(func() {
		ui.Row(c).Gap(10).Padding(11, 14).AlignItems(ui.Center).Children(func() {
			assets.Symbol(c, icon).TextColor(tone)
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				ui.Text(c, status).FontSize(assets.LabelSize(c, 13)).FontWeight(600).TextColor(tone)
				if job := m.session.Task(); job != nil && jump != nil && m.waiting == nil && job.Description != "" {
					summary := job.Description
					for _, record := range m.projectTasks() {
						if record.ID == job.ID {
							summary = m.ownerLabel(c, record) + "  ·  " + summary
							break
						}
					}
					ui.Text(c, summary).Tooltip(summary).FontSize(assets.LabelSize(c, 13)).MaxLines(2).TextColor(p.ink2)
				}
			})
			if jump != nil {
				m.actionButton(c, p, action, iconForward, true, false, jump)
			}
		})
		if live && !m.modalOpen() {
			if st == core.StateRunning {
				m.runProgress(c, p)
			} else {
				assets.Activity(c, tone)
			}
		}
	})
}

// Show one useful next stop even when the summary rail is hidden. Opening
// a historical record never accepts a review, retries a job or starts work.
func attentionRecord(tasks []workspace.TaskRecord) int {
	review := -1
	for i, t := range tasks {
		switch t.Status {
		case "failed", "blocked", "review-findings":
			return i
		case "reviewing", "review-pending", "assembled":
			if review < 0 {
				review = i
			}
		}
	}
	return review
}

func (m *Model) attentionShortcut(c *ui.Context, p paint, t workspace.TaskRecord) {
	fg, _ := statusColors(p, t.Status)
	icon := iconDiff
	if t.Status == "failed" || t.Status == "blocked" {
		icon = iconUnverified
	}
	btn := assets.Control(c).Key(t.ID).Radius(10).Padding(11, 13).Gap(11).AlignItems(ui.Center).Label(t.Description).Tooltip(t.Description)
	btn.Background(p.canvas.Mix(fg, .045)).Border(1, fg.Alpha(.24))
	if btn.Hovered() || btn.FocusWithin() {
		btn.Background(p.canvas.Mix(fg, .09))
	}
	btn.Children(func() {
		assets.PressIcon(c, btn, icon).TextColor(fg)
		ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, locale.T(c, taskStatusLabel(t.Status))).FontSize(12).TextColor(fg).FontWeight(600).SingleLine().Shrink(1)
				ui.Text(c, m.ownerLabel(c, t)).FontSize(12).TextColor(p.ink2).SingleLine().Shrink(1)
			})
			ui.Text(c, t.Description).FontSize(14).FontWeight(550).MaxLines(2)
		})
		ui.Text(c, locale.T(c, "任务详情")).FontSize(12).TextColor(p.ink2).MaxWidthPercent(25).SingleLine()
		assets.Inline(c, iconForward).TextColor(p.ink2)
	})
	if btn.Clicked() {
		m.showRecord(t.ID)
		m.panels().Output.Hidden = false
	}
}
