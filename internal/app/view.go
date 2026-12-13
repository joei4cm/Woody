package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"woody/internal/core"
	"woody/internal/discover"
	"woody/internal/perf"
	"woody/internal/provider"
	"woody/internal/redact"
	"woody/internal/workspace"
)

// View builds one frame. It is what the window shows.
func (m *Model) View(c *ui.Context) {
	dark := c.Theme().Dark
	if m.forced {
		dark = m.forceDark
	}
	d := m.density
	if m.densityShot != nil {
		d = *m.densityShot
	}
	prefs := c.Preferences()
	if m.cachedTheme == nil || m.themePrefs != prefs || m.themeDensity != d || m.themeDark != dark {
		m.cachedTheme = themeFor(dark, prefs, d)
		m.themePrefs, m.themeDensity, m.themeDark = prefs, d, dark
	}
	c.SetTheme(m.cachedTheme)
	m.refresh()
	m.EndClick("ui.click_response")
	p := paints(c, d)

	ui.Column(c).Fill().Background(p.chrome).Children(func() {
		m.header(c, p)
		m.subHeaderLine(c, p)
		switch {
		case m.demo != demoNone && m.demo != demoBoard && m.demo != demoDelivery:
			m.demoBody(c, p)
		case m.page == pageProvider:
			m.providerPage(c, p)
		case m.page == pageBoard:
			m.workspace(c, p, m.boardPage)
		case m.page == pageDelivery:
			m.workspace(c, p, m.deliveryPage)
		default:
			m.dmPage(c, p)
		}
	})
	if m.demo == demoNone {
		m.confirmDialog(c)
		m.shortcuts(c)
		m.commandPalette(c, p)
		m.projectMenu(c, p)
		m.newProjectDialog(c, p)
		m.newWorkgroupDialog(c, p)
	}
}

func (m *Model) shortcuts(c *ui.Context) {
	if c.Shortcut(ui.Cmd, ui.KeyO) {
		m.pickRepo()
	}
	if c.Shortcut(ui.Cmd, ui.KeyComma) {
		m.page = pageProvider
	}
	if c.Shortcut(ui.Cmd, ui.Key1) {
		m.page = pageDM
	}
	if c.Shortcut(ui.Cmd, ui.Key2) {
		m.page = pageBoard
	}
	if c.Shortcut(ui.Cmd, ui.Key3) {
		m.page = pageDelivery
	}
	if c.Shortcut(ui.Cmd, ui.KeyK) {
		m.commandOpen = !m.commandOpen
	}
	st, _ := m.session.State()
	if c.Shortcut(0, ui.KeyEscape) && !m.confirmKeep && !m.confirmRevert && !m.confirmDelete {
		if m.page == pageProvider || m.commandOpen {
			m.page = pageDM
			m.commandOpen = false
			return
		}
		switch st {
		case core.StatePlanning, core.StateRunning:
			m.CancelTask()
		case core.StatePlanned:
			m.BackToDraft()
		}
	}
}

// header is the context bar: mark, repository, protection, pages, density.
func (m *Model) header(c *ui.Context, p paint) {
	d := m.currentDensity()
	w, _ := c.Size()
	narrow := w > 0 && w < 1120
	_, info := m.session.Repo()
	st, cancelling := m.session.State()
	busy := st == core.StatePlanning || st == core.StateRunning || cancelling
	name, branch, dirty := info.RepoName, info.Branch, info.DirtyFilesCount
	if m.demo != demoNone {
		name, branch, dirty = "payments-api", "main", 2
	}
	if name == "" {
		name = "选择仓库"
	}
	ui.Row(c).Height(d.headerHeight()).Padding(0, columnPadX).AlignItems(ui.Center).
		Background(p.chrome).BorderWidth(0, 0, 1, 0).Border(1, p.line).Children(func() {
		ui.Box(c).Grow(1).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				brandMark(c, 22)
				// The brand name never shrinks: at 1024 the flexible repo
				// label squeezed it to "W…" (Peter's narrow-window audit).
				ui.Text(c, "Woody").Bold().SingleLine().Shrink(0)
				ui.Box(c).Size(1, 16).Shrink(0).Background(p.lineStrong)
				repo := ui.ButtonBase(c)
				repo.Height(d.headerControlHeight()).Padding(0, 8).Gap(6).AlignItems(ui.Center).Radius(7)
				if busy {
					repo.Disabled(true)
				}
				repo.Children(func() {
					ui.Icon(c, iconRepo).FontSize(15)
					proj := m.currentProjectName()
					if m.demo != demoNone {
						proj = "payments-api"
					}
					ui.Text(c, proj).SingleLine()
					kind := m.currentProjectKindLabel()
					if m.demo != demoNone {
						kind = "代码库"
					}
					// The kind reads as a weak pill and the chevron sits at
					// the far right, so "payments-api · 代码库 ▾ main" no
					// longer reads as if ▾ belonged to main.
					ui.Text(c, kind).FontSize(10.5).TextColor(p.ink2).Padding(1, 6).Radius(5).
						Background(p.subtle).SingleLine().Shrink(0)
					if branch != "" && !narrow {
						ui.Text(c, branch).Font(fontMono).FontSize(11).TextColor(p.ink2).SingleLine()
					}
					ui.Text(c, "▾").FontSize(14).TextColor(p.ink3).SingleLine()
				})
				if repo.Clicked() {
					m.projectMenuOpen = !m.projectMenuOpen
				}
				if !m.interactiveDone {
					m.interactiveDone = true
					perf.MarkEnd("window.interactive")
				}
				if dirty > 0 {
					if m.protectedDirty != dirty || m.protectedNarrow != narrow || m.protectedLabel == "" {
						m.protectedDirty, m.protectedNarrow = dirty, narrow
						if narrow {
							m.protectedLabel = fmt.Sprintf("%d 改动", dirty)
						} else {
							m.protectedLabel = fmt.Sprintf("%d 个改动受保护", dirty)
						}
					}
					ui.Row(c).Height(26).Padding(0, 8).Gap(6).AlignItems(ui.Center).Radius(999).Background(p.subtle).Children(func() {
						ui.Box(c).Size(6, 6).Radius(999).Background(p.amberDot)
						ui.Text(c, m.protectedLabel).FontSize(12).TextColor(p.ink2).SingleLine()
					})
				}
			})
		})
		ui.Row(c).Height(d.headerControlHeight()).Padding(2).Gap(2).Radius(8).Background(p.track).AlignItems(ui.Center).Children(func() {
			m.headerButton(c, p, "对话", iconDM, m.page == pageDM, false, func() { m.page = pageDM })
			m.headerButton(c, p, "协作板", iconBoard, m.page == pageBoard, false, func() { m.page = pageBoard })
			m.headerButton(c, p, "交付物", iconCanvas, m.page == pageDelivery, false, func() { m.page = pageDelivery })
		})
		ui.Box(c).Grow(1).Children(func() {
			ui.Row(c).Grow(1).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1)
				jobs := "空闲"
				if busy {
					jobs = "1 个作业"
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					statusDot(c, map[bool]ui.Color{true: p.amberDot, false: p.greenDot}[busy])
					ui.Text(c, jobs).FontSize(12).FontFeatures("tnum").TextColor(p.ink2).SingleLine()
				})
				m.headerButton(c, p, "命令", iconPrompt, m.commandOpen, false, func() { m.commandOpen = !m.commandOpen })
				ui.Text(c, "⌘K").Font(fontMono).FontSize(11).TextColor(p.ink3).SingleLine()
			})
		})
	})
}

// subHeaderLine is one absolute hairline across every column. Each column's own
// bottom border can land a device pixel apart; this line is their shared edge.
func (m *Model) subHeaderLine(c *ui.Context, p paint) {
	w, _ := c.Size()
	ui.Box(c).Height(1).Width(w).Background(p.line).Absolute().Left(0).Top(m.currentDensity().headerHeight() + m.currentDensity().subHeaderHeight() - 1)
}

// subHeader is the one 40/44/48dp bar every column uses, so its hairline is one line.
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

// densityButton switches the Spacing preset. It is text only: the sliders
// icon belongs to Provider, and sharing it made the two controls read as one.
func (m *Model) densityButton(c *ui.Context, p paint) {
	d := m.density
	if m.densityShot != nil {
		d = *m.densityShot
	}
	btn := ui.ButtonBase(c)
	btn.Height(d.headerControlHeight()).Padding(0, p.spacing*2).Radius(p.radius).Gap(4)
	btn.Border(1, p.lineStrong)
	btn.Tooltip("切换密度：紧凑、标准、宽舒")
	btn.Children(func() {
		ui.Text(c, "密度 ·").FontSize(12).TextColor(p.ink2)
		ui.Text(c, d.label()).SingleLine()
	})
	if btn.Clicked() {
		m.CycleDensity()
	}
}

