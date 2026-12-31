package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/discover"
	"woody/internal/locale"
	"woody/internal/perf"
	"woody/internal/provider"
	"woody/internal/redact"
	"woody/internal/workspace"
)

// View builds one frame. It is what the window shows.
func (m *Model) View(c *ui.Context) {
	// Serialize the frame with background agent and registry updates.
	m.mu.Lock()
	defer m.mu.Unlock()
	defer m.observeContinuity()
	if !m.creative.open || m.creative.mode != directorMode {
		m.director.sound.Stop()
		m.director.posters.reset()
	} else if !c.WindowActive() {
		m.director.sound.Stop()
		m.director.posters.Pause()
	}
	dark := c.Theme().Dark
	if m.appearance.Mode != "" {
		dark = m.appearance.Mode == "dark"
	}
	if m.forced {
		dark = m.forceDark
	}
	d := m.density
	if m.densityShot != nil {
		d = *m.densityShot
	}
	scene := m.appearance.landscape()
	src := scene.Tokens(dark)
	prefs := c.Preferences()
	family := m.typePicker.Active.Sans()
	if m.cachedScene != scene.ID || m.cachedTheme == nil || m.cachedTheme.Font != family || m.themePrefs != prefs || m.themeDensity != d || m.themeDark != dark {
		m.cachedScene = scene.ID
		m.cachedTheme = themeFor(src, dark, prefs, d)
		m.cachedTheme.Font = family
		m.themePrefs, m.themeDensity, m.themeDark = prefs, d, dark
	}
	c.SetTheme(m.cachedTheme)
	m.refresh()
	if m.inspection != nil {
		m.currentInspection()
	}
	m.checkDelivery()
	if m.page != pageProvider {
		m.settingsFromResearch = m.page == pageResearch
		if m.page != pageResearch && m.repoPath != "" && !m.opening {
			m.projectRepo, m.projectPage = m.repoPath, m.page
		}
	}
	if d := m.picker; d != nil && d.open && !d.editor && (m.page != pageDM || m.inRoom || d.owner != m.thread() || d.owner.mode == executeMode || m.waiting != nil) {
		d.open = false
	}
	if st := m.sessionState(); (st == core.StateRunning || st == core.StatePlanning) && len(m.permissions) == 0 && c.WindowActive() {
		// Agent events invalidate the view. Only the elapsed labels need a clock.
		c.After(time.Second)
	}
	m.EndClick("ui.click_response")
	p := paints(c, d, src)
	p.fonts = m.typePicker.Active
	m.typePicker.Poll(c)
	if !m.themeOpen {
		m.typePicker.Open = false
	}

	ui.Column(c).Fill().Background(p.chrome).Children(func() {
		if m.computer.open {
			m.computerView(c, p)
			return
		}
		if m.creative.open {
			m.creativeView(c, p)
			return
		}
		m.header(c, p)
		if !m.insetPage() && (m.repoPath != "" || m.page != pageDM || m.demo != demoNone) {
			m.subHeaderLine(c, p)
		}
		assets.Change(c, ui.Column(c).Basis(0).Grow(1), m.page).Children(func() {
			switch {
			case m.demo != demoNone && m.demo != demoBoard && m.demo != demoDelivery:
				m.demoBody(c, p)
			case m.page == pageResearch:
				m.researchPage(c, p)
			case m.page == pageOverview:
				m.overviewPage(c, p)
			case m.page == pageProvider:
				m.providerPage(c, p)
			case m.page == pageBoard || m.page == pageDelivery:
				panel := ui.Column(c).Grow(1).Background(p.canvas)
				if m.demo == demoNone {
					panel = insetPanel(panel, p, 0)
				}
				panel.Children(func() {
					if m.page == pageBoard {
						m.boardPage(c, p)
					} else {
						m.deliveryPage(c, p)
					}
				})
			default:
				m.dmPage(c, p)
			}
		})
	})
	if m.creative.open || m.computer.open {
		if m.creative.open {
			m.imageDialog(c, p)
		}
		m.permissionDialog(c, p)
		return
	}
	if m.demo == demoNone {
		m.confirmDialog(c)
		if m.modalOpen() {
			m.commandOpen = false
		} else if !m.commandOpen {
			m.shortcuts(c)
		}
		m.commandPalette(c, p)
		m.projectMenu(c, p)
		m.newProjectDialog(c, p)
		m.newWorkgroupDialog(c, p)
	}
	m.imageDialog(c, p)
	m.preferencesDialog(c, p)
	m.layoutDialog(c, p)
	m.switchDialog(c, p)
	m.researchDialogs(c, p)
	m.themeDialog(c, p)
	if m.demo == demoNone {
		m.promptDialog(c, p)
		m.teamDialog(c, p)
		m.flowHistory(c, p)
		m.messageDialogs(c, p)
		m.testSettings(c, p)
		m.threadDialogs(c, p)
		m.hostDialog(c, p)
		m.modelDialog(c, p)
		m.extensionDialog(c, p)
		m.reviewDialogs(c, p)
		m.pullDialog(c, p)
		m.workCenterDialog(c, p)
		m.permissionDialog(c, p)
	}
}

func (m *Model) shortcuts(c *ui.Context) {
	esc := pressedOnce(c, 0, ui.KeyEscape)
	if esc {
		switch {
		case m.projectMenuOpen:
			m.projectMenuOpen = false
			return
		case m.newProjectOpen:
			m.newProjectOpen = false
			return
		case m.newWorkgroupOpen:
			m.newWorkgroupOpen = false
			return
		case m.page == pageBoard && m.boardDetail != "":
			m.boardDetail = ""
			return
		case !m.overlayOpen() && m.page == pageResearch && m.research.current != nil && m.research.current.outline.Open:
			m.research.current.outline.Toggle()
			return
		case !m.overlayOpen() && m.page == pageDM && m.inRoom && m.groupRoom().outline.Open:
			m.groupRoom().outline.Toggle()
			return
		case !m.overlayOpen() && m.page == pageDM && !m.inRoom && m.repoPath != "" && m.thread().outline.Open:
			m.thread().outline.Toggle()
			return
		case m.page == pageDM && m.focusMode && !m.commandOpen:
			m.focusMode = false
			return
		}
	}
	if m.newProjectOpen || m.newWorkgroupOpen || m.confirmDelete || m.confirmKeep || m.confirmRevert {
		return
	}
	if !m.overlayOpen() {
		if pressedOnce(c, ui.Cmd|ui.Shift, ui.KeyI) {
			m.openWorkCenter()
			return
		}
		if pressedOnce(c, ui.Cmd, ui.KeyB) {
			m.toggleBar(true)
		}
		if pressedOnce(c, ui.Cmd, ui.KeyJ) {
			m.toggleBar(false)
		}
		if pressedOnce(c, ui.Cmd, ui.Key4) {
			m.page = pageResearch
		}
		if pressedOnce(c, ui.Cmd, ui.Key5) {
			m.page = pageOverview
		}
	}
	if pressedOnce(c, ui.Cmd, ui.KeyO) && m.canSwitchRepo() {
		m.pickRepo()
	}
	if pressedOnce(c, ui.Cmd, ui.KeyComma) {
		m.openPreferences(settingsHome)
		return
	}
	if pressedOnce(c, ui.Cmd, ui.Key1) {
		m.page = pageDM
	}
	if pressedOnce(c, ui.Cmd, ui.Key2) {
		m.page = pageBoard
	}
	if pressedOnce(c, ui.Cmd, ui.Key3) {
		m.page = pageDelivery
	}
	if pressedOnce(c, ui.Cmd, ui.KeyK) {
		m.commandOpen = !m.commandOpen
		m.projectMenuOpen = false
	}
	st, _ := m.session.State()
	if esc {
		if m.page == pageProvider {
			if m.compactCatalog {
				m.compactCatalog = false
				return
			}
			m.page = pageDM
			if m.settingsFromResearch {
				m.page = pageResearch
			}
			m.commandOpen = false
			return
		}
		if m.page != pageDM {
			return
		}
		switch st {
		case core.StatePlanning, core.StateRunning:
			return
		case core.StatePlanned:
			m.BackToDraft()
		}
	}
}

// subHeaderLine is one absolute hairline across every column. Each column's own
// bottom border can land a device pixel apart; this line is their shared edge.
func (m *Model) subHeaderLine(c *ui.Context, p paint) {
	w, _ := c.Size()
	ui.Box(c).Height(1).Width(w).Background(p.line).Absolute().Left(0).Top(m.currentDensity().headerHeight() + m.currentDensity().subHeaderHeight() - 1)
}

// subHeader is the shared bar every column uses, so its hairline is one line.
func (m *Model) subHeader(c *ui.Context, p paint, cache bool, fn func()) {
	row := ui.Row(c).Height(m.currentDensity().subHeaderHeight()).Padding(0, columnPadX).Gap(8).AlignItems(ui.Center)
	if cache {
		row = row.Cache()
	}
	row.Children(fn)
}

func (m *Model) currentDensity() density {
	if m.densityShot != nil {
		return *m.densityShot
	}
	return m.density
}

func (m *Model) dmPage(c *ui.Context, p paint) {
	if m.repoPath == "" || m.opening || m.repoError != "" {
		m.openPage(c, p)
		return
	}
	if _, ok := m.activeWorkgroup(); ok && m.inRoom && canCompose(m.sessionState()) && !m.session.ConflictGate() {
		m.panes(c, p, m.roomView)
		return
	}
	m.panes(c, p, m.workbench)
}

func shortDate(rfc3339 string) string {
	// 2026-12-13T10:22:08+08:00 → 12-13 10:22
	if len(rfc3339) < 16 {
		return rfc3339
	}
	return rfc3339[5:10] + " " + rfc3339[11:16]
}

// deliveryPage is the delivery hub. Code delivery is real: it reads the
// live session's review state and the registry's task history. Image and
// video delivery stay honest placeholders.
func (m *Model) deliveryPage(c *ui.Context, p paint) {
	w, _ := c.Size()
	pad := max(float32(24), (w-970)/2)
	panelHeader(c, p, func() {
		m.projectCrumb(c, p, locale.T(c, "交付物"))
		assets.Symbol(c, iconBranch).TextColor(p.ink2)
		ui.Text(c, locale.T(c, "本地工作区")).FontSize(12).TextColor(p.ink2)
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(24, pad, 30, pad).Gap(16).Children(func() {
			assets.PanoramaActive(c, ui.Column(c).Height(100).Radius(11).Clip().Padding(0, 22).Gap(7).Justify(ui.Center), m.appearance.landscape().ID, !m.modalOpen() && !m.commandOpen).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					assets.Symbol(c, iconCanvas).TextColor(p.brand)
					ui.Text(c, locale.T(c, "交付物")).TextColor(p.ink2).FontSize(13)
				})
				name := m.currentProjectName()
				if m.demo != demoNone {
					name = "payments-api"
				}
				ui.Text(c, name).FontSize(23).FontWeight(600).MaxWidth((w - 2*pad) * .5).SingleLine()
			})
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, locale.T(c, "当前交付")).FontSize(16).FontWeight(600).Grow(1)
				if m.demo == demoNone && m.repoPath != "" {
					m.pullButton(c, p)
					m.actionButton(c, p, locale.T(c, "封装与发布"), iconCanvas, false, false, func() { m.brief().tab = 3; m.page = pageOverview })
				}
			})
			m.deliveryCurrent(c, p)
			ui.Box(c).Height(1).Background(p.line).MarginY(4)
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				assets.Symbol(c, iconHistory).TextColor(p.ink2)
				ui.Text(c, locale.T(c, "交付历史")).FontSize(15).FontWeight(600).Grow(1)
				if glyph(c, p, iconForward, locale.T(c, "查看全部 →"), locale.T(c, "协作板"), false, false, true) {
					m.showRecord("")
				}
			})
			m.deliveryHistory(c, p)
			ui.Text(c, locale.T(c, "图像与视频交付暂未开放")).FontSize(12).TextColor(p.ink3)
		})
	})
	m.footer(c, p, func() {
		ui.Text(c, locale.T(c, "保留改动后，仍需手动提交到 Git。")).FontSize(12).TextColor(p.ink3).SingleLine().Grow(1)
		m.actionButton(c, p, locale.T(c, "返回对话 Ctrl 1"), iconDM, false, false, func() { m.page = pageDM })
	})
}

