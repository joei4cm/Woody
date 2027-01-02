package companion

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/windowframe"
)

var monitor = assets.Icon("monitor")
var states = map[string]string{
	"pending": "待处理", "queued": "等待", "transfer": "传输中", "offline": "离线", "interrupted": "请重新核对任务", "ready": "已完成", "verifying": "进行中",
	"repo-open": "已就绪", "task-draft": "草稿", "planning": "规划中", "planned": "待确认", "running": "执行中", "reviewing": "待验收", "review-pending": "待复核", "review-findings": "待审查",
	"kept": "已保留", "reverted": "已回退", "cancelled": "已停止", "failed": "失败", "waiting": "等待", "assembled": "已合并", "blocked": "阻塞", "started": "进行中", "done": "完成", "passed": "通过", "idle": "空闲", "none": "未运行",
}

func label(s string) string {
	if v := states[s]; v != "" {
		return v
	}
	return s
}
func (m *Model) button(c *ui.Context, text string, primary, disabled bool) bool {
	return m.action(c, text, nil, primary, disabled)
}

func (m *Model) action(c *ui.Context, text string, icon *ui.SVG, primary, disabled bool) bool {
	label := text
	if strings.HasPrefix(text, "＋ ") || strings.HasPrefix(text, "+ ") {
		icon = add
		label = strings.TrimSpace(strings.TrimLeft(text, "＋+"))
	}
	b := m.typePicker.Active.TouchAction(c, label, icon, primary, disabled).Label(text)
	return b.Clicked() && !disabled
}
func muted(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(assets.LabelSize(c, 13)).TextColor(c.Theme().TextMuted).LineHeight(1.35)
}
func tag(c *ui.Context, text string, col ui.Color) {
	ui.Box(c).Radius(6).Padding(3, 7).Background(col.Alpha(.12)).Center().Children(func() { ui.Text(c, text).FontSize(12).TextColor(col).Bold().SingleLine() })
}

// Keep a fixed leading slot even when the title or the host picker grows.
// In compact chat the slot itself is the entire switch-host touch target.
const (
	brandInset = 6
	brandSlot  = 48
)

func headerMark(c *ui.Context) {
	ui.Box(c).Size(brandSlot, brandSlot).Shrink(0).Center().Children(func() {
		assets.BullseyeMark(c, 28)
	})
}

// AppName is the client display name, independent of the host and storage IDs.
const AppName = "Bullseye"

