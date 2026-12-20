package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/locale"
	"woody/internal/workspace"
)

var iconInbox = assets.Icon("inbox")

type workCenter struct {
	open    bool
	tab     int
	history []workspace.TaskRecord
}

const (
	workPending = iota + 1
	workRunning
	workRecent
)

type workEntry struct {
	key, title, detail, status string
	group                      int
	icon                       *ui.SVG
	visit                      func()
}

func (m *Model) openWorkCenter() {
	m.commandOpen, m.projectMenuOpen = false, false
	m.center = workCenter{open: true, history: m.taskRecords}
	if m.ws != nil {
		m.center.history = m.ws.RecentTasks(24)
	}
}
func (m *Model) centerDevices() {
	d := &m.sharing
	d.open, d.settings, d.history = true, false, false
	d.choosing, d.pickingPosition, d.showQR, d.focusNote = false, false, false, nil
}

func (m *Model) restoreRecord(target projectSwitch) {
	if target.record != "" && target.project == m.currentProjectID {
		for _, rec := range m.taskRecords {
			if rec.ID == target.record {
				m.showRecord(rec.ID)
				break
			}
		}
	}
}

func (m *Model) openRecord(pr workspace.Project, id string) {
	if pr.ID == m.currentProjectID {
		m.showRecord(id)
		return
	}
	target := projectSwitch{project: pr.ID, record: id}
	if pr.Kind == workspace.KindGitRepo {
		target.path = pr.RootPath
	}
	m.requestSwitch(target)
}

// Build only while visible. Live state takes precedence over the persisted
// task status. Navigation never submits a decision or restarts a worker.
func (m *Model) workEntries(tag string) []workEntry {
	tr := func(s string) string { return locale.Text(tag, s) }
	var rows []workEntry
	project := m.currentProjectName()
	live := m.session.Live()
	current := ""
	if t := live.Task; t != nil {
		state := string(live.State)
		if live.State == core.StateReviewing {
			state = m.reviewStatus()
		}
		status := taskStatusLabel(state)
		group := workPending
		switch state {
		case "running", "planning":
			group = workRunning
		case "planned":
			status = "待确认"
		case "reviewing":
			status = "待验收"
		case "task-draft", "review-findings", "review-pending", "failed":
		default:
			group = workRecent
		}
		if live.Conflict {
			group, status = workPending, "请重新核对任务"
		}
		if m.activeTool() != nil {
			group, status = workPending, "工具审批"
		}
		if group != workRecent {
			current = t.ID
			rows = append(rows, workEntry{"live" + current, t.Description, project + "  ·  " + tr(m.selectedTitle()), status, group, iconBoard, m.resumeProjectTask})
		}
	}
	if d := m.gitWriter; d != nil && d == m.github && d.remote == nil {
		rows = append(rows, workEntry{"issue", fmt.Sprintf("#%d  %s", d.ticket.Number, d.ticket.Title), project + "  ·  GitHub", "执行中", workRunning, iconRepo, func() { d.open = true }})
	}
	// Keep the current task first. Stable row keys prevent an incoming
	// device handoff from changing the target under a pressed pointer.
	start := len(rows)
	for _, n := range m.sharing.notes() {
		if !n.from.CanReceiveDraft() {
			continue
		}
		rows = append(rows, workEntry{fmt.Sprintf("draft%p", n), tr("设备草稿"), n.from.Name + "  ·  " + n.name, "跨设备接续", workPending, iconDevices, func() { m.centerDevices(); m.sharing.focusNote = n }})
	}
	for dev, n := range m.sharing.receivedPositions {
		if !dev.CanReceiveDraft() {
			continue
		}
		rows = append(rows, workEntry{"position" + n.id, n.caption, dev.Name, "跨设备接续", workPending, iconDevices, func() {
			if !m.resumePosition(dev, n) {
				m.centerDevices()
				m.sharing.positionProblem = "主机状态已更新，请重新核对"
			}
		}})
	}
	for _, a := range m.sharing.pool.activities() {
		group, status := workRunning, "执行中"
		switch {
		case a.Retry:
			group, status = workPending, "请重新核对任务"
		case a.State == "waiting":
			status = "等待依赖"
		case a.State == "running" || a.State == "verifying" || a.State == "queued":
		default:
			continue
		}
		title := cmp.Or(a.Goal, a.Scope, a.Name)
		rows = append(rows, workEntry{"job" + a.ID, title, a.Name + "  ·  " + a.Member, status, group, iconDevices, m.centerDevices})
	}
	for _, r := range m.sharing.peers {
		if r.result.State == "running" {
			rows = append(rows, workEntry{"peer" + r.job.ID, r.job.Goal, r.device.Name + "  ·  " + r.job.Member, "执行中", workRunning, iconDevices, m.centerDevices})
		}
	}
	slices.SortStableFunc(rows[start:], func(a, b workEntry) int { return cmp.Compare(a.key, b.key) })
	recentChats := 0
	for _, n := range m.research.sessions {
		group, status := workRecent, "对话"
		if n.cancel != nil {
			group, status = workRunning, "执行中"
		} else if len(n.turns) == 0 && strings.TrimSpace(n.draft) == "" {
			continue
		}
		if group == workRecent {
			if recentChats >= 5 {
				continue
			}
			recentChats++
		}
		name := tr(m.agentDisplayName(n.member))
		if name == "" {
			name = tr("对话")
		}
		if n.cancel == nil && n.draft != "" {
			status = "草稿"
		}
		rows = append(rows, workEntry{fmt.Sprintf("chat%p", n), notebookTitle(n, tag), name, status, group, iconDM, func() { m.research.current = n; m.page = pageResearch }})
	}
	recentDecisions := 0
	for _, a := range m.resident.alerts {
		if a.State == "approval" && a.Decision != "" {
			if recentDecisions >= 3 {
				break
			}
			recentDecisions++
			rows = append(rows, workEntry{"approval" + a.ID, tr("工具审批"), project + "  ·  " + a.When.Local().Format("01-02 15:04") + "  ·  " + a.ID[:min(6, len(a.ID))], a.Label(), workRecent, iconKey, func() { m.centerDevices(); m.sharing.history = true }})
		}
	}
	canSwitch := m.canSwitchRepo()
	for _, t := range m.center.history {
		if t.ID == current {
			continue
		}
		for _, pr := range m.projects {
			if pr.ID != t.ProjectID {
				continue
			}
			visit := func() { m.openRecord(pr, t.ID) }
			if pr.ID != m.currentProjectID && !canSwitch {
				visit = nil
			}
			status := "历史记录"
			switch t.Status {
			case "kept", "reverted", "failed", "cancelled":
				status = taskStatusLabel(t.Status)
			}
			detail := pr.Name
			if stamp, err := time.Parse(time.RFC3339, t.UpdatedAt); err == nil {
				detail += "  ·  " + stamp.Local().Format("01-02 15:04")
			}
			rows = append(rows, workEntry{"record" + t.ID, t.Description, detail, status, workRecent, iconHistory, visit})
			break
		}
	}
	slices.SortStableFunc(rows, func(a, b workEntry) int { return cmp.Compare(a.group, b.group) })
	return rows
}