func (m *Model) deliveryCurrent(c *ui.Context, p paint) {
	task := m.session.Task()
	st := m.sessionState()
	rev := m.session.Review()
	if m.demo == demoDelivery {
		st, task = m.demoTask()
		rev = demoReviewData()
	}
	ui.Column(c).Gap(12).Padding(18).Radius(12).Background(p.chrome).Border(1, p.line).Children(func() {
		if task == nil || task.ID == "" || m.repoPath == "" && m.demo == demoNone || task.ProjectID != "" && task.ProjectID != m.currentProjectID || st == core.StateIdle || st == core.StateRepoOpen || boardColumnOf(string(st)) >= 3 {
			ui.Text(c, locale.T(c, "当前没有进行中的交付。在对话页派发任务后，可以在这里查看进度。")).
				FontSize(12.5).TextColor(p.ink2)
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, task.Description).FontSize(15).Bold().Grow(1)
			state := string(st)
			if st == core.StateReviewing && m.demo == demoNone {
				state = m.reviewStatus()
			}
			statusPill(c, p, state)
		})
		if st == core.StateReviewing && rev != nil && len(rev.Files) > 0 {
			if r := m.reviewReport(); r != nil && m.demo == demoNone {
				assets.DeliverySummary(c, r, len(rev.Files), string(rev.TestStatus), false)
			} else {
				ui.Text(c, fmt.Sprintf(locale.T(c, "%d 个文件待验收"), len(rev.Files))).FontSize(12).TextColor(p.ink2)
			}
			sections := splitDiff(rev.Diff)
			for _, f := range rev.Files {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					assets.Inline(c, iconDiff)
					p.fonts.Monospace(ui.Text(c, f)).FontSize(13).SingleLine().Grow(1)
					section := sections[f]
					if section == nil {
						return
					}
					added, removed := section.added, section.removed
					countText(c, fmt.Sprintf("+%d", added), p.green)
					countText(c, fmt.Sprintf("-%d", removed), p.red)
				})
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				switch rev.TestStatus {
				case core.TestPassed:
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						statusDot(c, p.greenDot)
						ui.Text(c, locale.T(c, "测试通过")).FontSize(12).TextColor(p.green)
					})
				case core.TestFailed:
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						statusDot(c, p.redDot)
						ui.Text(c, locale.T(c, "测试失败 · 仍在审查，不自动撤销")).FontSize(12).TextColor(p.red)
					})
				case core.TestRunning:
					ui.Text(c, locale.T(c, "测试运行中…")).FontSize(12).TextColor(p.ink3)
				}
				ui.Box(c).Grow(1)
				m.actionButton(c, p, locale.T(c, "查看当前代码审查"), iconDiff, true, false, func() { m.page = pageDM })
			})
		}
	})
}

func (m *Model) deliveryHistory(c *ui.Context, p paint) {
	var closed []workspace.TaskRecord
	for _, t := range m.projectTasks() {
		switch t.Status {
		case "kept", "reverted", "failed", "cancelled":
			closed = append(closed, t)
		}
	}
	if len(closed) == 0 {
		ui.Text(c, locale.T(c, "还没有已收尾的任务。保留或撤销一个任务后，历史会出现在这里。")).FontSize(13).TextColor(p.ink2)
		return
	}
	m.activity(c, p, closed)
}

func (m *Model) projectMenu(c *ui.Context, p paint) {
	if !m.projectMenuOpen || !m.canSwitchRepo() {
		return
	}
	ui.Column(c).Width(320).Padding(10, 10).Gap(6).Radius(12).Background(p.elevated).
		Border(1, p.control).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.16)).Absolute().Left(90).Top(m.currentDensity().headerHeight() + 4).Children(func() {
		ui.Text(c, locale.T(c, "项目")).Bold()
		ui.Scroll(c).MaxHeight(320).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				if len(m.projects) == 0 {
					ui.Text(c, locale.T(c, "还没有项目。打开一个代码仓库或新建素材项目。")).FontSize(12).TextColor(p.ink2)
				}
				for _, proj := range m.projects {
					proj := proj
					btn := assets.Control(c)
					btn.Height(36).Padding(0, 8).Radius(8).Gap(8).AlignItems(ui.Center)
					if proj.ID == m.currentProjectID {
						btn.Background(p.active)
					}
					btn.Children(func() {
						assets.Inline(c, iconRepo)
						ui.Column(c).Gap(1).Grow(1).Children(func() {
							ui.Text(c, proj.Name).SingleLine()
							ui.Text(c, locale.T(c, workspaceKindLabel(proj.Kind))).FontSize(10).TextColor(p.ink3).SingleLine()
						})
					})
					if btn.Clicked() {
						m.SelectProject(proj.ID)
					}
				}
			})
		})
		ui.Box(c).Height(1).Background(p.line)
		m.menuAction(c, p, locale.T(c, "+ 打开代码仓库"), func() { m.projectMenuOpen = false; m.pickRepo() })
		m.menuAction(c, p, locale.T(c, "+ 新建素材项目"), func() { m.projectMenuOpen = false; m.newProjectKind = "asset_folder"; m.OpenProjectDialog() })
	})
}

func workspaceKindLabel(kind string) string {
	return workspace.KindLabel(kind)
}

func (m *Model) menuAction(c *ui.Context, p paint, label string, fn func()) {
	btn := assets.Control(c)
	btn.Height(30).Padding(0, 8).Radius(8).AlignItems(ui.Center)
	btn.Children(func() { ui.Text(c, label).FontSize(12).SingleLine() })
	if btn.Clicked() {
		fn()
	}
}

func (m *Model) pickRepo() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: "选择本地 Git 仓库", Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		m.mu.Lock()
		m.OpenRepo(paths[0])
		m.mu.Unlock()
		m.poke()
	}()
}

func (m *Model) newProjectDialog(c *ui.Context, p paint) {
	if !m.newProjectOpen {
		return
	}
	ui.Box(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center().Background(ui.RGBA(7, 35, 32, 0.38)).Children(func() {
		ui.Column(c).Width(480).Padding(20, 20).Gap(14).Radius(14).Background(p.elevated).
			Border(1, p.control).Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.18)).Children(func() {
			ui.Text(c, locale.T(c, "新建项目")).FontSize(16).Bold()
			formField(c, p, locale.T(c, "项目名称"), locale.T(c, "真实业务或目录名，不能是代理/提供方名称。"), func() {
				singleInput(c, &m.newProjectName, m.currentDensity(), p).Placeholder(locale.T(c, "例如 payments-api"))
			})
			ui.Text(c, locale.T(c, "关联类型")).FontSize(12.5).Bold()
			ui.Row(c).Gap(8).Children(func() {
				m.projectKindChip(c, p, "git_repo", locale.T(c, "本地 Git 代码库"))
				m.projectKindChip(c, p, "asset_folder", locale.T(c, "本地素材目录"))
				m.projectKindChip(c, p, "hybrid", locale.T(c, "混合目录"))
			})
			formField(c, p, locale.T(c, "本地路径"), locale.T(c, "项目绑定的本地目录。"), func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					singleInput(c, &m.newProjectRoot, m.currentDensity(), p).Grow(1).Placeholder("/path/to/project")
					m.actionButton(c, p, locale.T(c, "选择目录"), iconRepo, false, false, m.pickProjectRoot)
				})
			})
			if m.newProjectError != "" {
				banner(c, p, "bad", m.newProjectError, "")
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1)
				m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() {
					m.newProjectOpen = false
					m.newProjectError = ""
				})
				m.brandButton(c, p, locale.T(c, "创建项目"), false, m.CreateProject)
			})
		})
	})
}

// compactOption draws a short selection inside a stable keyboard and pointer target.
func compactOption(c *ui.Context, label string, role ui.Role, active bool) ui.Element {
	b := assets.Control(c).Label(label).Role(role).Checked(active).Height(26).Padding(0, 8).Radius(6).Center()
	b.Children(func() {
		face := assets.Feedback(c, ui.Box(c).Absolute().ZIndex(-1).IgnoreInput(true).Top(2).Bottom(2).Left(0).Right(0).Radius(5))
		fg := assets.Selection(c, b, face, active)
		ui.Text(c, label).FontSize(12).SingleLine().TextColor(fg)
	})
	return b
}

func (m *Model) projectKindChip(c *ui.Context, p paint, kind, label string) {
	btn := compactOption(c, label, ui.RoleRadio, m.newProjectKind == kind)
	if btn.Clicked() {
		m.newProjectKind = kind
	}
}

func (m *Model) newWorkgroupDialog(c *ui.Context, p paint) {
	if !m.newWorkgroupOpen {
		return
	}
	ui.Box(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center().Background(ui.RGBA(7, 35, 32, 0.38)).Children(func() {
		ui.Column(c).Width(520).Padding(20, 20).Gap(14).Radius(14).Background(p.elevated).
			Border(1, p.control).Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.18)).Children(func() {
			ui.Text(c, locale.T(c, "新建工作组")).FontSize(16).Bold()
			formField(c, p, locale.T(c, "工作组名称"), locale.T(c, "例如 登录与鉴权组。"), func() {
				singleInput(c, &m.newWorkgroupName, m.currentDensity(), p).Placeholder(locale.T(c, "例如 登录与鉴权组"))
			})
			ui.Text(c, locale.T(c, "选择成员 Agent")).FontSize(12.5).Bold()
			ui.Text(c, locale.T(c, "只显示真实成员；右侧标注模型来源。")).FontSize(11).TextColor(p.ink3)
			// A fixed max height with real scrolling and a bottom pad, so
			// the last row is never cut in half by the button bar (Peter's
			// new-workgroup-dialog audit, P0-2).
			ui.Scroll(c).MaxHeight(232).Children(func() {
				ui.Column(c).Gap(4).Padding(0, 0, 8, 0).Children(func() {
					has := false
					for _, a := range m.agents {
						has = true
						m.memberPickRow(c, p, a.ID, a.Name, cliSource(a.Version), "", a.ID, selectable(a.Status))
					}
					for _, a := range m.own {
						if a.Disabled {
							continue
						}
						has = true
						source := locale.T(c, "未绑定模型")
						if a.ProviderID != "" && a.ModelID != "" {
							source = locale.T(c, "来源：") + a.ProviderID + "/" + a.ModelID
						}
						m.memberPickRow(c, p, "provider:"+a.ID, a.Name(), source, a.AvatarID, a.ID, true)
					}
					if m.fixture {
						has = true
						m.memberPickRow(c, p, "fake", locale.T(c, "[测试夹具] scripted fake"), locale.T(c, "测试夹具"), "", "fake", true)
					}
					if !has {
						ui.Text(c, locale.T(c, "还没有可选成员。先扫描本机 CLI 或新建自管成员。")).FontSize(12).TextColor(p.ink2)
					}
				})
			})
			if m.newWorkgroupError != "" {
				banner(c, p, "bad", m.newWorkgroupError, "")
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1)
				m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() {
					m.newWorkgroupOpen = false
					m.newWorkgroupError = ""
				})
				m.brandButton(c, p, locale.T(c, "创建工作组"), false, m.CreateWorkgroup)
			})
		})
	})
}