func (m *Model) View(c *ui.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.selected != nil && !c.WindowActive() {
		m.selected.studio.sound.Stop()
		m.selected.studio.posters.Pause()
	}
	if m.suspended {
		ui.Column(c).Fill().Center().Background(c.Theme().Background).Children(func() { assets.BullseyeMark(c, 32) })
		return
	}
	w, height := viewport(c)
	// Preserve the split across small resizes, but reclaim the transcript
	// when rotation or a keyboard leaves too little vertical room.
	m.split = w >= 760 && height >= 500 || m.split && w >= 728 && height >= 470
	wide := m.split
	m.back(c)
	m.typePicker.Poll(c)
	if !m.open {
		m.about = false
		m.typePicker.Open = false
	}
	t := m.applyStyle(c)
	m.mobile.lang = locale.Tag(c.Locale())
	if m.join.scanning {
		m.cameraPage(c)
		return
	}
	defer m.themeDialog(c)
	// Completed requests refresh the UI. Wake at the next actual poll,
	// without a separate 1 Hz heartbeat for idle or revoked devices.
	now := time.Now()
	for _, h := range m.hosts {
		if h.expired || h.busy {
			continue
		}
		if wait := h.next.Sub(now); wait > 0 {
			c.After(wait)
		} else {
			m.poll(h, "")
		}
	}
	if h := m.selected; !m.pairing && h.offlineCanvas() {
		defer m.observePhone(h)
		ui.Column(c).Fill().Background(t.Surface).Padding(c.TitleBar().Height, 0, 0, 0).Children(func() {
			m.canvasPage(c, h, h.view.Work.Studio)
		})
		return
	}
	if !m.pairing && m.selected != nil && m.selected.view.Work != nil && m.selected.problem == "" {
		if m.selected.rechecking {
			ui.Column(c).Fill().Gap(12).Center().Background(t.Background).Children(func() {
				assets.BullseyeMark(c, 32)
				muted(c, locale.T(c, "正在连接…"))
				if m.button(c, locale.T(c, "返回"), false, false) {
					m.selectHost(nil)
				}
			})
			return
		}
		// Finish a trailing edit even when the user immediately closes the
		// editor. Never poll a hidden idle room or a background host.
		if h := m.selected; h.panel != "studio" || !h.studio.canvas.open {
			if l := h.studio.activeLive(); l != nil && l.dirty && !l.rejected && len(l.conflicts) == 0 {
				l.schedule(c, h, m)
				m.observePhone(h)
			}
		}
		m.workspace(c, m.selected, wide)
		return
	}
	if !m.pairing && wide && m.selected == nil && len(m.hosts) > 0 && m.hosts[0].view.Work == nil {
		m.selectHost(m.hosts[0])
	}
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		back := m.pairing && (m.joinPageOpen() || len(m.hosts) > 0) || !wide && m.selected != nil
		header := windowframe.Header(c, brandSlot, 16).AlignItems(ui.Center).Gap(10)
		if !back {
			bar := c.TitleBar()
			header.Padding(0, 16+bar.Right, 0, brandInset+bar.Left).Gap(2)
		}
		header.Children(func() {
			if m.pairing && m.joinPageOpen() {
				if m.button(c, locale.T(c, "返回"), false, m.waiting) {
					m.joinBack()
				}
			} else if back {
				if m.button(c, locale.T(c, "返回"), false, m.waiting) {
					m.selectHost(nil)
				}
			} else {
				headerMark(c)
			}
			ui.Text(c, AppName).FontSize(16).Bold().Grow(1).SingleLine()
			if glyph(c, gear, locale.T(c, "设置"), false, false) {
				m.open = true
			}
			if !m.pairing && m.button(c, locale.T(c, "＋ 主机"), false, false) {
				m.selectHost(nil)
				m.pairing = true
				m.problem = ""
			}
		})
		ui.Box(c).Height(1).Background(t.Border)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			// First pairing has no host list to navigate. Center the form on tablets.
			showHosts := !m.pairing && m.selected == nil || wide && len(m.hosts) > 0
			var items []inboxItem
			if showHosts {
				items = m.inbox()
				list := ui.Scroll(c)
				if wide {
					list.Width(268)
				} else {
					list.Grow(1)
				}
				list.Children(func() { m.list(c, items) })
				if wide {
					ui.Box(c).Width(1).Background(t.Border)
				}
			}
			if m.pairing || m.selected != nil || wide {
				available := w
				if wide && showHosts {
					available -= 269
				}
				pad := max(float32(16), (available-660)/2)
				scroll := ui.Scroll(c).Grow(1).Background(t.Surface).Key(m.selected)
				if m.pairing {
					scroll.Key(fmt.Sprint("join-", m.join.manual, m.join.preview != nil, m.join.stopCheck != nil))
				}
				scroll.Children(func() {
					ui.Column(c).Padding(16, pad, 24, pad).Gap(11).Children(func() {
						if !m.pairing && m.selected == nil && len(m.hosts) > 0 {
							m.tabletInbox(c, items)
						} else if m.pairing || m.selected == nil {
							m.form(c)
						} else {
							m.detail(c, m.selected)
						}
					})
				})
			}
		})
	})
}
func (m *Model) form(c *ui.Context) {
	width, _ := viewport(c)
	assets.Landing(c, assets.Scenes[m.landscape].ID, "Woody  →  Bullseye", locale.T(c, "连接一台主机"), assets.BullseyeMark, min(width-32, 660), 132, !m.open && !m.waiting, false)
	j := &m.join
	if m.waiting || j.stopCheck != nil {
		muted(c, locale.T(c, "正在连接…"))
		assets.Activity(c, c.Theme().Accent)
		if !m.waiting && m.button(c, locale.T(c, "取消"), false, false) {
			m.cancelJoin()
		}
		return
	}
	if j.preview != nil {
		m.joinReview(c, j.preview)
		return
	}
	if m.problem != "" {
		ui.Text(c, locale.T(c, m.problem)).FontSize(13).TextColor(c.Theme().Danger)
	}
	if !j.manual {
		m.joinChoices(c)
		return
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locale.T(c, "主机地址")).FontSize(13).FontWeight(600).Grow(1).Basis(0)
		label := locale.T(c, "粘贴配对信息")
		b := assets.Control(c).Label(label).Tooltip(label).MinHeight(48).Gap(6).Center().Padding(0, 6).Radius(9).MaxWidthPercent(63).Disabled(m.waiting)
		if b.Hovered() {
			b.Background(c.Theme().SurfaceHover)
		}
		b.Children(func() {
			assets.PressIcon(c, b, devices).TextColor(c.Theme().Accent)
			ui.Text(c, label).FontSize(13).TextColor(c.Theme().Accent).Shrink(1)
		})
		if b.Clicked() && !m.waiting {
			m.pasteInvitation(c.ReadClipboard())
		}
	})
	address := ui.TextInput(c, &m.endpoint).Height(48).Label(locale.T(c, "主机地址")).Placeholder("https://studio.example.ts.net").Capitalize(ui.CapitalizeNone).Autocorrect(false).Disabled(m.waiting)
	if address.Changed() && m.inviteAddress != "" && m.endpoint != m.inviteAddress {
		m.inviteAddress, m.code = "", ""
	}
	ui.Text(c, locale.T(c, "一次性配对码")).FontSize(13).FontWeight(600)
	ui.TextInput(c, &m.code).Height(48).Password().Placeholder(locale.T(c, "粘贴主机生成的配对码")).Capitalize(ui.CapitalizeNone).Autocorrect(false).Disabled(m.waiting)
	if m.button(c, locale.T(c, "核对权限"), true, strings.TrimSpace(m.code) == "" || strings.TrimSpace(m.endpoint) == "") {
		m.pair()
	}
}
func (m *Model) joinPageOpen() bool {
	j := &m.join
	return j.scanning || j.preview != nil || j.stopCheck != nil || j.manual
}
func (m *Model) joinBack() {
	manual := m.join.manual && (m.join.preview != nil || m.join.stopCheck != nil)
	m.cancelJoin()
	m.join.manual = manual
	if !manual {
		m.endpoint = ""
	}
}
func (m *Model) list(c *ui.Context, items []inboxItem) {
	t := c.Theme()
	ui.Column(c).Padding(15).Gap(10).Children(func() {
		workbench := m.split && !m.pairing && m.selected == nil
		heading := fmt.Sprintf(locale.T(c, "我的主机   %d"), len(m.hosts))
		if workbench {
			title(c, heading)
		} else {
			m.landscapeBanner(c, monitor, heading)
		}
		if len(m.hosts) == 0 {
			muted(c, locale.T(c, "连接后可在这里切换项目和查看各台主机的状态。"))
		}
		pending := len(items)
		if pending == 0 {
			m.onlyPending = false
		}
		if pending > 0 {
			ui.Row(c).Gap(6).Children(func() {
				if choice(c, locale.T(c, "全部"), !m.onlyPending) {
					m.onlyPending = false
				}
				if choice(c, fmt.Sprintf(locale.T(c, "待处理 %d"), pending), m.onlyPending) {
					m.onlyPending = true
				}
			})
		}
		if m.onlyPending && !workbench {
			m.inboxRows(c, items)
			return
		}
		for _, h := range m.hosts {
			if workbench && m.onlyPending && !h.pendingItem() {
				continue
			}
			title := h.view.Project
			if title == "" {
				title = locale.T(c, "等待主机")
			}
			status, col := locale.T(c, h.taskStateLabel()), t.TextMuted
			live := h.view.State == "running" || h.view.State == "planning"
			needsAction := h.attention()
			switch {
			case h.problem != "" || h.expired:
				status, col, live = locale.T(c, "离线"), t.Danger, false
			case h.rechecking:
				status, col, live = locale.T(c, "连接中"), t.TextMuted, false
			case h.hasApproval():
				status, col, live = locale.T(c, "工具审批"), t.Warning, false
			case status == "":
				status = locale.T(c, "连接中")
			case h.view.State == "failed" || h.view.State == "blocked":
				col = t.Danger
			case needsAction:
				col = t.Warning
			case live:
				col = t.Accent
			case h.view.State == "kept":
				col = t.Success
			}
			b := assets.Control(c).Key(h).Label(h.client.Endpoint).Padding(14).Radius(13).Background(t.Surface).Border(1, t.Border).Disabled(m.waiting)
			if m.selected == h || h.pendingItem() {
				b.Border(1, col.Alpha(.52))
			}
			if b.Hovered() {
				b.Background(t.SurfaceHover)
			}
			b.Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(11).Children(func() {
					ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(32, 32).Radius(9).Background(col.Alpha(.095)).Center().Children(func() { assets.PressIcon(c, b, monitor).TextColor(col) })
						ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
							ui.Text(c, title).SingleLine().FontWeight(600).FontSize(15)
							name := routeLabel(h.client.ActiveEndpoint())
							if workbench {
								name = h.shortHost()
							}
							h.connectionLine(c, name, 12)
						})
						assets.Change(c, ui.Column(c).MaxWidth(105).Clip(), status).Children(func() { tag(c, status, col) })
					})
					if workbench || h.problem != "" || h.expired || h.rechecking {
						return
					}
					if h.unseenPosition() {
						ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
							assets.Symbol(c, devices).TextColor(t.Accent)
							ui.Text(c, locale.T(c, "从桌面接续")+" · "+positionTitle(c, *h.view.Work.Position, h.view.Work)).TextColor(t.Accent).FontSize(13).SingleLine().Shrink(1)
						})
					}
					if fullAccess(h) && h.view.Work.Offer != nil {
						ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
							assets.Symbol(c, monitor).TextColor(t.Accent)
							ui.Text(c, locale.T(c, "接收桌面草稿")).TextColor(t.Accent).FontSize(13).SingleLine().Shrink(1)
						})
					}
					if h.view.Goal != "" {
						ui.Text(c, h.view.Goal).FontSize(14).LineHeight(1.4).MaxLines(2)
					}
					if h.view.Agent != "" || !h.view.Control {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Text(c, h.view.Agent).SingleLine().FontSize(12).TextColor(t.TextMuted).Grow(1).Basis(0)
							if !h.view.Control {
								tag(c, locale.T(c, "只读"), t.TextMuted)
							}
						})
					}
					if h.hasApproval() {
						ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
							ui.Text(c, h.view.Work.Permission.Title).FontSize(13).TextColor(t.TextMuted).SingleLine().Grow(1).Basis(0)
							assets.TimeLeft(c, h.permissionUntil)
						})
					}
					if live {
						m.liveSteps(c, h)
					}
				})
			})
			if b.Clicked() && !m.waiting {
				if h.pendingItem() {
					m.openPending(h)
				} else {
					m.selectHost(h)
				}
			}
		}
	})
}
func (m *Model) detail(c *ui.Context, h *host) {
	t, v := c.Theme(), h.view
	role := locale.T(c, "只读")
	if v.Control {
		role = locale.T(c, "可执行")
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, v.Project).SingleLine().FontSize(21).Bold().Grow(1)
		if h.problem != "" || h.rechecking || h.expired {
			if h.failures > 0 && !h.expired {
				tag(c, locale.T(c, "离线"), t.TextMuted)
			}
			return
		}
		if v.State != "" {
			tag(c, locale.T(c, h.taskStateLabel()), t.Accent)
		}
		tag(c, role, t.TextMuted)
	})
	h.connectionDetails(c)
	m.showTrust(c, h)
	if h.failures > 0 && !h.expired {
		ui.Column(c).Padding(12).Radius(12).Gap(7).Background(t.SurfaceHover).Children(func() {
			if h.busy {
				ui.Text(c, locale.T(c, "正在连接…")).FontSize(14).TextColor(t.Accent)
				assets.Activity(c, t.Accent)
			} else {
				ui.Text(c, locale.T(c, "已离线，网络恢复后自动重连")).FontSize(14).FontWeight(600)
			}
			if h.notice != "" {
				muted(c, locale.T(c, h.notice))
			}
		})
	} else if h.problem != "" {
		ui.Text(c, locale.T(c, h.problem)).TextColor(t.Danger)
	}
	ui.Row(c).Gap(8).Children(func() {
		if m.button(c, locale.T(c, "刷新"), h.failures > 0, h.busy || h.expired) {
			h.client.NetworkChanged()
			m.poll(h, "")
		}
		if m.button(c, locale.T(c, "断开连接"), false, h.busy) {
			m.remove(h)
		}
	})
	if h.rechecking || h.problem != "" || v.State == "" {
		return
	}
	ui.Column(c).Gap(10).Padding(16).Radius(16).Background(t.Accent.Alpha(.07)).Children(func() {
		ui.Text(c, v.Agent+"  /  "+v.Branch).FontSize(14).Bold()
		m.liveSteps(c, h)
		if v.Goal != "" {
			ui.Text(c, v.Goal).FontSize(16).LineHeight(1.4).Selectable()
		}
		muted(c, locale.T(c, "验证 · ")+v.Verification)
		if len(v.Scope) > 0 {
			muted(c, locale.T(c, "引用 · ")+strings.Join(v.Scope, "，"))
		}
	})
	for i, step := range v.Steps {
		ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
			tag(c, fmt.Sprintf("%02d", i+1), t.Accent)
			ui.Text(c, step.Title).FontSize(14).Grow(1)
			if step.Status != "" {
				muted(c, locale.T(c, label(step.Status)))
			}
		})
	}
	if v.Notice != "" {
		muted(c, v.Notice)
	}
	if h.notice != "" {
		ui.Text(c, locale.T(c, h.notice)).TextColor(t.Accent)
	}
	if v.Tests != "" {
		ui.Text(c, locale.T(c, "测试 · ")+locale.T(c, label(v.Tests))).Bold()
	}
	if len(v.Files) > 0 {
		muted(c, strings.Join(v.Files, "\n"))
	}
	if v.Diff != "" {
		m.diff(c, v.Diff)
	}
	if !v.Control {
		return
	}
	if v.CanPlan {
		ui.Text(c, locale.T(c, "新建个人任务")).Bold()
		ui.TextArea(c, &h.draft).Height(118).Placeholder(locale.T(c, "描述目标和验收条件…"))
		if m.button(c, locale.T(c, "提交给主机规划"), true, h.busy || h.outstanding != nil || strings.TrimSpace(h.draft) == "") {
			m.poll(h, link.Plan)
		}
	}
	m.runControls(c, h)
}
func (m *Model) runControls(c *ui.Context, h *host) {
	v := h.view
	// Keep stop available while a lost start response is being reconciled.
	if h.outstanding != nil && !v.CanCancel {
		return
	}
	if v.CanConfirm || v.CanCancel {
		action, title, hint := link.Confirm, locale.T(c, "确认计划"), locale.T(c, "将由主机的 Agent 执行此计划，可能写入文件、调用外部服务并产生费用。")
		if v.CanCancel {
			action, title, hint = link.Cancel, locale.T(c, "停止任务"), locale.T(c, "将停止当前任务，主机将检查未完成的变更。")
		}
		if h.armed == action {
			ui.Text(c, hint).TextColor(c.Theme().Text)
			ui.Row(c).Gap(10).Children(func() {
				if m.button(c, locale.T(c, "取消"), false, false) {
					h.armed = ""
				}
				submit := locale.T(c, "开始执行")
				if action == link.Cancel {
					submit = locale.T(c, "确认停止")
				}
				if m.button(c, submit, true, h.busy) {
					m.poll(h, action)
				}
			})
		} else if m.button(c, title, true, h.busy) {
			h.armed = action
		}
	}
}

