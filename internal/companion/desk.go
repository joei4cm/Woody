package companion

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/windowframe"
)

type compose struct {
	room                                                       assets.DraftRoom
	focusStarter                                               bool
	outline                                                    assets.Outline
	media                                                      chatReference
	next                                                       assets.NextPrompt
	coding, repair                                             bool
	route                                                      link.Assignment
	consult                                                    *consultation
	more                                                       bool
	chat                                                       link.ChatOptions
	expanded, expandedBase                                     int
	expandedMessage                                            link.Message
	width, height                                              float32
	readingAnchor                                              string
	base                                                       int
	saved                                                      *compose
	text, mode, quote, target, path, model, attachment, search string
	options                                                    string
	// TrackScroll writes after View releases the model lock. Keep its state
	// separate from the form copied by background completion callbacks.
	scroll                 *ui.ScrollState
	followTail, jumpToTail bool
}
type desk struct {
	studio       mobileStudio
	approvalBack *approvalOrigin
	readingState
	claim                                                                     *draftClaim
	resumeHistory, resumeRecord                                               string
	taskFilter, pendingID                                                     string
	taskScroll                                                                *ui.ScrollState
	diffView                                                                  pageView
	workTrips                                                                 map[string]*trip
	permissionUntil                                                           time.Time
	hub                                                                       *hubState
	details                                                                   bool
	node                                                                      int
	moduleCollapsed, revealModule                                             bool
	tab                                                                       int
	panel, hunk                                                               string
	pending                                                                   *link.Operation
	forms                                                                     map[string]*compose
	history, filter, file, feedback, groupName, goal, ext, args, tool, source string
	groupMembers                                                              []string
	groupGoal                                                                 string
	proposal                                                                  assets.Proposal
	parts                                                                     []link.Part
	failover, round, withLog                                                  bool
	editor                                                                    *link.Member
	editVersion                                                               string
}

const (
	chat = iota
	collab
	task
	settings
)

func scope(w *link.Workbench) string {
	if w == nil {
		return ""
	}
	return w.Conversation()
}

func (f *compose) separate(mode, target, body, quote string) {
	if f.saved == nil {
		saved := *f
		f.saved = &saved
	}
	f.mode, f.target, f.text, f.quote = mode, target, body, quote
	f.coding, f.repair = false, false
	f.path, f.attachment, f.media = "", "", chatReference{}
}

func (f *compose) resume() {
	if f.saved != nil {
		*f = *f.saved
	}
}

func (h *host) formFor() *compose {
	if h.forms == nil {
		h.forms = map[string]*compose{}
	}
	k := scope(h.view.Work)
	if h.forms[k] == nil {
		f := &compose{mode: "ask", scroll: &ui.ScrollState{}, jumpToTail: true}
		if w := h.view.Work; w != nil {
			f.model, f.chat = w.Model, w.Chat
			if w.InRoom {
				f.mode = "all"
			} else if !w.CanChat && w.CanWrite {
				f.mode = "execute"
			}
		}
		h.forms[k] = f
	}
	return h.forms[k]
}

// Manual tab switches remember only read-only navigation. Never resurrect a
// confirmation, a GitHub preview, a permission prompt or a notification tap.
func (h *host) switchTab(tab int) {
	if h.tab == tab && h.panel == "" && h.history != "GitHub" {
		return
	}
	resume := tab == task && h.tab != task && !h.attention()
	h.goTo(tab)
	if resume {
		h.restoreHistory()
	}
}

func (h *host) restoreHistory() {
	h.history = h.resumeHistory
	if h.history != "" && h.view.Work != nil && h.resumeRecord != "" {
		for _, r := range h.view.Work.Tasks {
			if r.ID == h.resumeRecord {
				h.focusedTask = r.ID
				break
			}
		}
	}
	h.resumeHistory, h.resumeRecord = "", ""
}

func (h *host) goTo(tab int) {
	h.studio.pauseCanvas()
	h.studio.stopDownload()
	h.approvalBack = nil
	h.positionMenu = false
	h.checkingPosition = ""
	h.jumpPatch = nil
	h.chatPoint.Jump = 0
	h.patchPoint.Jump = 0
	if h.tab == task && tab != task {
		h.arenaPanel.Dismiss()
		h.resumeHistory, h.resumeRecord = "", ""
		if h.history == "协作板" || h.history == "交付物" {
			h.resumeHistory, h.resumeRecord = h.history, h.focusedTask
		}
	}
	if tab == task && h.tab == task {
		h.resumeHistory, h.resumeRecord = "", ""
	}
	h.leaveGitHub()
	h.tab, h.panel, h.pending, h.armed, h.notice = tab, "", nil, "", ""
	h.history = ""
	h.focusedTask = ""
	h.tap = nil
}