func (m *Model) memberPickRow(c *ui.Context, p paint, id, name, source, avatarID, seed string, enabled bool) {
	selected := m.newWorkgroupMembers[id]
	btn := assets.Control(c)
	btn.Height(36).Padding(0, 8).Radius(8).Gap(10).AlignItems(ui.Center)
	if selected {
		btn.Background(p.active)
	}
	if !enabled {
		btn.Disabled(true).DimDisabled(false)
	}
	btn.Children(func() {
		// Order: checkbox (with a visible check) → avatar → name, and the
		// source label right-aligned. The check glyph was missing entirely
		// before, and the checkbox sat between avatar and name.
		box := ui.Box(c).Size(16, 16).Radius(4).Shrink(0)
		box.Center()
		if selected {
			box.Background(p.brand)
			box.Children(func() {
				assets.Inline(c, iconCheck).TextColor(p.onPrimary)
			})
		} else {
			box.Border(1, p.lineStrong)
		}
		m.avatarBadge(c, p, avatarID, seed, 24, avatarInitial(name), p.ink2)
		ui.Text(c, name).SingleLine().Grow(1)
		ui.Text(c, source).FontSize(11).TextColor(p.ink3).SingleLine().Shrink(0)
	})
	if btn.Clicked() && enabled {
		if m.newWorkgroupMembers == nil {
			m.newWorkgroupMembers = map[string]bool{}
		}
		m.newWorkgroupMembers[id] = !m.newWorkgroupMembers[id]
	}
}

// cliSource is the short source tag for a local CLI row: the long
// "本机 CLI · v1.2.3" form clipped to "本机 C…" in the picker.
func cliSource(version string) string {
	if version == "" {
		return "CLI"
	}
	return "CLI · " + version
}

func (m *Model) railFooter(c *ui.Context, p paint) {
	label := locale.T(c, "成员与设置")
	m.footer(c, p, func() {
		btn := assets.Control(c).Label(label).Tooltip(label + locale.Shortcut(" · Ctrl ,"))
		btn.Grow(1).Height(m.currentDensity().controlHeight()).Padding(0, 8).Radius(8).Gap(6).AlignItems(ui.Center)
		if m.page == pageProvider {
			btn.Background(p.active)
		}
		btn.Children(func() {
			assets.Inline(c, iconSettings)
			available := btn.Bounds().W - 36
			width, _ := c.MeasureText(640, ui.Span{Font: c.Theme().Font, Size: 12, Text: label})
			caption := label
			if width > available {
				caption = locale.T(c, "设置")
			}
			ui.Text(c, caption).FontSize(12).SingleLine().Basis(0).Grow(1)
			if width+49 <= available {
				p.fonts.Monospace(ui.Text(c, locale.Shortcut("Ctrl ,"))).FontSize(11).TextColor(p.ink3).SingleLine()
			}
		})
		if btn.Clicked() {
			m.openPreferences(settingsHome)
		}
	})
}

// roster lists workgroups and real member agents for the current project.
func (m *Model) roster(c *ui.Context, p paint) {
	m.subHeader(c, p, false, func() {
		assets.Symbol(c, iconGroup).TextColor(p.ink2)
		ui.Text(c, locale.T(c, "工作组")).Bold().FontSize(12).TextColor(p.ink2)
		ui.Box(c).Grow(1)
		if len(m.workgroups) > 0 && glyph(c, p, iconPlus, locale.T(c, "新建工作组"), locale.T(c, "新建工作组"), false, false, true) {
			m.OpenWorkgroupDialog()
		}
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(4, 0, 12, 0).Gap(2).Children(func() {
			// Group A: workgroups
			if len(m.workgroups) == 0 {
				ui.Column(c).Padding(10, columnPadX).Gap(6).Children(func() {
					ui.Text(c, locale.T(c, "当前项目还没有工作组")).FontSize(12).TextColor(p.ink2)
					newWG := assets.Control(c)
					newWG.Padding(4, 0).Radius(4)
					newWG.Children(func() { ui.Text(c, locale.T(c, "+ 新建工作组")).FontSize(12).TextColor(p.brand) })
					if newWG.Clicked() {
						m.OpenWorkgroupDialog()
					}
				})
			} else {
				for _, w := range m.workgroups {
					m.workgroupRow(c, p, w)
				}
			}

			ui.Box(c).Height(1).Margin(7, 12, 5, 12).Background(p.line)
			// Group B: member agents
			ui.Row(c).Padding(0, columnPadX).AlignItems(ui.Center).Children(func() {
				assets.Symbol(c, iconAgentLocal).TextColor(p.ink2)
				ui.Text(c, locale.T(c, "执行成员")).Padding(0, 8).FontSize(12).Bold().TextColor(p.ink2)
				ui.Box(c).Grow(1)
				scan := assets.Control(c)
				scan.Size(28, 28).Center().Radius(p.radius)
				if scan.Hovered() {
					scan.Background(p.active)
				}
				if m.scanning {
					scan.Disabled(true)
				}
				scan.Label(locale.T(c, "重新扫描本机 CLI")).Tooltip(locale.T(c, "重新扫描本机 CLI"))
				scan.Children(func() {
					mark := assets.PressIcon(c, scan, iconScan).TextColor(p.ink2)
					assets.Spin(c, mark, m.scanning)
				})
				if scan.Clicked() {
					m.ScanAgents()
				}
				if glyph(c, p, iconPlus, locale.T(c, "新建成员"), locale.T(c, "新建成员"), false, false, true) {
					m.NewProvider()
					m.page = pageProvider
				}
			})

			if m.fixture {
				m.fixtureAgentRow(c, p)
			}
			// Personalized members first: they are the identities the user
			// shaped, so they lead the list (Peter's empty-workgroup audit).
			for _, a := range m.own {
				m.memberRowOwn(c, p, a)
			}
			// Local CLIs without a personalized member binding come second,
			// under their own subgroup label.
			visible := false
			for _, a := range m.agents {
				if a.Status != discover.Missing {
					visible = true
					break
				}
			}
			if visible {
				ui.Row(c).Height(22).Padding(0, columnPadX).AlignItems(ui.Center).Children(func() {
					label := locale.T(c, "本机 CLI")
					for _, a := range m.agents {
						if m.newCLI(a) {
							label += " · " + locale.T(c, "添加为成员？")
							break
						}
					}
					ui.Text(c, label).FontSize(10.5).TextColor(p.ink3).SingleLine().Tooltip(label)
				})
			}
			for _, a := range m.agents {
				if a.Status != discover.Missing {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).Basis(0).Children(func() { m.memberRowCLI(c, p, a) })
						m.offerCLI(c, p, a)
					})
				}
			}
			if len(m.agents) == 0 && !m.scanning && !m.fixture && len(m.own) == 0 {
				ui.Text(c, locale.T(c, "还没扫描到本机 CLI。点「扫描」，或新建一个自管成员。")).
					Padding(0, columnPadX).FontSize(12).TextColor(p.ink2)
			}
		})
	})
	m.railFooter(c, p)
}

func (m *Model) workgroupRow(c *ui.Context, p paint, w workspace.Workgroup) {
	count := 0
	for _, t := range m.taskRecords {
		if t.WorkgroupID == w.ID {
			count++
		}
	}
	active := m.inRoom && m.currentWorkgroupID == w.ID
	row := assets.Control(c).MarginX(7).Padding(0, 8).Height(34).Radius(7).AlignItems(ui.Center).Gap(8).Tooltip(m.workgroupMembersLabel(c, w))
	if active {
		row.Background(p.active)
	} else if row.Hovered() {
		row.Background(p.hover)
	}
	row.Children(func() {
		assets.Symbol(c, iconGroup).TextColor(p.brand)
		ui.Text(c, w.Name).FontSize(13).SingleLine().Grow(1)
		if count > 0 {
			ui.Text(c, fmt.Sprintf(locale.T(c, "%d 任务"), count)).FontSize(11).TextColor(p.ink3)
		} else {
			ui.Text(c, fmt.Sprintf(locale.T(c, "%d 人"), len(w.MemberAgentIDs))).FontSize(11).TextColor(p.ink3)
		}
	})
	if row.Clicked() && m.canSwitchRepo() {
		m.selectWorkgroup(w.ID)
	}
}

func (m *Model) fixtureAgentRow(c *ui.Context, p paint) {
	active := !m.inRoom && m.selectedID == "fake"
	row := assets.Control(c)
	row.MarginX(6).Height(m.currentDensity().headerHeight()).Padding(0, 8).Gap(8).Radius(7).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(p.hover)
	}
	if active {
		row.Background(p.active)
	}
	row.Children(func() {
		m.avatar(c, p, "S", p.amber)
		ui.Column(c).Gap(1).Grow(1).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locale.T(c, "[测试夹具] scripted fake")).FontSize(11).Bold().SingleLine()
			})
			ui.Text(c, locale.T(c, "离线脚本 · 无模型调用")).FontSize(11).TextColor(p.ink2).SingleLine()
		})

	})
	if row.Clicked() {
		m.SelectAgent("fake")
	}
}

func (m *Model) memberRowCLI(c *ui.Context, p paint, a discover.Agent) {
	active := !m.inRoom && m.selectedID == a.ID
	enabled := selectable(a.Status)
	row := assets.Control(c)
	row.MarginX(6).Height(m.currentDensity().headerHeight()).Padding(0, 8).Gap(8).Radius(7).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(p.hover)
	}
	if active {
		row.Background(p.active)
	}
	if !enabled {
		row.Disabled(true).DimDisabled(false)
	}
	row.Children(func() {
		assets.ProviderMark(c, a.ID, true, 22)
		ui.Column(c).Gap(1).Grow(1).Children(func() {
			ui.Text(c, a.Name).FontSize(13).TextColor(rowInk(p, a.Status)).SingleLine()
			sub := locale.T(c, "本机 CLI")
			if a.Version != "" {
				sub = locale.T(c, "本机 CLI · ") + a.Version
			}
			ui.Text(c, sub).FontSize(11).TextColor(rowSub(p, a.Status)).SingleLine().Tooltip(sub)
		})
		statusBadge(c, p, a.Status)
	})
	if row.Clicked() {
		m.SelectAgent(a.ID)
	}
}