func (m *Model) headerButton(c *ui.Context, p paint, label string, icon *ui.SVG, active, disabled bool, fn func()) {
	btn := ui.ButtonBase(c)
	btn.Height(m.currentDensity().headerControlHeight()-4).Padding(0, p.spacing*2).Radius(p.radius).Gap(p.spacing)
	if active {
		btn.Background(p.thumb).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.10))
	}
	if disabled {
		btn.Disabled(true)
		btn.Tooltip("任务进行中，不能切换仓库")
	}
	btn.Children(func() {
		ui.Icon(c, icon).FontSize(14)
		ui.Text(c, label).SingleLine()
	})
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
		m.OpenRepo(paths[0])
		m.poke()
	}()
}

// dmPage is the agent roster, the composer, and the task workbench.
func (m *Model) dmPage(c *ui.Context, p paint) {
	if m.repoPath == "" {
		m.openPage(c, p)
		return
	}
	w, _ := c.Size()
	left, dm, _ := frameFor(w)
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(left).Background(p.chrome).
			BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.roster(c, p) })
		ui.Column(c).Width(dm).Background(p.canvas).
			BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.composer(c, p) })
		ui.Column(c).Grow(1).Background(p.canvas).Children(func() { m.workbench(c, p) })
	})
}

// openPage is the centered first-run page.
func (m *Model) openPage(c *ui.Context, p paint) {
	ui.Column(c).Grow(1).Center().Gap(p.spacing * 2).Children(func() {
		colorIcon(c, markColor, 48)
		ui.Text(c, "打开一个本地 Git 仓库").FontSize(18).Bold()
		ui.Text(c, "Woody 一次只处理一个小改动。工作区里已有的未提交改动会被保护，不会被覆盖。").
			TextColor(p.ink2)
		if m.opening {
			ui.Text(c, "正在打开…").TextColor(p.ink2)
		}
		if ui.PrimaryButton(c, "选择仓库目录…").Clicked() {
			m.pickRepo()
		}
		if m.repoError != "" {
			banner(c, p, "bad", "这个目录打不开", m.repoError)
			if ui.Button(c, "重新选择目录").Clicked() {
				m.repoError = ""
				m.pickRepo()
			}
		}
	})
}

func (m *Model) workspace(c *ui.Context, p paint, main func(*ui.Context, paint)) {
	w, _ := c.Size()
	left, _, _ := frameFor(w)
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(left).Background(p.chrome).
			BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.roster(c, p) })
		ui.Column(c).Grow(1).Background(p.canvas).Children(func() { main(c, p) })
	})
}

func (m *Model) placeholderPage(c *ui.Context, p paint) {
	title, body := "协作板", "看板和画板派工属于第二批。这一页只是占位，不创建任务，也不交接。"
	if m.page == pageDelivery {
		title, body = "交付物", "图像、视频和统一交付审查属于第二批。代码差异仍在对话里的审查页。"
	}
	m.subHeader(c, p, true, func() {
		ui.Text(c, m.currentProjectName()+" / "+title).Bold().Grow(1)
		pill(c, "占位 · 第二批", p.ink2, p.subtle, p.line)
	})
	ui.Column(c).Grow(1).Center().Gap(10).Padding(columnPadX, columnPadX).Children(func() {
		ui.Text(c, title+"尚未实现").FontSize(16).Bold()
		ui.Text(c, body).TextColor(p.ink2)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, "返回对话 ⌘1").Clicked() {
				m.page = pageDM
			}
			if m.page == pageDelivery {
				m.actionButton(c, p, "查看当前代码审查", nil, false, false, func() { m.page = pageDM })
			}
		})
	})
}

// boardPage is the collaboration board over the workspace registry's real
// task records. Dispatch still happens in the conversation; execution is
// single-writer. The board reflects what the registry actually holds.
func (m *Model) boardPage(c *ui.Context, p paint) {
	tasks := m.projectTasks()
	m.subHeader(c, p, true, func() {
		ui.Text(c, m.currentProjectName()+" / 协作板").Bold().Grow(1)
		countText(c, fmt.Sprintf("%d 任务", len(tasks)), p.ink3)
		pill(c, "对话页派发 · 单写者执行", p.ink2, p.subtle, p.line)
	})
	if len(tasks) == 0 {
		ui.Column(c).Grow(1).Center().Gap(10).Padding(columnPadX, columnPadX).Children(func() {
			ui.Text(c, "当前项目还没有任务").FontSize(16).Bold()
			ui.Text(c, "在对话页输入描述派发后，注册表里的真实任务会出现在这里。").TextColor(p.ink2)
			if ui.Button(c, "返回对话 ⌘1").Clicked() {
				m.page = pageDM
			}
		})
		return
	}
	ui.Row(c).Grow(1).Padding(columnPadX, columnPadX, columnPadX, columnPadX).Gap(10).AlignItems(ui.Stretch).Children(func() {
		for _, col := range boardColumns {
			col := col
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				count := 0
				for _, t := range tasks {
					if boardColumnOf(t.Status) >= 0 && boardColumns[boardColumnOf(t.Status)].label == col.label {
						count++
					}
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, col.label).FontSize(12.5).Bold().SingleLine()
					countText(c, fmt.Sprintf("%d", count), p.ink3)
				})
				ui.Scroll(c).Grow(1).Children(func() {
					ui.Column(c).Gap(6).Padding(0, 0, 8, 0).Children(func() {
						shown := false
						for _, t := range tasks {
							if boardColumnOf(t.Status) < 0 || boardColumns[boardColumnOf(t.Status)].label != col.label {
								continue
							}
							shown = true
							m.taskCard(c, p, t)
						}
						if !shown {
							ui.Text(c, "暂无").FontSize(11.5).TextColor(p.ink3)
						}
					})
				})
			})
		}
	})
	m.footer(c, p, func() {
		ui.Text(c, "任务由选中成员在对话页顺序执行；协作板只显示注册表里的真实状态，不做并行派工。").FontSize(12).TextColor(p.ink3).SingleLine().Grow(1)
		if ui.Button(c, "返回对话 ⌘1").Clicked() {
			m.page = pageDM
		}
	})
}

func (m *Model) taskCard(c *ui.Context, p paint, t workspace.TaskRecord) {
	card := ui.ButtonBase(c)
	card.Grow(1).Padding(8, 10).Radius(8).Background(p.elevated).Border(1, p.line).
		AlignItems(ui.Start).Gap(4)
	card.Children(func() {
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Text(c, t.Description).FontSize(12.5).Bold().SingleLine()
			who := "成员：" + m.agentDisplayName(t.AssigneeID)
			if t.AssigneeKind == string(core.AssigneeWorkgroup) || t.WorkgroupID != "" {
				name := t.WorkgroupID
				for _, w := range m.workgroups {
					if w.ID == t.WorkgroupID {
						name = w.Name
					}
				}
				who = "整组：" + name
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, who).FontSize(11).TextColor(p.ink2).SingleLine().Grow(1)
				if t.UpdatedAt != "" {
					countText(c, shortDate(t.UpdatedAt), p.ink3)
				}
			})
			if st := taskStatusLabel(t.Status); st != "" {
				ui.Row(c).Children(func() {
					pill(c, st, p.ink2, p.subtle, p.line)
				})
			}
		})
	})
	if card.Clicked() {
		m.page = pageDM
	}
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
	m.subHeader(c, p, true, func() {
		ui.Text(c, m.currentProjectName()+" / 交付物").Bold().Grow(1)
		pill(c, "代码 · 真实审查", p.ink2, p.subtle, p.line)
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(columnPadX, columnPadX, columnPadX, columnPadX).Gap(14).Children(func() {
			sectionLabel(c, p, "代码交付（当前）")
			m.deliveryCurrent(c, p)
			sectionLabel(c, p, "交付历史")
			m.deliveryHistory(c, p)
			sectionLabel(c, p, "图像 / 视频交付")
			ui.Column(c).Gap(6).Padding(10, 12).Radius(10).Background(p.subtle).Border(1, p.line).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "视觉与生图交付、生视频交付尚未实现").FontSize(12.5).Bold()
					pill(c, "占位 · 第二批", p.ink2, p.subtle, p.line)
				})
				ui.Text(c, "五模态路由可在设置里配置；除 LLM 文本外只保存槽位，不做真实调用。").FontSize(11.5).TextColor(p.ink3)
			})
		})
	})
	m.footer(c, p, func() {
		ui.Text(c, "代码差异永远不自动提交；保留只写入本地工作区。").FontSize(12).TextColor(p.ink3).SingleLine().Grow(1)
		if ui.Button(c, "返回对话 ⌘1").Clicked() {
			m.page = pageDM
		}
	})
}