func (h *host) syncDesk(s link.Snapshot) {
	a, b := h.view.Work, s.Work
	if b != nil && b.Permission != nil {
		until := time.Now().Add(time.Duration(min(int64(120000), max(int64(0), b.PermissionMillis))) * time.Millisecond)
		if a == nil || a.Permission == nil || a.Permission.ID != b.Permission.ID || h.permissionUntil.IsZero() || until.Before(h.permissionUntil) {
			h.permissionUntil = until
		}
	} else {
		h.permissionUntil = time.Time{}
	}
	if h.notice == "桌面有待处理的设备草稿" && (b == nil || b.DraftInbox != "pending") {
		h.notice = ""
	}
	if b == nil || !b.GitHub {
		h.hub = nil
		if h.history == "GitHub" {
			h.history = ""
		}
	}
	if b == nil || h.jumpPatch != nil && !h.jumpPatch.Matches(b) {
		h.jumpPatch = nil
	}
	if o := h.pending; o != nil && (o.Kind == "allowOnce" || o.Kind == "denyOnce") {
		// A reused ID cannot carry an approval over to new tool arguments.
		// Replaced IDs are handled below to reconcile the exact notification.
		changed := !s.Control || b == nil || a == nil || a.Permission == nil || !fullAccess(h)
		if !changed && b.Permission != nil && b.Permission.ID == o.Target {
			changed = !h.hasApproval() || *a.Permission != *b.Permission || a.PermissionGoal != b.PermissionGoal ||
				h.view.Goal != s.Goal || h.view.Project != s.Project || h.view.Branch != s.Branch || h.view.Agent != s.Agent
		}
		if changed {
			h.pending = nil
			h.notice = "主机状态已更新，请重新核对"
		}
	}
	if b == nil {
		return
	}
	if a == nil {
		if s.CanConfirm || s.CanCancel || b.Review != nil || b.Permission != nil {
			h.tab = task
		}
		return
	}
	// A different controller can consume the request without changing the
	// surrounding task. Match the opaque alert ID, not the most recent alert.
	if o := h.pending; o != nil && (o.Kind == "allowOnce" || o.Kind == "denyOnce") && (b.Permission == nil || b.Permission.ID != o.Target) {
		h.pending = nil
		h.notice = "主机状态已更新，请重新核对"
		for _, before := range a.Alerts {
			if before.State != "approval" || before.ID == "" || before.Request != o.Target {
				continue
			}
			for _, after := range b.Alerts {
				if after.ID == before.ID && after.State == "approval" && after.Decision != "" {
					h.notice = after.Label()
					break
				}
			}
			break
		}
	}
	if a.Revision != b.Revision {
		if scope(a) == scope(b) && (a.Chat != b.Chat || a.Model != b.Model) {
			if f := h.forms[scope(a)]; f != nil && f.chat == a.Chat && f.model == a.Model && f.text == "" && f.options == "" {
				f.chat, f.model = b.Chat, b.Model
			}
		}
		if h.pending != nil {
			h.notice = "主机状态已更新，请重新核对"
			h.pending = nil
		}
		if scope(a) != scope(b) || a.MessageBase != b.MessageBase {
			h.chatPoint.ResetMark()
		}
		if scope(a) != scope(b) {
			h.panel = ""
			h.armed = ""
		}
		if a.Group != b.Group {
			h.parts = nil
			h.proposal = assets.Proposal{}
			h.node = 0
			h.goal = ""
		}
		if a.Review != nil && b.Review != nil && a.Review.Output != b.Review.Output {
			h.withLog = false
			h.changes.logOpen = false
		}
		if a.Review != nil && (b.Review == nil || a.Review.PatchID != b.Review.PatchID || a.Review.Diff != b.Review.Diff) {
			h.file, h.hunk = "", ""
			h.feedback = ""
			h.withLog = false
			h.changes = changeNavigation{}
			h.round = false
		}
	}
	if a.Waiting || len(a.Messages) != len(b.Messages) {
		h.formFor().followTail = true
	}
}

