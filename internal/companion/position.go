package companion

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

type readingState struct {
	secondReviewer, chooseForReport string
	timelineRow, reviewer           string
	timelineOpen, reviewerOpen      bool
	changes                         changeNavigation
	chatPoint, patchPoint           assets.ReadingPoint
	positionMenu                    bool
	checkingPosition, seenPosition  string
	jumpPatch                       *link.Position
	patchPage                       int
	patchStamp                      string
	patchRound                      bool
	runSequence                     int
}

func (h *host) readingPosition() link.Position {
	w := h.view.Work
	if !fullAccess(h) || !w.SupportsPositions || h.panel != "" || h.pending != nil {
		return link.Position{}
	}
	switch h.tab {
	case chat:
		if !w.Ready && !w.Waiting || h.view.State == "failed" || h.view.State == "cancelled" {
			return link.Position{}
		}
		p := link.Position{Kind: "chat", Target: w.Conversation()}
		i := h.chatPoint.Visible - 1
		if i < 0 || i >= len(w.Messages) {
			i = len(w.Messages) - 1
		}
		if i >= 0 && w.Messages[i].Pending {
			i--
		}
		if i >= 0 {
			p.Stamp = w.Messages[i].Anchor
		}
		return p
	case task:
		switch h.history {
		case "协作板":
			return link.Position{Kind: "board", Target: h.focusedTask}
		case "交付物":
			return link.Position{Kind: "delivery", Target: h.focusedTask}
		case "", "当前任务":
		default:
			return link.Position{}
		}
		if w.Permission != nil {
			if time.Now().Before(h.permissionUntil) {
				return link.Position{Kind: "tool", Target: w.Permission.ID}
			}
			return link.Position{}
		}
		if h.view.CanConfirm {
			return link.Position{Kind: "plan", Target: w.CurrentTask, Stamp: w.PlanID}
		}
		if r := w.Review; r != nil && r.PatchID == h.patchStamp && h.round == h.patchRound && h.patchPoint.Visible > 0 {
			return link.Position{Kind: "diff", Target: w.CurrentTask, Stamp: r.PatchID, RoundOnly: h.round, Page: h.patchPage, Line: h.patchPoint.Visible}
		}
		return link.Position{Kind: "task", Target: w.CurrentTask}
	}
	return link.Position{}
}

func (h *host) hasPosition() bool {
	w := h.view.Work
	return fullAccess(h) && w.SupportsPositions && w.PositionID != "" && w.Position != nil && w.Position.Matches(w)
}

func positionTitle(c *ui.Context, p link.Position, w *link.Workbench) string {
	name := locale.T(c, p.Label())
	switch p.Kind {
	case "board", "delivery":
		for _, r := range w.Tasks {
			if r.ID == p.Target {
				return name + " · " + r.Goal
			}
		}
	case "diff":
		return name + " · " + fmt.Sprintf(locale.T(c, "第 %d 页 · 第 %d 行"), p.Page, p.Line)
	case "chat":
		for i, msg := range w.Messages {
			if msg.Anchor == p.Stamp && p.Stamp != "" {
				return fmt.Sprintf("%s · #%d", name, w.MessageBase+i+1)
			}
		}
	}
	return name
}

// Resolve again on tap. A stale cached snapshot must not reopen an old
// permission or silently replace it with a different job.
func (m *Model) checkPosition(h *host) {
	if h.busy || !h.hasPosition() || h.pending != nil {
		return
	}
	h.positionMenu = false
	h.checkingPosition = h.view.Work.PositionID
	m.poll(h, "")
}

func (h *host) resumePosition(id string) bool {
	if !h.hasPosition() || h.view.Work.PositionID != id || h.pending != nil {
		return false
	}
	if !h.openReading(*h.view.Work.Position) {
		return false
	}
	h.seenPosition = id
	return true
}