func (h *host) unseenPosition() bool {
	return h.hasPosition() && h.seenPosition != h.view.Work.PositionID
}

// Keep approvals separate from handoffs. Selecting a host never claims a
// draft or approves a request. Reading positions require a fresh snapshot.
func (h *host) pendingItem() bool {
	return len(h.appendInbox(nil)) != 0
}
func (m *Model) openPending(h *host) {
	if items := h.appendInbox(nil); len(items) > 0 {
		m.openInboxItem(items[0])
	}
}

func (h *host) taskStateLabel() string {
	if w := h.view.Work; w != nil && w.Arena != nil {
		a := w.Arena
		if a.Busy {
			if a.Run != nil && a.Run.Record.State == "running" {
				if a.Run.Stage == "review" {
					return "独立复核"
				}
				if a.Run.Prior != nil {
					return "复测并复核"
				}
			}
			return "工程试跑"
		}
		if a.Run != nil {
			if a.Run.Record.State == "failed" && a.Run.Record.Reviewed && !a.Run.Record.Approved {
				return "请求修改"
			}
			switch a.Run.Record.State {
			case "passed":
				return "测试通过"
			case "cancelled":
				return "已取消"
			default:
				return "检查失败"
			}
		}
	}
	if w := h.view.Work; w != nil && w.Loop != nil {
		switch {
		case w.Loop.Active && w.Loop.InspectOnly():
			return "独立复核"
		case w.Loop.Active && w.Loop.CheckOnly:
			return "复测并复核"
		case w.Loop.Active:
			return "自动返修"
		case w.Loop.Pending:
			return "待复核"
		case w.Loop.Remaining > 0:
			return "待审查"
		}
	}
	if w := h.view.Work; w != nil && w.Review != nil {
		r := w.Review
		switch {
		case r.History != nil || r.Inspection != nil && (r.Inspection.Error != "" || r.Inspection.Partial || r.Inspection.Running):
			return "待复核"
		case r.Inspection != nil && len(r.Inspection.Findings) > 0:
			return "待审查"
		case h.view.Tests == "failed":
			return "待复核"
		}
	}
	return label(h.view.State)
}
func (h *host) attention() bool {
	if h.problem != "" || h.expired || h.rechecking || !h.view.Control || !h.client.Expires.IsZero() && !time.Now().Before(h.client.Expires) {
		return false
	}
	return h.hasApproval() || h.taskNeedsAction()
}