func (m *Model) memberRowOwn(c *ui.Context, p paint, a provider.ConfiguredAgent) {
	id := "provider:" + a.ID
	active := !m.inRoom && m.selectedID == id && !a.Disabled
	row := assets.Control(c)
	row.MarginX(6).Height(m.currentDensity().headerHeight()).Padding(0, 8).Gap(8).Radius(7).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(p.hover)
	}
	if active {
		row.Background(p.active)
	}
	if a.Disabled {
		row.Disabled(true).DimDisabled(false)
	}
	row.Children(func() {
		m.avatarBadge(c, p, a.AvatarID, a.ID, 22, avatarInitial(a.Name()), p.brand)
		ui.Column(c).Gap(1).Grow(1).Children(func() {
			ui.Text(c, a.Name()).FontSize(13).SingleLine().Tooltip(a.Name())
			role := a.Role
			if role == "" {
				role = a.ModelID
				if a.ExecKind == "cli" {
					role = locale.T(c, "本机 CLI · ") + a.ExecCLI
				}
				if role == "" {
					role = locale.T(c, "未绑定模型")
				}
			}
			source := locale.T(c, "未绑定模型")
			if a.ExecKind == "cli" {
				source = locale.T(c, "本机 CLI · ") + a.ExecCLI
			} else if a.ProviderID != "" && a.ModelID != "" {
				source = locale.T(c, "来源：") + a.ProviderID + "/" + a.ModelID
			}
			ui.Text(c, role).Tooltip(source).FontSize(11).TextColor(p.ink2).SingleLine()
		})
		if a.Disabled {
			ui.Text(c, locale.T(c, "已停用")).FontSize(11).TextColor(p.ink3).SingleLine()
		} else {
			if a.ExecKind == "cli" {
				if a.CLIPath != "" {
					label := locale.T(c, "指定路径")
					if _, err := cliLocation(a, discover.Agent{}); err != nil {
						label = locale.T(c, "路径无效")
					}
					ui.Text(c, label).FontSize(11)
				} else if local, ok := m.local(a.ExecCLI); ok {
					statusBadge(c, p, local.Status)
				} else {
					ui.Text(c, locale.T(c, "待绑定")).FontSize(11)
				}
			} else if a.Ready() != nil {
				ui.Text(c, locale.T(c, "待配置")).FontSize(11).TextColor(p.amber)
			} else {
				label := locale.T(c, "仅文本")
				if a.Route.Edit {
					label = locale.T(c, "文件工具")
				}
				ui.Text(c, label).FontSize(11).TextColor(p.ink2)
			}
		}
	})
	if row.Clicked() && !a.Disabled {
		m.SelectAgent(id)
	}
}

func (m *Model) ownStatus(c *ui.Context, p paint) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		statusDot(c, p.greenDot)
		ui.Text(c, locale.T(c, "已配置")).FontSize(11).TextColor(p.ink2).SingleLine()
	})
}

func (m *Model) avatar(c *ui.Context, p paint, letter string, fg ui.Color) {
	ui.Column(c).Size(28, 28).Radius(7).Background(p.subtle).Border(1, p.avatarEdge).Center().Children(func() {
		ui.Box(c).Grow(1)
		ui.Text(c, letter).FontSize(12).Bold().TextColor(fg)
		ui.Box(c).Grow(1)
	})
}

// avatarBadge draws the member's avatar: the pinned Winkfold piece when the
// id is bundled, a geometric mark for an empty id, and the deterministic
// initial-letter box when the id is unknown or the art fails to parse.
func (m *Model) avatarBadge(c *ui.Context, p paint, avatarID, seed string, size float32, fallbackLetter string, fallbackFg ui.Color) {
	id := avatarID
	if id == "" {
		assets.MemberMark(c, seed, size)
		return
	}
	if svg, ok := avatarSVG(id); ok {
		meta, _ := AvatarMeta(id)
		bg := p.subtle
		if meta.DefaultBg != "" {
			bg = ui.Hex(meta.DefaultBg)
		}
		ui.Column(c).Size(size, size).Radius(size/4).Background(bg).Border(1, p.avatarEdge).Center().Children(func() {
			ui.Box(c).Grow(1)
			ui.Image(c, svg).Size(size, size)
			ui.Box(c).Grow(1)
		})
		return
	}
	m.avatarAt(c, p, size, fallbackLetter, fallbackFg)
}

func (m *Model) avatarAt(c *ui.Context, p paint, size float32, letter string, fg ui.Color) {
	ui.Column(c).Size(size, size).Radius(size/4).Background(p.subtle).Border(1, p.avatarEdge).Center().Children(func() {
		ui.Box(c).Grow(1)
		ui.Text(c, letter).FontSize(size * 0.43).Bold().TextColor(fg)
		ui.Box(c).Grow(1)
	})
}

func avatarInitial(name string) string {
	r := []rune(strings.TrimSpace(name))
	if len(r) == 0 {
		return "?"
	}
	// use first rune uppercased ASCII-ish; for CJK just return it
	ch := r[0]
	if ch >= 'a' && ch <= 'z' {
		ch = ch - 'a' + 'A'
	}
	return string(ch)
}

func (m *Model) agentRow(c *ui.Context, p paint, id, name, sub string, status discover.Status, enabled bool) {
	active := m.selectedID == id || (m.selectedID == "" && id == "fake")
	row := assets.Control(c)
	row.Height(44).MarginX(8).Padding(0, 8, 0, 10).Radius(6).AlignItems(ui.Center)
	if active {
		row.Background(p.active)
	}
	if !enabled {
		row.Disabled(true).DimDisabled(false)
	}
	row.Children(func() {
		if active {
			ui.Box(c).Width(2.5).Radius(999).Background(p.brand).Absolute().Left(2).Top(0).Bottom(0)
		}
		ui.Column(c).Gap(1).Grow(1).Children(func() {
			ui.Text(c, name).Bold().TextColor(rowInk(p, status)).SingleLine()
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				if sub != "" {
					ui.Text(c, sub).FontSize(11).TextColor(rowSub(p, status)).FontFeatures("tnum").SingleLine()
				}
				modalityMark(c, p, "LLM")
			})
		})
		statusBadge(c, p, status)
	})
	if row.Clicked() {
		m.SelectAgent(id)
	}
}

func (m *Model) ownRow(c *ui.Context, p paint, a provider.ConfiguredAgent) {
	id := "provider:" + a.ID
	row := assets.Control(c)
	row.MarginX(8).Padding(p.spacing*1.5, 8).Radius(6).Gap(8)
	active := m.selectedID == id
	if active {
		row.Background(p.active)
	}
	row.Children(func() {
		if active {
			ui.Box(c).Width(2.5).Radius(999).Background(p.brand).Absolute().Left(0).Top(0).Bottom(0)
		}
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Text(c, a.ID).Bold().SingleLine()
			role := a.Role
			if role == "" {
				role = locale.T(c, "未设角色")
			}
			ui.Text(c, role).FontSize(11).TextColor(p.ink2).SingleLine()
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				modes := a.Modalities
				if len(modes) == 0 {
					modes = []string{"LLM"}
				}
				for _, mode := range modes {
					modalityMark(c, p, mode)
				}
				statusDot(c, p.brand)
				ui.Text(c, locale.T(c, "自管")).FontSize(11).TextColor(p.ink2).SingleLine()
			})
		})
	})
	if row.Clicked() {
		m.SelectAgent(id)
	}
}

func modalityMark(c *ui.Context, p paint, mode string) {
	fg, bg := p.ink2, p.subtle
	switch mode {
	case "VLM":
		fg, bg = p.vlm, p.vlmBg
	case "Omni":
		fg, bg = p.omni, p.omniBg
	case "生图":
		fg, bg = p.img, p.imgBg
	case "生视频":
		fg, bg = p.vid, p.vidBg
	case "LLM":
		fg, bg = p.info, p.infoBg
	}
	ui.Text(c, locale.T(c, mode)).FontSize(10).TextColor(fg).Background(bg).Padding(0, 4).Radius(4).SingleLine()
}

func statusIcon(s discover.Status) *ui.SVG {
	switch s {
	case discover.Ready:
		return iconReady
	case discover.InstalledUnverified, discover.NotLoggedIn:
		return iconUnverified
	case discover.Missing:
		return iconAgentLocal
	default:
		return iconConflict
	}
}

func statusTone(p paint, s discover.Status) ui.Color {
	switch s {
	case discover.Ready:
		return p.green
	case discover.InstalledUnverified:
		return p.amber
	case discover.NotLoggedIn:
		return p.red
	default:
		return p.ink3
	}
}

// rowInk is the name color of an agent row. A row that cannot take a task
// reads in the secondary text color, never dimmed: the secondary color clears
// 4.5:1 against the chrome in both appearances.
func rowInk(p paint, s discover.Status) ui.Color {
	if selectable(s) {
		return p.ink
	}
	return p.ink2
}

// rowSub is the smaller line under the name, one step quieter than the name.
func rowSub(p paint, s discover.Status) ui.Color {
	if selectable(s) {
		return p.ink2
	}
	return p.ink3
}

// statusBadge draws the status chip. The actionable states keep their
// semantic color; the ones that cannot take a task use the text colors, so a
// badge stays legible without borrowing a warning color it did not earn.
func statusBadge(c *ui.Context, p paint, s discover.Status) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		statusDot(c, statusTone(p, s))
		ui.Text(c, locale.T(c, statusLabel(s))).FontSize(11).TextColor(p.ink2).SingleLine()
	})
}

func statusDot(c *ui.Context, color ui.Color) {
	ui.Box(c).Size(6, 6).Radius(999).Background(color)
}

func statusLabel(s discover.Status) string {
	switch s {
	case discover.Ready:
		return "已就绪"
	case discover.InstalledUnverified:
		return "未验证"
	case discover.NotLoggedIn:
		return "未登录"
	case discover.Missing:
		return "未安装"
	default:
		return string(s)
	}
}

func taskStatusLabel(s string) string {
	switch s {
	case "waiting":
		return "等待依赖"
	case "assembled":
		return "已交接"
	case "blocked":
		return "上游阻塞"
	case "task-draft":
		return "草稿"
	case "planning":
		return "规划中"
	case "planned":
		return "已规划"
	case "running":
		return "执行中"
	case "review-pending":
		return "待复核"
	case "reviewing":
		return "待验收"
	case "review-findings":
		return "待审查"
	case "kept":
		return "已保留"
	case "reverted":
		return "已撤销"
	case "failed":
		return "失败"
	case "cancelled":
		return "已取消"
	default:
		return s
	}
}

// boardColumns is the kanban mapping over real task-record statuses. A
// record keeps its own status pill, so grouping never hides the truth.
type boardColumn struct {
	label    string
	statuses []string
	closed   bool
}

var boardColumns = []boardColumn{
	{"待办", []string{"task-draft", "planning", "planned", "waiting"}, false},
	{"进行中", []string{"running"}, false},
	{"待验收", []string{"reviewing", "assembled", "review-pending"}, false},
	{"已保留", []string{"kept"}, true},
	{"已收尾", []string{"reverted", "cancelled"}, true},
	{"需关注", []string{"failed", "blocked", "review-findings"}, false},
}

