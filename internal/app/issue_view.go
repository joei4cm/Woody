package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/forge"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/team"
)

func (m *Model) issueList(c *ui.Context, p paint, d *pullPanel, locked bool) {
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Issues").FontSize(14).FontWeight(600).Grow(1)
		m.actionButton(c, p, locale.T(c, "新建 Issue"), iconPlus, false, locked, func() {
			d.reset()
			d.newIssue = true
			d.notice = ""
		})
	})
	singleInput(c, &d.query, m.currentDensity(), p).Placeholder("# · " + locale.T(c, "标题"))
	ui.Scroll(c).Grow(1).Children(func() {
		for _, i := range d.tickets {
			num := fmt.Sprintf("#%d", i.Number)
			if !strings.Contains(strings.ToLower(num+" "+i.Title+" "+i.User.Login), strings.ToLower(d.query)) {
				continue
			}
			r := assets.Control(c.Key(i.Number)).Label("Issue " + num).Disabled(locked).Padding(10).Radius(8)
			if d.ticket.Number == i.Number {
				r.Background(p.active)
			} else if r.Hovered() {
				r.Background(p.hover)
			}
			r.Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
					ui.Text(c, i.Title).SingleLine().Tooltip(i.Title).FontSize(13).FontWeight(550)
					ui.Text(c, num+"  ·  @"+i.User.Login).SingleLine().FontSize(12).TextColor(p.ink2)
				})
			})
			if r.Clicked() && !locked {
				d.notice = ""
				m.loadIssue(d, i.Number, "")
			}
		}
	})
	if d.more || d.issuePage > 1 {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if glyph(c, p, iconBack, "‹", "‹", false, locked || d.issuePage <= 1, true) {
				m.loadIssues(d, d.issuePage-1)
			}
			ui.Text(c, fmt.Sprint(d.issuePage)).FontSize(12)
			if glyph(c, p, iconForward, "›", "›", false, locked || !d.more, true) {
				m.loadIssues(d, d.issuePage+1)
			}
		})
	}
}
func (m *Model) memberOptions(ids []string) []option {
	opts := make([]option, 0, len(ids))
	for k, id := range ids {
		opts = append(opts, option{id, fmt.Sprintf("%d · %s", k+1, m.relayName(id))})
	}
	return opts
}
func (m *Model) issuePlan(c *ui.Context, p paint, d *pullPanel) {
	opts := m.memberOptions(m.writers())
	if len(opts) == 0 {
		ui.Text(c, locale.T(c, "请先配置可执行的 Pal。")).TextColor(p.amber).FontSize(13)
	}
	if d.feedback != "" {
		ui.Text(c, "CI  /  "+locale.T(c, "讨论")).FontSize(12).TextColor(p.ink2)
		ui.TextArea(c, &d.feedback).Height(88).FontSize(13)
	}
	for k := range d.track.Jobs {
		j := &d.track.Jobs[k]
		ui.Column(c.Key(k)).Gap(8).Padding(10).Radius(9).Background(p.active).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%02d", k+1)).TextColor(p.brand).FontSize(12).FontWeight(600)
				ui.Row(c).Grow(1).Basis(0).Height(32).Children(func() {
					if len(opts) > 0 {
						choose(c, j.Member, opts, func(id string) { j.Member = id })
					}
				})
				if k > 0 {
					ui.Checkbox(c, &j.AfterPrevious, locale.T(c, "依赖上一步"))
				}
			})
			singleInput(c, &j.Scope, m.currentDensity(), p).Placeholder(locale.T(c, "工作范围") + " · src/ui/").Label(fmt.Sprintf("Scope %d", k+1))
			singleInput(c, &j.Goal, m.currentDensity(), p).Placeholder(locale.T(c, "任务目标")).Label(fmt.Sprintf("Goal %d", k+1))
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, locale.T(c, "验收标准")).FontSize(12).TextColor(p.ink2).Grow(1)
				if source := strings.TrimSpace(m.brief().Acceptance); source != "" && j.Criteria == "" {
					m.actionButton(c, p, locale.T(c, "引用")+" · "+locale.T(c, "项目"), iconPlus, false, false, func() { j.Criteria = source })
				}
			})
			ui.TextArea(c, &j.Criteria).Height(54).FontSize(13).Label(locale.T(c, "验收标准")).Placeholder(locale.T(c, "验收标准，每行一项"))
		})
	}
	ui.Row(c).Gap(8).Children(func() {
		m.actionButton(c, p, locale.T(c, "添加子任务"), iconPlus, false, len(d.track.Jobs) >= team.MaxJobs, func() { m.addIssueJob(d) })
		if len(d.track.Jobs) > 1 {
			m.actionButton(c, p, locale.T(c, "移除末项"), iconClose, false, false, func() { d.track.Jobs = d.track.Jobs[:len(d.track.Jobs)-1] })
		}
	})
	if m.failover {
		ui.Checkbox(c, &d.fallback, locale.T(c, "自动切换"))
	}
	ui.Text(c, locale.T(c, "测试命令")+"  "+d.verify.Directory).TextColor(p.ink2).FontSize(12)
	singleInput(c, &d.verify.Command, m.currentDensity(), p).Placeholder(d.verify.Label()).Label(locale.T(c, "测试命令"))
}
func (m *Model) issueDetail(c *ui.Context, p paint, d *pullPanel) {
	tr := d.track
	busy := d.cancel != nil
	action, label := "run", locale.T(c, "预览")
	switch tr.Phase {
	case forge.Review, forge.Committed:
		action, label = "push", locale.T(c, "提交并推送")
	case forge.Pushed:
		action, label = "link", locale.T(c, "新建 PR")
		if tr.Pull != 0 {
			label = fmt.Sprintf("PR #%d", tr.Pull)
		}
	}
	if d.newIssue {
		action, label = "create", locale.T(c, "新建 Issue")
	}
	if !d.newIssue {
		title := fmt.Sprintf("#%d  %s", tr.Number, d.ticket.Title)
		ui.Text(c, title).SingleLine().Tooltip(title).FontSize(16).FontWeight(600)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			assets.Inline(c, iconBranch).TextColor(p.brand)
			ui.Text(c, tr.Branch+"  →  "+tr.Base).SingleLine().FontSize(12).TextColor(p.ink2).Grow(1).Basis(0).Selectable()
			if tr.Head != "" && glyph(c, p, iconDuplicate, "Worktree", tr.Path(), false, false, true) {
				c.WriteClipboard(tr.Path())
			}
			if tr.Pull != 0 && action != "link" {
				m.actionButton(c, p, fmt.Sprintf("PR #%d", tr.Pull), iconForward, false, busy, func() { m.readPull(d, tr.Pull) })
			}
		})
	}
	ui.Scroll(c.Key(fmt.Sprint(tr.Number, action))).Grow(1).Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			if d.summary != "" && action != "link" {
				ui.Text(c, d.summary).FontSize(12).TextColor(p.ink2).Selectable()
			}
			switch action {
			case "create", "link":
				if action == "link" {
					ui.Text(c, fmt.Sprintf("✓  %.10s   ·   %s", tr.Head, tr.Test)).TextColor(p.green).FontSize(13)
				}
				if tr.Pull == 0 {
					singleInput(c, &d.title, m.currentDensity(), p).Placeholder(locale.T(c, "标题")).Label(locale.T(c, "标题"))
					ui.TextArea(c, &d.body).Height(176).FontSize(13)
				}
			case "push":
				ui.Text(c, "✓  "+tr.Test).FontSize(13).TextColor(p.green)
				evidenceView(c, p, d, tr.Phase == forge.Review)
				if d.patch != "" {
					issuePatch(c, p, d)
				}
			case "run":
				if d.ticket.Body != "" {
					p.fonts.Answer(c, scrub(d.ticket.Body), false)
				}
				if d.ticket.State == "open" && tr.Phase != forge.Merged {
					m.issuePlan(c, p, d)
				} else {
					ui.Text(c, d.ticket.State).TextColor(p.ink2)
				}
			}
		})
	})
	disabled := busy || (tr.Phase == forge.Review && (d.patch == "" || !tr.Ready(d.checked))) || d.issue == forge.ErrUnknown || (!d.newIssue && (tr.Phase == forge.Merged || d.ticket.State != "open")) || ((action == "link" || action == "create") && tr.Pull == 0 && strings.TrimSpace(d.title) == "")
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Gap(7).Grow(1).Basis(0).Children(func() {
			current := map[string]int{"create": 0, "run": 1, "push": 2, "link": 3}[action]
			for k, name := range []string{"Issue", "Agent", "Worktree", "PR", "CI"} {
				if k > 0 {
					ui.Text(c, "›").FontSize(12).TextColor(p.ink3)
				}
				color := p.ink3
				if k == current {
					color = p.brand
				}
				ui.Text(c, name).FontSize(12).FontWeight(550).TextColor(color)
			}
		})
		if tr.Phase == forge.Review {
			m.actionButton(c, p, locale.T(c, "撤销改动"), iconBack, false, busy, func() { d.confirmation = "shelve" })
		}
		m.actionButton(c, p, label, iconForward, true, disabled, func() {
			if action == "run" {
				b, err := m.issueBatch(d)
				if err != nil {
					d.issue = err
					return
				}
				d.plan = b
			}
			d.issue = nil
			d.confirmation = action
		})
	})
}