func (m *Model) deliveryCurrent(c *ui.Context, p paint) {
	task := m.session.Task()
	st := m.sessionState()
	ui.Column(c).Gap(6).Padding(10, 12).Radius(10).Background(p.canvas).Border(1, p.line).Children(func() {
		if task == nil || task.ID == "" || st == core.StateIdle || st == core.StateRepoOpen {
			ui.Text(c, "当前没有进行中的交付。在对话页派发一个任务后，这里的审查状态会实时更新。").
				FontSize(12.5).TextColor(p.ink2)
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, task.Description).FontSize(12.5).Bold().SingleLine().Grow(1)
			pill(c, taskStatusLabel(string(st)), p.ink2, p.subtle, p.line)
		})
		if rev := m.session.Review(); rev != nil && len(rev.Files) > 0 {
			ui.Text(c, fmt.Sprintf("%d 个文件待验收", len(rev.Files))).FontSize(12).TextColor(p.ink2)
			for _, f := range rev.Files {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconDiff).FontSize(12)
					ui.Text(c, f).Font(fontMono).FontSize(11.5).SingleLine().Grow(1)
				})
			}
			switch rev.TestStatus {
			case core.TestPassed:
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					statusDot(c, p.greenDot)
					ui.Text(c, "测试通过").FontSize(12).TextColor(p.green)
				})
			case core.TestFailed:
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					statusDot(c, p.redDot)
					ui.Text(c, "测试失败 · 仍在审查，不自动撤销").FontSize(12).TextColor(p.red)
				})
			case core.TestRunning:
				ui.Text(c, "测试运行中…").FontSize(12).TextColor(p.ink3)
			}
			m.actionButton(c, p, "查看当前代码审查", nil, false, false, func() { m.page = pageDM })
		}
	})
}

func (m *Model) deliveryHistory(c *ui.Context, p paint) {
	closed := 0
	for _, t := range m.projectTasks() {
		switch t.Status {
		case "kept", "reverted", "failed", "cancelled":
			closed++
		}
	}
	if closed == 0 {
		ui.Text(c, "还没有已收尾的任务。保留或撤销一个任务后，历史会出现在这里。").FontSize(12).TextColor(p.ink2)
		return
	}
	ui.Column(c).Gap(4).Children(func() {
		for _, t := range m.projectTasks() {
			switch t.Status {
			case "kept", "reverted", "failed", "cancelled":
			default:
				continue
			}
			t := t
			ui.Row(c).Gap(8).Padding(6, 8).Radius(8).AlignItems(ui.Center).
				Background(p.canvas).Border(1, p.line).Children(func() {
				ui.Text(c, t.Description).FontSize(12.5).SingleLine().Grow(1)
				if t.UpdatedAt != "" {
					countText(c, shortDate(t.UpdatedAt), p.ink3)
				}
				pill(c, taskStatusLabel(t.Status), p.ink2, p.subtle, p.line)
			})
		}
	})
}

func (m *Model) commandPalette(c *ui.Context, p paint) {
	if !m.commandOpen {
		return
	}
	ui.Column(c).Width(360).Padding(12, 12).Gap(8).Radius(14).Background(p.elevated).
		Border(1, p.control).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.16)).Absolute().Right(16).Top(48).Children(func() {
		ui.Text(c, "命令").Bold()
		m.commandItem(c, p, "对话", "⌘1", func() { m.page = pageDM })
		m.commandItem(c, p, "协作板", "⌘2", func() { m.page = pageBoard })
		m.commandItem(c, p, "交付物", "⌘3", func() { m.page = pageDelivery })
		m.commandItem(c, p, "设置 · Provider 与外观", "⌘,", func() { m.page = pageProvider })
		ui.Text(c, "Esc 关闭").Font(fontMono).FontSize(11).TextColor(p.ink3)
	})
}

func (m *Model) projectMenu(c *ui.Context, p paint) {
	if !m.projectMenuOpen {
		return
	}
	ui.Column(c).Width(320).Padding(10, 10).Gap(6).Radius(12).Background(p.elevated).
		Border(1, p.control).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.16)).Absolute().Left(90).Top(44).Children(func() {
		ui.Text(c, "项目").Bold()
		if len(m.projects) == 0 {
			ui.Text(c, "还没有项目。打开一个代码仓库或新建素材项目。").FontSize(12).TextColor(p.ink2)
		}
		for _, proj := range m.projects {
			proj := proj
			btn := ui.ButtonBase(c)
			btn.Height(36).Padding(0, 8).Radius(8).Gap(8).AlignItems(ui.Center)
			if proj.ID == m.currentProjectID {
				btn.Background(p.active)
			}
			btn.Children(func() {
				ui.Icon(c, iconRepo).FontSize(13)
				ui.Column(c).Gap(1).Grow(1).Children(func() {
					ui.Text(c, proj.Name).SingleLine()
					ui.Text(c, workspaceKindLabel(proj.Kind)).FontSize(10).TextColor(p.ink3).SingleLine()
				})
			})
			if btn.Clicked() {
				m.SelectProject(proj.ID)
			}
		}
		ui.Box(c).Height(1).Background(p.line)
		m.menuAction(c, p, "+ 打开代码仓库", func() { m.projectMenuOpen = false; m.pickProjectAsRepo() })
		m.menuAction(c, p, "+ 新建素材项目", func() { m.projectMenuOpen = false; m.newProjectKind = "asset_folder"; m.OpenProjectDialog() })
	})
}

func workspaceKindLabel(kind string) string {
	return workspace.KindLabel(kind)
}

func (m *Model) menuAction(c *ui.Context, p paint, label string, fn func()) {
	btn := ui.ButtonBase(c)
	btn.Height(30).Padding(0, 8).Radius(8).AlignItems(ui.Center)
	btn.Children(func() { ui.Text(c, label).FontSize(12).SingleLine() })
	if btn.Clicked() {
		fn()
	}
}

func (m *Model) pickProjectAsRepo() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: "选择本地 Git 仓库", Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		root := paths[0]
		m.mu.Lock()
		if m.ws != nil {
			name := filepathBase(root)
			p, err := m.ws.CreateProject(name, "git_repo", root)
			if err == nil {
				m.currentProjectID = p.ID
				m.reloadWorkspace()
			} else {
				// existing root: select it
				for _, ex := range m.ws.Projects() {
					if ex.RootPath == root {
						m.currentProjectID = ex.ID
						m.reloadWorkspace()
						break
					}
				}
			}
		}
		m.mu.Unlock()
		m.OpenRepo(root)
		m.poke()
	}()
}

func filepathBase(path string) string {
	base := path
	for len(base) > 0 && (base[len(base)-1] == '/' || base[len(base)-1] == '\\') {
		base = base[:len(base)-1]
	}
	i := strings.LastIndexAny(base, "/\\")
	if i >= 0 {
		return base[i+1:]
	}
	if base == "" {
		return "项目"
	}
	return base
}

func (m *Model) newProjectDialog(c *ui.Context, p paint) {
	if !m.newProjectOpen {
		return
	}
	ui.Box(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).Background(ui.RGBA(0, 0, 0, 0.18)).Children(func() {
		ui.Column(c).Width(480).Padding(20, 20).Gap(14).Radius(14).Background(p.elevated).
			Border(1, p.control).Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.18)).Absolute().Left(200).Top(120).Children(func() {
			ui.Text(c, "新建项目").FontSize(16).Bold()
			formField(c, p, "项目名称", "真实业务或目录名，不能是代理/提供方名称。", func() {
				singleInput(c, &m.newProjectName, m.currentDensity(), p).Placeholder("例如 payments-api")
			})
			ui.Text(c, "关联类型").FontSize(12.5).Bold()
			ui.Row(c).Gap(8).Children(func() {
				m.projectKindChip(c, p, "git_repo", "本地 Git 代码库")
				m.projectKindChip(c, p, "asset_folder", "本地素材目录")
				m.projectKindChip(c, p, "hybrid", "混合目录")
			})
			formField(c, p, "本地路径", "项目绑定的本地目录。", func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					singleInput(c, &m.newProjectRoot, m.currentDensity(), p).Grow(1).Placeholder("/path/to/project")
					if ui.Button(c, "选择目录").Clicked() {
						m.pickProjectRoot()
					}
				})
			})
			if m.newProjectError != "" {
				banner(c, p, "bad", m.newProjectError, "")
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1)
				if ui.Button(c, "取消").Clicked() {
					m.newProjectOpen = false
					m.newProjectError = ""
				}
				m.brandButton(c, p, "创建项目", false, m.CreateProject)
			})
		})
	})
}

func (m *Model) projectKindChip(c *ui.Context, p paint, kind, label string) {
	btn := ui.ButtonBase(c)
	btn.Padding(4, 10).Radius(999)
	if m.newProjectKind == kind {
		btn.Background(p.primaryBg)
		btn.Children(func() { ui.Text(c, label).FontSize(12).TextColor(p.onPrimary) })
	} else {
		btn.Border(1, p.lineStrong)
		btn.Children(func() { ui.Text(c, label).FontSize(12) })
	}
	if btn.Clicked() {
		m.newProjectKind = kind
	}
}