func boardColumnOf(status string) int {
	for i, col := range boardColumns {
		for _, s := range col.statuses {
			if s == status {
				return i
			}
		}
	}
	return -1
}

func (m *Model) dispatchChip(c *ui.Context, p paint, label string, active bool, fn func()) {
	btn := assets.Control(c)
	btn.Height(24).Center().Padding(0, 8).Radius(6)
	if active {
		btn.Background(p.active)
		btn.Children(func() {
			ui.Text(c, label).LetterSpacing(p.fonts.Spacing(label)).FontSize(11).TextColor(p.brand).SingleLine()
		})
	} else {
		btn.Border(1, p.lineStrong)
		btn.Children(func() {
			ui.Text(c, label).LetterSpacing(p.fonts.Spacing(label)).FontSize(11).TextColor(p.ink2).SingleLine()
		})
	}
	if btn.Clicked() {
		fn()
	}
}

func (m *Model) composerNotices(c *ui.Context, p paint, st core.State) {
	if a, ok := m.selectedDiscovered(); ok {
		switch a.Status {
		case discover.InstalledUnverified:
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				statusDot(c, p.amberDot)
				ui.Text(c, locale.T(c, "已安装 · 登录状态未验证")).FontSize(12).TextColor(p.ink3)
			})
		case discover.NotLoggedIn:
			banner(c, p, "warn", a.Name+locale.T(c, " 未登录"), locale.T(c, "在终端执行：")+a.LoginHint+locale.T(c, "，然后点「重新扫描」。"))
		case discover.Missing:
			banner(c, p, "warn", a.Name+locale.T(c, " 未安装"), locale.T(c, "PATH 上没有这个命令。安装后重新扫描，或换一个已就绪的 Agent。"))
		}
	}
	if m.authHint != "" {
		banner(c, p, "bad", locale.T(c, "鉴权失败"), locale.T(c, "在终端执行：")+m.authHint+locale.T(c, "，然后重新扫描再发。"))
	}
	if m.session.ConflictGate() {
		banner(c, p, "bad", locale.T(c, "冲突未解决，不能发起新任务"),
			locale.T(c, "先在右侧处理冲突文件，再点「已解决，重新建立基准」。"))
	}
	if m.conflictNote != "" && !m.session.ConflictGate() {
		banner(c, p, "bad", locale.T(c, "这步做不了"), m.conflictNote)
	}
	switch st {
	case core.StateKept:
		banner(c, p, "good", locale.T(c, "已保留本轮改动"), locale.T(c, "改动留在本地工作区，没有自动 git commit。提交由你自己完成。"))
	case core.StateReverted:
		// 面3 wording (Peter's final copy): the badge stays neutral/amber —
		// never the red conflict state — when the revert preserved the
		// user's concurrent edits.
		if m.session.HasAccepted() {
			banner(c, p, "info", locale.T(c, "已撤销其余改动"), locale.T(c, "局部保留的内容和你的编辑仍在工作区。"))
		} else if files := m.session.RevertPreservedFiles(); len(files) > 0 {
			banner(c, p, "warn",
				locale.T(c, "已撤销代理改动 · 已保留你的修改"),
				fmt.Sprintf(locale.T(c, "工作区仍含你自行修改的文件（%d 个）：%s，与开工前基准不同。可继续在此基础上发起新任务（将重新建立基准），或自行在编辑器处理上述文件。"),
					len(files), strings.Join(files, ", ")))
		} else {
			banner(c, p, "info", locale.T(c, "已撤销本轮改动"), locale.T(c, "工作区回到任务开始前的快照，原描述还在输入框里。"))
		}
	}
}

func (m *Model) selectedTitle() string {
	if strings.HasPrefix(m.selectedID, "provider:") {
		return m.agentDisplayName(m.selectedID)
	}
	if a, ok := m.selectedDiscovered(); ok {
		return a.Name
	}
	if m.fixture {
		return "scripted fake"
	}
	if m.selectedID == "" || m.selectedID == "fake" {
		return "未选择成员"
	}
	return m.selectedID
}

func (m *Model) selectedSubtitle() string {
	if strings.HasPrefix(m.selectedID, "provider:") {
		for _, a := range m.own {
			if "provider:"+a.ID == m.selectedID {
				return a.ProviderID + " / " + a.ModelID
			}
		}
	}
	if a, ok := m.selectedDiscovered(); ok {
		return a.BinaryPath
	}
	return "WOODY_FAKE_AGENT"
}

func (m *Model) selectedDiscovered() (discover.Agent, bool) {
	for _, a := range m.agents {
		if a.ID == m.selectedID {
			return a, true
		}
	}
	return discover.Agent{}, false
}

func (m *Model) selectedBlocked() bool {
	if m.selectedID == "fake" || m.selectedID == "" {
		return !m.fixture
	}
	cfg, cli := m.selection()
	if cfg.Disabled {
		return true
	}
	if cli != "" {
		a, _ := m.local(cli)
		_, err := cliLocation(cfg, a)
		return err != nil
	}
	return cfg.ID == "" || cfg.ExecKind == "cli" || cfg.Ready() != nil
}

// workbench is the right canvas: plan, progress, review, or recovery.
func (m *Model) workbench(c *ui.Context, p paint) {
	st, cancelling := m.session.State()
	if st != core.StateReviewing {
		m.presentedReview = false
	}
	switch {
	case cancelling:
		m.cancellingView(c, p)
	case st == core.StatePlanning:
		m.planningView(c, p)
	case st == core.StatePlanned:
		m.plannedView(c, p)
	case st == core.StateRunning:
		m.runningView(c, p)
	case st == core.StateReviewing:
		m.reviewView(c, p)
	case st == core.StateFailed:
		m.failedView(c, p)
	case st == core.StateCancelled:
		m.cancelledView(c, p)
	default:
		m.readyView(c, p, st)
	}
}

func (m *Model) planningView(c *ui.Context, p paint) {
	ui.Column(c).Grow(1).Padding(p.spacing * 3).Gap(p.spacing * 2).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			assets.BrandSeal(c, 40, brandMark)
			ui.Column(c).Gap(4).Basis(0).Grow(1).Children(func() {
				ui.Text(c, m.selectedTitle()).SingleLine().FontSize(12).TextColor(p.ink2)
				ui.Text(c, locale.T(c, "正在生成计划…")).Bold()
			})
		})
		if len(m.permissions) == 0 && !m.modalOpen() {
			assets.Activity(c, p.brand)
		}
		ui.Text(c, locale.T(c, "计划确认之前不会改文件。")).TextColor(p.ink2)
		ui.Box(c).Grow(1)
		m.footer(c, p, func() {
			m.actionButton(c, p, locale.T(c, "取消"), iconStop, false, false, m.CancelTask)
		})
	})
}

func (m *Model) plannedView(c *ui.Context, p paint) { m.plan(c, p, m.stepOrder) }

// stepList draws the plan steps with the latest status of each.
func (m *Model) stepList(c *ui.Context, p paint) {
	ui.Column(c).Gap(10).Padding(columnPadX, columnPadX).Radius(10).Background(p.subtle).Children(func() {
		for i, id := range m.stepOrder {
			mark := m.stepState[id]
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(p.spacing/2, p.spacing).Children(func() {
				ui.Box(c).Size(20, 20).Center().Children(func() {
					switch mark.Status {
					case "done":
						assets.Symbol(c, iconReady).TextColor(p.green)
					case "failed":
						assets.Symbol(c, iconConflict).TextColor(p.red)
					case "started":
						assets.Spin(c, assets.Symbol(c, iconScan).TextColor(p.brand), len(m.permissions) == 0 && !m.modalOpen())
					default:
						ui.Text(c, fmt.Sprint(i+1)).Font(p.fonts.Mono()).FontFeatures("tnum").TextColor(p.ink3)
					}
				})
				label := locale.T(c, stepLabel(id))
				if m.batch != nil && i < len(m.parts) && i < len(m.batch.Jobs) && m.parts[i].Member != m.batch.Jobs[i].Member {
					label = fmt.Sprintf("#%d %s · %s", i+1, m.relayName(m.parts[i].Member), m.parts[i].Goal)
					if m.parts[i].Status == "running" {
						label += " · " + m.parts[i].Note
					}
				}
				if id == "go-test" {
					label = locale.T(c, testLabel(m.verify))
				}
				ui.Text(c, label).Grow(1)
				if mark.Status != "" && mark.Status != "pending" {
					p.fonts.Monospace(ui.Text(c, locale.T(c, stepLabel(mark.Status)))).FontSize(11).TextColor(p.ink3)
				}
			})
		}
	})
}

func (m *Model) runProgress(c *ui.Context, p paint) {
	done := 0
	current, next := "", ""
	for _, id := range m.stepOrder {
		switch m.stepState[id].Status {
		case "pending":
			if next == "" {
				next = locale.T(c, stepLabel(id))
				if id == "go-test" {
					next = locale.T(c, testLabel(m.verify))
				}
			}
		case "done":
			done++
		case "started":
			if current == "" {
				current = locale.T(c, stepLabel(id))
				if id == "go-test" {
					current = locale.T(c, testLabel(m.verify))
				}
			}
		}
	}
	active := len(m.permissions) == 0 && !m.modalOpen() && !m.commandOpen
	ui.Column(c).Gap(7).Padding(4, 16, 10, 16).Children(func() {
		if len(m.stepOrder) > 0 {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if current == "" {
					current = locale.T(c, "步骤")
				}
				assets.Change(c, ui.Text(c, current).SingleLine().Grow(1).Basis(0).FontSize(13).TextColor(p.ink2).Tooltip(current), current)
				countText(c, fmt.Sprintf("%d / %d", done, len(m.stepOrder)), p.ink2)
			})
		}
		assets.StepTrack(c, done, len(m.stepOrder), active)
		assets.NextStep(c, next, len(m.permissions) > 0)
		assets.TaskCost(c, m.taskUsage())
	})
}

