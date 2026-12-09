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
		switch {
		case m.demo != demoNone:
			m.demoBody(c, p)
		case m.page == pageProvider:
			m.providerPage(c, p)
		default:
			m.dmPage(c, p)
		}
	})
	if m.demo == demoNone {
		m.confirmDialog(c)
		m.shortcuts(c)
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
	st, _ := m.session.State()
	if c.Shortcut(0, ui.KeyEscape) && !m.confirmKeep && !m.confirmRevert {
		switch st {
		case core.StatePlanning, core.StateRunning:
			m.CancelTask()
		case core.StatePlanned:
			m.BackToDraft()
		}
	}
}

// header is the context bar: mark, repo, branch, dirty count, pages.
func (m *Model) header(c *ui.Context, p paint) {
	d := m.currentDensity()
	_, info := m.session.Repo()
	st, cancelling := m.session.State()
	ui.Row(c).Height(d.headerHeight()).Padding(0, p.spacing*3).Gap(8).AlignItems(ui.Center).
		Background(p.chrome).BorderWidth(0, 0, 1, 0).Border(1, p.line).Children(func() {
		busy := st == core.StatePlanning || st == core.StateRunning || cancelling
		repo := ui.ButtonBase(c)
		repo.Width(360).Height(d.headerControlHeight()).Padding(0, 8).Gap(6).Justify(ui.Start).AlignItems(ui.Center).Radius(7)
		if busy {
			repo.Disabled(true)
		}
		repo.Children(func() {
			colorIcon(c, markColor, 20)
			ui.Text(c, "Woody").Bold().SingleLine()
			name, branch, dirty := info.RepoName, info.Branch, info.DirtyFilesCount
			if m.demo != demoNone {
				name, branch, dirty = "payments-api", "main", 2
			}
			if name == "" {
				name = "选择仓库"
			}
			ui.Text(c, name).SingleLine()
			if branch != "" {
				ui.Text(c, branch).Font("monospace").FontSize(11).TextColor(p.ink2).SingleLine()
			}
			if dirty > 0 {
				if m.protectedDirty != dirty || m.protectedLabel == "" {
					m.protectedDirty = dirty
					m.protectedLabel = fmt.Sprintf("%d 个改动受保护", dirty)
				}
				ui.Text(c, m.protectedLabel).FontSize(11).TextColor(p.ink2).SingleLine()
			} else if m.repoPath != "" {
				ui.Text(c, "工作区干净").FontSize(11).TextColor(p.ink2).SingleLine()
			}
		})
		if repo.Clicked() {
			m.pickRepo()
		}
		if !m.interactiveDone {
			m.interactiveDone = true
			perf.MarkEnd("window.interactive")
		}
		ui.Box(c).Grow(1)
		ui.Row(c).Height(d.headerControlHeight()).Padding(2).Gap(2).Radius(7).Background(p.subtle).AlignItems(ui.Center).Children(func() {
			m.headerButton(c, p, "DM", iconDM, m.page == pageDM, false, func() { m.page = pageDM })
			m.headerButton(c, p, "Provider", iconSettings, m.page == pageProvider, false, func() { m.page = pageProvider })
		})
		ui.Box(c).Grow(1)
		ui.Row(c).Width(360).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1)
			m.densityButton(c, p)
		})
	})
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
	btn.Border(1, p.line)
	btn.Tooltip("切换密度：紧凑、标准、宽舒")
	btn.Children(func() {
		ui.Text(c, "密度：").FontSize(12).TextColor(p.ink2)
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
		btn.Background(p.canvas)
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
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(244).Background(p.chrome).
			BorderWidth(0, 1, 0, 0).Border(1, p.line).Children(func() { m.roster(c, p) })
		ui.Column(c).Width(360).Background(p.canvas).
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

// roster lists discovered CLIs and Woody's own provider agents.
func (m *Model) roster(c *ui.Context, p paint) {
	ui.Row(c).Height(m.currentDensity().subHeaderHeight()).Padding(0, 12).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).Border(1, p.line).Children(func() {
		sectionLabel(c, p, "本机代理")
		ui.Box(c).Grow(1)
		label := "重新扫描"
		if m.scanning {
			label = "扫描中…"
		}
		btn := ui.ButtonBase(c)
		btn.Padding(2, 6).Radius(p.radius).Gap(4)
		if m.scanning {
			btn.Disabled(true)
		}
		btn.Children(func() {
			ui.Icon(c, iconScan).FontSize(13)
			ui.Text(c, label).FontSize(12)
		})
		if btn.Clicked() {
			m.ScanAgents()
		}
	})
	if len(m.agents) == 0 && !m.scanning {
		ui.Text(c, "还没扫描过。点「重新扫描」查看本机的 claude、codex、agy、pi。").
			FontSize(12).TextColor(p.ink2)
	}
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(8, 8, 16, 8).Gap(p.spacing).Children(func() {
			m.agentRow(c, p, "fake", "scripted fake", "脚本假代理", discover.Ready, true)
			for _, a := range m.agents {
				m.agentRow(c, p, a.ID, a.Name, a.Version, a.Status, selectable(a.Status))
			}
			ui.Box(c).Height(p.spacing)
			sectionLabel(c, p, "自管代理")
			for _, a := range m.own {
				m.ownRow(c, p, a)
			}
			if len(m.own) == 0 {
				ui.Text(c, "还没有。在 Provider 页新建一个。").FontSize(12).TextColor(p.ink2)
			}
		})
	})
}