func (h *host) completed(o link.Operation, f *compose) {
	h.notice = ""
	h.pending = nil
	switch o.Kind {
	case "workflow":
		if strings.HasPrefix(o.Mode, "canvas-capped-") {
			o.Mode = "canvas-" + strings.TrimPrefix(o.Mode, "canvas-capped-")
		}
		if h.view.Work != nil {
			h.studio.didEditBoard(h.view.Work.Studio, o)
		}
		if o.Mode == "canvas-run" || o.Mode == "canvas-live-run" || o.Mode == "canvas-live-partial" {
			h.studio.pauseCanvas()
			h.studio.canvas.open = false
			if h.view.Work != nil && h.view.Work.Studio != nil && h.view.Work.Studio.Incremental {
				h.studio.files = true
			}
		}
		h.studio.note = ""
	case "steer":
		if h.guidance[o.Path] == o.Text {
			delete(h.guidance, o.Path)
		}
	case "allowOnce":
		h.notice = "已允许一次"
	case "denyOnce":
		h.notice = "已拒绝"
	case "send", "discuss", "aside", "branch":
		if o.Media != "" && o.Media == f.media.item.ID {
			f.media = chatReference{}
		}
		if o.Mode != "regenerate" && strings.TrimSpace(f.text) == strings.TrimSpace(o.Text) {
			f.text = ""
			f.quote = ""
			f.attachment = ""
			f.path = ""
			f.coding, f.repair = false, false
			f.options = ""
			f.target = ""
		}
		f.jumpToTail = true
		if o.Kind == "branch" || o.Kind == "aside" {
			f.resume()
		}
		if o.Kind == "branch" || o.Mode == "execute" {
			h.goTo(task)
		} else if o.Kind == "aside" {
			h.panel = "aside"
		}
	case "select", "room", "group":
		h.goTo(chat)
		h.groupMembers = nil
		h.groupName = ""
		if o.Kind == "group" && h.groupGoal != "" && h.view.Work != nil && h.view.Work.Group != "" && h.goal == "" && len(h.parts) == 0 {
			h.goTo(collab)
			h.goal = h.groupGoal
		}
		h.groupGoal = ""
	case "inspectReview", "retryInspection":
		h.reviewerOpen = true
	case "reviewLoop", "recheckLoop":
		h.reviewerOpen = false
		h.goTo(task)
	case "team", "revise", "partial", "previous", "keep", "revert":
		h.goTo(task)
		h.file, h.hunk = "", ""
		h.feedback = ""
		h.withLog = false
		h.changes = changeNavigation{}
		h.round = false
	case "member", "delete":
		h.editor = nil
		h.panel = ""
		h.notice = "成员设置已更新"
	case "scan":
		h.ext = ""
		h.tool = ""
		h.args = "{}"
	case "position":
		h.notice = "位置已发送到桌面"
	case "handoff":
		// This was a copy. Never clear local text, even on success.
		if f.options == "all" {
			f.options = ""
		}
		h.notice = "桌面有待处理的设备草稿"
	case "save", "restore":
		h.notice = "已更新主机存档"
	case "redraft":
		if h.view.Work != nil && h.view.Work.Review != nil {
			h.goTo(task)
		} else {
			h.goTo(chat)
		}
	}
}

func (m *Model) issue(h *host, o link.Operation) {
	if h.busy || h.view.Work == nil {
		return
	}
	m.request(h, "", &o)
}

func (h *host) confirm(o link.Operation) {
	if o.Revision == "" {
		o.Revision = h.view.Work.Revision
	}
	o.Confirmed = true
	h.pending = &o
}

var (
	revealNav = assets.Icon("reveal-nav")

	nextIcon  = assets.Icon("forward")
	play      = assets.Icon("play")
	localIcon = assets.Icon("agent-local")
	devices   = assets.Icon("devices")

	historyIcon = assets.Icon("history")
	gear        = assets.Icon("settings-providers")
	repo        = assets.Icon("repo")
	ready       = assets.Icon("status-ready")

	down = assets.Icon("down")

	more = assets.Icon("more")

	attach = assets.Icon("attach")

	palette = assets.Icon("palette")

	dm     = assets.Icon("dm")
	nodes  = assets.Icon("flow")
	checks = assets.Icon("plan")

	tune = assets.Icon("tune")

	reload = assets.Icon("scan")

	add = assets.Icon("plus")

	xmark = assets.Icon("close")

	send = assets.Icon("send-up")

	back = assets.Icon("back")

	people = assets.Icon("group")

	branch = assets.Icon("branch")

	reply = assets.Icon("reply")

	quote = assets.Icon("quote")

	asideIcon = assets.Icon("aside")

	copyIcon = assets.Icon("duplicate")
)

func glyph(c *ui.Context, ico *ui.SVG, name string, on, disabled bool) bool {
	b := assets.Control(c).Label(name).Tooltip(name).Size(48, 48).Radius(10).Center().Disabled(disabled)
	b.Children(func() {
		face := assets.Feedback(c, ui.Box(c).Size(28, 28).Radius(7).Center())
		fg := assets.Selection(c, b, face, on)
		face.Children(func() { assets.PressIcon(c, b, ico).TextColor(fg) })
	})
	return b.Clicked() && !disabled
}

func title(c *ui.Context, s string) { ui.Text(c, s).Bold().FontSize(16) }