func (m *Model) runningView(c *ui.Context, p paint) {
	if !m.sharing.open && m.sharing.pool != nil && m.sharing.pool.queue != nil {
		m.loanGuidance(c, m.sharing.pool.queue.activities())
	}
	m.subHeader(c, p, false, func() {
		statusDot(c, p.amberDot)
		ui.Text(c, locale.T(c, "正在执行")).Bold()
		if n := len(m.events); n > 0 {
			seconds := max(0, int(time.Since(m.events[n-1].Timestamp).Seconds()))
			ui.Text(c, fmt.Sprintf(locale.T(c, "最近活动 %d 秒前"), seconds)).FontSize(11).TextColor(p.ink3)
		}
		ui.Box(c).Grow(1)
		if m.batch != nil && len(m.parts) > 0 {
			if tab(c, p, iconFlow, locale.T(c, "画布"), !m.showSteps) {
				m.showSteps = false
			}
			if tab(c, p, iconPlan, locale.T(c, "步骤"), m.showSteps) {
				m.showSteps = true
			}
		}
	})
	if loop := m.cycleView(); loop != nil && loop.Active {
		assets.RepairProgress(c, loop, false, m.stopCycle, nil, nil)
	} else {
		m.runProgress(c, p)
	}
	if m.batch != nil && len(m.parts) > 0 && !m.showSteps {
		_, h := c.Size()
		ui.Column(c).Height(min(430, h*.49)).Padding(12, 16).Children(func() { m.flowSurface(c, p, recordedFlow(m.parts), false) })
	} else {
		ui.Scroll(c).MaxHeight(220).Children(func() { ui.Column(c).Padding(p.spacing*2, p.spacing*3).Children(func() { m.stepList(c, p) }) })
	}
	if m.demo != demoNone || m.demoLong {
		m.eventList(c, p)
	} else {
		ui.Text(c, locale.T(c, "工作时间线")).Padding(6, 16).FontSize(12).FontWeight(600).TextColor(p.ink2)
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Padding(0, 10).Children(func() { assets.Timeline(c, m.timeline(), &m.timelineRow, false) })
		})
	}
	if m.cycleActive() {
		return
	}
	m.footer(c, p, func() {
		ui.Text(c, locale.T(c, "取消会先安全停止，再恢复任务碰过的文件")).FontSize(12).TextColor(p.ink2)
		ui.Box(c).Grow(1)
		m.actionButton(c, p, locale.T(c, "取消任务"), iconStop, false, false, m.CancelTask)
	})
}

func (m *Model) cancellingView(c *ui.Context, p paint) {
	ui.Column(c).Grow(1).Center().Gap(p.spacing * 1.5).Children(func() {
		assets.Heading(c, iconStop).TextColor(p.amber)
		ui.Text(c, locale.T(c, "正在安全停止…")).Bold()
		ui.Text(c, locale.T(c, "停下来之后才会恢复工作区。")).TextColor(p.ink2)
	})
}

// eventList is the progress stream. It is a virtualized list: only the rows
// in view are built, so a long run does not rebuild thousands of elements.
func (m *Model) eventList(c *ui.Context, p paint) {
	count := len(m.events)
	if m.demoLong {
		count += 4000
		if m.eventOrigin.IsZero() {
			m.eventOrigin = c.Now()
		}
	}
	ui.Column(c).Grow(1).Padding(0, p.spacing*3, p.spacing, p.spacing*3).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Cache().Children(func() {
			assets.Inline(c, iconDiff).TextColor(p.ink3)
			ui.Text(c, locale.T(c, "事件流")).FontSize(12).TextColor(p.ink2)
			countText(c, fmt.Sprintf("%d", count), p.ink3)
		})
		m.eventState.FollowEnd = true
		m.eventState.Key = func(i int) any { return i }
		list := ui.List(c, &m.eventState, count).Grow(1).Padding(0, 0, 16, 0)
		list.TrackScroll(&m.eventScroll)
		list.Rows(func(row ui.ListRow) {
			ev := m.eventAt(row.Index)
			ui.Row(row.Context).Gap(8).Padding(2, 4).Children(func() {
				ui.Text(row.Context, ev.Timestamp.Format("15:04:05")).
					FontFeatures("tnum").FontSize(11).TextColor(p.ink3)
				title, detail := eventDisplay(ev)
				ui.Text(row.Context, title).FontSize(12).Tooltip(ev.Name)
				ui.Text(row.Context, detail).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1).Tooltip(eventSummary(ev))
			})
		})
		// After the rows, so the list has written the offset this frame shows.
		m.noteScrollFrame(c)
	})
}

// noteScrollFrame records that this frame moved the progress list. It is an
// annotation of the offset, not a count of scroll frames: the view callbacks
// do not run on repaint-only frames, and the list's own following moves the
// offset with no wheel anywhere near. woody-measure maps the counted
// perf.scroll_frame records from the render side's MYGO_FRAME_STATS log.
func (m *Model) noteScrollFrame(c *ui.Context) {
	y := m.eventScroll.Y
	if !m.eventScrollSeen {
		m.eventScrollSeen = true
		m.eventScrollY = y
		// The first frame places the list, and a list that follows its end
		// starts at the bottom. That placement is not a scroll, and the
		// offset is only known once the frame has been laid out.
		return
	}
	if m.eventScrollY == 0 && y > 0 {
		m.eventScrollY = y
		return
	}
	delta := y - m.eventScrollY
	if math.Abs(float64(delta)) < 0.5 {
		return
	}
	m.eventScrollY = y
	perf.MarkScrollOffset(c.Now(), delta)
}

// Synthetic benchmark rows use the same virtualization as real events.
// Their timestamps stay fixed across frames and never enter session history.
func (m *Model) eventAt(i int) core.Event {
	if i < len(m.events) {
		return m.events[i]
	}
	i -= len(m.events)
	return core.Event{Name: "task.step_updated", Timestamp: m.eventOrigin.Add(time.Duration(i) * time.Millisecond), Data: map[string]any{"step_id": fmt.Sprintf("step-%d", i), "status": "done"}}
}

func eventDisplay(ev core.Event) (string, string) {
	switch ev.Name {
	case "repo.opened":
		return "已打开仓库", ""
	case "task.started":
		return "开始规划", ""
	case "task.plan_ready":
		return "执行计划已就绪", ""
	case "task.revised":
		return "收到审查反馈", ""
	case "task.step_updated":
		step, _ := ev.Data["step_id"].(string)
		status, _ := ev.Data["status"].(string)
		return stepLabel(step), stepLabel(status)
	case "test.finished":
		return "测试完成", eventSummary(ev)
	case "task.diff_ready":
		return "差异已生成", eventSummary(ev)
	case "changes.kept":
		return "已保留改动", ""
	case "changes.reverted":
		return "已撤销改动", ""
	}
	return ev.Name, eventSummary(ev)
}

func eventSummary(ev core.Event) string {
	parts := make([]string, 0, 3)
	for _, key := range []string{"step_id", "status", "exit_code", "files"} {
		if v, ok := ev.Data[key]; ok {
			parts = append(parts, fmt.Sprintf("%s=%v", key, v))
		}
	}
	return strings.Join(parts, " ")
}

func (m *Model) reviewView(c *ui.Context, p paint) { m.reviewContent(c, p, m.session.Review()) }

func (m *Model) reviewContent(c *ui.Context, p paint, rev *core.Review) {
	if rev != nil && m.demo == demoNone && !rev.Stale && rev.TestStatus != core.TestRunning {
		m.probeReview(rev)
		c.After(6 * time.Second)
	}
	if loop := m.cycleView(); loop != nil {
		assets.RepairProgress(c, loop, false, m.stopCycle, func() {
			m.recheckConsent = m.cycle
			m.loopConsent, m.actionError, m.panel = "", "", "review"
		}, nil)
		if loop.Active {
			if rev != nil {
				assets.DeliverySummary(c, m.reviewReport(), len(rev.Files), string(rev.TestStatus), false)
			}
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Padding(8, 12).Children(func() {
					assets.Timeline(c, m.timeline(), &m.timelineRow, false)
				})
			})
			return
		}
	}
	if rev != nil && !rev.Stale && len(rev.Files) == 0 {
		m.emptyReviewView(c, p, rev)
		return
	}
	m.subHeader(c, p, false, func() {
		assets.Symbol(c, iconDiff)
		ui.Text(c, locale.T(c, "差异审查与测试")).Bold().SingleLine().Basis(0).Grow(1)
		if rev != nil && !rev.Stale {
			m.studioButtons(c, p)
			if m.demo == demoNone && glyph(c, p, iconComposeNote, locale.T(c, "交接报告"), locale.T(c, "交接报告"), false, false, true) {
				m.openCreative(m.reviewBrief(c, rev))
			}
		}
		if rev != nil && rev.TestCommand != "" {
			if rev.TestStatus == core.TestRunning {
				m.actionButton(c, p, locale.T(c, "停止验证"), iconStop, false, false, func() { _ = m.session.StopRetest() })
			} else if !rev.Stale {
				m.runTestsButton(c, p, rev.TestCommand)
			}
		}
	})
	if rev == nil {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, locale.T(c, "没有差异")).TextColor(p.ink2)
		})
	} else {
		if rev.Stale {
			ui.Row(c).Gap(8).Padding(6, 12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locale.T(c, core.ErrReviewChanged.Error())).FontSize(12).TextColor(p.amber).Basis(0).Grow(1)
				m.actionButton(c, p, locale.T(c, "保护外部编辑"), iconDiff, false, false, func() { m.openDecision("保护外部编辑") })
			})
		} else if m.demo == demoNone {
			if r := m.reviewReport(); r != nil {
				assets.DeliverySummary(c, r, len(rev.Files), string(rev.TestStatus), false)
			}
			m.reviewBar(c, p, rev)
		}
		display := *rev
		if m.roundOnly && rev.Round > 1 {
			display.Files, display.Diff = rev.RoundFiles, rev.RoundDiff
		}
		m.studioPanel(c, p, rev)
		m.diffView(c, p, &display)
		m.testDrawer(c, p, rev)
		if !m.presentedReview {
			m.presentedReview = true
			perf.MarkEnd("diff.present")
		}
	}
	m.footer(c, p, func() {
		if rev == nil {
			return
		}
		report := m.reviewReport()
		busy := rev.TestStatus == core.TestRunning || rev.Stale || report != nil && report.Running
		risk := m.riskAck()
		next := assets.NextReview(string(rev.TestStatus), rev.Stale, rev.TestCommand != "", risk, report)
		hint, col := locale.T(c, "保留到工作区"), p.ink2
		switch {
		case next == assets.Repair:
			hint, col = locale.T(c, "测试失败，保留需确认"), p.red
			for _, point := range m.navigator.points {
				if point.Trace && point.File >= 0 && point.File < len(m.navigator.files) {
					hint += fmt.Sprintf("  ·  %s:%d", m.navigator.files[point.File], point.Line)
					break
				}
			}
		case risk:
			hint, col = locale.T(c, "核对风险后保留"), p.amber
		case next == assets.Inspect:
			hint, col = locale.T(c, "仍有问题待处理"), p.amber
		case !busy && next != assets.Keep:
			hint = locale.T(c, "未验证")
		}
		ui.Text(c, hint).SingleLine().Tooltip(hint).Basis(0).Grow(1).FontSize(12).TextColor(col)
		m.actionButton(c, p, locale.T(c, "撤销改动"), iconRevert, false, busy, m.AskRevert)
		m.actionButton(c, p, locale.T(c, "保留改动"), iconKeep, next == assets.Keep, busy, func() {
			m.MarkClick("ui.click_response")
			perf.MarkStart("ui.diff_open")
			m.AskKeep()
			perf.MarkEnd("ui.diff_open")
		})
		switch next {
		case assets.Repair:
			m.actionButton(c, p, locale.T(c, "起草返修"), iconPrompt, true, m.demo != demoNone, func() {
				m.openFeedback("")
				assets.DraftRepair(c, &m.feedback)
			})
		case assets.Inspect:
			if m.panel != "review" {
				m.actionButton(c, p, locale.T(c, "查看审查"), iconScan, true, false, func() {
					m.loopConsent, m.chooseForReport, m.recheckConsent, m.panel = "", "", nil, "review"
				})
			}
		}
	})
	if m.panels().Footer.Hidden || m.overlayOpen() || rev != nil && (rev.Stale || rev.TestStatus == core.TestRunning) {
		return
	}
	if pressedOnce(c, ui.Cmd|ui.Shift, ui.KeyR) {
		m.AskRevert()
	}
	// Keeping changes requires activating the review button. An Enter event
	// from the preceding phase must never accept the result.
}

