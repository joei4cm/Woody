package companion

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

func (m *Model) gitIssue(c *ui.Context, h *host) {
	g := h.hub
	v := g.view
	if v.Busy {
		activities(c, h.view.Work.Cluster)
		if x := h.view.Work.Cluster; x != nil {
			m.loanGuidance(c, h, x)
		}
	}
	f := g.form()
	if g.tab == "link" {
		m.gitCreate(c, h, "link")
		return
	}
	hubTitle(c, v)
	reviewing := v.Phase == "reviewing" || v.Phase == "committed"
	closed := v.Phase == "merged" || v.State != "open"
	section(c, "ticket"+g.key(), func() {
		if v.Pull > 0 && m.button(c, fmt.Sprintf("PR #%d  →", v.Pull), false, g.locked()) {
			g.tab = ""
			m.hubAction(h, "pull", v.Pull)
		}
		if v.Summary != "" {
			m.typePicker.Active.Monospace(ui.Text(c, v.Summary).FontSize(12)).Selectable()
		}
		if reviewing || v.Phase == "pushed" {
			tag(c, "✓  "+locale.T(c, "测试通过"), c.Theme().Success)
			if len(v.Evidence) == 0 {
				muted(c, v.Test)
			}
			showEvidence(c, v, f.checked)
			if v.Patch != "" {
				m.pagedDiff(c, h, "issue", v.Tree, v.Patch, v.DiffPages)
			}
			return
		}
		if v.Body != "" {
			m.typePicker.Active.Answer(c, v.Body, false)
		}
		if closed {
			muted(c, v.State)
			return
		}
		if len(v.Writers) == 0 {
			muted(c, locale.T(c, "请先配置可执行的 Pal。"))
			return
		}
		if f.feedback != "" || v.Repair || v.Pull != 0 {
			muted(c, "CI  /  "+locale.T(c, "审查返修"))
			ui.TextArea(c, &f.feedback).Height(116)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			title(c, locale.T(c, "手动分工"))
			ui.Box(c).Grow(1)
			if glyph(c, add, locale.T(c, "添加子任务"), false, len(f.jobs) >= 6 || g.locked()) {
				f.jobs = append(f.jobs, link.Assignment{Member: v.Writers[len(f.jobs)%len(v.Writers)].ID})
			}
		})
		for i := range f.jobs {
			j := &f.jobs[i]
			ui.Column(c.Key(i)).Radius(10).Padding(10).Background(c.Theme().Background).Gap(7).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					tag(c, fmt.Sprintf("%02d", i+1), c.Theme().Accent)
					ui.Column(c).Grow(1).Basis(0).Children(func() { hubPicker(c, v.Writers, &j.Member) })
					if i > 0 && i == len(f.jobs)-1 && glyph(c, xmark, locale.T(c, "移除末项"), false, false) {
						f.jobs = f.jobs[:i]
					}
				})
				ui.TextInput(c, &j.Scope).Height(48).Label(fmt.Sprintf("Scope %d", i+1)).Placeholder(locale.T(c, "工作范围") + "   ·   src/ui/").Capitalize(ui.CapitalizeNone).Autocorrect(false)
				ui.TextArea(c, &j.Goal).Height(54).Label(fmt.Sprintf("Goal %d", i+1)).Placeholder(locale.T(c, "任务目标"))
				muted(c, locale.T(c, "验收标准"))
				ui.TextArea(c, &j.Criteria).Height(54).Label(locale.T(c, "验收标准")).Placeholder(locale.T(c, "验收标准，每行一项"))
				if i > 0 {
					ui.Checkbox(c, &j.After, locale.T(c, "依赖上一步"))
				}
				m.destinationPicker(c, h, j, false)
			})
		}
		if v.Fallback {
			ui.Checkbox(c, &f.fallback, locale.T(c, "自动切换"))
		}
		muted(c, locale.T(c, "测试命令")+"  "+v.Directory)
		options := []string{v.Test}
		for _, cmd := range []string{"go test .", "go test ./..."} {
			if cmd != v.Test {
				options = append(options, cmd)
			}
		}
		pick(c, &f.test, options, options, v.Test)
	})
	if closed {
		return
	}
	hubBar(c, func() {
		if v.Phase == "reviewing" && m.button(c, locale.T(c, "撤销改动"), false, g.locked()) {
			m.hubAction(h, "shelve", 0)
		}
		if !reviewing && v.Phase != "pushed" {
			ui.Text(c, fmt.Sprintf("Agent  ·  %02d    ›    Worktree", len(f.jobs))).FontSize(12).SingleLine().TextColor(c.Theme().TextMuted).Grow(1).Basis(0)
		} else {
			ui.Box(c).Grow(1)
		}
		switch {
		case reviewing:
			if m.button(c, locale.T(c, "提交并推送"), true, g.locked() || v.Error != "" || !reviewReady(v, f.checked)) {
				m.exchange(h, link.GitHubRequest{Action: "push", Checked: append([]bool(nil), f.checked...)})
			}
		case v.Phase == "pushed":
			if v.Pull != 0 {
				if m.button(c, fmt.Sprintf("PR #%d", v.Pull), true, g.locked()) {
					m.hubAction(h, "link", 0)
				}
			} else if m.button(c, locale.T(c, "新建 PR"), true, g.locked()) {
				g.tab = "link"
			}
		default:
			invalid := len(f.jobs) == 0 || len(v.Writers) == 0
			for _, j := range f.jobs {
				if j.Node != "" && (!m.routeValid(h, j.Node, j.Peer)) || j.Member == "" || strings.TrimSpace(j.Goal) == "" || strings.TrimSpace(j.Scope) == "" {
					invalid = true
				}
			}
			if m.button(c, locale.T(c, "核对分工"), true, g.locked() || invalid) {
				jobs := append([]link.Assignment(nil), f.jobs...)
				m.exchange(h, link.GitHubRequest{Action: "run", Jobs: jobs, Fallback: f.fallback, Feedback: f.feedback, Test: f.test})
			}
		}
	})
}