func line(c *ui.Context) { ui.Box(c).Height(1).Background(c.Theme().Border) }

func card(c *ui.Context, body func()) {
	ui.Column(c).Radius(10).Background(c.Theme().Background).Padding(11).Gap(7).Children(body)
}

func section(c *ui.Context, key string, body func()) {
	sectionBody(c, ui.Scroll(c).Key(key).Grow(1), 14, body)
}

func sectionBody(c *ui.Context, scroll ui.Element, top float32, body func()) {
	scroll.Children(func() { ui.Column(c).Padding(top, 14, 14, 14).Gap(10).Children(body) })
}

func choice(c *ui.Context, label string, active bool) bool {
	return assets.TouchChoice(c, label, label, active, 13).Clicked()
}

func field(c *ui.Context, label string, value *string) {
	muted(c, label)
	assets.Field(c, value, 48).Label(label).Capitalize(ui.CapitalizeNone).Autocorrect(false)
}

func pick(c *ui.Context, id *string, ids, labels []string, placeholder string) {
	if len(ids) == 0 {
		muted(c, placeholder)
		return
	}
	current := placeholder
	for i, k := range ids {
		if k == *id {
			current = labels[i]
		}
	}
	if ui.Select(c, &current, labels).Height(48).Changed() {
		for i, v := range labels {
			if current == v {
				*id = ids[i]
				return
			}
		}
	}
}

var tabs = []string{"对话", "协作", "任务", "设置"}
var tabIcons = []*ui.SVG{dm, nodes, checks, gear}

// In phone landscape, move the four tabs into the header to make room for chat.
// Size includes the area reserved by the OS. Only the root is inset
// automatically. Overlays need the same padding explicitly.
func viewport(c *ui.Context) (float32, float32) {
	w, h := c.Size()
	t, r, b, l := c.SafeArea()
	return max(0, w-l-r), max(0, h-t-b)
}
func dialogArea(c *ui.Context, bg ui.Element) (float32, float32) {
	t, r, b, l := c.SafeArea()
	bg.Padding(t, r, b, l)
	return viewport(c)
}
func landscapeTabs(c *ui.Context) bool {
	width, _ := viewport(c)
	return windowframe.Width(c, width) >= 620
}

func sidebarWidth(w float32) float32 {
	if w < 728 {
		return 0
	}
	return min(216, w*.246)
}

func phoneChat(c *ui.Context, h *host) bool {
	// Reclaim the second toolbar when the landscape keyboard is open.
	_, height := viewport(c)
	return c.TitleBar().Height == 0 && (!landscapeTabs(c) || height < 240) && h.tab == chat && h.panel == ""
}

func (m *Model) nav(c *ui.Context, h *host) {
	w, height := viewport(c)
	strip := ui.Row(c).Gap(2).Role(ui.RoleTabList)
	n, width, bar := len(tabs), float32(0), float32(48)
	if landscapeTabs(c) {
		width = min(88, max(54, windowframe.Width(c, w)*.083))
	} else {
		strip.Grow(1)
		bar = m.panels.Nav.Extent(bar, 48, 84)
	}
	strip.Children(func() {
		for i := range n {
			if m.typePicker.Active.SectionTab(c, tabIcons[i], locale.T(c, tabs[i]), h.tab == i, !landscapeTabs(c) && height >= 490, width, bar) {
				h.switchTab(i)
			}
		}
	})
}

