package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/locale"
	"woody/internal/perf"
	"woody/internal/windowframe"
	"woody/internal/workspace"
)

func (m *Model) header(c *ui.Context, p paint) {
	w, _ := c.Size()
	w = windowframe.Width(c, w)
	_, info := m.session.Repo()
	branch, dirty := info.Branch, info.DirtyFilesCount
	name := m.currentProjectName()
	if m.demo != demoNone {
		name, branch, dirty = "payments-api", "main", 2
	}
	if m.repoPath == "" && m.demo == demoNone {
		name = locale.T(c, "打开项目")
		branch, dirty = "", 0
	}
	st, cancelling := m.session.State()
	busy := st == core.StatePlanning || st == core.StateRunning || cancelling
	// Keep the three navigation controls centered even when the path changes.
	windowframe.Header(c, m.currentDensity().headerHeight(), 12).Gap(6).AlignItems(ui.Center).Background(p.chrome).Children(func() {
		ui.Row(c).Basis(0).Grow(1).AlignItems(ui.Center).Gap(8).Children(func() {
			brandMark(c, 26)
			if m.demo == demoNone && (w >= 1160 || (m.page == pageResearch || m.repoPath == "") && w >= 880) {
				ui.Text(c, "Woody").FontSize(15).FontWeight(600).MarginRight(6)
			}
			if m.demo == demoNone {
				m.viewSwitcher(c, p)
			} else if w >= 920 {
				ui.Text(c, "Woody").FontSize(15).Bold()
			}
			if m.page == pageResearch {
				return
			}
			ui.Box(c).Size(1, 18).Background(p.line)
			repo := assets.Control(c).Shrink(1).Height(32).Center().Padding(0, 6).Gap(6).Radius(8).Disabled(!m.canSwitchRepo()).DimDisabled(false).Tooltip(name)
			if repo.Hovered() {
				repo.Background(p.subtle)
			}
			repo.Children(func() {
				assets.Symbol(c, iconRepo).TextColor(p.ink2)
				ui.Text(c, name).Shrink(1).MaxWidth(max(56, w/2-339)).FontSize(13).Bold().SingleLine()
				assets.Inline(c, iconDown).TextColor(p.ink3)
			})
			if repo.Clicked() {
				m.projectMenuOpen = !m.projectMenuOpen
				m.commandOpen = false
			}
			if !m.interactiveDone {
				m.interactiveDone = true
				perf.MarkEnd("window.interactive")
			}
			if branch != "" && w >= 1120 && m.page != pageOverview {
				assets.Inline(c, iconBranch).TextColor(p.ink3)
				p.fonts.Monospace(ui.Text(c, branch)).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1).Tooltip(branch)
			}
		})
		ui.Row(c).Role(ui.RoleTabList).Gap(4).Center().Children(func() {
			if m.page == pageResearch && m.repoPath != "" && w >= 690 {
				m.projectShortcut(c, p, st, w)
				return
			}
			if m.page == pageResearch || m.repoPath == "" && m.demo == demoNone && m.page == pageDM {
				return
			}
			for _, item := range []struct {
				label string
				icon  *ui.SVG
				page  page
			}{{locale.T(c, "对话"), iconDM, pageDM}, {locale.T(c, "协作板"), iconBoard, pageBoard}, {locale.T(c, "交付物"), iconCanvas, pageDelivery}} {
				if p.fonts.SectionTab(c, item.icon, item.label, m.page == item.page, false, min(114, max(74, (w-570)/4)), m.currentDensity().headerHeight()-1) {
					m.page = item.page
					m.commandOpen = false
					m.projectMenuOpen = false
				}
			}
		})
		ui.Row(c).Basis(0).Grow(1).Gap(2).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1)
			if m.fixture || m.demo != demoNone {
				pill(c, locale.T(c, "演示"), p.amber, p.amberBg, p.amberBg)
			}
			if busy && (m.page != pageResearch || w < 690) || dirty > 0 && w >= 840 && m.page != pageResearch {
				label := fmt.Sprintf(locale.T(c, "%d 个改动受保护"), dirty)
				if w < 1200 {
					label = fmt.Sprintf(locale.T(c, "保护 %d 项"), dirty)
				}
				if busy {
					label = locale.T(c, "执行中")
					if len(m.permissions) > 0 {
						label = locale.T(c, "工具审批")
					}
				}
				ui.Text(c, label).Shrink(1).Tooltip(label).FontSize(12).TextColor(p.ink2).SingleLine().Padding(0, 4)
			}
			if m.demo == demoNone && (m.page == pageResearch || m.repoPath == "" || w >= 1120 || m.creative.cancel != nil || m.creative.unread) {
				if toolButton(c, p, iconFlow, locale.T(c, "工作流"), w >= 1060 && (m.page == pageResearch || m.repoPath == ""), m.creative.unread || m.creative.cancel != nil) {
					m.openCreative("")
				}
			}
			if m.demo == demoNone && toolButton(c, p, iconResident, "Computer Use", false, false) {
				m.openComputer()
			}
			if m.demo == demoNone && toolButton(c, p, iconInbox, locale.T(c, "工作中心"), false, m.center.open) {
				m.openWorkCenter()
			}
			if m.demo == demoNone && toolButton(c, p, iconSettings, locale.T(c, "设置"), w >= 1240, m.prefs.open) {
				m.openPreferences(settingsHome)
			}
			if m.page == pageDM && (m.repoPath != "" || m.demo != demoNone) {
				label, ico := locale.T(c, "专注"), iconExpand
				if m.focusMode {
					label, ico = locale.T(c, "展开"), iconCollapse
				}
				if toolButton(c, p, ico, label, false, m.focusMode) {
					m.focusMode = !m.focusMode
				}
			}
			deviceLabel := locale.T(c, "设备连接")
			pending := m.sharing.note != nil || m.sharing.outgoing != nil
			if len(m.sharing.receivedPositions) > 0 {
				pending = true
				deviceLabel = locale.T(c, "跨设备接续")
			} else if pending {
				deviceLabel = locale.T(c, "设备草稿")
			}
			if m.demo == demoNone && toolButton(c, p, iconDevices, deviceLabel, pending && w >= 1210, m.sharing.host != nil || m.sharing.open) {
				if pending {
					m.sharing.settings, m.sharing.history = false, false
				}
				m.sharing.open = true
				m.commandOpen = false
				m.projectMenuOpen = false
			}
			if toolButton(c, p, iconPalette, locale.T(c, "主题"), false, m.themeOpen) {
				m.themeOpen = true
				m.commandOpen = false
				m.projectMenuOpen = false
			}
			if toolButton(c, p, iconSearch, locale.Shortcut("Ctrl K"), w >= 1000, m.commandOpen) {
				m.commandOpen = !m.commandOpen
				m.projectMenuOpen = false
			}
		})
	})
	if m.insetPage() {
		return
	}
	ui.Box(c).Height(1).Absolute().Left(0).Right(0).Top(m.currentDensity().headerHeight() - 1).Background(p.line)
}

