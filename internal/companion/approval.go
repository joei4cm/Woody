package companion

import (
	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

// A host-local navigation hint, never an operation or an approval token.
// Returning must not reopen a confirmation or restore an earlier draft.
type approvalOrigin struct {
	inbox, alerts, studio bool
	tab                   int
	history, record       string
}

func (a approvalOrigin) label() string {
	switch {
	case a.inbox:
		return "工作中心"
	case a.studio:
		return "工作流"
	case a.alerts:
		return "任务通知"
	case a.history != "":
		return a.history
	default:
		return tabs[a.tab]
	}
}

func (h *host) openApproval(inbox bool) {
	if !inbox && h.tab == task && (h.history == "" || h.history == "当前任务") && h.panel == "" {
		return
	}
	origin := approvalOrigin{inbox: inbox, studio: h.panel == "studio", tab: h.tab, alerts: h.tab == settings && h.panel == "alerts"}
	if h.tab == task && h.history == "GitHub" {
		origin.history = "GitHub"
	} else if h.tab == task && (h.history == "协作板" || h.history == "交付物") {
		origin.history, origin.record = h.history, h.focusedTask
	}
	h.goTo(task)
	h.approvalBack = &origin
}

func (m *Model) returnFromApproval(h *host) {
	a := h.approvalBack
	if a == nil || m.selected != h || h.pending != nil {
		return
	}
	if a.inbox {
		m.selectHost(nil)
		return
	}
	h.goTo(a.tab)
	if a.studio && fullAccess(h) && h.view.Work.Studio != nil {
		h.panel = "studio"
	}
	if a.alerts {
		h.panel = "alerts"
	}
	if a.history == "GitHub" {
		// Re-enter the live hub only. Its normal refresh discards any
		// outstanding preview, and no previous action is replayed.
		if h.hub != nil && fullAccess(h) && h.view.Work.GitHub {
			h.enterGitHub(0)
		}
		return
	}
	if a.history != "" {
		h.resumeHistory, h.resumeRecord = a.history, a.record
		h.restoreHistory()
	}
}

// Pin both the deadline and decisions. An untrusted title or a long tool
// argument may scroll, but cannot move the action targets off the screen.
func (m *Model) permissionCard(c *ui.Context, h *host, req *link.ToolRequest, height float32) {
	t := c.Theme()
	width, _ := viewport(c)
	margin := float32(12)
	if height < 410 {
		margin = 4
	}
	assets.Enter(c, ui.Column(c).Key(req.ID).Grow(1).Basis(0).Margin(margin).Radius(12).Background(t.Background).Border(1, t.Border).Clip()).Children(func() {
		ui.Row(c).Height(48).Padding(0, 12, 0, 6).Gap(6).AlignItems(ui.Center).Children(func() {
			if h.approvalBack != nil {
				if glyph(c, back, locale.T(c, "返回")+" · "+locale.T(c, h.approvalBack.label()), false, false) {
					m.returnFromApproval(h)
				}
			} else {
				ui.Box(c).Padding(0, 5).Children(func() { assets.ApprovalMark(c) })
			}
			ui.Text(c, locale.T(c, "工具审批")).FontSize(15).FontWeight(600).Basis(0).Grow(1).SingleLine()
			assets.ApprovalClock(c, h.permissionUntil)
		})
		line(c)
		ui.Scroll(c).Key(req.ID).Grow(1).Basis(0).Children(func() {
			details := func() {
				goal := h.view.Work.PermissionGoal
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Radius(7).Padding(4, 7).Background(t.SurfacePressed).Children(func() { ui.Text(c, req.Kind).FontSize(12).FontWeight(600).TextColor(t.Accent) })
					if goal == "" {
						ui.Text(c, h.view.Agent).FontSize(13).FontWeight(550).Basis(0).Grow(1)
						goal = h.view.Goal
					}
				})
				if goal != "" {
					ui.Text(c, goal).FontSize(assets.ReadingSize(c, 13)).LineHeight(1.45).TextColor(t.TextMuted).Selectable()
				}
				line(c)
				ui.Text(c, req.Title).FontSize(assets.ReadingSize(c, 15)).FontWeight(600).Selectable()
			}
			input := func() { m.typePicker.Active.ToolInput(c, req.ID, req.Kind, req.Input, true) }
			if width >= 620 && height < 410 {
				ui.Row(c).Padding(8, 12).Gap(12).AlignItems(ui.Start).Children(func() {
					ui.Column(c).Basis(0).Grow(1).Gap(6).Children(details)
					ui.Column(c).Basis(0).Grow(2).Padding(10).Radius(8).Background(t.Surface).Children(input)
				})
			} else {
				ui.Column(c).Padding(14).Gap(10).Children(func() {
					details()
					ui.Column(c).Padding(10).Radius(8).Background(t.Surface).Children(input)
				})
			}
		})
		line(c)
		// Never let a long tool input scroll the destination away.
		if width < 560 {
			ui.Row(c).Padding(6, 12, 0, 12).Children(func() { approvalDestination(c, h) })
		}
		ui.Row(c).AlignItems(ui.Center).Justify(ui.End).Padding(2, 12).Gap(10).Children(func() {
			if width >= 560 {
				approvalDestination(c, h)
			}
			locked := !h.hasApproval() || h.busy || h.outstanding != nil || h.pending != nil || m.selected != h
			for _, kind := range []string{"denyOnce", "allowOnce"} {
				if m.button(c, locale.T(c, link.Actions[kind]), kind == "allowOnce", locked) {
					h.confirm(link.Operation{Kind: kind, Target: req.ID})
				}
			}
		})
	})
}

// Keep the paired name stable across LAN and Tailscale changes. The review
// sheet separately exposes the full endpoint used for this request.
func approvalDestination(c *ui.Context, h *host) {
	t := c.Theme()
	ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(6).Children(func() {
		assets.Inline(c, monitor).TextColor(t.Accent)
		ui.Text(c, h.shortHost()).FontSize(12).FontWeight(600).MaxWidthPercent(42).SingleLine().Tooltip(hostIdentity(h))
		assets.Inline(c, repo).TextColor(t.TextMuted)
		ui.Text(c, h.view.Project).FontSize(12).SingleLine().Grow(1).Basis(0).Tooltip(h.view.Project)
	})
}
