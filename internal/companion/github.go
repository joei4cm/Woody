package companion

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"woody/internal/link"
)

// Each host owns its drafts. Only status reads are polled, never an action
// whose receipt might have been lost.
type hubState struct {
	jumpPull                                                bool
	returnHistory                                           string
	trips                                                   map[string]*trip
	view                                                    link.GitHubView
	sending, detail, discard                                bool
	next                                                    time.Time
	problem, filter, tab, creating, submitted, submittedKey string
	jump                                                    int
	drafts                                                  map[string]*hubDraft
}
type hubDraft struct {
	checked                                         []bool
	title, body, base, mode, reader, feedback, test string
	draft, fallback                                 bool
	jobs                                            []link.Assignment
}

func (v *hubState) key() string {
	if v.creating != "" {
		return v.creating
	}
	return fmt.Sprintf("%t/%d/%s/%s/%s/%s", v.view.Issues, v.view.Item.Number, v.view.Commit, v.view.Phase, v.view.Tree, v.view.RunID)
}
func (g *hubState) form() *hubDraft {
	if g.drafts == nil {
		g.drafts = map[string]*hubDraft{}
	}
	k := g.key()
	if g.drafts[k] == nil {
		v := g.view
		f := &hubDraft{checked: make([]bool, len(v.Evidence)), mode: "comment", base: v.Base}
		if g.creating == "" {
			f.jobs = slices.Clone(v.Jobs)
			f.feedback, f.test = v.Feedback, v.Test
			if v.Issues {
				f.title = v.Item.Title
				f.body = fmt.Sprintf("Closes #%d\n\n`%s` ✓", v.Item.Number, v.Test)
			} else {
				f.body = v.Draft
			}
			if len(v.Readers) > 0 {
				f.reader = v.Readers[0].ID
			}
		}
		g.drafts[k] = f
	}
	return g.drafts[k]
}
func (h *host) enterGitHub(jump int) {
	h.history = "GitHub"
	h.armed = ""
	h.pending = nil
	if h.hub == nil {
		h.hub = &hubState{}
	}
	h.hub.jumpPull = false
	h.hub.returnHistory = ""
	h.hub.jump = jump
	h.hub.next = time.Time{}
}
func (h *host) leaveGitHub() {
	if h.hub != nil && h.history == "GitHub" {
		h.hub.discard = true
	}
}
func (g *hubState) locked() bool { return g.sending || g.view.Busy || g.view.Preview != "" }
func (m *Model) hubAction(h *host, act string, n int) {
	m.exchange(h, link.GitHubRequest{Action: act, Number: n})
}
func (m *Model) exchange(h *host, q link.GitHubRequest) {
	g := h.hub
	if g == nil || g.sending || h.expired || h.view.Work == nil || !h.view.Work.GitHub {
		return
	}
	if q.Action != "" {
		q.Revision = g.view.Revision
	}
	if (q.Action == "allow" || q.Action == "deny") && !h.reserveApproval(&q) {
		return
	}
	if q.Action == "confirm" {
		ticket, ok := h.reserveWrite("github")
		if !ok {
			return
		}
		q.Ticket = ticket
		g.submitted, g.submittedKey = g.view.Preview, g.key()
	}
	g.sending = true
	client := h.client
	go func() {
		v, e := client.GitHub(context.Background(), q)
		m.mu.Lock()
		defer func() { m.mu.Unlock(); m.refresh() }()
		if q.Ticket != nil && slices.Contains(m.hosts, h) {
			h.finishWrite(q.Ticket, e)
			h.next = time.Time{}
		}
		if h.hub != g || !slices.Contains(m.hosts, h) {
			return
		}
		g.sending = false
		g.next = time.Now().Add(time.Second)
		if e != nil {
			if errors.Is(e, link.ErrAccess) {
				h.expired = true
				m.forgetPhone(h)
				h.view = link.Snapshot{}
				h.desk = desk{}
				h.problem = e.Error()
				return
			}
			g.submitted = ""
			g.problem = e.Error()
			if errors.Is(e, link.ErrNetwork) && q.Action != "" {
				g.problem = "请求结果未知，请核对最新状态后再操作"
				if q.Ticket != nil {
					g.problem = ""
				} // Receipt bar survives tab changes.
			}
			if q.Action != "" {
				g.view.Preview = ""
				g.next = time.Time{}
				g.discard = true
			}
			return
		}
		m.cleanupTrips(g.trips, v.Jobs)
		if v.Busy || q.Action != "" && q.Action != "dismiss" {
			g.problem = ""
		}
		if v.Busy {
			// Retain the previous selection while a read runs. Confirmations
			// disappear immediately after consumption, including during reconnect.
			g.view = v
			return
		}
		g.view = v
		if v.Preview != "" {
			return
		}
		if g.discard {
			g.discard = false
		}
		if v.Error != "" {
			g.submitted = ""
			return
		}
		if g.submitted != "" {
			switch g.submitted {
			case "review":
				g.tab = "discussion"
				g.form().body = v.Draft
				g.form().mode = "comment"
			case "run", "shelve":
				g.tab = ""
			default:
				if g.drafts != nil {
					delete(g.drafts, g.submittedKey)
				}
				g.creating = ""
				g.tab = ""
			}
			g.submitted = ""
		}
		if v.Item.Number > 0 {
			g.detail = true
		} else if g.creating == "" {
			g.detail = false
		}
		if v.Feedback != "" && v.Issues && g.form().feedback == "" {
			g.form().feedback = v.Feedback
		}
	}()
}