func toolButton(c *ui.Context, p paint, icon *ui.SVG, label string, showText, selected bool) bool {
	b := assets.Control(c).Height(32).Radius(6).Center().Gap(5).Label(label).Tooltip(label)
	if showText {
		b.Padding(0, 9)
	} else {
		b.Width(32)
	}
	b.Children(func() {
		// A 26 dp face inside a stable 32 dp pointer target.
		face := assets.Feedback(c, ui.Box(c).Absolute().ZIndex(-1).IgnoreInput(true).Top(3).Bottom(3).Left(2).Right(2).Radius(7))
		fg := assets.Selection(c, b, face, selected)
		if !selected && !b.Pressed() && !b.Hovered() && label == locale.Shortcut("Ctrl K") {
			face.Background(p.subtle)
		}
		assets.PressIcon(c, b, icon).TextColor(fg)
		if icon == iconDevices && (label == locale.T(c, "设备草稿") || label == locale.T(c, "跨设备接续")) {
			ui.Box(c).Absolute().Top(3).Right(3).Size(6, 6).Radius(3).Background(p.amberDot)
		}
		if showText {
			ui.Text(c, label).FontSize(12).TextColor(fg).SingleLine()
		}
	})
	return b.Clicked()
}

// A draft shares the window with the roster. Only active tasks need a
// request summary, and a narrow review gives those columns to the diff.
func (m *Model) paneWidths(w float32) (left, summary float32) {
	if m.focusMode {
		return 0, 0
	}
	_, summary, _ = frameFor(w)
	left = m.leftSize(w)
	st := m.sessionState()
	if m.demo != demoNone {
		st, _ = m.demoTask()
	}
	switch st {
	case core.StateReviewing:
		if w < 1100 {
			summary = 0
		}
	case core.StatePlanning, core.StatePlanned, core.StateRunning, core.StateCancelled, core.StateFailed:
	default:
		return left, 0
	}
	if w < 940 {
		left = 0
	}
	if summary > 0 {
		summary = m.panels().Secondary.Extent(summary, 224, summaryLimit(w, left))
	}
	return left, summary
}