func (m *Model) agentRow(c *ui.Context, p paint, id, name, sub string, status discover.Status, enabled bool) {
	active := m.selectedID == id || (m.selectedID == "" && id == "fake")
	row := ui.ButtonBase(c)
	row.Padding(p.spacing*1.5, p.spacing*2).Radius(7).AlignItems(ui.Stretch)
	if active {
		row.Background(p.active)
	}
	if !enabled {
		// Disabled keeps the row from taking a task, but the default dimming
		// halves the whole row. Not logged in and not installed must stay
		// readable, so the row keeps its opacity and says the state with
		// text color and a badge instead.
		row.Disabled(true).DimDisabled(false)
	}
	row.Children(func() {
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, name).Bold().TextColor(rowInk(p, status)).SingleLine().Grow(1)
				statusBadge(c, p, status)
			})
			if sub != "" {
				ui.Text(c, sub).FontSize(11).TextColor(rowSub(p, status)).FontFeatures("tnum").SingleLine()
			}
		})
	})
	if row.Clicked() {
		m.SelectAgent(id)
	}
}

func (m *Model) ownRow(c *ui.Context, p paint, a provider.ConfiguredAgent) {
	id := "provider:" + a.ID
	row := ui.ButtonBase(c)
	row.Padding(p.spacing*1.5, p.spacing*2).Radius(7).Gap(8)
	if m.selectedID == id {
		row.Background(p.active)
	}
	row.Children(func() {
		colorIcon(c, agentWoodyColor, 18)
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.ID).Bold().SingleLine()
				pill(c, "自有提示词", p.brand, p.brand.Alpha(0.12), p.brand.Alpha(0.4))
			})
			ui.Text(c, a.ProviderID+" · "+a.ModelID).FontSize(11).TextColor(p.ink2).SingleLine()
		})
	})
	if row.Clicked() {
		m.SelectAgent(id)
	}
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
	tone := statusTone(p, s)
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(tone)
		ui.Text(c, statusLabel(s)).FontSize(11).TextColor(p.ink2).SingleLine()
	})
}