func (m *Model) newWorkgroupDialog(c *ui.Context, p paint) {
	if !m.newWorkgroupOpen {
		return
	}
	ui.Box(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).Background(ui.RGBA(0, 0, 0, 0.18)).Children(func() {
		ui.Column(c).Width(520).Padding(20, 20).Gap(14).Radius(14).Background(p.elevated).
			Border(1, p.control).Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.18)).Absolute().Left(180).Top(100).Children(func() {
			ui.Text(c, "新建工作组").FontSize(16).Bold()
			formField(c, p, "工作组名称", "例如 登录与鉴权组。", func() {
				singleInput(c, &m.newWorkgroupName, m.currentDensity(), p).Placeholder("例如 登录与鉴权组")
			})
			ui.Text(c, "选择成员 Agent").FontSize(12.5).Bold()
			ui.Text(c, "只显示真实成员；右侧标注模型来源。").FontSize(11).TextColor(p.ink3)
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
						source := "未绑定模型"
						if a.ProviderID != "" && a.ModelID != "" {
							source = "来源：" + a.ProviderID + "/" + a.ModelID
						}
						m.memberPickRow(c, p, "provider:"+a.ID, a.Name(), source, a.AvatarID, a.ID, true)
					}
					if m.fixture {
						has = true
						m.memberPickRow(c, p, "fake", "[测试夹具] scripted fake", "测试夹具", "", "fake", true)
					}
					if !has {
						ui.Text(c, "还没有可选成员。先扫描本机 CLI 或新建自管成员。").FontSize(12).TextColor(p.ink2)
					}
				})
			})
			if m.newWorkgroupError != "" {
				banner(c, p, "bad", m.newWorkgroupError, "")
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1)
				if ui.Button(c, "取消").Clicked() {
					m.newWorkgroupOpen = false
					m.newWorkgroupError = ""
				}
				m.brandButton(c, p, "创建工作组", false, m.CreateWorkgroup)
			})
		})
	})
}

func (m *Model) memberPickRow(c *ui.Context, p paint, id, name, source, avatarID, seed string, enabled bool) {
	selected := m.newWorkgroupMembers[id]
	btn := ui.ButtonBase(c)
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
		box.AlignItems(ui.Center)
		if selected {
			box.Background(p.brand)
			box.Children(func() {
				ui.Text(c, "✓").FontSize(10).Bold().TextColor(p.onPrimary)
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

func (m *Model) commandItem(c *ui.Context, p paint, label, shortcut string, fn func()) {
	btn := ui.ButtonBase(c)
	btn.Height(32).Padding(0, 8).Radius(8).AlignItems(ui.Center)
	btn.Children(func() {
		ui.Text(c, label).Grow(1).SingleLine()
		ui.Text(c, shortcut).Font(fontMono).FontSize(11).TextColor(p.ink3).SingleLine()
	})
	if btn.Clicked() {
		fn()
		m.commandOpen = false
	}
}

func (m *Model) railFooter(c *ui.Context, p paint) {
	w, _ := c.Size()
	label := "设置 · Provider 与外观"
	if w > 0 && w < 1120 {
		label = "设置 · Provider"
	}
	m.footer(c, p, func() {
		btn := ui.ButtonBase(c)
		btn.Grow(1).Height(m.currentDensity().controlHeight()).Padding(0, 8).Radius(8).Gap(6).AlignItems(ui.Center)
		if m.page == pageProvider {
			btn.Background(p.active)
		}
		btn.Children(func() {
			ui.Icon(c, iconSettings).FontSize(14)
			ui.Text(c, label).SingleLine().Grow(1)
			ui.Text(c, "⌘,").Font(fontMono).FontSize(11).TextColor(p.ink3).SingleLine()
		})
		if btn.Clicked() {
			m.page = pageProvider
		}
	})
}

// roster lists workgroups and real member agents for the current project.
func (m *Model) roster(c *ui.Context, p paint) {
	projectName := m.currentProjectName()
	if m.demo != demoNone {
		projectName = "payments-api"
	}
	m.subHeader(c, p, false, func() {
		sectionLabel(c, p, "工作组 · "+projectName)
		ui.Box(c).Grow(1)
		btn := ui.ButtonBase(c)
		btn.Padding(2, 6).Radius(p.radius)
		btn.Children(func() { ui.Text(c, "+ 新建").FontSize(12).TextColor(p.brand) })
		if btn.Clicked() {
			m.OpenWorkgroupDialog()
		}
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(8, 0, 16, 0).Gap(p.spacing).Children(func() {
			// Group A: workgroups
			if len(m.workgroups) == 0 {
				ui.Column(c).Padding(10, columnPadX).Gap(6).Children(func() {
					ui.Text(c, "当前项目还没有工作组").FontSize(12).TextColor(p.ink2)
					newWG := ui.ButtonBase(c)
					newWG.Padding(4, 0).Radius(4)
					newWG.Children(func() { ui.Text(c, "+ 新建工作组").FontSize(12).TextColor(p.brand) })
					if newWG.Clicked() {
						m.OpenWorkgroupDialog()
					}
				})
			} else {
				for _, w := range m.workgroups {
					m.workgroupRow(c, p, w)
				}
			}

			ui.Box(c).Height(16)
			// Group B: member agents. The header is one 24dp line — the old
			// long title wrapped to two lines at 1280 and three at 1024 —
			// with the compact rescan and new actions on the same midline.
			ui.Row(c).Height(24).Padding(0, columnPadX).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "成员 Agent").FontSize(11).Bold().TextColor(p.ink3).SingleLine().Shrink(0)
				ui.Box(c).Grow(1)
				scan := ui.ButtonBase(c)
				scan.Padding(2, 5).Radius(p.radius)
				if m.scanning {
					scan.Disabled(true)
				}
				scan.Tooltip("重新扫描本机 CLI")
				scan.Children(func() {
					ui.Icon(c, iconScan).FontSize(12)
					if !m.scanning {
						ui.Text(c, "扫描").FontSize(11).TextColor(p.ink2).SingleLine()
					} else {
						ui.Text(c, "扫描中…").FontSize(11).TextColor(p.ink2).SingleLine()
					}
				})
				if scan.Clicked() {
					m.ScanAgents()
				}
				newBtn := ui.ButtonBase(c)
				newBtn.Padding(2, 6).Radius(p.radius)
				newBtn.Children(func() { ui.Text(c, "+ 新建").FontSize(12).TextColor(p.brand).SingleLine() })
				if newBtn.Clicked() {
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
			if len(m.agents) > 0 {
				ui.Row(c).Height(22).Padding(0, columnPadX).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "本机 CLI（运行方式 / 直接对话）").FontSize(10.5).TextColor(p.ink3).SingleLine()
				})
			}
			for _, a := range m.agents {
				m.memberRowCLI(c, p, a)
			}
			if len(m.agents) == 0 && !m.scanning && !m.fixture && len(m.own) == 0 {
				ui.Text(c, "还没扫描到本机 CLI。点「扫描」，或新建一个自管成员。").
					Padding(0, columnPadX).FontSize(12).TextColor(p.ink2)
			}
		})
	})
	m.railFooter(c, p)
}

func (m *Model) workgroupRow(c *ui.Context, p paint, w workspace.Workgroup) {
	active := m.currentWorkgroupID == w.ID
	row := ui.ButtonBase(c)
	row.MarginX(8).Padding(8, 10).Radius(8).AlignItems(ui.Start)
	if active {
		row.Background(p.active)
	}
	row.Children(func() {
		if active {
			ui.Box(c).Width(2.5).Radius(999).Background(p.brand).Absolute().Left(2).Top(6).Bottom(6)
		}
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, w.Name).Bold().SingleLine().Grow(1)
				countText(c, fmt.Sprintf("%d 任务", len(w.TaskIDs)), p.ink3)
			})
			ui.Text(c, m.workgroupMembersLabel(w)).FontSize(11).TextColor(p.ink2).SingleLine()
		})
	})
	if row.Clicked() {
		m.selectWorkgroup(w.ID)
	}
}

func (m *Model) fixtureAgentRow(c *ui.Context, p paint) {
	active := m.selectedID == "fake"
	row := ui.ButtonBase(c)
	row.MinHeight(48).MarginX(8).Padding(8, 10).Radius(8).Gap(10).AlignItems(ui.Center)
	if active {
		row.Background(p.active)
	}
	row.Children(func() {
		if active {
			ui.Box(c).Width(2.5).Radius(999).Background(p.brand).Absolute().Left(2).Top(6).Bottom(6)
		}
		m.avatar(c, p, "S", p.amber)
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "[测试夹具] scripted fake").FontSize(13).Bold().SingleLine()
			})
			ui.Text(c, "测试夹具 · 不是真实 Agent").FontSize(11.5).TextColor(p.ink2).SingleLine()
		})
		statusBadge(c, p, discover.Ready)
	})
	if row.Clicked() {
		m.SelectAgent("fake")
	}
}