// emptyReviewView is a finished run that changed no file. Keep and revert are
// absent, including their shortcuts, and the draft can be edited again.
func (m *Model) emptyReviewView(c *ui.Context, p paint, rev *core.Review) {
	m.subHeader(c, p, false, func() {
		assets.Symbol(c, iconDiff)
		ui.Text(c, locale.T(c, "Agent 已完成，但工作区没有文件改动")).Bold().Grow(1)
		if rev.TestStatus == core.TestRunning {
			m.actionButton(c, p, locale.T(c, "停止验证"), iconStop, false, false, func() { _ = m.session.StopRetest() })
		} else if rev.TestCommand != "" {
			m.runTestsButton(c, p, rev.TestCommand)
		}
	})
	reason := strings.TrimSpace(rev.Answer)
	if reason == "" {
		reason = strings.TrimSpace((&redact.Redactor{}).String(rev.OutputTail))
	}
	if reason == "" {
		reason = locale.T(c, "Agent 未提供原因")
	}
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(p.spacing * 3).Gap(p.spacing * 2).Children(func() {
			banner(c, p, "info", locale.T(c, "Agent 已完成，但工作区没有文件改动"), reason)
			if rev.TestCommand != "" {
				m.testDrawer(c, p, rev)
			}
			ui.Text(c, locale.T(c, "没有可保留的代码改动。返回修改描述后可以重新发送，草稿会原样留着。")).TextColor(p.ink2)
		})
	})
	m.footer(c, p, func() {
		ui.Text(c, locale.T(c, "没有文件变化，不能保留或撤销")).FontSize(12).TextColor(p.ink2).Grow(1)
		if rev.Round > 1 {
			m.actionButton(c, p, locale.T(c, "上一轮"), nil, false, false, func() { m.openDecision("回到上一轮") })
		}
		m.actionButton(c, p, locale.T(c, "返回修改描述"), iconRetry, true, false, m.BackToDraft)
	})
}

// runTestsButton is the review header's test action: a labeled secondary
// button that always fits. The command it runs is shown in the drawer, not
// here, where a long one was clipped off the window's edge.
func (m *Model) runTestsButton(c *ui.Context, p paint, command string) {
	review := m.session.Review()
	disabled := m.demo == demoNone && (command == "" || review == nil || review.TestStatus == core.TestRunning)
	if r := m.currentInspection(); r != nil && r.Running {
		disabled = true
	}
	primary := review != nil && review.TestStatus != core.TestPassed && review.TestStatus != core.TestFailed
	btn := m.command(c, p, locale.T(c, "运行测试"), command, iconTest, primary, disabled).Shrink(0)
	if btn.Clicked() && m.demo == demoNone {
		go func() {
			_ = m.session.RerunTests(m.poke)
			m.poke()
		}()
	}
}

// diffView shows the unified diff as text, additions and deletions tinted.
// Long file lists scroll independently of the code.
func (m *Model) diffView(c *ui.Context, p paint, rev *core.Review) {
	nav := &m.navigator
	log := ""
	if rev.TestStatus == core.TestFailed {
		log = rev.OutputTail
	}
	nav.load(rev.Diff, log, m.repoPath, rev.Files)
	sections := nav.sections
	selected := m.diffFile
	found := false
	for _, f := range rev.Files {
		if f == selected {
			found = true
			break
		}
	}
	if !found && len(rev.Files) > 0 {
		selected = rev.Files[0]
		if m.demo == demoNone {
			m.diffFile = selected
		}
	}
	ui.ScrollHorizontal(c).Height(54).Children(func() {
		ui.Row(c).Padding(10, columnPadX).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				for _, f := range rev.Files {
					button := assets.Control(c)
					button.Padding(6, 10).Gap(8).Radius(7).AlignItems(ui.Center).Background(p.chrome)
					if f == selected {
						button.Background(p.active)
						if nav.reveal == f {
							button.ScrollIntoView()
							nav.reveal = ""
						}
					}
					section := sections[f]
					button.Children(func() {
						ui.Text(c, f).FontSize(12).SingleLine()
						if section != nil && (section.added > 0 || section.removed > 0) {
							added, removed := section.added, section.removed
							ui.Text(c, fmt.Sprintf("+%d", added)).Font(p.fonts.Mono()).FontFeatures("tnum").FontSize(11).TextColor(p.green)
							ui.Text(c, fmt.Sprintf("-%d", removed)).Font(p.fonts.Mono()).FontFeatures("tnum").FontSize(11).TextColor(p.red)
						}
					})
					if button.Clicked() {
						m.diffFile = f
					}
				}
			})
			if len(rev.Files) == 0 {
				ui.Text(c, locale.T(c, "没有文件变化")).FontSize(12).TextColor(p.ink2)
			}
		})
	})
	if len(rev.Files) == 0 {
		ui.Text(c, locale.T(c, "本轮没有新增差异")).Grow(1).Padding(12)
		return
	}

	d := &m.sharing
	resumeRow := 0
	if d.patchFile == selected && d.patchRound == m.roundOnly {
		resumeRow = d.patchPoint.Jump
	}
	if len(nav.points) > 0 && nav.selectFile(selected, resumeRow) {
		jump := assets.ChangeMap(c, nav.files, nav.points, nav.cursor, assets.ChangeControls{})
		if len(nav.points) > 1 && !m.overlayOpen() {
			if pressedOnce(c, ui.Shift, ui.KeyF7) {
				jump = (nav.cursor + len(nav.points) - 1) % len(nav.points)
			} else if pressedOnce(c, 0, ui.KeyF7) {
				jump = (nav.cursor + 1) % len(nav.points)
			}
		}
		if jump >= 0 {
			nav.cursor = jump
			point := nav.points[jump]
			selected = nav.files[point.File]
			nav.reveal = selected
			m.diffFile = selected
			d.patchFile, d.patchRound = selected, m.roundOnly
			d.patchRows = &ui.ListState{}
			d.patchRows.ScrollTo(point.Row-1, ui.Start)
			d.patchPoint = assets.ReadingPoint{Jump: point.Row}
		}
	}
	section := sections[selected]
	if section == nil {
		ui.Text(c, locale.T(c, "此文件没有可显示的文本差异")).Padding(16).TextColor(p.ink2).Grow(1)
		return
	}
	if section.rows == nil {
		section.rows = assets.PatchLines(section.lines)
	}
	lines := section.rows
	if d.patchRows == nil || d.patchFile != selected || d.patchRound != m.roundOnly {
		d.patchFile, d.patchRound = selected, m.roundOnly
		d.patchRows = &ui.ListState{}
		d.patchPoint = assets.ReadingPoint{}
	}
	if m.sideBySide && len(lines) <= 50000 {
		if section.pairs == nil {
			section.pairs = assets.PairRows(lines)
		}
		if d.pairs == nil || d.patchPoint.Jump > 0 {
			index, _ := d.patchRows.Visible()
			if d.patchPoint.Jump > 0 {
				index = d.patchPoint.Jump - 1
			}
			d.patchRows = &ui.ListState{}
			d.patchRows.ScrollTo(assets.PairIndex(section.pairs, index), ui.Start)
		}
		d.pairs = section.pairs
		ui.List(c, d.patchRows, len(section.pairs)).Grow(1).Rows(func(row ui.ListRow) {
			p.fonts.SplitRow(row.Context, lines, section.pairs[row.Index], &d.patchPoint, false, func(i int) {
				if m.demo == demoNone && !rev.Stale && rev.TestStatus != core.TestRunning {
					m.commentLine(c, selected, lines[i], i)
				}
			})
		})
		return
	}
	if d.pairs != nil {
		index, _ := d.patchRows.Visible()
		if index >= 0 && index < len(d.pairs) && d.patchPoint.Jump == 0 && len(section.pairs) > 0 && &d.pairs[0] == &section.pairs[0] {
			d.patchRows = &ui.ListState{}
			d.patchRows.ScrollTo(d.pairs[index].Index(), ui.Start)
		}
		d.pairs = nil
	}
	ui.List(c, d.patchRows, len(lines)).Grow(1).Padding(0, 0, 16, 0).Rows(func(row ui.ListRow) {
		r := lines[row.Index]
		line := r.Text
		bg, fg := r.Colors(c.Theme())
		marker := ""
		if r.Kind == '+' || r.Kind == '-' || r.Kind == ' ' {
			marker = string(r.Kind)
		}
		b := assets.Control(row.Context).Padding(2, 0).Background(bg).AlignItems(ui.Start)
		if b.Hovered() {
			b.Background(p.active)
		}
		d.patchPoint.Mark(row.Context, b, row.Index+1)
		if b.Clicked() && m.demo == demoNone && !rev.Stale && rev.TestStatus != core.TestRunning {
			m.commentLine(c, selected, r, row.Index)
		}
		b.Children(func() {
			for _, num := range []int{r.Old, r.New} {
				label := ""
				if num > 0 {
					label = fmt.Sprint(num)
				}
				p.fonts.Monospace(ui.Text(row.Context, label).Width(p.fonts.CodeSize(c, diffLineNumWidth)).TextAlign(ui.End)).FontSize(p.fonts.CodeSize(c, 12)).LineHeight(1.6).TextColor(p.ink3)
			}
			p.fonts.Monospace(ui.Text(row.Context, marker).Width(p.fonts.CodeSize(c, diffSignWidth)).TextAlign(ui.Center)).FontSize(p.fonts.CodeSize(c, 12)).TextColor(fg)
			var code ui.Element
			if spans := assets.InlinePatch(lines, row.Index, false, c.Theme()); len(spans) > 0 {
				code = ui.RichText(row.Context, spans...)
			} else {
				code = ui.Text(row.Context, strings.TrimPrefix(line, marker))
			}
			p.fonts.Monospace(code.Direction(ui.LeftToRight).Padding(0, 12, 0, diffCodePad)).FontSize(p.fonts.CodeSize(c, 13)).TabSize(4).LineHeight(1.5).TextColor(fg).Basis(0).Grow(1)
		})
	})
}