func (m *Model) panes(c *ui.Context, p paint, main func(*ui.Context, paint)) {
	w, _ := c.Size()
	left, summary := m.paneWidths(w)
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
		if left > 0 {
			m.sidebar(c, p, left)
		}
		if summary > 0 {
			ui.Column(c).Width(summary).Background(p.canvas).Clip().Children(func() {
				m.composer(c, p)
				m.panels().Secondary.Grip(c, locale.T(c, "任务摘要"), true, 1, summary, 224, summaryLimit(w, left), m.saveLayout)
			})
			ui.Box(c).Width(1).Background(p.line)
		}
		panel := ui.Column(c).Basis(0).Grow(1).Background(p.canvas).Clip()
		if m.insetPage() {
			insetPanel(panel, p, left)
		}
		assets.Change(c, panel, struct {
			Project, Member, Group string
			Room                   bool
		}{m.currentProjectID, m.selectedID, m.currentWorkgroupID, m.inRoom}).Children(func() { main(c, p) })
	})
}

func (m *Model) sidebar(c *ui.Context, p paint, left float32) {
	ui.Column(c).Width(left - 1).Background(p.chrome).Children(func() { m.roster(c, p); m.rosterGrip(c, left) })
	if !m.insetPage() {
		ui.Box(c).Width(1).Background(p.line)
	}
}

func (m *Model) openPage(c *ui.Context, p paint) {
	ui.Scroll(c).Grow(1).Children(func() {
		width, height := c.Size()
		size := min(752, width-48)
		top := max(float32(24), (height-m.currentDensity().headerHeight()-475)*.42)
		if m.page == pageDM && (m.fixture || len(m.own) > 0 || len(m.agents) > 0) {
			top += 32
		}
		if m.page == pageDM && height < 720 {
			top = 16
		}
		if len(m.projects) > 0 || m.repoError != "" {
			top = min(48, top)
		}
		ui.Column(c).Padding(top, 20, 24, 20).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Width(size).Gap(10).Children(func() {
				if m.research.current == nil {
					m.newNotebook()
				}
				n := m.research.current
				showConversation := !m.opening && m.repoError == "" && m.page == pageDM
				home := showConversation && len(n.turns) == 0 && len(n.refs) == 0
				if showConversation {
					if home {
						if n.input != nil && n.input.name != "" && n.input.problem == "" {
							m.referencePreview(c, p, n.input, size)
							m.researchComposer(c, p, n, 0, size, height)
						} else {
							m.homeSurface(c, p, n, size, height)
						}
						if len(m.projects) > 0 && toolButton(c, p, iconInbox, locale.T(c, "工作中心"), true, false) {
							m.openWorkCenter()
						}
					} else {
						b := assets.Control(c).Height(64).Gap(12).AlignItems(ui.Center).Padding(0, 16).Label(locale.T(c, "最近会话")).Background(p.canvas).Border(1, p.line).Radius(12)
						if b.Hovered() {
							b.Background(p.active)
						}
						b.Children(func() {
							assets.PressIcon(c, b, iconDM).TextColor(p.brand)
							ui.Text(c, notebookTitle(n, c.Locale())).Grow(1).Basis(0).SingleLine().FontSize(15).FontWeight(500)
							assets.Symbol(c, iconForward).TextColor(p.brand)
						})
						if b.Clicked() {
							m.page = pageResearch
						}
					}
				} else {
					ui.Text(c, locale.T(c, "打开项目")).FontSize(23).FontWeight(600)
					ui.Text(c, locale.T(c, "选定执行成员，确认计划后再改代码。审查差异和测试结果后，由你决定保留或撤销。")).TextColor(p.ink2)
				}
				ui.Column(c).Gap(12).Children(func() {
					ui.Row(c).Gap(9).Wrap().AlignItems(ui.Center).Children(func() {
						if m.page == pageDM && !m.opening {
							if toolButton(c, p, iconRepo, locale.T(c, "选择仓库目录…"), true, false) {
								m.pickRepo()
							}
						} else {
							m.actionButton(c, p, locale.T(c, "选择仓库目录…"), iconRepo, true, m.opening, m.pickRepo)
						}
						if width > 700 {
							p.fonts.Monospace(ui.Text(c, locale.Shortcut("Ctrl O"))).FontSize(12).TextColor(p.ink3)
						}
						ui.Box(c).Grow(1)
						if home {
							m.creativeStart(c, n)
							ui.Box(c).Grow(1)
						}
						if !m.opening && m.page == pageDM {
							if toolButton(c, p, iconHistory, locale.T(c, "本机会话"), true, false) {
								m.openNotes()
							}
						}
						if toolButton(c, p, iconDevices, locale.T(c, "设备连接"), true, false) {
							m.sharing.open = true
						}
					})
					if m.opening {
						ui.Text(c, locale.T(c, "正在建立工作区快照…")).TextColor(p.brand)
					}
					if m.repoError != "" {
						banner(c, p, "bad", locale.T(c, "这个目录打不开"), m.repoError)
					}
					shown := 0
					for i := len(m.projects) - 1; i >= 0 && shown < 4; i-- {
						proj := m.projects[i]
						if proj.Kind != workspace.KindGitRepo {
							continue
						}
						if shown == 0 {
							ui.Box(c).Height(1).Background(p.line)
							sectionLabel(c, p, locale.T(c, "已登记的仓库"))
						}
						shown++
						b := assets.Control(c).Gap(10).Height(36).Radius(8).Padding(0, 8).AlignItems(ui.Center).Disabled(m.opening)
						if b.Hovered() {
							b.Background(p.hover)
						}
						b.Children(func() {
							assets.Symbol(c, iconRepo).TextColor(p.brand)
							ui.Text(c, proj.Name).SingleLine().Bold().MaxWidth(200)
							ui.Text(c, proj.RootPath).FontSize(12).TextColor(p.ink3).SingleLine().Grow(1)
						})
						if b.Clicked() {
							m.SelectProject(proj.ID)
						}
					}
				})
			})
		})
	})
}

