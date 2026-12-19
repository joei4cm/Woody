package companion

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/redact"
)

func (h *host) canOfferDraft(f *compose) bool {
	if !fullAccess(h) || h.busy {
		return false
	}
	w := h.view.Work
	return w.DraftInbox == "ready" && w.Ready && w.Member != "" && !w.InRoom && !w.Waiting && !w.Conflict && f.saved == nil && strings.TrimSpace(f.text) != "" && len(f.text) <= link.DraftLimit
}

// A handoff is a local copy of the visible task goal. No operation, prior
// messages, test output, file selection or permission crosses hosts.
type handoff struct {
	record                                                          string
	from, to                                                        *host
	version, revision, scope, goal, project, member, sourceRevision string
}

func fullAccess(h *host) bool {
	return h != nil && !h.rechecking && h.problem == "" && !h.expired && (h.client.Expires.IsZero() || time.Now().Before(h.client.Expires)) && h.view.Control && h.view.Work != nil
}

func canReceive(h *host) bool {
	if !fullAccess(h) {
		return false
	}
	w := h.view.Work
	if !w.Ready || w.InRoom || w.Member == "" || !w.CanChat || w.Waiting || w.Asking || w.Calling || w.Conflict || w.HasDraft || h.pending != nil || h.armed != "" {
		return false
	}
	f := h.forms[scope(w)]
	return f == nil || (f.text == "" && f.saved == nil && f.quote == "" && f.path == "" && f.attachment == "" && f.target == "" && f.mode == "ask" && f.route.Node == "" && f.consult == nil)
}

func previewHandoff(src, dst *host, record string) handoff {
	if !fullAccess(src) || src == dst || !canReceive(dst) {
		return handoff{}
	}
	goal := src.view.Goal
	if record != "" {
		goal = ""
		for _, r := range src.view.Work.Tasks {
			if r.ID == record {
				goal = r.Goal
				break
			}
		}
	}
	if strings.TrimSpace(goal) == "" {
		return handoff{}
	}
	w := dst.view.Work
	return handoff{
		from: src, to: dst, version: src.view.Version, sourceRevision: src.view.Work.Revision,
		revision: w.Revision, scope: scope(w), member: findMember(w, w.Member).Name,
		project: dst.view.Project, goal: redact.New(nil, "").String(goal), record: record,
	}
}

func (m *Model) stageHandoff(p handoff) bool {
	if p.to == nil || m.selected != p.from || m.waiting || !slices.Contains(m.hosts, p.from) || !slices.Contains(m.hosts, p.to) || previewHandoff(p.from, p.to, p.record) != p {
		return false
	}
	f := p.to.formFor()
	f.text = p.goal
	f.options = ""
	m.selectHost(p.to)
	p.to.goTo(chat)
	m.panels.Input.Hidden = false
	return true
}

func (m *Model) handoffPicker(c *ui.Context, h *host, record string) bool {
	if len(m.hosts) < 2 || !fullAccess(h) || record == "" && h.view.Goal == "" {
		return false
	}
	panel := ui.Column(c).Key(h).Gap(8)
	state := ui.Local(panel, "copy-goal/"+record, func() handoff { return handoff{} })
	open := state.from != nil
	panel.Children(func() {
		if state.from == nil {
			if gitActionRow(c, devices, locale.T(c, "在另一台主机起草"), m.waiting) {
				h.armed = ""
				state.from = h
			}
			return
		}
		assets.Enter(c, ui.Column(c).Gap(10).Radius(12).Background(c.Theme().Background).Padding(14)).Children(func() {
			muted(c, locale.T(c, "仅复制目标到空白对话草稿，不会发送。"))
			if state.to == nil {
				for _, dst := range m.hosts {
					if dst == h {
						continue
					}
					name := dst.view.Project + " · " + strings.TrimPrefix(dst.client.ActiveEndpoint(), "https://")
					if !canReceive(dst) {
						why := locale.T(c, "会话草稿")
						switch {
						case dst.problem != "" || dst.expired:
							why = locale.T(c, "离线")
						case !fullAccess(dst):
							why = locale.T(c, "只读")
						case !dst.view.Work.Ready:
							why = locale.T(c, "先处理当前任务")
						case dst.view.Work.InRoom || !dst.view.Work.CanChat:
							why = locale.T(c, "选择成员")
						}
						muted(c, name+" · "+why)
						continue
					}
					if m.button(c, name, false, false) {
						*state = previewHandoff(h, dst, record)
					}
				}
			} else if previewHandoff(h, state.to, record) != *state {
				muted(c, locale.T(c, "主机状态已更新，请重新核对"))
			} else {
				ui.Text(c, state.project+" · "+state.member).FontWeight(600)
				muted(c, state.to.client.ActiveEndpoint())
				ui.Text(c, state.goal).LineHeight(1.4)
				if m.button(c, locale.T(c, "前往对话"), true, m.waiting) {
					m.stageHandoff(*state)
					*state = handoff{}
				}
			}
			if m.button(c, locale.T(c, "取消"), false, false) {
				*state = handoff{}
			}
		})
	})
	return open || state.from != nil
}