func (m *Model) header(c *ui.Context, h *host, wide bool) {
	v, t := h.view, c.Theme()
	width, _ := viewport(c)
	width = windowframe.Width(c, width)
	windowframe.Header(c, brandSlot, brandInset).Background(t.Background).Gap(5).AlignItems(ui.Center).Children(func() {
		b := assets.Control(c).Label(locale.T(c, "我的主机")).Tooltip(hostIdentity(h)).Height(brandSlot).Grow(1).Basis(0).Justify(ui.Start).AlignItems(ui.Center).Gap(2)
		b.Children(func() {
			headerMark(c)
			ui.Row(c).Shrink(1).Gap(7).AlignItems(ui.Center).Children(func() {
				if wide && width >= 970 {
					ui.Text(c, AppName).FontSize(15).Bold()
					ui.Box(c).Size(1, 20).Background(t.Border)
					assets.Symbol(c, repo).TextColor(t.TextMuted)
				}
				ui.Column(c).Shrink(1).Gap(1).Children(func() {
					ui.Text(c, v.Project).FontSize(13).Bold().SingleLine()
					server := routeLabel(h.client.ActiveEndpoint())
					if v.Branch != "" {
						server = v.Branch + "  ·  " + server
					}
					h.connectionLine(c, server, 10.5)
				})
				assets.Inline(c, down).TextColor(t.TextMuted)
			})
		})
		if b.Clicked() {
			m.selectHost(nil)
		}
		if landscapeTabs(c) {
			m.nav(c, h)
		}
		right := ui.Row(c).AlignItems(ui.Center)
		if wide {
			right.Basis(0).Grow(1)
		}
		right.Children(func() {
			if landscapeTabs(c) {
				ui.Box(c).Grow(1)
			}
			state := locale.T(c, h.taskStateLabel())
			approval := v.Work != nil && v.Work.Permission != nil
			if approval {
				state = locale.T(c, "工具审批")
			}
			status := assets.Control(c).Label(locale.T(c, "任务状态")).Tooltip(state).Center().MinWidth(48).Gap(6).Height(48).Padding(0, 5)
			if width < 360 || landscapeTabs(c) && width < 850 {
				status.Width(48).Tooltip(state)
			}
			status.Children(func() {
				col := t.Success
				switch v.State {
				case "failed":
					col = t.Danger
				case "planned", "reviewing":
					col = t.Warning
				case "running", "planning":
					col = t.Accent
				}
				if v.Work != nil && v.Work.Loop != nil && v.Work.Loop.Active {
					col = t.Accent
				}
				if approval {
					col = t.Warning
				}
				ui.Box(c).Size(7, 7).Radius(4).Background(col)
				if width >= 360 && (!landscapeTabs(c) || width >= 850) {
					ui.Text(c, state).TextColor(t.TextMuted).FontSize(12).SingleLine().MaxWidth(width * .23).Tooltip(state)
				}
			})
			if status.Clicked() {
				if h.hasApproval() {
					h.openApproval(false)
				} else {
					h.goTo(task)
				}
			}
			showPositions := v.Work != nil && v.Work.SupportsPositions && h.panel == "" && h.history != "GitHub" && (h.tab == task || h.tab == chat && wide)
			if showPositions && glyph(c, monitor, locale.T(c, "跨设备接续"), h.hasPosition() && h.seenPosition != v.Work.PositionID, !fullAccess(h)) {
				h.positionMenu = true
			}
			if (!showPositions || width >= 850) && (width < 620 || width >= 710) && (h.tab != settings || h.panel != "") && glyph(c, palette, locale.T(c, "主题"), false, false) {
				m.open = true
			}
			if !wide && !landscapeTabs(c) && m.panels.Nav.Hidden {
				if glyph(c, revealNav, locale.T(c, "展开导航栏"), false, false) {
					m.panels.Nav.Hidden = false
					m.savePanels()
				}
			} else if glyph(c, reload, locale.T(c, "刷新"), false, h.busy) {
				m.poll(h, "")
			}
		})
	})
	if !wide {
		line(c)
	}
}