func (m *Model) deliveryPreview(c *ui.Context, p paint, d *pullPanel) {
	action, tr := d.confirmation, d.track
	label := locale.T(c, "确认发送到 GitHub")
	target := tr.Branch + "  →  " + tr.Base
	switch action {
	case "create":
		target = locale.T(c, "新建 Issue")
	case "run":
		label = locale.T(c, "确认并执行")
	case "shelve":
		label = locale.T(c, "确认撤销")
		target = "git stash  ·  " + tr.Branch
	case "push":
		label = locale.T(c, "提交并推送")
		target = fmt.Sprintf("origin/%s  ·  %.10s", tr.Branch, tr.Tree)
	case "auto":
		label = locale.T(c, "CI 通过后批准此版本")
		target = d.target()
	case "merge":
		label = locale.T(c, "压缩并合并")
		target = d.target()
	case "review":
		label = locale.T(c, "生成审查草稿")
		target = m.relayName(d.reader)
	}
	heading := locale.T(c, "预览")
	if d.working || d.watching {
		heading = locale.T(c, "执行中")
	}
	ui.Text(c, heading+"  ·  "+label).FontSize(16).FontWeight(600)
	ui.Text(c, target).FontSize(13).TextColor(p.brand).Selectable()
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			switch action {
			case "run":
				ui.Text(c, fmt.Sprintf("Issue #%d · %s", tr.Number, d.ticket.Title)).FontSize(14).FontWeight(550)
				for k, j := range tr.Jobs {
					state := ""
					if k > 0 && j.AfterPrevious {
						state = fmt.Sprintf("  ← %02d", k)
					}
					if k < len(d.stage) {
						state += "   " + locale.T(c, d.stage[k])
					}
					ui.Text(c, fmt.Sprintf("%02d   %s   ·   %s%s", k+1, m.relayName(j.Member), j.Scope, state)).FontSize(13).TextColor(p.brand)
					ui.Text(c, j.Goal).FontSize(14)
					if j.Criteria != "" {
						ui.Text(c, j.Criteria).FontSize(12).TextColor(p.ink2)
					}
					for _, a := range d.plan.Jobs[k].Backups {
						ui.Text(c, locale.T(c, "候补")+"  ·  "+a.Name).FontSize(12).TextColor(p.ink2)
					}
				}
				ui.Text(c, locale.T(c, "测试命令")+"  ·  "+d.verify.Directory+"  "+d.verify.Label()).FontSize(13)
				ui.Text(c, tr.Path()).FontSize(12).TextColor(p.ink2).Selectable()
				if d.feedback != "" {
					ui.Text(c, scrub(d.feedback)).FontSize(12)
				}
			case "create", "link":
				if tr.Pull > 0 {
					ui.Text(c, fmt.Sprintf("PR #%d · %.10s", tr.Pull, tr.Head))
				} else {
					ui.Text(c, d.title).FontWeight(600)
					ui.Text(c, d.body).FontSize(13)
				}
			case "push", "shelve":
				ui.Text(c, "✓  "+tr.Test).TextColor(p.green)
				if d.patch != "" {
					issuePatch(c, p, d)
				}
			case "auto", "merge":
				ui.Text(c, d.detail.Title).FontWeight(550)
				if action == "auto" {
					ui.Text(c, "15 min  ·  "+d.detail.Head.SHA).FontSize(13)
				}
				checksView(c, p, d.report)
			case "review":
				ui.Text(c, reviewInput(d)).Selectable().FontSize(12)
			}
		})
	})
	if d.cancel == nil {
		ui.Row(c).Gap(8).Children(func() {
			m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { d.confirmation = "" })
			m.actionButton(c, p, label, iconReady, true, false, func() {
				switch action {
				case "run":
					m.runIssue(d)
				case "auto", "merge":
					m.approveOrMerge(d, action)
				case "review":
					m.reviewDraft(d)
				default:
					m.advanceIssue(d, action)
				}
			})
		})
	}
}

