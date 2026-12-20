package companion

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
)

const (
	inboxReceipt = iota
	inboxApproval
	inboxTask
	inboxPool
	inboxPosition
	inboxDraft
)

type inboxItem struct {
	h                 *host
	kind              int
	id, label, detail string
}

func (h *host) taskNeedsAction() bool {
	w := h.view.Work
	return h.view.CanConfirm || w != nil && (w.Conflict || w.Review != nil && (w.Loop == nil || !w.Loop.Active) || h.view.State == "blocked" || h.view.State == "failed")
}

func (h *host) hasApproval() bool {
	return fullAccess(h) && h.view.Work.Permission != nil && time.Now().Before(h.permissionUntil)
}

// Items point to live host state, never to a cached command or draft body.
func (h *host) appendInbox(out []inboxItem) []inboxItem {
	if !fullAccess(h) {
		if h.attention() {
			out = append(out, inboxItem{h, inboxTask, h.view.Version, h.taskStateLabel(), h.view.Goal})
		}
		return out
	}
	w := h.view.Work
	if r := h.outstanding; r != nil && !r.sending {
		out = append(out, inboxItem{h, inboxReceipt, r.Ticket.ID, "核对回执", ""})
	}
	if h.hasApproval() {
		out = append(out, inboxItem{h, inboxApproval, w.Permission.ID, "工具审批", w.Permission.Title})
	}
	if h.taskNeedsAction() {
		label := h.taskStateLabel()
		if w.Conflict {
			label = "请重新核对任务"
		}
		out = append(out, inboxItem{h, inboxTask, w.CurrentTask, label, h.view.Goal})
	}
	if w.Cluster != nil {
		for _, job := range w.Cluster.Tasks {
			if job.Retry {
				out = append(out, inboxItem{h, inboxPool, job.ID, "请重新核对任务", job.Name + " · " + job.Scope})
			}
		}
	}
	if h.unseenPosition() {
		out = append(out, inboxItem{h, inboxPosition, w.PositionID, "跨设备接续", ""})
	}
	if w.Offer != nil {
		out = append(out, inboxItem{h, inboxDraft, w.Offer.ID, "设备草稿", ""})
	}
	return out
}

func (m *Model) inbox() []inboxItem {
	var items []inboxItem
	for _, h := range m.hosts {
		items = h.appendInbox(items)
	}
	slices.SortStableFunc(items, func(a, b inboxItem) int {
		if a.kind == inboxApproval && b.kind == inboxApproval {
			return a.h.permissionUntil.Compare(b.h.permissionUntil)
		}
		return cmp.Compare(a.kind, b.kind)
	})
	return items
}

func (m *Model) openInboxItem(item inboxItem) {
	h := item.h
	if !slices.Contains(m.hosts, h) || !slices.Contains(h.appendInbox(nil), item) {
		return
	}
	m.selectHost(h)
	if !fullAccess(h) {
		return
	}
	switch item.kind {
	case inboxPosition:
		m.checkPosition(h)
	case inboxDraft:
		h.goTo(chat)
		h.formFor().options = ""
	case inboxPool:
		h.goTo(settings)
		h.panel = "pool"
		h.focusedTask = item.id
	default:
		h.goTo(task)
	}
}

var inboxIcons = [...]*ui.SVG{assets.Icon("history"), assets.Icon("key"), assets.Icon("board"), assets.Icon("retry"), assets.Icon("devices"), assets.Icon("compose-note")}

func (m *Model) inboxRows(c *ui.Context, items []inboxItem) {
	t := c.Theme()
	assets.Change(c, ui.Column(c).Gap(7), "inbox").Children(func() {
		for _, item := range items {
			h := item.h
			label := locale.T(c, item.label)
			color := t.Accent
			if item.kind <= inboxApproval || item.kind == inboxPool {
				color = t.Warning
			}
			if item.kind == inboxTask && (h.view.State == "failed" || h.view.State == "blocked") {
				color = t.Danger
			}
			key := fmt.Sprintf("%p/%d/%s", h, item.kind, item.id)
			b := assets.Control(c).Key(key).Label(h.view.Project+" · "+label).Disabled(m.waiting || item.kind == inboxPosition && h.busy).Padding(11, 12).Gap(11).Radius(12).AlignItems(ui.Center).Background(t.Surface).Border(1, t.Border)
			if b.Hovered() || b.Pressed() {
				b.Background(t.SurfaceHover)
			}
			b.Children(func() {
				ui.Box(c).Size(34, 34).Radius(10).Background(color.Alpha(.10)).Center().Children(func() { assets.PressIcon(c, b, inboxIcons[item.kind]).TextColor(color) })
				ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, h.view.Project).FontSize(14).FontWeight(600).Grow(1).Basis(0).SingleLine()
						if item.kind == inboxApproval {
							assets.TimeLeft(c, h.permissionUntil)
						}
					})
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, label).MaxWidthPercent(62).FontSize(12).FontWeight(500).TextColor(color).SingleLine()
						ui.Text(c, routeLabel(h.client.ActiveEndpoint())).FontSize(12).TextColor(t.TextMuted).SingleLine().Basis(0).Grow(1)
					})
					if item.detail != "" {
						ui.Text(c, item.detail).FontSize(13).TextColor(t.TextMuted).SingleLine()
					}
				})
				assets.Inline(c, nextIcon).TextColor(t.TextMuted)
			})
			if b.Clicked() {
				m.openInboxItem(item)
				return
			}
		}
	})
}