func (m *Model) insetPage() bool {
	return m.demo == demoNone && (m.page == pageBoard || m.page == pageDelivery || m.page == pageResearch || m.page == pageOverview || m.page == pageDM && m.repoPath != "" && canCompose(m.sessionState()))
}
func insetPanel(panel ui.Element, p paint, left float32) ui.Element {
	var start float32
	if left == 0 {
		start = 8
	}
	return panel.Margin(0, 8, 8, start).Border(1, p.line).Background(p.canvas).Radius(12).Clip().Shadow(0, 1, 3, 0, ui.RGBA(20, 25, 40, .035))
}

func panelHeader(c *ui.Context, p paint, fn func()) {
	ui.Row(c).Height(48).Padding(0, 16).Gap(8).AlignItems(ui.Center).Children(fn)
	ui.Box(c).Height(1).Background(p.line)
}

// Keep the executing checkout visible while reading across projects.
// This shortcut only navigates. It never approves a plan or moves text.
func (m *Model) projectShortcut(c *ui.Context, p paint, st core.State, width float32) {
	dest, label, col := pageOverview, "项目概览", p.ink2
	switch st {
	case core.StatePlanning, core.StateRunning:
		dest, label, col = pageDM, taskStatusLabel(string(st)), p.brand
	case core.StatePlanned, core.StateReviewing:
		dest, label, col = pageDM, taskStatusLabel(string(st)), p.amber
	case core.StateFailed:
		dest, label, col = pageDM, "失败", p.red
	}
	if len(m.permissions) > 0 {
		dest, label, col = pageDM, "工具审批", p.amber
	}
	name := m.currentProjectName()
	status := locale.T(c, label)
	title := name + " · " + status
	b := assets.Control(c).Label(title).Tooltip(title).Height(30).MaxWidth(min(324, width*.3)).Padding(0, 9).Radius(8).AlignItems(ui.Center).Gap(7)
	if b.Hovered() {
		b.Background(p.active)
	}
	b.Children(func() {
		assets.PressIcon(c, b, iconRepo).TextColor(p.ink2)
		ui.Text(c, name).FontSize(13).FontWeight(500).SingleLine().Shrink(1)
		ui.Box(c).Size(5, 5).Radius(3).Background(col)
		ui.Text(c, status).FontSize(12).TextColor(col).SingleLine().MaxWidth(width * .14)
		assets.Inline(c, iconForward).TextColor(p.ink2)
	})
	if b.Clicked() {
		m.page = dest
	}
}

// Keep the illustration and draft on one surface. The composer retains
// its own focus ring and the editor's full keyboard and resize behavior.
func (m *Model) homeSurface(c *ui.Context, p paint, n *notebook, width, height float32) {
	pad := float32(18)
	if height < 690 || width < 560 {
		pad = 10
	}
	surface := ui.Column(c).Radius(20).Background(p.canvas).Border(1, p.line)
	if !c.Preferences().HighContrast && !c.Preferences().ReduceTransparency {
		surface.Shadow(0, 8, 28, -6, ui.RGBA(15, 35, 47, .10))
	}
	surface.Clip().Children(func() {
		m.welcome(c, n, width)
		ui.Column(c).Padding(pad-4, pad, pad, pad).Children(func() {
			m.researchComposer(c, p, n, 0, width-2*pad, height)
		})
	})
}