func (m *Model) workspace(c *ui.Context, h *host, wide bool) {
	defer m.observePhone(h)
	t, w := c.Theme(), h.view.Work
	width, _ := viewport(c)
	focus := h.panel == "studio" && h.studio.canvas.open && h.studio.activeCanvas().editor.canvasFocus
	if wide && !m.panels.Side.Hidden && h.panel == "roster" {
		h.panel = ""
	}
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		if c.TitleBar().Height > 0 || !phoneChat(c, h) && (h.history != "GitHub" || wide || landscapeTabs(c)) {
			m.header(c, h, wide)
		}
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
			if size := m.sideWidth(width); !focus && wide && size > 0 && h.history != "GitHub" {
				ui.Column(c).Width(size).Children(func() {
					ui.Scroll(c).Grow(1).Children(func() { ui.Column(c).Padding(4, 6).Gap(2).Children(func() { m.roster(c, h) }) })
					m.panels.Side.Grip(c, locale.T(c, "会话栏"), true, 1, size, 168, min(400, width-508), m.savePanels)
				})
			}
			panel := ui.Column(c).Grow(1).Basis(0).Background(t.Surface)
			if wide {
				start := float32(0)
				if m.panels.Side.Hidden || h.history == "GitHub" {
					start = 8
				}
				panel.Margin(0, 8, 8, start).Radius(12).Border(1, t.Border).Clip()
			}
			assets.Change(c, panel, struct {
				Tab                                   int
				Panel, Member, Group, History, Record string
				Room                                  bool
			}{h.tab, h.panel, w.Member, w.Group, h.history, h.focusedTask, w.InRoom}).Children(func() {
				if !phoneChat(c, h) {
					m.positionRow(c, h)
				}
				if h.newAlert && len(w.Alerts) > 0 && h.panel != "alerts" && !(h.hasApproval() && w.Alerts[0].State == "approval" && w.Alerts[0].Request == w.Permission.ID) {
					if gitActionRow(c, localIcon, locale.T(c, "任务通知")+" · "+locale.T(c, w.Alerts[0].Label()), false) {
						m.followAlert(h, w.Alerts[0].ID)
					}
				}
				m.receiptBar(c, h)
				if h.notice != "" || w.Problem != "" {
					msg := h.notice
					if msg == "" {
						msg = w.Problem
					}
					switch msg {
					case "桌面有待处理的设备草稿", "位置已发送到桌面", "已允许一次", "已拒绝", "已处理", "审批已失效", "主机已接收操作":
						ui.Row(c).Gap(6).Padding(0, 12).AlignItems(ui.Center).Background(t.Accent.Alpha(.07)).Children(func() {
							assets.Symbol(c, monitor).TextColor(t.Accent)
							ui.Text(c, locale.T(c, msg)).FontSize(13).Grow(1).Basis(0)
							if glyph(c, xmark, locale.T(c, "关闭"), false, false) {
								h.notice = ""
							}
						})
					default:
						ui.Text(c, locale.T(c, msg)).TextColor(t.Danger).Padding(8, 15).FontSize(13).MaxLines(3)
					}
				}
				if h.hasApproval() && (h.tab != task || h.history != "" && h.history != "当前任务" || h.panel != "") {
					if gitActionRow(c, localIcon, locale.T(c, "工具审批")+" · "+w.Permission.Kind, false) {
						h.openApproval(false)
					}
				}
				if g := h.hub; g != nil && g.view.Cancelable && h.history != "GitHub" {
					if !g.sending && time.Now().After(g.next) {
						m.hubAction(h, "", 0)
					}
					label := locale.T(c, "执行中")
					if g.view.Tool != nil {
						label = locale.T(c, "工具审批")
					}
					if gitActionRow(c, branch, "GitHub  ·  "+label, false) {
						h.goTo(task)
						h.enterGitHub(0)
					}
				}
				switch {
				case h.panel == "studio" && w.Studio != nil:
					m.studioPage(c, h, w.Studio)
				case h.panel == "roster":
					section(c, "people", func() { m.roster(c, h) })
				case h.panel == "aside":
					section(c, "answer", func() {
						title(c, locale.T(c, "独立旁问"))
						muted(c, w.AsideQuestion)
						m.typePicker.Active.Answer(c, w.Aside, w.Asking)
						if w.Asking {
							if m.button(c, locale.T(c, "停止旁问"), false, h.busy) {
								m.issue(h, link.Operation{Kind: "stop", Target: "aside"})
							}
						}
						if m.button(c, locale.T(c, "回到对话"), true, false) {
							h.panel = ""
						}
					})
				case h.tab == chat:
					m.chatPage(c, h, wide)
				case h.tab == task:
					m.taskPage(c, h)
				case h.tab == collab:
					m.teamPage(c, h, wide)
				case h.tab == settings:
					m.settingsPage(c, h)
				}
			})
		})
		if !focus && !wide && !landscapeTabs(c) && !m.panels.Nav.Hidden {
			_, height := viewport(c)
			if height >= 490 {
				// The resize grip owns a dedicated strip, never the tab hit boxes.
				ui.Box(c).Height(7).Center().Children(func() {
					ui.Box(c).Size(30, 2).Radius(1).Background(t.TextMuted.Alpha(.32))
					m.panels.Nav.Grip(c, locale.T(c, "导航栏"), false, -1, m.panels.Nav.Extent(48, 48, 84), 48, 84, m.savePanels)
				})
			} else {
				line(c)
			}
			ui.Row(c).Background(t.Background).Padding(0, 6, 2, 6).Children(func() { m.nav(c, h) })
		}
	})
	m.positionsDialog(c, h)
	m.inspectionSheet(c, h)
	if o := h.pending; o != nil {
		m.confirmSheet(c, h, o)
	}
}