func (m *Model) workCenterDialog(c *ui.Context, p paint) {
	center := &m.center
	if !center.open {
		return
	}
	ui.DialogBase(c, &center.open, func(back, panel ui.Element) {
		w, h := c.Size()
		styleToolPanel(back, panel, p, min(w-32, 680))
		panel.Height(min(h-36, 562)).Padding(12).Gap(10)
		assets.Enter(c, panel)
		rows := m.workEntries(c.Locale())
		var count [4]int
		for _, r := range rows {
			count[r.group]++
		}
		assets.PanoramaActive(c, ui.Column(c).Height(78).Radius(10).Clip().Justify(ui.Center).Padding(0, 16).Gap(5), m.appearance.landscape().ID, len(m.permissions) == 0).Children(func() {
			ui.Text(c, locale.T(c, "工作中心")).FontSize(19).FontWeight(600)
			ui.Text(c, fmt.Sprintf(locale.T(c, "待处理 %d"), count[workPending])+"    ·    "+locale.T(c, "执行中")+fmt.Sprintf(" %d", count[workRunning])).FontSize(12).TextColor(p.ink2)
			ui.Row(c).Absolute().Top(9).Right(9).Children(func() {
				if toolButton(c, p, iconClose, locale.T(c, "关闭"), false, false) {
					center.open = false
				}
			})
		})
		ui.Row(c).AlignItems(ui.Center).Padding(0, 4).Gap(5).Children(func() {
			for i, key := range []string{"全部", "待处理", "执行中", "最近"} {
				label := locale.T(c, key)
				b := assets.Control(c).Key(key).Label(label).Center().Height(28).Radius(7).Padding(0, 10)
				fg := assets.Selection(c, b, b, center.tab == i)
				b.Children(func() { ui.Text(c, label).FontWeight(500).FontSize(12).TextColor(fg).SingleLine() })
				if b.Clicked() {
					center.tab = i
				}
			}
		})
		ui.Box(c).Height(1).Background(p.line)
		assets.Change(c, ui.Scroll(c).Key(fmt.Sprint(center.tab)).Grow(1), center.tab).Children(func() {
			if len(rows) == 0 || center.tab > 0 && count[center.tab] == 0 {
				ui.Column(c).Height(180).Center().Gap(10).Children(func() {
					assets.Symbol(c, iconInbox).TextColor(p.ink2)
					ui.Text(c, locale.T(c, "暂无任务")).FontSize(13).TextColor(p.ink2)
				})
			}
			for _, r := range rows {
				if center.tab == 0 || center.tab == r.group {
					m.centerRow(c, p, r)
				}
			}
		})
	})
}

func (m *Model) centerRow(c *ui.Context, p paint, r workEntry) {
	label := locale.T(c, r.status)
	title := cmp.Or(strings.TrimSpace(r.title), label)
	tip := title
	if r.visit == nil {
		tip = locale.T(c, "先处理当前任务")
	}
	b := assets.Control(c).Key(r.key).Label(title+" · "+label).Tooltip(tip).Height(56).Shrink(0).Gap(10).AlignItems(ui.Center).Padding(0, 10).Radius(9).Disabled(r.visit == nil)
	if b.Hovered() {
		b.Background(p.subtle)
	}
	if b.Pressed() {
		b.Background(p.active)
	}
	fg, bg := p.ink2, p.subtle
	switch r.group {
	case workPending:
		fg, bg = p.amber, p.amberBg
	case workRunning:
		fg, bg = p.brand, p.active
	}
	b.Children(func() {
		ui.Box(c).Size(32, 32).Radius(9).Background(bg).Center().Children(func() { assets.Symbol(c, r.icon).TextColor(fg) })
		ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
			ui.Text(c, title).SingleLine().FontWeight(500).FontSize(13)
			ui.Text(c, r.detail).SingleLine().FontSize(12).TextColor(p.ink2)
		})
		ui.Text(c, label).SingleLine().MaxWidthPercent(34).FontSize(12).TextColor(fg)
		assets.Inline(c, iconForward).TextColor(p.ink3)
	})
	if b.Clicked() && r.visit != nil {
		m.center.open = false
		r.visit()
	}
}