func (h *host) backArena() bool {
	if h.tab != task || h.history != "" && h.history != "当前任务" || h.view.Work == nil || h.view.Work.Arena == nil {
		return false
	}
	if h.arenaPanel.Dismiss() {
		return true
	}
	a := h.view.Work.Arena
	if h.arenaScope == "" || h.arenaScope != a.Scope || a.Busy || a.Preview != nil || a.Run != nil || a.Rival != nil {
		return false
	}
	h.arenaScope = ""
	return true
}

// Android delivers Back and Escape together. Consume at most one level,
// and leave the system back action unclaimed on the host list.
func (m *Model) back(c *ui.Context) {
	h := m.selected
	if m.open || m.waiting || h == nil && (!m.pairing || len(m.hosts) == 0 && !m.joinPageOpen()) {
		return
	}
	// The modal owns Escape and Back while a decision is pending.
	if h != nil && (h.pending != nil || h.positionMenu || h.recovery.comparing) {
		return
	}
	if !(c.Shortcut(0, ui.KeyBack) || c.Shortcut(0, ui.KeyEscape)) || c.ShortcutRepeated() {
		return
	}
	switch {
	case m.pairing && m.joinPageOpen():
		m.joinBack()
	case m.pairing || h == nil:
		m.selectHost(nil)
	case h.armed != "":
		h.armed = ""
	case h.panel == "receipt":
		h.panel = "alerts"
		h.focusedTask = ""
	case h.panel == "studio" && h.studio.canvas.open:
		h.studio.canvasBack()
	case h.panel == "studio" && h.studio.files:
		h.studio.backToEditor()
	case h.panel != "":
		h.studio.stopDownload()
		h.panel = ""
		h.tap = nil
	case h.history == "GitHub":
		m.backGitHub(h, m.split)
	case h.backArena():
		return
	case h.focusedTask != "":
		h.focusedTask = ""
	case h.history != "":
		h.history = ""
	case h.tab == task && h.approvalBack != nil:
		m.returnFromApproval(h)
	case h.tab == task && h.resumeHistory != "":
		h.restoreHistory()
	case h.tab == chat && h.formFor().outline.Open:
		h.formFor().outline.Toggle()
	case h.tab == chat && h.formFor().options != "":
		h.formFor().options = ""
	case h.tab == chat && h.formFor().saved != nil:
		h.formFor().resume()
	case h.tab != chat && h.view.Work != nil:
		h.goTo(chat)
	default:
		m.selectHost(nil)
	}
}