func (m *Model) memberRowCLI(c *ui.Context, p paint, a discover.Agent) {
	active := m.selectedID == a.ID
	enabled := selectable(a.Status)
	row := ui.ButtonBase(c)
	row.MinHeight(48).MarginX(8).Padding(8, 10).Radius(8).Gap(10).AlignItems(ui.Center)
	if active {
		row.Background(p.active)
	}
	if !enabled {
		row.Disabled(true).DimDisabled(false)
	}
	row.Children(func() {
		if active {
			ui.Box(c).Width(2.5).Radius(999).Background(p.brand).Absolute().Left(2).Top(6).Bottom(6)
		}
		m.avatarBadge(c, p, "", a.ID, 28, avatarInitial(a.Name), p.ink2)
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Text(c, a.Name).FontSize(13).Bold().TextColor(rowInk(p, a.Status)).SingleLine()
			sub := "本机 CLI"
			if a.Version != "" {
				sub = "本机 CLI · " + a.Version
			}
			ui.Text(c, sub).FontSize(11.5).TextColor(rowSub(p, a.Status)).SingleLine()
		})
		statusBadge(c, p, a.Status)
	})
	if row.Clicked() {
		m.SelectAgent(a.ID)
	}
}

func (m *Model) memberRowOwn(c *ui.Context, p paint, a provider.ConfiguredAgent) {
	id := "provider:" + a.ID
	active := m.selectedID == id && !a.Disabled
	row := ui.ButtonBase(c)
	row.MinHeight(48).MarginX(8).Padding(8, 10).Radius(8).Gap(10).AlignItems(ui.Center)
	if active {
		row.Background(p.active)
	}
	if a.Disabled {
		row.Disabled(true).DimDisabled(false)
	}
	row.Children(func() {
		if active {
			ui.Box(c).Width(2.5).Radius(999).Background(p.brand).Absolute().Left(2).Top(6).Bottom(6)
		}
		m.avatarBadge(c, p, a.AvatarID, a.ID, 28, avatarInitial(a.Name()), p.brand)
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Text(c, a.Name()).FontSize(13).Bold().SingleLine()
			role := a.Role
			if role == "" {
				role = "未设角色"
			}
			source := "未绑定模型"
			if a.ProviderID != "" && a.ModelID != "" {
				source = "来源：" + a.ProviderID + "/" + a.ModelID
			}
			ui.Text(c, role+" · "+source).FontSize(11.5).TextColor(p.ink2).SingleLine()
		})
		if a.Disabled {
			ui.Text(c, "已停用").FontSize(11).TextColor(p.ink3).SingleLine()
		} else {
			m.ownStatus(c, p)
		}
	})
	if row.Clicked() && !a.Disabled {
		m.SelectAgent(id)
	}
}

func (m *Model) ownStatus(c *ui.Context, p paint) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		statusDot(c, p.greenDot)
		ui.Text(c, "已配置").FontSize(11).TextColor(p.ink2).SingleLine()
	})
}

func (m *Model) avatar(c *ui.Context, p paint, letter string, fg ui.Color) {
	ui.Column(c).Size(28, 28).Radius(7).Background(p.subtle).Border(1, p.avatarEdge).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Grow(1)
		ui.Text(c, letter).FontSize(12).Bold().TextColor(fg)
		ui.Box(c).Grow(1)
	})
}

// avatarBadge draws the member's avatar: the pinned Winkfold piece when the
// id is bundled, an auto-picked piece for an empty id, and the deterministic
// initial-letter box when the id is unknown or the art fails to parse.
func (m *Model) avatarBadge(c *ui.Context, p paint, avatarID, seed string, size float32, fallbackLetter string, fallbackFg ui.Color) {
	id := avatarID
	if id == "" {
		id = AutoAvatarID(seed)
	}
	if svg, ok := avatarSVG(id); ok {
		meta, _ := AvatarMeta(id)
		bg := p.subtle
		if meta.DefaultBg != "" {
			bg = ui.Hex(meta.DefaultBg)
		}
		ui.Column(c).Size(size, size).Radius(size/4).Background(bg).Border(1, p.avatarEdge).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1)
			ui.Image(c, svg).Size(size, size)
			ui.Box(c).Grow(1)
		})
		return
	}
	m.avatarAt(c, p, size, fallbackLetter, fallbackFg)
}

func (m *Model) avatarAt(c *ui.Context, p paint, size float32, letter string, fg ui.Color) {
	ui.Column(c).Size(size, size).Radius(size/4).Background(p.subtle).Border(1, p.avatarEdge).AlignItems(ui.Center).Children(func() {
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
	row := ui.ButtonBase(c)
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
	row := ui.ButtonBase(c)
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
				role = "未设角色"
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
				ui.Text(c, "自管").FontSize(11).TextColor(p.ink2).SingleLine()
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
	ui.Text(c, mode).FontSize(10).TextColor(fg).Background(bg).Padding(0, 4).Radius(4).SingleLine()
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
		ui.Text(c, statusLabel(s)).FontSize(11).TextColor(p.ink2).SingleLine()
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

// composer is the DM input. It stays usable in every state that can draft.
func (m *Model) composer(c *ui.Context, p paint) {
	st, _ := m.session.State()
	m.subHeader(c, p, true, func() {
		breadcrumb := m.currentProjectName()
		if w, ok := m.activeWorkgroup(); ok {
			breadcrumb += " / " + w.Name
		} else {
			breadcrumb += " / 成员：" + m.selectedTitle()
		}
		ui.Text(c, breadcrumb).Bold().SingleLine().Grow(1)
		if w, ok := m.activeWorkgroup(); ok {
			ui.Text(c, fmt.Sprintf("%d人", len(w.MemberAgentIDs))).FontSize(11).TextColor(p.ink3).SingleLine()
		}
	})
	m.taskStrip(c, p)
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(columnPadX, columnPadX).Gap(p.spacing * 1.5).Children(func() {
			m.composerNotices(c, p, st)
		})
	})
	canDraft := st == core.StateRepoOpen || st == core.StateTaskDraft || st == core.StateKept ||
		st == core.StateReverted || st == core.StateFailed || st == core.StateCancelled
	blocked := m.selectedBlocked() || m.session.ConflictGate()
	ui.Column(c).Height(148).Padding(8, 10).Radius(14).Background(p.elevated).
		Absolute().Left(12).Right(12).Bottom(0).
		Border(1, p.control).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.06)).Children(func() {
		m.dispatchRow(c, p)
		area := ui.TextArea(c, &m.draft).Grow(1)
		area.Placeholder("给当前 Agent 发一个小改动…")
		if !canDraft || blocked {
			area.Disabled(true)
		}
		submit := c.Shortcut(ui.Cmd, ui.KeyEnter) && canDraft && !blocked && strings.TrimSpace(m.draft) != ""
		ui.Row(c).Height(28).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "⌘↵").Font(fontMono).FontSize(11).TextColor(p.ink3)
			ui.Text(c, "发送").FontSize(11).TextColor(p.ink3)
			ui.Box(c).Grow(1)
			btn := ui.PrimaryButton(c, "").Size(28, 28).Radius(999).Label("发送任务").Padding(0)
			btn.AlignItems(ui.Center)
			btn.Children(func() {
				ui.Row(c).Gap(0).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconSend).FontSize(14).TextColor(p.onPrimary)
				})
			})
			if blocked || strings.TrimSpace(m.draft) == "" || !canDraft {
				btn.Disabled(true)
			}
			if btn.Clicked() || submit {
				m.SubmitDraft()
			}
		})
	})
}

func (m *Model) taskStrip(c *ui.Context, p paint) {
	tasks := m.projectTasks()
	if len(tasks) == 0 && m.demo == demoNone {
		return
	}
	ui.Row(c).Height(34).Padding(0, columnPadX).Gap(6).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).Border(1, p.line).Children(func() {
		if len(tasks) == 0 {
			ui.Text(c, "还没有任务").FontSize(11).TextColor(p.ink3)
			return
		}
		for _, t := range tasks {
			label := t.Description
			r := []rune(label)
			if len(r) > 10 {
				label = string(r[:10]) + "…"
			}
			who := "个人"
			if t.AssigneeKind == string(core.AssigneeWorkgroup) {
				who = "整组"
			}
			ui.Row(c).Padding(2, 8).Gap(4).Radius(999).Background(p.subtle).Border(1, p.line).AlignItems(ui.Center).Children(func() {
				ui.Text(c, who).FontSize(10).TextColor(p.ink3)
				ui.Text(c, label).FontSize(11).SingleLine()
				if t.Status != "" {
					ui.Text(c, taskStatusLabel(t.Status)).FontSize(10).TextColor(p.ink2).SingleLine()
				}
			})
		}
	})
}

