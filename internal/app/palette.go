package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workspace"
)

type commandSearch struct {
	query   string
	index   int
	scroll  ui.ScrollState
	started bool
}

// Use the same IME-safe keyboard behavior for local work and commands.
func (s *commandSearch) navigate(field ui.Element) (move, submit bool) {
	if !s.started {
		field.Focus()
		s.started = true
	}
	if field.Changed() {
		s.index = 0
		move = true
	}
	if field.Shortcut(0, ui.KeyDown) {
		s.index++
		move = true
	}
	if field.Shortcut(0, ui.KeyUp) {
		s.index = max(0, s.index) - 1
		move = true
	}
	// A single-line editor consumes Enter before overlay shortcuts.
	// Wait for submission so accepting IME text cannot navigate.
	plain := ui.Local(field, "plain-enter", func() bool { return false })
	field.ObserveInput(func(e ui.InputEvent) {
		if e.Kind == ui.InputKeyDown && e.Key == ui.KeyEnter {
			*plain = e.Mods == 0 && !e.Repeat
		}
	})
	submit = field.Submitted() && *plain
	*plain = false
	return move, submit
}

type paletteItem struct {
	icon                *ui.SVG
	title, detail, hint string
	open                func()
}

func (m *Model) matchTask(c *ui.Context, q assets.Query, t workspace.TaskRecord) bool {
	return len(q) == 0 || q.Matches(t.Description, m.ownerLabel(c, t), t.Status, locale.T(c, taskStatusLabel(t.Status)), assets.TaskRefs(t.Issue, t.Pull), t.Branch)
}

// Only index the active project's work. Never search prompts, credentials,
// message bodies or other projects' task history.
func (m *Model) destinations(c *ui.Context, query string) []paletteItem {
	q := assets.SearchTerms(query)
	var rows []paletteItem
	add := func(icon *ui.SVG, key, hint string, open func()) {
		title := locale.T(c, key)
		if q.Matches(title, locale.Text("en", key), locale.Shortcut(hint)) {
			rows = append(rows, paletteItem{icon, title, "", locale.Shortcut(hint), open})
		}
	}
	add(iconDM, "对话", "Ctrl 1", func() { m.page = pageDM })
	add(iconBoard, "协作板", "Ctrl 2", func() { m.page = pageBoard })
	add(iconCanvas, "交付物", "Ctrl 3", func() { m.page = pageDelivery })
	add(iconPrompt, "跨项目会话", "Ctrl 4", func() { m.page = pageResearch })
	add(iconRepo, "项目概览", "Ctrl 5", func() { m.page = pageOverview })
	if m.repoPath != "" {
		add(iconBranch, "GitHub · PR", "", m.openPulls)
	}
	add(iconSettings, "设置", "Ctrl ,", func() { m.openPreferences(settingsHome) })
	add(iconGroup, "成员与设置", "", func() { m.page = pageProvider })
	add(iconAgentLocal, "本机 CLI", "", func() { m.openPreferences(settingsCLI) })
	add(iconKey, "模型 API", "", func() { m.openPreferences(settingsAPI) })
	add(iconRetry, "检查更新", "", func() { m.openPreferences(settingsVersion) })
	add(iconDevices, "设备连接", "", func() { m.sharing.open = true })
	if d := &m.sharing; d.host != nil && m.canSendPosition() && m.hasRecipients() {
		add(iconDevices, "跨设备接续", "", func() { d.open, d.pickingPosition, d.history, d.settings = true, true, false, false })
	}
	if d := &m.sharing; d.host != nil && m.canChooseDevice(d.host.Devices()) {
		add(iconDevices, "交给设备继续", "", func() { d.open, d.choosing, d.settings, d.history = true, true, false, false })
	}
	add(iconInbox, "工作中心", "Ctrl Shift I", m.openWorkCenter)
	add(iconPanels, "布局", "", func() { m.layout.open = true })
	add(iconPalette, "自然主题", "", func() { m.themeOpen = true })
	mode, key := "dark", "切换到深色"
	if c.Theme().Dark {
		mode, key = "light", "切换到浅色"
	}
	add(iconPalette, key, "", func() { m.setAppearance(appearance{Scene: m.appearance.landscape().ID, Mode: mode}) })
	if len(q) == 0 {
		return rows
	}
	for _, proj := range m.projects {
		if !q.Matches(proj.Name, locale.T(c, "项目")) {
			continue
		}
		current := proj.ID == m.currentProjectID
		info := locale.T(c, "项目")
		if current {
			info = locale.T(c, "当前项目")
		}
		row := paletteItem{icon: iconRepo, title: proj.Name, detail: info + " · " + proj.RootPath}
		if current || m.canSwitchRepo() {
			row.open = func() {
				if !current {
					if !m.canSwitchRepo() {
						return
					}
					m.SelectProject(proj.ID)
				}
				m.page = pageOverview
			}
		} else {
			row.hint = locale.T(c, "先处理当前任务")
		}
		rows = append(rows, row)
	}
	for _, task := range boardRows(m.projectTasks()) {
		if boardColumnOf(task.Status) < 0 || !m.matchTask(c, q, task) {
			continue
		}
		info := m.ownerLabel(c, task) + " · " + locale.T(c, taskStatusLabel(task.Status))
		if refs := assets.TaskRefs(task.Issue, task.Pull); refs != "" {
			info += " · " + refs
		}
		rows = append(rows, paletteItem{icon: iconPlan, title: strings.Join(strings.Fields(task.Description), " "), detail: info, open: func() {
			m.showRecord(task.ID)
			m.panels().Output.Hidden = false
		}})
	}
	return rows
}