func (m *Model) testDrawer(c *ui.Context, p paint, rev *core.Review) {
	var tone, title string
	switch rev.TestStatus {
	case core.TestPassed:
		tone, title = "good", fmt.Sprintf(locale.T(c, "测试通过 · 退出码 %d"), rev.ExitCode)
	case core.TestFailed:
		tone, title = "bad", fmt.Sprintf(locale.T(c, "测试失败 · 退出码 %d"), rev.ExitCode)
	case core.TestIdle:
		tone, title = "info", locale.T(c, "未运行测试")
	case core.TestNone:
		tone, title = "warn", locale.T(c, "未找到测试")
	case core.TestRunning:
		tone, title = "info", locale.T(c, "测试运行中")
	default:
		return
	}
	bar := &m.panels().Output
	_, h := c.Size()
	if bar.Hidden {
		ui.Row(c).Padding(2, 16).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(12).TextColor(p.ink2)
			if glyph(c, p, iconTest, locale.T(c, "展开测试输出"), locale.T(c, "展开测试输出"), false, false, true) {
				bar.Hidden = false
				m.saveLayout()
			}
		})
		return
	}
	size := bar.Extent(134, 80, h*.4)
	ui.Column(c).Height(size).Padding(10, columnPadX).Gap(p.spacing/2).
		BorderWidth(1, 0, 0, 0).Border(1, p.line).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locale.T(c, "测试")).Bold()
			ui.Box(c).Grow(1)
			if rev.TestCommand != "" {
				p.fonts.Monospace(ui.Text(c, rev.TestCommand)).FontSize(12).TextColor(p.ink2).SingleLine()
			}
		})
		ui.Scroll(c).Grow(1).Children(func() {
			banner(c, p, tone, title, "")
			if rev.OutputTail != "" {
				p.fonts.Monospace(ui.Text(c, scrub(rev.OutputTail)).Padding(6, 0)).FontSize(p.fonts.CodeSize(c, 12)).TabSize(4).Selectable()
			}
		})
		bar.Grip(c, locale.T(c, "测试输出"), false, -1, size, 80, h*.4, m.saveLayout)
	})
}

func (m *Model) failedView(c *ui.Context, p paint) {
	f := m.session.Failure()
	conflict := f != nil && len(f.ConflictFiles) > 0
	title := locale.T(c, "代理执行失败")
	if conflict {
		title = locale.T(c, "代理执行失败 · 同文件冲突")
	}
	m.subHeader(c, p, false, func() {
		if conflict {
			colorIcon(c, conflictColorIcon, 18)
		} else {
			assets.Symbol(c, iconConflict).TextColor(p.red)
		}
		ui.Text(c, title).Bold()
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(p.spacing * 3).Gap(p.spacing * 2).Children(func() {
			if f == nil {
				return
			}
			m.recoveryNote(c, p, f.UserMessage, f.WorkspaceDirty, conflict)
			m.conflictFiles(c, p, f.ConflictFiles)
			m.technicalDetail(c, p, f.TechnicalDetail)
			m.pastActivity(c, p)
		})
	})
	m.recoveryFooter(c, p)
}

func (m *Model) cancelledView(c *ui.Context, p paint) {
	can := m.session.Cancellation()
	m.subHeader(c, p, false, func() {
		assets.Symbol(c, iconStop)
		ui.Text(c, locale.T(c, "任务已取消")).Bold()
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(p.spacing * 3).Gap(p.spacing * 2).Children(func() {
			if can == nil {
				return
			}
			if len(can.ConflictFiles) > 0 {
				banner(c, p, "warn", locale.T(c, "检测到同文件冲突，已停止自动撤销并保留你的内容"), locale.T(c, "工作区仍有本轮残留，请先解决冲突。"))
			} else if can.WorkspaceDirty {
				banner(c, p, "warn", locale.T(c, "任务已取消，工作区仍有本轮残留"), "")
			} else {
				banner(c, p, "good", locale.T(c, "任务已取消，工作区无 Woody 残留改动"), "")
			}
			m.conflictFiles(c, p, can.ConflictFiles)
			m.pastActivity(c, p)
		})
	})
	m.recoveryFooter(c, p)
}

// recoveryNote is the one red card on the failure page: why it stopped, and
// whether this round left anything behind. One card carries both, so the page
// does not stack a banner, a heading and a second banner.
func (m *Model) recoveryNote(c *ui.Context, p paint, why string, dirty, conflict bool) {
	note := locale.T(c, "工作区相对任务基线没有本轮残留。")
	if dirty {
		note = locale.T(c, "工作区仍有本轮 Woody 残留。")
	}
	if why != "" {
		note = why + note
	}
	title := locale.T(c, "代理执行失败")
	if conflict {
		title = locale.T(c, "已停止自动撤销，保留你的内容")
	}
	banner(c, p, "bad", title, note)
}

// conflictFiles lists the files a restore refused to touch, as a plain list
// rather than another red box. The gate stays shut until they are resolved.
func (m *Model) conflictFiles(c *ui.Context, p paint, files []string) {
	if len(files) == 0 {
		return
	}
	ui.Text(c, locale.T(c, "冲突文件")).FontSize(12).Bold().TextColor(p.ink2)
	ui.Column(c).Gap(4).Children(func() {
		for _, f := range files {
			ui.Row(c).Padding(8, 10).Radius(7).Background(p.subtle).AlignItems(ui.Center).Children(func() {
				p.fonts.Monospace(ui.Text(c, f)).SingleLine().Grow(1)
				ui.Text(c, locale.T(c, "已保留用户内容")).FontSize(12).TextColor(p.ink2).SingleLine()
			})
		}
	})
	ui.Text(c, locale.T(c, "请手动解决后点「已解决」；在此之前不能重试。")).FontSize(12).TextColor(p.ink2)
}

func (m *Model) technicalDetail(c *ui.Context, p paint, detail string) {
	if detail == "" {
		return
	}
	ui.Text(c, locale.T(c, "技术详情")).FontSize(12).Bold().TextColor(p.ink3)
	p.fonts.Monospace(ui.Text(c, detail)).FontSize(12)
}

func (m *Model) recoveryFooter(c *ui.Context, p paint) {
	gated := m.session.ConflictGate() || m.demo == demoConflict
	m.footer(c, p, func() {
		if gated {
			msg := locale.T(c, "解决冲突前已锁定重试闸门")
			w, _ := c.Size()
			if w == 0 || w < 1120 {
				msg = locale.T(c, "冲突锁定重试")
			}
			ui.Text(c, msg).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				m.actionButton(c, p, locale.T(c, "修改描述后重试"), iconRetry, false, true, nil)
				m.actionButton(c, p, locale.T(c, "已解决冲突，重新建立基准"), iconReady, true, false, m.ResolveConflicts)
			})
			return
		}
		m.actionButton(c, p, locale.T(c, "修改描述后重试"), iconRetry, true, false, m.Retry)
	})
}

func (m *Model) footer(c *ui.Context, p paint, fn func()) {
	// Explicit 1px top line + content row avoids a 1dp cross-column rounding
	// step (audit P1-4d): every footer shares the same top edge.
	base := m.currentDensity().footerHeight()
	bar := &m.panels().Footer
	h := bar.Extent(base, base, 92)
	if h == 0 {
		return
	}
	ui.Column(c).Height(h).Background(p.chrome).Children(func() {
		ui.Box(c).Height(1).Background(p.line)
		ui.Row(c).Height(h-1).Padding(0, columnPadX).Gap(p.spacing * 1.5).AlignItems(ui.Center).Children(fn)
		bar.Grip(c, locale.T(c, "底部操作栏"), false, -1, h, base, 92, m.saveLayout)
	})
}

// actionButton pairs a label with an optional monochrome icon.
func (m *Model) actionButton(c *ui.Context, p paint, label string, icon *ui.SVG, primary, disabled bool, fn func()) {
	btn := m.command(c, p, label, label, icon, primary, disabled)
	if btn.Clicked() && !disabled && fn != nil {
		fn()
	}
}

func (m *Model) command(c *ui.Context, p paint, label, hint string, icon *ui.SVG, primary, disabled bool) ui.Element {
	height := m.currentDensity().controlHeight()
	// Keep 28/32/36 dp hit targets while painting 22/24/26 dp controls.
	inset := height/4 - 4
	btn := assets.Control(c).Label(label).Tooltip(hint).Shrink(1).Height(height).Padding(0, 8).Gap(5).Radius(7).Center().Disabled(disabled).DimDisabled(false)
	btn.Children(func() {
		fg := assets.ActionFace(c, btn, primary, disabled, inset, 5)
		if icon != nil {
			mark := assets.PressIcon(c, btn, icon).TextColor(fg)
			if icon == iconScan && disabled && m.checking {
				assets.Spin(c, mark, true)
			}
		}
		ui.Text(c, label).Shrink(1).LetterSpacing(p.fonts.Spacing(label)).FontWeight(500).FontSize(13).TextColor(fg).SingleLine()
	})
	return btn
}

// brandButton uses the theme accent for the main form action.
func (m *Model) brandButton(c *ui.Context, p paint, label string, disabled bool, fn func()) {
	m.actionButton(c, p, label, nil, true, disabled, fn)
}

// confirmDialog is the second confirmation for keeping a failing test, the
// confirmation before a revert, and the confirmation before deleting a
// member. The default button is the safe one.
func (m *Model) confirmDialog(c *ui.Context) {
	if !m.confirmKeep && !m.confirmRevert && !m.confirmDelete {
		return
	}
	title := locale.T(c, "仍有测试失败")
	body := locale.T(c, "确认保留这些改动？它们只留在本地工作区，不会自动提交。")
	yes := locale.T(c, "仍保留改动")
	no := locale.T(c, "返回修复")
	switch {
	case m.confirmKeep && m.riskAck():
		title = locale.T(c, "核对风险后保留")
		body = locale.T(c, assets.RiskNotice) + " " + body
		if r := m.session.Review(); r != nil && r.TestStatus == core.TestFailed {
			body = locale.T(c, "仍有测试失败") + " · " + body
		}
	case m.confirmRevert:
		title = locale.T(c, "撤销全部待审查改动")
		body = locale.T(c, "撤销各轮尚未保留的改动，开工前已有的未提交改动不受影响。若遇到同文件冲突，会停下并列出冲突文件。")
		yes = locale.T(c, "确认撤销")
	case m.confirmDelete:
		title = locale.T(c, "删除成员")
		body = locale.T(c, "从本地配置删除「") + m.editName + locale.T(c, "」。不会动磁盘上的任何文件；工作组里对它的引用会显示为已删除成员。")
		yes = locale.T(c, "删除成员")
		no = locale.T(c, "取消")
	}
	open := true
	n := ui.AlertDialogWith(c, &open, title, body, ui.AlertButton{Label: no}, ui.AlertButton{Label: yes, Destructive: true})
	if !open && n != 1 {
		m.DismissConfirm()
		return
	}
	switch n {
	case 1:
		switch {
		case m.confirmDelete:
			m.DeleteProvider()
		case m.confirmRevert:
			m.Revert()
		default:
			m.Keep()
		}
	case 0:
		m.DismissConfirm()
	}
}

// One physical key press can only act on one state, even for very fast runs.
func pressedOnce(c *ui.Context, mods ui.Modifiers, key ui.Key) bool {
	return c.Shortcut(mods, key) && !c.ShortcutRepeated()
}

func (m *Model) commentLine(c *ui.Context, selected string, r assets.PatchLine, index int) {
	location := fmt.Sprintf(locale.T(c, "补丁第 %d 行"), index+1)
	if r.New > 0 {
		location = fmt.Sprintf(locale.T(c, "新文件第 %d 行"), r.New)
	} else if r.Old > 0 {
		location = fmt.Sprintf(locale.T(c, "原文件第 %d 行"), r.Old)
	}
	m.openFeedback(fmt.Sprintf(locale.T(c, "%s · 差异行 · %s · %s"), selected, location, r.Text))
}