func taskStatusLabel(s string) string {
	switch s {
	case "task-draft":
		return "草稿"
	case "planning":
		return "规划中"
	case "planned":
		return "已规划"
	case "running":
		return "执行中"
	case "reviewing":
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
}

var boardColumns = []boardColumn{
	{"待办", []string{"task-draft", "planning", "planned"}},
	{"进行中", []string{"running"}},
	{"待验收", []string{"reviewing"}},
	{"已交付", []string{"kept"}},
	{"已收尾", []string{"reverted", "cancelled", "failed"}},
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

func (m *Model) dispatchRow(c *ui.Context, p paint) {
	w, _ := c.Size()
	short := w > 0 && w < 340
	// One 24dp line: the label and the chips share the same horizontal
	// midline (Peter's composer audit, item 8).
	ui.Row(c).Height(24).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "派发：").FontSize(11).TextColor(p.ink3).SingleLine().Shrink(0)
		if wg, ok := m.activeWorkgroup(); ok {
			groupLabel := fmt.Sprintf("整组：%s (%d人)", wg.Name, len(wg.MemberAgentIDs))
			if !short {
				groupLabel = fmt.Sprintf("整个工作组：%s (%d人)", wg.Name, len(wg.MemberAgentIDs))
			}
			m.dispatchChip(c, p, groupLabel, m.dispatchWorkgroup, func() { m.dispatchWorkgroup = true })
			m.dispatchChip(c, p, "个人："+m.selectedTitle(), !m.dispatchWorkgroup, func() { m.dispatchWorkgroup = false })
		} else {
			m.dispatchChip(c, p, "成员："+m.selectedTitle(), true, func() {})
			if !short {
				ui.Text(c, "（无工作组时直接派给成员）").FontSize(11).TextColor(p.ink3).SingleLine()
			}
		}
	})
}

func (m *Model) dispatchChip(c *ui.Context, p paint, label string, active bool, fn func()) {
	btn := ui.ButtonBase(c)
	btn.Padding(2, 8).Radius(999)
	if active {
		btn.Background(p.primaryBg)
		btn.Children(func() { ui.Text(c, label).FontSize(11).TextColor(p.onPrimary).SingleLine() })
	} else {
		btn.Border(1, p.lineStrong)
		btn.Children(func() { ui.Text(c, label).FontSize(11).TextColor(p.ink2).SingleLine() })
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
				ui.Text(c, "已安装 · 登录未验证，可直接发送").FontSize(12).TextColor(p.ink3)
			})
		case discover.NotLoggedIn:
			banner(c, p, "warn", a.Name+" 未登录", "在终端执行："+a.LoginHint+"，然后点「重新扫描」。")
		case discover.Missing:
			banner(c, p, "warn", a.Name+" 未安装", "PATH 上没有这个命令。安装后重新扫描，或换一个已就绪的 Agent。")
		}
	}
	if m.authHint != "" {
		banner(c, p, "bad", "鉴权失败", "在终端执行："+m.authHint+"，然后重新扫描再发。")
	}
	if m.session.ConflictGate() {
		banner(c, p, "bad", "冲突未解决，不能发起新任务",
			"先在右侧处理冲突文件，再点「已解决，重新建立基准」。")
	}
	if m.conflictNote != "" && !m.session.ConflictGate() {
		banner(c, p, "bad", "这步做不了", m.conflictNote)
	}
	switch st {
	case core.StateKept:
		banner(c, p, "good", "已保留本轮改动", "改动留在本地工作区，没有自动 git commit。提交由你自己完成。")
	case core.StateReverted:
		// 面3 wording (Peter's final copy): the badge stays neutral/amber —
		// never the red conflict state — when the revert preserved the
		// user's concurrent edits.
		if files := m.session.RevertPreservedFiles(); len(files) > 0 {
			banner(c, p, "warn",
				"已撤销代理改动 · 已保留你的修改",
				fmt.Sprintf("工作区仍含你自行修改的文件（%d 个）：%s，与开工前基准不同。可继续在此基础上发起新任务（将重新建立基准），或自行在编辑器处理上述文件。",
					len(files), strings.Join(files, ", ")))
		} else {
			banner(c, p, "info", "已撤销本轮改动", "工作区回到任务开始前的快照，原描述还在输入框里。")
		}
	}
}

func (m *Model) selectedTitle() string {
	if strings.HasPrefix(m.selectedID, "provider:") {
		return strings.TrimPrefix(m.selectedID, "provider:")
	}
	if a, ok := m.selectedDiscovered(); ok {
		return a.Name
	}
	if m.fixture {
		return "scripted fake"
	}
	if m.selectedID == "" || m.selectedID == "fake" {
		if len(m.own) > 0 {
			return m.own[0].ID
		}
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
	a, ok := m.selectedDiscovered()
	if !ok {
		return false
	}
	return !selectable(a.Status)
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

func (m *Model) readyView(c *ui.Context, p paint, st core.State) {
	ui.Column(c).Grow(1).Center().Gap(p.spacing * 1.5).Children(func() {
		ui.Icon(c, iconPlan).FontSize(28).TextColor(p.ink3)
		ui.Text(c, "仓库已就绪").FontSize(16).Bold()
		ui.Text(c, "在左侧选一个 Agent，描述一个小改动，然后发送。").TextColor(p.ink2)
		ui.Text(c, "当前阶段："+string(st)).FontSize(12).TextColor(p.ink3)
	})
}

func (m *Model) planningView(c *ui.Context, p paint) {
	ui.Column(c).Grow(1).Padding(p.spacing * 3).Gap(p.spacing * 2).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconPlan).FontSize(16)
			ui.Text(c, "正在生成计划…").Bold()
		})
		ui.Text(c, "计划确认之前不会改文件。").TextColor(p.ink2)
		ui.Box(c).Grow(1)
		m.footer(c, p, func() {
			m.actionButton(c, p, "取消", iconStop, false, false, m.CancelTask)
		})
	})
}

func (m *Model) plannedView(c *ui.Context, p paint) {
	task := m.session.Task()
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconPlan).FontSize(16)
		ui.Text(c, "查看并确认计划").Bold().Grow(1)
		pill(c, "确认前不改文件", p.ink2, p.subtle, p.line)
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(p.spacing * 3).Gap(p.spacing * 2).Children(func() {
			if task != nil {
				ui.Text(c, task.Description).TextColor(p.ink2)
				m.stepList(c, p)
			}
		})
	})
	m.footer(c, p, func() {
		ui.Text(c, "基准 = 开工时的整棵工作树快照").FontSize(12).TextColor(p.ink2)
		ui.Box(c).Grow(1)
		m.actionButton(c, p, "返回修改描述", iconRetry, false, false, m.BackToDraft)
		m.actionButton(c, p, "确认并执行", iconPlay, true, false, m.ConfirmPlan)
		if c.Shortcut(ui.Cmd, ui.KeyEnter) {
			m.ConfirmPlan()
		}
	})
}

// stepList draws the plan steps with the latest status of each.
func (m *Model) stepList(c *ui.Context, p paint) {
	ui.Column(c).Gap(10).Padding(columnPadX, columnPadX).Radius(10).Background(p.subtle).Children(func() {
		for i, id := range m.stepOrder {
			mark := m.stepState[id]
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(p.spacing/2, p.spacing).Children(func() {
				glyph, col := stepGlyph(p, mark.Status, i)
				ui.Text(c, glyph).Font(fontMono).FontFeatures("tnum").TextColor(col)
				ui.Text(c, id).Grow(1)
				if mark.Status != "" && mark.Status != "pending" {
					ui.Text(c, mark.Status).Font(fontMono).FontSize(11).TextColor(p.ink3)
				}
			})
		}
	})
}

func stepGlyph(p paint, status string, i int) (string, ui.Color) {
	switch status {
	case "done":
		return "✓", p.green
	case "failed":
		return "✕", p.red
	case "started":
		return "●", p.amber
	default:
		return fmt.Sprintf("%d", i+1), p.ink3
	}
}

func (m *Model) runningView(c *ui.Context, p paint) {
	done := 0
	for _, id := range m.stepOrder {
		if m.stepState[id].Status == "done" {
			done++
		}
	}
	m.subHeader(c, p, false, func() {
		statusDot(c, p.amberDot)
		ui.Text(c, "正在执行").Bold()
		ui.Box(c).Grow(1)
		countText(c, fmt.Sprintf("%d / %d", done, len(m.stepOrder)), p.ink2)
	})
	ui.Column(c).Padding(p.spacing*2, p.spacing*3).Children(func() { m.stepList(c, p) })
	m.eventList(c, p)
	m.footer(c, p, func() {
		ui.Text(c, "取消会先安全停止，再恢复任务碰过的文件").FontSize(12).TextColor(p.ink2)
		ui.Box(c).Grow(1)
		m.actionButton(c, p, "取消任务", iconStop, false, false, m.CancelTask)
	})
}