func statusLabel(s discover.Status) string {
	switch s {
	case discover.Ready:
		return "已就绪"
	case discover.InstalledUnverified:
		return "已安装 · 登录未验证"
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
	ui.Row(c).Height(m.currentDensity().subHeaderHeight()).Padding(0, p.spacing*3).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).Border(1, p.line).Cache().Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if strings.HasPrefix(m.selectedID, "provider:") {
				colorIcon(c, agentWoodyColor, 16)
			}
			ui.Text(c, m.selectedTitle()).Bold()
		})
		ui.Text(c, m.selectedSubtitle()).FontSize(11).TextColor(p.ink2).SingleLine().Grow(1)
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(p.spacing*2, p.spacing*3).Gap(p.spacing * 1.5).Children(func() {
			m.composerNotices(c, p, st)
		})
	})
	canDraft := st == core.StateRepoOpen || st == core.StateTaskDraft || st == core.StateKept ||
		st == core.StateReverted || st == core.StateFailed || st == core.StateCancelled
	blocked := m.selectedBlocked() || m.session.ConflictGate()
	// The input sits in its own bordered box, so the message list and the
	// place you type read as two regions rather than one split by a hairline.
	ui.Column(c).Padding(p.spacing*2, p.spacing*3, 12-p.spacing*1.5, p.spacing*3).Children(func() {
		ui.Column(c).Padding(p.spacing*1.5).Gap(p.spacing*1.5).Radius(p.radius).
			Background(p.canvas).Border(1, p.line).Children(func() {
			area := ui.TextArea(c, &m.draft).MinHeight(72)
			area.Placeholder("给当前 Agent 发一个小改动…")
			if !canDraft || blocked {
				area.Disabled(true)
			}
			submit := c.Shortcut(ui.Cmd, ui.KeyEnter) && canDraft && !blocked && strings.TrimSpace(m.draft) != ""
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "⌘↵ 发送").FontSize(11).TextColor(p.ink3)
				ui.Box(c).Grow(1)
				btn := ui.PrimaryButton(c, "发送任务").Height(m.currentDensity().controlHeight())
				if blocked || strings.TrimSpace(m.draft) == "" || !canDraft {
					btn.Disabled(true)
				}
				if btn.Clicked() || submit {
					m.SubmitDraft()
				}
			})
		})
	})
}

