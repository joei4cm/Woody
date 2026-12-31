package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/team"
)

func (m *Model) loanGuidance(c *ui.Context, tasks []link.Activity) {
	d := &m.sharing
	d.guidance.Show(c, tasks, false, false, func(a link.Activity, text string) {
		if err := m.steer(a.Steering, text); err != nil {
			m.toolError = err.Error()
		} else {
			delete(d.guidance, a.ID)
		}
	})
}
func (m *Model) borrowedBatch() bool {
	if m.batch != nil {
		for _, j := range m.batch.Jobs {
			if w, ok := j.Worker.(*poolJob); ok && strings.HasPrefix(w.policy, link.Borrow) {
				return true
			}
		}
	}
	return false
}
func (m *Model) loanAvailable() bool {
	if m.thread().borrowed != "" {
		return true
	}
	if p := m.sharing.pool; p != nil {
		for _, n := range p.machines() {
			if n.Online && !n.Incoming && n.Loan != nil {
				return true
			}
		}
	}
	return false
}
func (m *Model) usingLoan() bool {
	_, group := m.activeWorkgroup()
	t := m.thread()
	return t.mode == executeMode && !m.inRoom && !(group && m.dispatchWorkgroup) && t.borrowed != ""
}
func (m *Model) loanRoute(c *ui.Context, p paint) bool {
	t := m.thread()
	_, group := m.activeWorkgroup()
	if t.mode != executeMode || m.inRoom || group && m.dispatchWorkgroup {
		return false
	}
	opts := []option{{"", locale.T(c, "本地工作区")}}
	if pool := m.sharing.pool; pool != nil {
		for _, n := range pool.machines() {
			if a := n.Loan; !n.Incoming && a != nil && n.Online {
				opts = append(opts, option{link.Borrow + n.Node + "/" + a.ID, a.Name + " @ " + n.Name + " · " + n.Node[:min(6, len(n.Node))]})
			}
		}
	}
	if len(opts) == 1 && t.borrowed == "" {
		return false
	}
	selected := ""
	for _, o := range opts {
		if o.key == t.borrowed {
			selected = o.label
		}
	}
	if selected == "" {
		opts = append(opts, option{t.borrowed, locale.T(c, "离线")})
	}
	ui.Row(c).AlignItems(ui.Center).Gap(7).Padding(4, 2).Children(func() {
		assets.Inline(c, iconDevices).TextColor(p.brand)
		choose(c, t.borrowed, opts, func(id string) { t.borrowed = id })
		if t.borrowed != "" {
			label := locale.T(c, "工作范围")
			assets.Field(c, &t.borrowPath, 30).Grow(1).Basis(0).FontSize(13).Label(label).Placeholder(label + "  ·  src/")
		}
	})
	if t.borrowed != "" && (t.reply != "" || t.extraText != "" || t.input != nil || len(t.attachments) != 0 || t.proposal != "") {
		ui.Text(c, locale.T(c, "请先处理主机的未发送草稿和引用")).FontSize(12).TextColor(p.amber)
	}
	if t.borrowed != "" {
		assets.Change(c, ui.Text(c, locale.T(c, assets.LoanNotice)), t.borrowed).TextColor(p.ink2).FontSize(12)
	}
	return t.borrowed != ""
}
func (m *Model) canBorrow() bool {
	t := m.thread()
	if !m.canSwitchRepo() || m.sharing.pool == nil {
		return false
	}
	available := false
	for _, n := range m.sharing.pool.machines() {
		if n.Online && !n.Incoming && n.Loan != nil && link.Borrow+n.Node+"/"+n.Loan.ID == t.borrowed {
			available = true
			break
		}
	}
	return available && strings.TrimSpace(m.draft) != "" && strings.TrimSpace(t.borrowPath) != "" && t.input == nil && len(t.attachments) == 0 && t.reply == "" && t.extraText == "" && t.proposal == ""
}
func (m *Model) submitLoan() {
	if !m.usingLoan() || !m.canBorrow() {
		return
	}
	t := m.thread()
	j := team.Job{Member: m.selectedID, Goal: strings.TrimSpace(m.draft), Scope: strings.TrimRight(strings.TrimSpace(t.borrowPath), "/")}
	if j.Member == "" {
		j.Member = "remote"
	}
	if !strings.HasPrefix(t.borrowed, link.Borrow) {
		return
	}
	if e := m.poolJob(&j, t.borrowed, "git"); e != nil {
		m.toolError = e.Error()
		return
	}
	if m.startTask(&team.Batch{Relay: true, Jobs: []team.Job{j}}, j.Goal, "", nil, true) {
		t.borrowed, t.borrowPath, m.draft = "", "", ""
	}
}