func (h *host) openReading(p link.Position) bool {
	w := h.view.Work
	if p.Kind == "tool" && !time.Now().Before(h.permissionUntil) {
		return false
	}
	if p.Kind == "plan" && !h.view.CanConfirm {
		return false
	}
	if p.Kind == "diff" && (w.Permission != nil || w.Conflict) {
		return false
	}
	switch p.Kind {
	case "chat":
		h.goTo(chat)
		f := h.formFor()
		f.options, f.search = "", ""
		for i, msg := range w.Messages {
			if msg.Anchor == p.Stamp && p.Stamp != "" {
				h.chatPoint.Jump = i + 1
				break
			}
		}
	case "board", "delivery":
		h.goTo(task)
		h.history, h.focusedTask = "协作板", p.Target
		if p.Kind == "delivery" {
			h.history = "交付物"
		}
	case "diff":
		h.goTo(task)
		h.round = p.RoundOnly
		h.jumpPatch = &p
		h.diffView = pageView{}
	case "tool":
		h.openApproval(false)
	case "task", "plan":
		h.goTo(task)
	default:
		return false
	}
	h.runSequence++
	return true
}

func (m *Model) positionRow(c *ui.Context, h *host) {
	if !h.hasPosition() || h.seenPosition == h.view.Work.PositionID || h.panel != "" || h.history == "GitHub" {
		return
	}
	w, t := h.view.Work, c.Theme()
	_, height := viewport(c)
	if height < 400 || w.Permission != nil && w.Position.Kind != "tool" {
		return
	}
	assets.Change(c, ui.Row(c).AlignItems(ui.Center).Padding(0, 8).Background(t.Accent.Alpha(.075)), w.PositionID).Children(func() {
		label := locale.T(c, "从桌面接续")
		b := assets.Control(c).Label(label).MinHeight(48).Gap(9).AlignItems(ui.Center).Grow(1).Basis(0).Disabled(h.busy)
		b.Children(func() {
			ui.Box(c).Size(30, 30).Radius(9).Center().Background(t.Surface).Children(func() { assets.PressIcon(c, b, monitor).TextColor(t.Accent) })
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				ui.Text(c, label).SingleLine().FontSize(13).FontWeight(600).TextColor(t.Accent)
				ui.Text(c, positionTitle(c, *w.Position, w)).SingleLine().FontSize(12).TextColor(t.TextMuted)
			})
			if h.checkingPosition != "" {
				assets.Spin(c, assets.Symbol(c, reload).TextColor(t.Accent), true)
			} else {
				assets.Inline(c, nextIcon).TextColor(t.Accent)
			}
		})
		if b.Clicked() {
			m.checkPosition(h)
		}
		if glyph(c, xmark, locale.T(c, "关闭"), false, false) {
			h.seenPosition = w.PositionID
		}
	})
}

func (m *Model) positionsDialog(c *ui.Context, h *host) {
	w := h.view.Work
	if !h.positionMenu || !fullAccess(h) || !w.SupportsPositions || h.pending != nil {
		h.positionMenu = false
		return
	}
	ui.DialogBase(c, &h.positionMenu, func(bg, panel ui.Element) {
		if bg.OverlayShortcut(0, ui.KeyBack) {
			h.positionMenu = false
			return
		}
		assets.Enter(c, panel)
		width, height := dialogArea(c, bg)
		bg.Background(ui.RGBA(8, 20, 24, .36))
		pad := float32(12)
		if height < 420 {
			pad = 6
		}
		panel.Width(min(420, width-20)).MaxHeight(height - 16).Radius(15).Padding(pad).Background(c.Theme().Surface).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
				assets.Heading(c, devices).TextColor(c.Theme().Accent)
				ui.Text(c, locale.T(c, "跨设备接续")).FontWeight(600).FontSize(16).Grow(1).Basis(0)
				if glyph(c, xmark, locale.T(c, "关闭"), false, false) {
					h.positionMenu = false
				}
			})
			ui.Scroll(c).Shrink(1).Children(func() {
				ui.Column(c).Gap(pad * .65).Padding(3).Children(func() {
					muted(c, hostIdentity(h))
					if h.hasPosition() {
						card(c, func() {
							muted(c, positionTitle(c, *w.Position, w))
							if gitActionRow(c, monitor, locale.T(c, "从桌面接续"), h.busy) {
								m.checkPosition(h)
							}
						})
					}
					p := h.readingPosition()
					if p.Matches(w) {
						card(c, func() {
							muted(c, positionTitle(c, p, w))
							if gitActionRow(c, devices, locale.T(c, "发送位置到桌面"), h.busy) {
								h.positionMenu = false
								m.issue(h, link.Operation{Kind: "position", Confirmed: true, Position: &p})
							}
						})
						muted(c, locale.T(c, "仅发送阅读位置，不发送草稿或审批决定。"))
					} else {
						muted(c, locale.T(c, "此位置不在同步范围内"))
					}
				})
			})
		})
	})
}
