package companion

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

// No prompt, GitHub body or capability is kept with a receipt. Never
// reconstruct a command from this record, including after a cold start.
type writeRecord struct {
	Ticket            link.WriteTicket
	Kind, Task, State string
	Round             int
	sending           bool
}

func trackedWrite(cmd link.Command) string {
	if cmd.Action == link.Confirm || cmd.Action == link.Plan {
		return cmd.Action
	}
	if cmd.Op != nil {
		switch cmd.Op.Kind {
		case "lend", "steer", "workflow", "learning", "arena", "allowOnce", "denyOnce", "send", "discuss", "branch", "aside", "inspectReview", "keep", "revert", "partial", "previous", "reviewLoop", "retryInspection", "recheckLoop", "revise", "team", "resolve", "protectEdits", "retest":
			return cmd.Op.Kind
		}
	}
	return ""
}

func (h *host) reserveApproval(q *link.GitHubRequest) bool {
	if q.Body == "" || !fullAccess(h) {
		return false
	}
	var kind string
	switch q.Action {
	case "allow", "peer-allow":
		kind = "allowOnce"
	case "deny", "peer-deny":
		kind = "denyOnce"
	default:
		return false
	}
	t, ok := h.reserveWrite(kind)
	q.Ticket = t
	return ok
}

func (h *host) reserveWrite(kind string) (*link.WriteTicket, bool) {
	if h.outstanding != nil {
		return nil, false
	}
	if h.view.Receipt == nil || h.view.Work == nil {
		return nil, true
	} // older hosts
	if !fullAccess(h) {
		return nil, false
	}
	w := h.view.Work
	t := link.WriteTicket{Sequence: max(h.view.Receipt.Sequence, h.receiptFloor) + 1, ID: rand.Text()}
	r := &writeRecord{Ticket: t, Kind: kind, Task: w.CurrentTask, sending: true}
	if w.Review != nil {
		r.Round = w.Review.Round
	}
	h.outstanding = r
	if !h.writePhone() {
		h.outstanding = nil
		h.notice = "无法保存接续进度"
		return nil, false
	}
	return &t, true
}

func (h *host) observeReceipt() {
	if h.view.Receipt == nil && fullAccess(h) && h.outstanding != nil {
		h.outstanding.State = link.Uncertain
	}
	if h.view.Receipt == nil || !fullAccess(h) {
		return
	}
	v := h.view.Receipt
	h.receiptFloor = max(h.receiptFloor, v.Sequence)
	r := h.outstanding
	if r == nil {
		return
	}
	if v.WriteTicket == r.Ticket {
		r.State = v.State
	} else if v.Sequence >= r.Ticket.Sequence {
		r.State = link.Uncertain
	}
}

func (h *host) finishWrite(t *link.WriteTicket, err error) {
	r := h.outstanding
	if r == nil || r.Ticket != *t {
		return
	}
	r.sending = false
	if !errors.Is(err, link.ErrNetwork) {
		if err == nil {
			h.receiptFloor = max(h.receiptFloor, t.Sequence)
		}
		h.outstanding = nil
	}
	h.writePhone()
}

// Checking a missing receipt closes the slot before a delayed original
// can arrive. The request contains the identifier only, never the payload.
func (m *Model) checkReceipt(h *host) {
	r := h.outstanding
	if r == nil || r.sending || h.busy || h.checkingReceipt || !fullAccess(h) || h.view.Receipt == nil {
		return
	}
	h.checkingReceipt = true
	cmd := link.Command{Action: link.CheckReceipt, Ticket: &r.Ticket}
	go func() {
		err := h.client.Send(context.Background(), cmd)
		m.mu.Lock()
		h.checkingReceipt = false
		if h.outstanding == r {
			if err != nil {
				h.notice = err.Error()
			}
			h.next = time.Time{}
		}
		m.mu.Unlock()
		m.refresh()
	}()
}

func (m *Model) receiptBar(c *ui.Context, h *host) {
	r := h.outstanding
	if r == nil || r.sending || !fullAccess(h) {
		return
	}
	status, action := "请求结果未知，请核对最新状态后再操作", "核对回执"
	color := c.Theme().Warning
	if r.State != "" {
		action = "已核对"
		if r.State == link.Admitted {
			status = "主机已接收操作"
			color = c.Theme().Accent
		}
		if r.State == link.NotAccepted {
			status = "主机未接收操作"
		}
	}
	kind := link.Actions[r.Kind]
	switch r.Kind {
	case "pool-retry":
		kind = "确认执行"
	case "github":
		kind = "GitHub"
	case link.Confirm:
		kind = "确认执行"
	case link.Plan:
		kind = "提交计划"
	}
	assets.Enter(c, ui.Row(c)).Padding(0, 10).Gap(8).AlignItems(ui.Center).Background(color.Alpha(.08)).Children(func() {
		title := locale.T(c, kind)
		if r.Round > 0 {
			title += " · " + fmt.Sprintf(locale.T(c, "第 %d 轮审查"), r.Round)
		}
		ui.Column(c).Grow(1).Basis(0).Children(func() {
			ui.Text(c, title).FontSize(12).TextColor(color).SingleLine().Tooltip(r.Task)
			ui.Text(c, locale.T(c, status)).FontSize(12)
		})
		if m.button(c, locale.T(c, action), r.State == "", h.busy || h.checkingReceipt) {
			if r.State == "" {
				m.checkReceipt(h)
				return
			}
			h.outstanding = nil
			if !h.writePhone() {
				h.outstanding = r
				h.notice = "无法保存接续进度"
				return
			}
			h.notice = ""
		}
	})
}