func (m *Model) cancellingView(c *ui.Context, p paint) {
	ui.Column(c).Grow(1).Center().Gap(p.spacing * 1.5).Children(func() {
		ui.Icon(c, iconStop).FontSize(22).TextColor(p.amber)
		ui.Text(c, "正在安全停止…").Bold()
		ui.Text(c, "停下来之后才会恢复工作区。").TextColor(p.ink2)
	})
}

// eventList is the progress stream. It is a virtualized list: only the rows
// in view are built, so a long run does not rebuild thousands of elements.
func (m *Model) eventList(c *ui.Context, p paint) {
	rows := m.shownEvents()
	ui.Column(c).Height(480).Padding(0, p.spacing*3, p.spacing, p.spacing*3).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Cache().Children(func() {
			ui.Icon(c, iconDiff).FontSize(13).TextColor(p.ink3)
			ui.Text(c, "事件流").FontSize(12).TextColor(p.ink2)
			countText(c, fmt.Sprintf("%d", len(rows)), p.ink3)
		})
		m.eventState.FollowEnd = true
		m.eventState.Key = func(i int) any { return i }
		list := ui.List(c, &m.eventState, len(rows)).Grow(1).Padding(0, 0, 16, 0)
		list.TrackScroll(&m.eventScroll)
		list.Rows(func(row ui.ListRow) {
			ev := rows[row.Index]
			ui.Row(row.Context).Gap(8).Padding(2, 4).Children(func() {
				ui.Text(row.Context, ev.Timestamp.Format("15:04:05")).
					FontFeatures("tnum").FontSize(11).TextColor(p.ink3)
				ui.Text(row.Context, ev.Name).Font(fontMono).FontSize(12)
				ui.Text(row.Context, eventSummary(ev)).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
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

// shownEvents returns the rows the progress list draws. refresh fills it
// once a frame; the padding rows are display-only and never enter the log.
func (m *Model) shownEvents() []core.Event {
	if m.shown != nil {
		return m.shown
	}
	return m.shownEventsLocked()
}

func (m *Model) shownEventsLocked() []core.Event {
	if !m.demoLong {
		return m.events
	}
	out := make([]core.Event, 0, len(m.events)+4000)
	out = append(out, m.events...)
	base := time.Now()
	for i := 0; i < 4000; i++ {
		out = append(out, core.Event{
			Name: "task.step_updated", Timestamp: base.Add(time.Duration(i) * time.Millisecond),
			Data: map[string]any{"step_id": fmt.Sprintf("step-%d", i), "status": "done"},
		})
	}
	return out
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

func (m *Model) reviewView(c *ui.Context, p paint) {
	rev := m.session.Review()
	if rev != nil && len(rev.Files) == 0 {
		m.emptyReviewView(c, p, rev)
		return
	}
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconDiff).FontSize(16)
		ui.Text(c, "差异审查与测试").Bold().Grow(1)
		if rev != nil && rev.TestCommand != "" {
			m.runTestsButton(c, p, rev.TestCommand)
		}
	})
	if rev == nil {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "没有差异").TextColor(p.ink2)
		})
	} else {
		m.diffView(c, p, rev)
		m.testDrawer(c, p, rev)
		if !m.presentedReview {
			m.presentedReview = true
			perf.MarkEnd("diff.present")
		}
	}
	m.footer(c, p, func() {
		hint := "保留只写入工作区，不自动 git commit"
		if rev != nil && rev.TestStatus == core.TestFailed {
			hint = "测试失败仍可显式确认后保留"
		}
		ui.Text(c, hint).FontSize(12).TextColor(p.ink2).Grow(1)
		m.actionButton(c, p, "撤销改动", iconRevert, false, false, m.AskRevert)
		m.actionButton(c, p, "保留改动", iconKeep, true, false, func() {
			m.MarkClick("ui.click_response")
			perf.MarkStart("ui.diff_open")
			m.AskKeep()
			perf.MarkEnd("ui.diff_open")
		})
	})
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyR) {
		m.AskRevert()
	}
	if c.Shortcut(ui.Cmd, ui.KeyEnter) {
		m.AskKeep()
	}
}

// emptyReviewView is a finished run that changed no file. Keep and revert are
// absent, including their shortcuts, and the draft can be edited again.
func (m *Model) emptyReviewView(c *ui.Context, p paint, rev *core.Review) {
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconDiff).FontSize(16)
		ui.Text(c, "Agent 已完成，但工作区没有文件改动").Bold().Grow(1)
		if rev.TestCommand != "" {
			m.runTestsButton(c, p, rev.TestCommand)
		}
	})
	reason := strings.TrimSpace((&redact.Redactor{}).String(rev.OutputTail))
	if reason == "" {
		reason = "Agent 未提供原因"
	}
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(p.spacing * 3).Gap(p.spacing * 2).Children(func() {
			banner(c, p, "info", "Agent 已完成，但工作区没有文件改动", reason)
			ui.Text(c, "没有可保留的代码改动。返回修改描述后可以重新发送，草稿会原样留着。").TextColor(p.ink2)
		})
	})
	m.footer(c, p, func() {
		ui.Text(c, "没有文件变化，不能保留或撤销").FontSize(12).TextColor(p.ink2).Grow(1)
		m.actionButton(c, p, "返回修改描述", iconRetry, true, false, m.BackToDraft)
	})
}

// runTestsButton is the review header's test action: a labeled secondary
// button that always fits. The command it runs is shown in the drawer, not
// here, where a long one was clipped off the window's edge.
func (m *Model) runTestsButton(c *ui.Context, p paint, command string) {
	btn := ui.Button(c, "")
	btn.Shrink(0)
	btn.Children(func() { iconText(c, iconTest, "运行测试", 13) })
	btn.Tooltip(command)
	review := m.session.Review()
	if m.demo == demoNone && (command != "go test ." || review == nil || review.TestStatus == core.TestRunning) {
		btn.Disabled(true)
	}
	if btn.Clicked() && m.demo == demoNone {
		go func() {
			_ = m.session.RerunTests(m.poke)
			m.poke()
		}()
	}
}

// diffView shows the unified diff as text, additions and deletions tinted.
// The file strip is cached: it does not change while the diff scrolls.
func (m *Model) diffView(c *ui.Context, p paint, rev *core.Review) {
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
	}
	ui.Row(c).Padding(p.spacing, columnPadX).Cache().Children(func() {
		ui.Row(c).Padding(2).Gap(2).Radius(8).Background(p.track).Children(func() {
			for _, f := range rev.Files {
				button := ui.ButtonBase(c)
				button.Padding(4, 8).Gap(6).Radius(6).AlignItems(ui.Center)
				if f == selected {
					button.Background(p.thumb).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.10))
				}
				added, removed := diffCounts(rev.Diff, f)
				button.Children(func() {
					ui.Text(c, f).FontSize(12).SingleLine()
					if added > 0 || removed > 0 {
						ui.Text(c, fmt.Sprintf("+%d", added)).Font(fontMono).FontFeatures("tnum").FontSize(11).TextColor(p.green)
						ui.Text(c, fmt.Sprintf("-%d", removed)).Font(fontMono).FontFeatures("tnum").FontSize(11).TextColor(p.red)
					}
				})
				if button.Clicked() {
					m.diffFile = f
				}
			}
		})
		if len(rev.Files) == 0 {
			ui.Text(c, "没有文件变化").FontSize(12).TextColor(p.ink2)
		}
	})
	lines := strings.Split(rev.Diff, "\n")
	if selected != "" {
		start, end := -1, len(lines)
		for i, line := range lines {
			if strings.HasPrefix(line, "diff --git ") {
				if start >= 0 {
					end = i
					break
				}
				name := strings.TrimPrefix(line, "diff --git a/")
				if strings.HasPrefix(name, selected) {
					rest := strings.TrimPrefix(name, selected)
					if strings.HasPrefix(rest, " b/") && strings.TrimPrefix(rest, " b/") == selected {
						start = i
					}
				}
			}
		}
		if start >= 0 {
			lines = lines[start:end]
		}
	}
	var state ui.ListState
	ui.List(c, &state, len(lines)).Grow(1).Padding(0, 0, 16, 0).Rows(func(row ui.ListRow) {
		line := lines[row.Index]
		bg := ui.Color{}
		fg := p.ink
		marker := " "
		switch {
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			bg, fg, marker = p.addBg, p.green, "+"
		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			bg, fg, marker = p.delBg, p.red, "-"
		case strings.HasPrefix(line, "@@"):
			fg = p.focus
		}
		ui.Row(row.Context).Background(bg).AlignItems(ui.Center).Children(func() {
			ui.Row(row.Context).Width(diffLineNumWidth).AlignItems(ui.Center).BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() {
				ui.Text(row.Context, fmt.Sprintf("%4d", row.Index+1)).Grow(1).TextAlign(ui.End).Font(fontMono).
					FontFeatures("tnum").FontSize(12).TextColor(p.ink3)
			})
			ui.Text(row.Context, marker).Width(diffSignWidth).TextAlign(ui.Center).Font(fontMono).FontSize(12).TextColor(fg)
			ui.Text(row.Context, strings.TrimPrefix(line, marker)).Padding(0, 0, 0, diffCodePad).Font(fontMono).FontSize(12).
				TextColor(fg).SingleLine().Grow(1)
		})
	})
}