func hubActionName(c *ui.Context, s string) string {
	return locale.T(c, map[string]string{"run": "确认并执行", "push": "提交并推送", "shelve": "确认撤销", "create": "新建 Issue", "link": "新建 PR", "pr": "新建 PR", "review": "生成审查草稿", "auto": "CI 通过后批准此版本", "merge": "压缩并合并", "comment": "评论", "approve": "批准", "changes": "请求修改"}[s])
}
func (m *Model) gitPreview(c *ui.Context, h *host) {
	g := h.hub
	v := g.view
	heading := locale.T(c, "执行中")
	if !v.Busy {
		heading = locale.T(c, "预览") + "  ·  " + hubActionName(c, v.Preview)
	}
	section(c, "preview"+v.Preview, func() {
		title(c, heading)
		if req := v.Tool; req != nil {
			card(c, func() {
				title(c, locale.T(c, "工具审批")+" · "+req.Kind)
				ui.Text(c, req.Title).Selectable().FontSize(13)
				m.typePicker.Active.ToolInput(c, req.ID, req.Kind, req.Input, true)
				ui.Row(c).Gap(8).Children(func() {
					for _, act := range []string{"deny", "allow"} {
						label := locale.T(c, "拒绝")
						if act == "allow" {
							label = locale.T(c, "仅允许一次")
						}
						if m.button(c, label, act == "allow", g.sending || h.outstanding != nil) {
							m.exchange(h, link.GitHubRequest{Action: act, Body: req.ID})
						}
					}
				})
			})
		}
		if v.Item.Number != 0 && v.Preview != "pr" && v.Preview != "create" {
			muted(c, fmt.Sprintf("#%d  %s", v.Item.Number, v.Item.Title))
		}
		if v.PreviewText != "" {
			ui.Text(c, v.PreviewText).FontSize(13).Selectable()
		}
		if v.Preview == "run" || v.Cancelable && v.Issues {
			for i, j := range v.Jobs {
				text := j.Member
				for _, person := range v.Writers {
					if person.ID == j.Member {
						text = person.Name
						break
					}
				}
				if j.After {
					text += fmt.Sprintf("   ←   %02d", i)
				}
				card(c, func() {
					if j.Node != "" && j.Node != link.Pool {
						text = locale.T(c, "候补") + "  ·  " + text
					}
					ui.Text(c, fmt.Sprintf("%02d   %s", i+1, text)).Bold().FontSize(14)
					if job := j.Dispatch; job != nil {
						muted(c, job.Scope)
						ui.Text(c, job.Goal).FontSize(14)
					} else {
						muted(c, j.Scope)
						ui.Text(c, j.Goal).FontSize(14)
						if j.Criteria != "" {
							muted(c, j.Criteria)
						}
					}
					if j.Node != "" {
						m.dispatchCard(c, h, i, j)
					}
					for _, name := range j.Backups {
						muted(c, locale.T(c, "候补")+"  ·  "+name)
					}
					if i < len(v.Stages) && j.Dispatch == nil {
						tag(c, locale.T(c, v.Stages[i]), c.Theme().Accent)
					}
				})
			}
			muted(c, v.Head+"   ·   "+v.Directory+"  "+v.Test)
			if v.Feedback != "" {
				muted(c, v.Feedback)
			}
		}
		if (v.Preview == "push" || v.Preview == "shelve") && v.Patch != "" {
			m.pagedDiff(c, h, "issue", v.Tree, v.Patch, v.DiffPages)
		}
		if v.Preview == "auto" || v.Preview == "merge" || v.Cancelable && !v.Issues {
			checkRows(c, v)
		}
	})
	hubBar(c, func() {
		if m.button(c, locale.T(c, "取消"), false, g.sending) {
			act := "dismiss"
			if v.Cancelable {
				act = "cancel"
			}
			m.hubAction(h, act, 0)
		}
		ui.Box(c).Grow(1)
		if !v.Busy && m.button(c, hubActionName(c, v.Preview), true, g.sending || h.outstanding != nil) {
			m.hubAction(h, "confirm", 0)
		}
	})
}