func (m *Model) composerNotices(c *ui.Context, p paint, st core.State) {
	if a, ok := m.selectedDiscovered(); ok {
		switch a.Status {
		case discover.InstalledUnverified:
			ui.Text(c, "已安装 · 登录未验证，可直接发送").FontSize(12).TextColor(p.ink3)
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
		banner(c, p, "info", "已撤销本轮改动", "工作区回到任务开始前的快照，原描述还在输入框里。")
	}
}

func (m *Model) selectedTitle() string {
	if strings.HasPrefix(m.selectedID, "provider:") {
		return strings.TrimPrefix(m.selectedID, "provider:")
	}
	if a, ok := m.selectedDiscovered(); ok {
		return a.Name
	}
	return "scripted fake"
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
	ui.Row(c).Height(m.currentDensity().subHeaderHeight()).Padding(0, p.spacing*3).Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).Border(1, p.line).Children(func() {
		ui.Icon(c, iconPlan).FontSize(15)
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
	ui.Column(c).Gap(2).Padding(p.spacing * 1.5).Radius(p.radius).Background(p.subtle).Children(func() {
		for i, id := range m.stepOrder {
			mark := m.stepState[id]
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(p.spacing/2, p.spacing).Children(func() {
				glyph, col := stepGlyph(p, mark.Status, i)
				ui.Text(c, glyph).Font("monospace").FontFeatures("tnum").TextColor(col)
				ui.Text(c, id).Grow(1)
				if mark.Status != "" && mark.Status != "pending" {
					ui.Text(c, mark.Status).Font("monospace").FontSize(11).TextColor(p.ink3)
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
	ui.Row(c).Height(m.currentDensity().subHeaderHeight()).Padding(0, p.spacing*3).Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).Border(1, p.line).Children(func() {
		ui.Icon(c, iconPlay).FontSize(14).TextColor(p.amber)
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
				ui.Text(row.Context, ev.Timestamp.Format("15:04:05")).Font("monospace").
					FontFeatures("tnum").FontSize(11).TextColor(p.ink3)
				ui.Text(row.Context, ev.Name).Font("monospace").FontSize(12)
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
	ui.Row(c).Height(m.currentDensity().subHeaderHeight()).Padding(0, p.spacing*3).Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).Border(1, p.line).Children(func() {
		ui.Icon(c, iconDiff).FontSize(15)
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
	ui.Row(c).Padding(p.spacing, p.spacing*3).Cache().Children(func() {
		ui.Row(c).Padding(2).Gap(2).Radius(7).Background(p.subtle).Children(func() {
			for _, f := range rev.Files {
				button := ui.ButtonBase(c)
				button.Padding(4, 8).Radius(6)
				if f == selected {
					button.Background(p.canvas)
				}
				button.Children(func() { ui.Text(c, f).FontSize(12).SingleLine() })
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
		switch {
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			bg, fg = p.addBg, p.green
		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			bg, fg = p.delBg, p.red
		case strings.HasPrefix(line, "@@"):
			fg = p.focus
		}
		ui.Row(row.Context).Background(bg).Children(func() {
			ui.Text(row.Context, fmt.Sprintf("%4d", row.Index+1)).Font("monospace").
				FontFeatures("tnum").FontSize(12).TextColor(p.ink3).
				Padding(0, 8).Background(gutter(p, line))
			ui.Text(row.Context, line).Font("monospace").FontSize(12).TextColor(fg).
				Padding(0, 8).SingleLine().Grow(1)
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
	ui.Column(c).Padding(p.spacing, p.spacing*3).Gap(p.spacing / 2).Children(func() {
		if rev.TestCommand != "" {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconTest).FontSize(13).TextColor(p.ink2)
				ui.Text(c, rev.TestCommand).Font("monospace").FontSize(12).TextColor(p.ink2).Grow(1)
			})
		}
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
	ui.Row(c).Height(m.currentDensity().subHeaderHeight()).Padding(0, p.spacing*3).Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).Border(1, p.line).Children(func() {
		if conflict {
			colorIcon(c, conflictColorIcon, 18)
		} else {
			ui.Icon(c, iconConflict).FontSize(15).TextColor(p.red)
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
	ui.Row(c).Height(m.currentDensity().subHeaderHeight()).Padding(0, p.spacing*3).Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).Border(1, p.line).Children(func() {
		ui.Icon(c, iconStop).FontSize(15)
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
	ui.Column(c).Gap(2).Padding(p.spacing*1.5).Radius(p.radius).
		Border(1, p.line).Children(func() {
		for _, f := range files {
			ui.Text(c, f).Font("monospace").SingleLine()
		}
	})
	ui.Text(c, "请手动解决后点「已解决」；在此之前不能重试。").FontSize(12).TextColor(p.ink2)
}

func (m *Model) technicalDetail(c *ui.Context, p paint, detail string) {
	if detail == "" {
		return
	}
	ui.Text(c, "技术详情").FontSize(12).Bold().TextColor(p.ink3)
	ui.Text(c, detail).Font("monospace").FontSize(12)
}

func (m *Model) recoveryFooter(c *ui.Context, p paint) {
	gated := m.session.ConflictGate()
	m.footer(c, p, func() {
		if gated {
			m.actionButton(c, p, "已解决冲突，重新建立基准", iconReady, true, false, m.ResolveConflicts)
			m.actionButton(c, p, "修改描述后重试", iconRetry, false, true, nil)
			return
		}
		m.actionButton(c, p, "修改描述后重试", iconRetry, true, false, m.Retry)
	})
}

func (m *Model) footer(c *ui.Context, p paint, fn func()) {
	ui.Row(c).Height(m.currentDensity().footerHeight()).Padding(0, p.spacing*3, 12, p.spacing*3).Gap(p.spacing*1.5).AlignItems(ui.End).
		BorderWidth(1, 0, 0, 0).Border(1, p.line).Background(p.chrome).Children(fn)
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

// confirmDialog is the second confirmation for keeping a failing test, and
// the confirmation before a revert. The default button is the safe one.
func (m *Model) confirmDialog(c *ui.Context) {
	if !m.confirmKeep && !m.confirmRevert {
		return
	}
	title := "仍有测试失败"
	body := "确认保留这些改动？它们只留在本地工作区，不会自动提交。"
	yes := "仍保留改动"
	if m.confirmRevert {
		title = "撤销本轮改动"
		body = "只撤销本轮任务写入的内容，开工前已有的未提交改动不受影响。若遇到同文件冲突，会停下并列出冲突文件。"
		yes = "确认撤销"
	}
	open := true
	n := ui.AlertDialog(c, &open, title, body, "返回修复", yes)
	if !open {
		m.DismissConfirm()
		return
	}
	switch n {
	case 1:
		if m.confirmRevert {
			m.Revert()
		} else {
			m.Keep()
		}
	case 0:
		m.DismissConfirm()
	}
}