func (m *Model) confirmSheet(c *ui.Context, h *host, o *link.Operation) {
	open := true
	ui.DialogBase(c, &open, func(bg, panel ui.Element) {
		if bg.OverlayShortcut(0, ui.KeyBack) {
			open = false
			return
		}
		assets.Enter(c, panel)
		t := c.Theme()
		width, height := dialogArea(c, bg)
		bg.Background(ui.RGBA(8, 20, 24, .36))
		compact := height < 330
		padding, gap := float32(16), float32(10)
		if compact {
			padding, gap = 8, 4
		}
		limit := max(100, height-16)
		panel.Width(min(448, width-20)).MaxHeight(limit).Gap(gap).Padding(padding).Radius(16).Background(t.Background)
		approval := o.Kind == "allowOnce" || o.Kind == "denyOnce"
		req := h.view.Work.Permission
		if o.Revision != h.view.Work.Revision || approval && (!h.hasApproval() || req.ID != o.Target) {
			open = false
			return
		}
		action := link.Actions[o.Kind]
		if o.Kind == "stopLoop" && h.view.Work.Loop != nil && h.view.Work.Loop.CheckOnly {
			action = "停止验证"
			if h.view.Work.Loop.InspectOnly() {
				action = "停止复核"
			}
		}
		ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, locale.T(c, action)).FontSize(16).Bold().SingleLine().Basis(0).Grow(1)
			if approval {
				assets.TimeLeft(c, h.permissionUntil)
			}
		})
		identity := hostIdentity(h)
		if approval {
			ui.Row(c).Children(func() { approvalDestination(c, h) })
		} else if o.Kind != "handoff" && o.Kind != "takeDraft" {
			ui.Text(c, identity).FontSize(13).TextColor(t.TextMuted).SingleLine().Tooltip(identity)
		}
		// Only the review content scrolls. A long tool invocation can never
		// push either decision below the keyboard.
		ui.Scroll(c).Shrink(1).MaxHeight(max(24, limit-2*padding-3*gap-96)).Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				if approval {
					name := h.view.Agent
					if h.view.Work.PermissionGoal != "" {
						name = h.view.Work.PermissionGoal
					}
					ui.Text(c, h.client.ActiveEndpoint()).FontSize(12).TextColor(t.TextMuted).Selectable()
					if h.view.Branch != "" {
						ui.Text(c, h.view.Branch).FontSize(12).TextColor(t.Accent).Selectable()
					}
					muted(c, name)
					ui.Text(c, req.Kind+" · "+req.Title).FontWeight(600)
					m.typePicker.Active.ToolInput(c, req.ID, req.Kind, req.Input, true)
					return
				}
				if o.Kind == "lend" {
					ui.Text(c, o.Text+" · "+fmt.Sprintf("%.8s", o.Node)).FontWeight(600)
					if o.Peer == "" {
						ui.Text(c, locale.T(c, "停止共享"))
					} else {
						ui.Text(c, findMember(h.view.Work, o.Peer).Name)
						muted(c, locale.T(c, assets.LendingNotice))
					}
					return
				}
				if o.Kind == "takeDraft" {
					m.previewIncoming(c, h)
					return
				}
				if o.Kind == "handoff" {
					muted(c, identity)
					ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
						assets.Symbol(c, monitor).TextColor(t.Accent)
						ui.Text(c, h.view.Agent).FontWeight(600).Basis(0).Grow(1)
					})
					muted(c, locale.T(c, "只复制下方文字，桌面确认后追加。不会发送给成员。"))
					ui.Column(c).Background(t.Surface).Radius(9).Padding(11).Children(func() {
						ui.Text(c, o.Text).FontSize(14).LineHeight(1.4).Selectable()
					})
					return
				}
				if o.Kind != "retryInspection" && o.Kind != "recheckLoop" && o.Kind != "reviewLoop" && o.Kind != "stopLoop" {
					muted(c, h.client.ActiveEndpoint())
				}
				warning := map[string]string{
					"resolve":         locale.T(c, "请先核对并处理主机上的冲突文件。确认后当前工作区将成为新基线。"),
					"tests":           locale.T(c, "更改将用于该主机项目后续任务。"),
					"keep":            locale.T(c, "将接受本轮全部待审查变更，不会提交 Git。"),
					"revert":          locale.T(c, "将撤销尚未保留的变更，恢复主机工作区。"),
					"inspectReview":   locale.T(c, "将向所选成员发送脱敏差异摘录和验证状态，可能产生费用。不会发送测试日志。"),
					"stopInspection":  locale.T(c, "停止复核"),
					"retryInspection": locale.T(c, assets.RetryNotice),
					"reviewLoop":      locale.T(c, assets.RepairNotice),
					"recheckLoop":     locale.T(c, assets.RecheckNotice),
					"stopLoop":        locale.T(c, action),
					"protectEdits":    locale.T(c, "外部改动的文件将退出待审范围。保留磁盘内容，清除旧轮次并重新核对差异。"),
					"stopTest":        locale.T(c, "停止验证"),
					"partial":         locale.T(c, map[string]string{"keep": "保留所选", "revert": "撤销所选"}[o.Mode]) + " · " + o.Target,
					"previous":        locale.T(c, "当前轮次的修改将被撤销。"),
					"list":            locale.T(c, "只信任已知服务。列出工具可能在主机启动本地程序。"),
					"call":            locale.T(c, "将调用外部工具 ") + o.Mode + locale.T(c, "，可能修改主机或发送数据。"),
					"delete":          locale.T(c, "该成员将从主机移除。"),
					"member":          locale.T(c, "成员设置将更新到主机，并影响使用该成员的其他项目。"),
					"save":            locale.T(c, "在主机保存当前进度，将覆盖之前的存档。"),
					"restore":         locale.T(c, "将从主机载入已有进度并替换当前会话。"),
					"retest":          locale.T(c, "将运行主机的项目测试。"),
					"redraft":         locale.T(c, "将返回草稿或上一轮审查。"),
					"revise":          locale.T(c, "将把反馈写入任务历史，待核对后再执行。"),
				}[o.Kind]

				if r := h.view.Work.Review; o.Kind == "retryInspection" && r != nil && r.Inspection != nil {
					assets.ReaderTracks(c, r.Inspection)
				}
				if o.Kind == "recheckLoop" && h.view.Work.Loop != nil {
					ui.Text(c, h.view.Work.Loop.Reviewer+" · "+h.view.Verification).FontSize(13)
				}
				if o.Kind == "reviewLoop" {
					ui.Text(c, h.view.Agent+" · "+h.view.Verification).FontSize(13)
				}
				if o.Kind == "inspectReview" || o.Kind == "reviewLoop" {
					ui.Text(c, locale.T(c, assets.BatchNotice)).FontSize(13)
					if r := h.view.Work.Review; o.Kind == "reviewLoop" && r != nil && r.TeamRepair {
						ui.Text(c, locale.T(c, assets.OwnerNotice)).FontSize(13)
					}
					for _, a := range h.view.Work.Members {
						if a.ID == o.Target || slices.Contains(o.Members, a.ID) {
							ui.Text(c, a.Name+" · "+a.Model).Bold()
						}
					}
				}
				ui.Text(c, warning).FontSize(15)
				if r := h.view.Work.Review; r != nil {
					if r.NeedsRiskAck && (o.Kind == "keep" || o.Kind == "partial" && o.Mode == "keep") {
						ui.Text(c, locale.T(c, assets.RiskNotice)).FontSize(14).TextColor(t.Danger)
					}
					switch o.Kind {
					case "partial":
						partialPreview(c, r, o)
					case "protectEdits":
						muted(c, r.Notice)
					case "revise":
						if o.Mode == "log" {
							ui.Text(c, r.Output).FontSize(12).Selectable()
						}
					}
				}
				if o.Kind == "call" || o.Kind == "list" {
					for _, e := range h.view.Work.Extensions {
						if e.ID == o.Target {
							muted(c, e.Name+" · "+e.Address)
							break
						}
					}
					if o.Kind == "call" {
						ui.Text(c, locale.T(c, "JSON 参数")).FontWeight(600).FontSize(13)
						m.typePicker.Active.Monospace(ui.Text(c, o.Text)).Selectable().FontSize(13)
					}
				}
				if h.view.Tests == "failed" {
					ui.Text(c, locale.T(c, "注意 · 当前测试失败")).TextColor(t.Danger)
				}
				if o.Kind == "revise" {
					if o.Quote != "" {
						muted(c, o.Quote)
					}
					if o.Mode == "log" {
						muted(c, locale.T(c, "附上测试输出"))
					}
				}
				if o.Text != "" && o.Kind != "call" {
					ui.Text(c, o.Text).MaxLines(3).FontSize(13).TextColor(t.TextMuted)
				}
			})
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if m.button(c, locale.T(c, "取消"), false, false) {
				open = false
			}
			disabled := h.busy || approval && !fullAccess(h) || h.outstanding != nil && trackedWrite(link.Command{Op: o}) != ""
			if o.Kind == "handoff" {
				f := h.formFor()
				disabled = !h.canOfferDraft(f) || o.Text != f.text || o.Target != h.view.Work.Member
			}
			if o.Kind == "takeDraft" {
				disabled = !h.canTakeDraft(o.Target)
			}
			primary := true
			if r := h.view.Work.Review; r != nil && (o.Kind == "keep" || o.Kind == "partial" && o.Mode == "keep") {
				primary = assets.NextReview(h.view.Tests, r.Stale, r.CanRetest, r.NeedsRiskAck, r.Inspection) == assets.Keep
			}
			if m.button(c, locale.Confirm(c, action), primary, disabled) {
				if r := h.view.Work.Review; r != nil && r.NeedsRiskAck && (o.Kind == "keep" || o.Kind == "partial" && o.Mode == "keep") {
					o.AcceptRisk = true
				}
				m.issue(h, *o)
				open = false
			}
		})
	})
	if !open {
		h.pending = nil
	}
}

func hostIdentity(h *host) string {
	host := strings.TrimPrefix(h.client.ActiveEndpoint(), "https://")
	if host == "" {
		return h.view.Project
	}
	label := host + " · " + h.view.Project
	if h.view.Branch != "" {
		label += " · " + h.view.Branch
	}
	return label
}