func evidenceView(c *ui.Context, p paint, d *pullPanel, editable bool) {
	tr := d.track
	if len(tr.Evidence) == 0 {
		return
	}
	ui.Column(c).Gap(8).Padding(12).Radius(10).Background(p.active).Children(func() {
		ui.Text(c, fmt.Sprintf("%s   ·   %.10s", locale.T(c, "验收标准"), tr.Tree)).FontSize(13).FontWeight(600)
		ui.Text(c, locale.T(c, "整体验证，单项需人工核对")+"   ·   "+tr.TestDir+"  "+tr.Test).FontSize(12).TextColor(p.ink2)
		for k, row := range tr.Evidence {
			ui.Column(c.Key(k)).Gap(5).Children(func() {
				ui.Box(c).Height(1).Background(p.line)
				owner := row.Member
				if row.Host != "" {
					owner = fmt.Sprintf("%.8s  /  %s", row.Host, owner)
				}
				if row.Accepted {
					owner = "✓   " + owner
				}
				ui.Text(c, fmt.Sprintf("%02d   %s   ·   %s", k+1, owner, row.Scope)).FontSize(12).TextColor(p.brand)
				if editable && row.Required && k < len(d.checked) {
					ui.Checkbox(c, &d.checked[k], fmt.Sprintf("%s   %02d", locale.T(c, "确认"), k+1))
				}
				ui.Text(c, row.Criterion).FontSize(13).Selectable()
				files := strings.Join(row.Files, "   ·   ")
				if files == "" {
					files = locale.T(c, "没有文件差异")
				}
				if files != row.Scope {
					ui.Text(c, files).TextColor(p.ink2).FontSize(12).Selectable()
				}
			})
		}
	})
}

func issuePatch(c *ui.Context, p paint, d *pullPanel) {
	panel := ui.Column(c).Key(d.track.Tree).Gap(6)
	page := ui.Local(panel, "patch-page", func() int { return 1 })
	excerpt, pages := link.DiffPage(d.patch, *page)
	panel.Children(func() {
		if pages > 1 {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				if glyph(c, p, iconBack, "‹", locale.T(c, "上一页"), false, *page == 1, true) {
					*page--
				}
				ui.Text(c, fmt.Sprintf("%d / %d", *page, pages)).FontSize(12)
				if glyph(c, p, iconForward, "›", locale.T(c, "下一页"), false, *page >= pages, true) {
					*page++
				}
			})
		}
		p.fonts.Patch(c, excerpt)
	})
}