func gutter(p paint, line string) ui.Color {
	switch {
	case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
		return p.addGutter
	case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
		return p.delGutter
	default:
		return ui.Color{}
	}
}

func diffCounts(diff, file string) (added, removed int) {
	inside := false
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			inside = strings.Contains(line, " a/"+file+" ") && strings.HasSuffix(line, " b/"+file)
			continue
		}
		if !inside {
			continue
		}
		switch {
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			added++
		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			removed++
		}
	}
	return added, removed
}

func (m *Model) testDrawer(c *ui.Context, p paint, rev *core.Review) {
	var tone, title string
	switch rev.TestStatus {
	case core.TestPassed:
		tone, title = "good", fmt.Sprintf("测试通过（exit_code %d）", rev.ExitCode)
	case core.TestFailed:
		tone, title = "bad", fmt.Sprintf("测试失败（exit_code %d）· 仍在差异审查，不进入失败恢复", rev.ExitCode)
	case core.TestRunning:
		tone, title = "info", "测试运行中"
	default:
		return
	}
	ui.Column(c).Padding(columnPadX, columnPadX, 0, columnPadX).Gap(p.spacing/2).
		BorderWidth(1, 0, 0, 0).Border(1, p.line).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "测试").Bold()
			ui.Box(c).Grow(1)
			if rev.TestCommand != "" {
				ui.Text(c, rev.TestCommand).Font(fontMono).FontSize(12).TextColor(p.ink2).SingleLine()
			}
		})
		banner(c, p, tone, title, rev.OutputTail)
	})
}

func (m *Model) failedView(c *ui.Context, p paint) {
	f := m.session.Failure()
	conflict := f != nil && len(f.ConflictFiles) > 0
	title := "代理执行失败"
	if conflict {
		title = "代理执行失败 · 同文件冲突"
	}
	m.subHeader(c, p, false, func() {
		if conflict {
			colorIcon(c, conflictColorIcon, 18)
		} else {
			ui.Icon(c, iconConflict).FontSize(16).TextColor(p.red)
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
		})
	})
	m.recoveryFooter(c, p)
}

func (m *Model) cancelledView(c *ui.Context, p paint) {
	can := m.session.Cancellation()
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconStop).FontSize(16)
		ui.Text(c, "任务已取消").Bold()
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(p.spacing * 3).Gap(p.spacing * 2).Children(func() {
			if can == nil {
				return
			}
			if len(can.ConflictFiles) > 0 {
				banner(c, p, "warn", "检测到同文件冲突，已停止自动撤销并保留你的内容", "工作区仍有本轮残留，请先解决冲突。")
			} else if can.WorkspaceDirty {
				banner(c, p, "warn", "任务已取消，工作区仍有本轮残留", "")
			} else {
				banner(c, p, "good", "任务已取消，工作区无 Woody 残留改动", "")
			}
			m.conflictFiles(c, p, can.ConflictFiles)
		})
	})
	m.recoveryFooter(c, p)
}

// recoveryNote is the one red card on the failure page: why it stopped, and
// whether this round left anything behind. One card carries both, so the page
// does not stack a banner, a heading and a second banner.
func (m *Model) recoveryNote(c *ui.Context, p paint, why string, dirty, conflict bool) {
	note := "工作区相对任务基线没有本轮残留。"
	if dirty {
		note = "工作区仍有本轮 Woody 残留。"
	}
	if why != "" {
		note = why + note
	}
	title := "代理执行失败"
	if conflict {
		title = "已停止自动撤销，保留你的内容"
	}
	banner(c, p, "bad", title, note)
}

// conflictFiles lists the files a restore refused to touch, as a plain list
// rather than another red box. The gate stays shut until they are resolved.
func (m *Model) conflictFiles(c *ui.Context, p paint, files []string) {
	if len(files) == 0 {
		return
	}
	ui.Text(c, "冲突文件").FontSize(12).Bold().TextColor(p.ink2)
	ui.Column(c).Gap(4).Children(func() {
		for _, f := range files {
			ui.Row(c).Padding(8, 10).Radius(7).Background(p.subtle).AlignItems(ui.Center).Children(func() {
				ui.Text(c, f).Font(fontMono).SingleLine().Grow(1)
				ui.Text(c, "已保留用户内容").FontSize(12).TextColor(p.ink2).SingleLine()
			})
		}
	})
	ui.Text(c, "请手动解决后点「已解决」；在此之前不能重试。").FontSize(12).TextColor(p.ink2)
}

func (m *Model) technicalDetail(c *ui.Context, p paint, detail string) {
	if detail == "" {
		return
	}
	ui.Text(c, "技术详情").FontSize(12).Bold().TextColor(p.ink3)
	ui.Text(c, detail).Font(fontMono).FontSize(12)
}

func (m *Model) recoveryFooter(c *ui.Context, p paint) {
	gated := m.session.ConflictGate()
	m.footer(c, p, func() {
		if gated {
			msg := "解决冲突前已锁定重试闸门"
			w, _ := c.Size()
			if w == 0 || w < 1120 {
				msg = "冲突锁定重试"
			}
			ui.Text(c, msg).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				m.actionButton(c, p, "修改描述后重试", iconRetry, false, true, nil)
				m.actionButton(c, p, "已解决冲突，重新建立基准", iconReady, true, false, m.ResolveConflicts)
			})
			return
		}
		m.actionButton(c, p, "修改描述后重试", iconRetry, true, false, m.Retry)
	})
}

func (m *Model) footer(c *ui.Context, p paint, fn func()) {
	// Explicit 1px top line + content row avoids a 1dp cross-column rounding
	// step (audit P1-4d): every footer shares the same top edge.
	h := m.currentDensity().footerHeight()
	ui.Column(c).Height(h).Background(p.chrome).Children(func() {
		ui.Box(c).Height(1).Background(p.line)
		ui.Row(c).Height(h-1).Padding(0, columnPadX).Gap(p.spacing * 1.5).AlignItems(ui.Center).Children(fn)
	})
}

// actionButton is a labeled button with a mono icon. primary uses the ink
// fill; the brand accent stays off ordinary actions.
func (m *Model) actionButton(c *ui.Context, p paint, label string, icon *ui.SVG, primary, disabled bool, fn func()) {
	var btn ui.Element
	if primary {
		btn = ui.PrimaryButton(c, "")
	} else {
		btn = ui.Button(c, "")
	}
	btn.Height(m.currentDensity().controlHeight())
	// A left icon visually indents the label, so the left padding runs
	// 2dp lighter than the right (optical compensation, Peter's item 7).
	btn.Padding(0, 12, 0, 10)
	btn.Children(func() {
		if icon == nil || icon == iconPlay {
			ui.Text(c, label).SingleLine()
			return
		}
		iconText(c, icon, label, 13)
	})
	if disabled {
		btn.Disabled(true)
		btn.Tooltip("冲突解决之前不能重试")
	}
	if btn.Clicked() && fn != nil {
		fn()
	}
}

// brandButton is the high-intent cedar action. Ordinary confirms stay ink.
func (m *Model) brandButton(c *ui.Context, p paint, label string, disabled bool, fn func()) {
	btn := ui.ButtonBase(c)
	btn.Height(m.currentDensity().controlHeight()).Padding(0, 12).Radius(p.radius).
		Background(p.brand).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.14))
	btn.Children(func() { ui.Text(c, label).TextColor(p.onBrand).SingleLine() })
	if disabled {
		btn.Disabled(true)
	}
	if btn.Clicked() && fn != nil {
		fn()
	}
}

// confirmDialog is the second confirmation for keeping a failing test, the
// confirmation before a revert, and the confirmation before deleting a
// member. The default button is the safe one.
func (m *Model) confirmDialog(c *ui.Context) {
	if !m.confirmKeep && !m.confirmRevert && !m.confirmDelete {
		return
	}
	title := "仍有测试失败"
	body := "确认保留这些改动？它们只留在本地工作区，不会自动提交。"
	yes := "仍保留改动"
	no := "返回修复"
	switch {
	case m.confirmRevert:
		title = "撤销本轮改动"
		body = "只撤销本轮任务写入的内容，开工前已有的未提交改动不受影响。若遇到同文件冲突，会停下并列出冲突文件。"
		yes = "确认撤销"
	case m.confirmDelete:
		title = "删除成员"
		body = "从本地配置删除「" + m.editName + "」。不会动磁盘上的任何文件；工作组里对它的引用会显示为已删除成员。"
		yes = "删除成员"
		no = "取消"
	}
	open := true
	n := ui.AlertDialog(c, &open, title, body, no, yes)
	if !open {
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