func (m *Model) commandPalette(c *ui.Context, p paint) {
	if !m.commandOpen {
		m.finder = commandSearch{}
		return
	}
	s := &m.finder
	w, h := c.Size()
	ui.DialogBase(c, &m.commandOpen, func(bg, panel ui.Element) {
		if !m.commandOpen || (bg.OverlayShortcut(ui.Cmd, ui.KeyK) && !c.ShortcutRepeated()) {
			m.commandOpen = false
			return
		}
		bg.Background(p.ink.Alpha(.15)).Justify(ui.Start).PaddingTop(min(92, h*.12))
		name := locale.T(c, "搜索命令、项目或当前项目的任务")
		assets.Enter(c, panel).Width(min(556, w-32)).MaxHeight(h*.8).Radius(13).Background(p.elevated).Border(1, p.line).Shadow(0, 10, 30, 0, p.ink.Alpha(.15)).Clip()
		var move, submit bool
		ui.Row(c).Height(54).Gap(10).Padding(0, 14).AlignItems(ui.Center).Children(func() {
			assets.Heading(c, iconSearch).TextColor(p.ink2)
			field := ui.TextInputBase(c, &s.query).Label(name).Placeholder(name).Grow(1).Basis(0).Height(42).FontSize(assets.LabelSize(c, 15))
			move, submit = s.navigate(field)
			if glyph(c, p, iconClose, locale.T(c, "关闭"), locale.T(c, "Esc 关闭"), false, false, true) {
				m.commandOpen = false
			}
		})
		ui.Box(c).Height(1).Background(p.line)
		rows := m.destinations(c, s.query)
		var action func()
		if len(rows) == 0 {
			ui.Text(c, locale.T(c, "没有匹配项")).Padding(32, 14).TextAlign(ui.Center).TextColor(p.ink2)
		} else {
			s.index = (s.index + len(rows)) % len(rows)
			ui.Scroll(c).TrackScroll(&s.scroll).MaxHeight(max(50, min(400, h*.8-94))).Children(func() {
				ui.Column(c).Gap(2).Padding(6).Children(func() {
					for i, r := range rows {
						b := assets.Control(c).Label(r.title).Disabled(r.open == nil).AlignItems(ui.Center).MinHeight(38).Gap(11).Padding(7, 10).Radius(7)
						col := p.ink2
						if s.index == i {
							b.Background(p.active)
							col = p.brand
							if move {
								b.ScrollIntoView()
							}
						} else if b.Hovered() {
							b.Background(p.hover)
						}
						b.Children(func() {
							assets.PressIcon(c, b, r.icon).TextColor(col)
							ui.Column(c).Basis(0).Grow(1).Gap(2).Children(func() {
								ui.Text(c, r.title).FontSize(assets.LabelSize(c, 14)).SingleLine().Tooltip(r.title)
								if r.detail != "" {
									ui.Text(c, r.detail).FontSize(12).TextColor(p.ink2).SingleLine().Tooltip(r.detail)
								}
							})
							if r.hint != "" {
								ui.Text(c, r.hint).TextColor(p.ink2).FontSize(12).SingleLine().MaxWidth(w * .25)
							} else if i == s.index {
								assets.Inline(c, iconForward).TextColor(col)
							}
						})
						if b.Clicked() || submit && i == s.index {
							action = r.open
						}
					}
				})
			})
		}
		ui.Row(c).Height(34).Padding(0, 16).AlignItems(ui.Center).Background(p.chrome).Children(func() {
			label := locale.T(c, "命令")
			if strings.TrimSpace(s.query) != "" {
				label = locale.T(c, "搜索结果")
			}
			ui.Text(c, fmt.Sprintf("%s  ·  %d", label, len(rows))).TextColor(p.ink2).FontSize(12).Grow(1)
			ui.Text(c, "↑ ↓     Enter     "+locale.T(c, "Esc 关闭")).FontSize(12).TextColor(p.ink2)
		})
		if action != nil && m.commandOpen {
			m.commandOpen = false
			action()
		}
	})
	if !m.commandOpen {
		m.finder = commandSearch{}
		c.After(0)
	}
}
