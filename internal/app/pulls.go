package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/forge"
	"woody/internal/locale"
)

type pullPanel struct {
	remote *devicePanel
	openPR int
	issueFlow
	drafts                        map[int]string
	createDraft                   forge.Submission
	open, preview, files, writing bool
	path, notice, query, expanded string
	issue                         error
	cancel                        context.CancelFunc
	client                        *forge.Client
	rows                          []forge.Pull
	page                          int
	detail                        forge.Detail
	form                          forge.Submission
}

func (m *Model) pullButton(c *ui.Context, p paint) {
	m.actionButton(c, p, "GitHub · PR", iconBranch, false, m.repoPath == "", m.openPulls)
}
func (m *Model) openPulls() {
	if m.repoPath == "" {
		return
	}
	d := &pullPanel{open: true, path: m.repoPath}
	m.github = d
	m.listPulls(d, 1)
}

// Only apply a result to the panel and project that initiated the request.
func (m *Model) pullRequest(d *pullPanel, write bool, work func(context.Context) (func(), error)) {
	m.timedPull(d, write, 40*time.Second, work)
}
func (m *Model) timedPull(d *pullPanel, write bool, limit time.Duration, work func(context.Context) (func(), error)) {
	if d.cancel != nil || !m.activePull(d) {
		return
	}
	if write && (m.gitWriter != nil || m.peerBusy()) {
		d.issue = changed
		d.working, d.watching = false, false
		d.confirmation = ""
		return
	}
	if write {
		m.gitWriter = d
	}
	parent := context.Background()
	if d.remote != nil {
		parent = d.remote.ctx
		// The separately authorized host link owns unattended work. All other
		// panel operations still end when the mobile grant closes.
		if d.working && d.plan != nil {
			if l, ok := d.plan.Journal.(*journal); ok {
				parent = l.p.ctx
			}
		}
	}
	ctx, cancel := context.WithTimeout(parent, limit)
	d.cancel, d.issue, d.writing = cancel, nil, write
	go func() {
		defer cancel()
		apply, e := work(ctx)
		m.mu.Lock()
		if m.gitWriter == d {
			m.gitWriter = nil
		}
		// A revoked run must still finish its local task record. Its result
		// closure only records the batch outcome and cannot schedule follow-up
		// GitHub calls. All other callbacks require a live panel.
		finishBatch := d.remote != nil && d.working && d.path == m.repoPath
		if m.activePull(d) || finishBatch {
			d.cancel, d.issue, d.writing = nil, e, false
			if d.remote != nil {
				d.remote.rotate()
			}
			d.working, d.watching = false, false
			d.confirmation = ""
			if e == nil {
				apply()
			} else if write {
				d.preview = false
			}
		}
		m.mu.Unlock()
		m.poke()
	}()
}

func (m *Model) listPulls(d *pullPanel, page int) {
	path := d.path
	m.pullRequest(d, false, func(ctx context.Context) (func(), error) {
		c, e := forge.Connect(ctx, path)
		if e != nil {
			return nil, e
		}
		rows, e := c.List(ctx, page)
		return func() {
			d.reset()
			if d.client != nil && (d.client.Repo != c.Repo || d.client.Login != c.Login) {
				d.drafts = nil
				d.tickets = nil
				d.issuePage = 0
				d.createDraft = forge.Submission{}
			}
			d.client, d.rows, d.page = c, rows, page
			d.query = ""
			if d.openNumber > 0 {
				n := d.openNumber
				d.openNumber = 0
				m.loadIssue(d, n, "")
			} else if d.openPR > 0 {
				n := d.openPR
				d.openPR = 0
				m.readPull(d, n)
			}
		}, e
	})
}

// Retain text within this panel only. A pending approval is never restored.
func (d *pullPanel) reset() {
	d.clearTask()
	if d.drafts == nil {
		d.drafts = map[int]string{}
	}
	if d.detail.Number > 0 {
		d.drafts[d.detail.Number] = d.form.Body
	}
	if d.form.Action == forge.Create {
		d.createDraft = d.form
	}
	d.form = forge.Submission{}
	d.detail = forge.Detail{}
	d.files, d.preview, d.expanded = false, false, ""
	d.issue = nil
}
func (m *Model) readPull(d *pullPanel, n int) {
	client := d.client
	m.pullRequest(d, false, func(ctx context.Context) (func(), error) {
		detail, e := client.Read(ctx, n)
		return func() {
			d.reset()
			d.issues = false
			d.query = ""
			d.detail = detail
			d.form = forge.Submission{Action: forge.Discuss, Target: detail.Pull, Body: d.drafts[n]}
			if index := slices.IndexFunc(d.rows, func(p forge.Pull) bool { return p.Number == n }); index >= 0 {
				d.rows[index] = detail.Pull
			} else {
				d.rows = append([]forge.Pull{detail.Pull}, d.rows...)
			}
		}, e
	})
}
func (m *Model) moreFiles(d *pullPanel) {
	client, pr, page := d.client, d.detail.Pull, len(d.detail.Files)/100+1
	m.pullRequest(d, false, func(ctx context.Context) (func(), error) {
		files, e := client.Files(ctx, pr, page)
		if len(files) == 0 && e == nil {
			return nil, forge.ErrStale
		}
		return func() { d.detail.Files = append(d.detail.Files, files...) }, e
	})
}
func (m *Model) submitPull(d *pullPanel) {
	if !d.preview || !d.client.Valid(d.form) || d.issue != nil {
		return
	}
	client, form := d.client, d.form
	m.pullRequest(d, true, func(ctx context.Context) (func(), error) {
		n, e := client.Submit(ctx, form)
		return func() {
			d.reset()
			delete(d.drafts, n)
			if form.Action == forge.Create {
				d.createDraft = forge.Submission{}
			}
			d.notice = client.URL(n)
			m.readPull(d, n)
		}, e
	})
}

func (m *Model) pullDialog(c *ui.Context, p paint) {
	d := m.github
	if d == nil || !d.open {
		return
	}
	if d.path != m.repoPath {
		d.open = false
	}
	ui.DialogBase(c.Key("github"), &d.open, func(back, panel ui.Element) {
		w, h := c.Size()
		styleToolPanel(back, panel, p, min(w-32, 980))
		panel.Height(min(h-32, 690)).Padding(16).Gap(12).Radius(14)
		busy := d.cancel != nil
		ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			assets.ProviderMark(c, "github", false, 24)
			ui.Text(c, "GitHub").FontSize(16).FontWeight(600)
			label := "PR"
			if d.client != nil {
				label = d.client.Repo + "  ·  @" + d.client.Login + "  /  " + d.client.Source
			}
			ui.Text(c, label).FontSize(12).TextColor(p.ink2).SingleLine().Tooltip(label).Grow(1).Basis(0)
			if d.working || d.watching {
				m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() {
					if d.cancel != nil {
						d.cancel()
					}
				})
			} else if busy {
				ui.Text(c, "…").TextColor(p.brand).FontSize(16)
			}
			if glyph(c, p, iconScan, locale.T(c, "刷新"), locale.T(c, "刷新"), false, busy || d.preview || d.confirmation != "", true) {
				d.notice = ""
				if d.issues {
					if d.ticket.Number > 0 {
						m.loadIssue(d, d.ticket.Number, d.feedback)
					} else {
						m.loadIssues(d, 1)
					}
				} else if d.detail.Number > 0 {
					m.readPull(d, d.detail.Number)
				} else {
					m.listPulls(d, 1)
				}
			}
			if glyph(c, p, iconClose, locale.T(c, "关闭"), locale.T(c, "关闭"), false, d.writing, true) {
				d.open = false
			}
		})
		if d.issue != nil {
			ui.Text(c, locale.T(c, d.issue.Error())).TextColor(p.red).FontSize(13).Selectable()
		}
		if d.notice != "" {
			ui.Text(c, locale.T(c, "已完成")+" · "+d.notice).TextColor(p.green).FontSize(12).Selectable().SingleLine()
		}
		if d.client == nil {
			ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
				assets.Feature(c, iconBranch).TextColor(p.ink3)
				ui.Text(c, "origin  ·  github.com").TextColor(p.ink2)
				if !busy {
					ui.Text(c, "gh auth login  /  GH_TOKEN  /  GITHUB_TOKEN").Selectable().FontSize(13).TextColor(p.ink2)
				}
			})
			return
		}
		narrow := w < 790
		active := d.form.Action != "" || d.ticket.Number > 0 || d.newIssue
		ui.Row(c).Grow(1).Gap(16).AlignItems(ui.Stretch).Children(func() {
			if !narrow || !active {
				rail := ui.Column(c).Gap(8)
				if narrow {
					rail.Grow(1)
				} else {
					rail.Width(258)
				}
				rail.Children(func() { m.pullList(c, p, d) })
			}
			if !narrow {
				ui.Box(c).Width(1).Background(p.line)
			}
			if !narrow || active {
				ui.Column(c).Basis(0).Grow(1).Gap(10).Children(func() {
					if narrow {
						m.actionButton(c, p, locale.T(c, "返回"), iconBack, false, busy, func() {
							d.reset()
							if d.issues && d.issuePage == 0 {
								m.loadIssues(d, 1)
							}
						})
					}
					switch {
					case d.confirmation != "":
						m.deliveryPreview(c, p, d)
					case d.newIssue || d.ticket.Number > 0:
						m.issueDetail(c, p, d)
					case d.preview:
						m.pullPreview(c, p, d)
					case d.form.Action == forge.Create:
						m.createPull(c, p, d)
					case d.detail.Number != 0:
						m.pullDetail(c, p, d)
					default:
						ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
							assets.Feature(c, iconBranch).TextColor(p.ink3)
							ui.Text(c, d.client.Branch+" → "+d.client.Default).FontSize(15).FontWeight(550).TextColor(p.ink2).SingleLine()
							hint := locale.T(c, "选择 PR 或新建 PR")
							if d.issues {
								hint = "Issue → Worktree → PR → CI"
							}
							ui.Text(c, hint).TextColor(p.ink3).FontSize(13)
						})
					}
				})
			}
		})
	})
	if !d.open {
		if d.writing && d.path == m.repoPath {
			d.open = true
			return
		}
		if d.cancel != nil {
			d.cancel()
		}
		m.github = nil
	}
}

func (m *Model) pullList(c *ui.Context, p paint, d *pullPanel) {
	locked := d.cancel != nil || d.preview || d.confirmation != ""
	ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
		m.dispatchChip(c, p, "Issues", d.issues, func() {
			if !locked && (!d.issues || d.issuePage == 0) {
				m.loadIssues(d, 1)
			}
		})
		m.dispatchChip(c, p, "Pull requests", !d.issues, func() {
			if !locked && d.issues {
				d.reset()
				d.issues = false
				d.query = ""
				d.notice = ""
			}
		})
	})
	if d.issues {
		m.issueList(c, p, d, locked)
		return
	}
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "PR").FontSize(14).FontWeight(600).Grow(1)
		m.actionButton(c, p, locale.T(c, "新建 PR"), iconPlus, false, locked, func() {
			d.reset()
			d.notice = ""
			d.form = d.createDraft
			if d.form.Action == "" {
				d.form = forge.Submission{Action: forge.Create, Base: d.client.Default}
			}
		})
	})
	singleInput(c, &d.query, m.currentDensity(), p).Placeholder("# · " + locale.T(c, "标题"))
	ui.Scroll(c).Grow(1).Children(func() {
		if len(d.rows) == 0 {
			ui.Text(c, locale.T(c, "没有开放的 PR")).FontSize(13).TextColor(p.ink2)
		}
		for _, pr := range d.rows {
			number := fmt.Sprintf("#%d", pr.Number)
			if !strings.Contains(strings.ToLower(number+" "+pr.Title+" "+pr.User.Login), strings.ToLower(d.query)) {
				continue
			}
			r := assets.Control(c.Key(pr.Number)).Label(number).Disabled(locked).Padding(10).Radius(8)
			if d.detail.Number == pr.Number {
				r.Background(p.active)
			} else if r.Hovered() {
				r.Background(p.hover)
			}
			r.Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
					ui.Text(c, pr.Title).SingleLine().Tooltip(pr.Title).FontSize(13).FontWeight(550)
					by := number + "  ·  @" + pr.User.Login
					if pr.Draft {
						by += "  ·  " + locale.T(c, "草稿")
					}
					ui.Text(c, by).SingleLine().FontSize(12).TextColor(p.ink2)
				})
			})
			if r.Clicked() && !locked {
				d.notice = ""
				m.readPull(d, pr.Number)
			}
		}
	})
	if len(d.rows) >= forge.PageSize || d.page > 1 {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			if glyph(c, p, iconBack, "‹", "‹", false, locked || d.page <= 1, true) {
				m.listPulls(d, d.page-1)
			}
			ui.Text(c, fmt.Sprint(d.page)).FontSize(12)
			if glyph(c, p, iconForward, "›", "›", false, locked || len(d.rows) < forge.PageSize, true) {
				m.listPulls(d, d.page+1)
			}
		})
	}
}

func (d *pullPanel) target() string {
	if d.form.Action == forge.Create {
		return fmt.Sprintf("%s → %s  ·  %.10s", d.client.Branch, d.form.Base, d.client.SHA)
	}
	pr := d.detail
	return fmt.Sprintf("#%d  ·  %s → %s  ·  %.10s", pr.Number, pr.Head.Label, pr.Base.Ref, pr.Head.SHA)
}

func actionName(c *ui.Context, a forge.Action) string {
	switch a {
	case forge.Create:
		return locale.T(c, "新建 PR")
	case forge.Approve:
		return locale.T(c, "批准")
	case forge.Changes:
		return locale.T(c, "请求修改")
	}
	return locale.T(c, "评论")
}
func (m *Model) reviewButton(c *ui.Context, p paint, d *pullPanel) {
	m.actionButton(c, p, locale.T(c, "预览"), iconForward, true, d.cancel != nil || !d.client.Valid(d.form) || d.issue == forge.ErrUnknown || d.issue == forge.ErrStale, func() { d.preview = true; d.issue = nil })
}

func (m *Model) createPull(c *ui.Context, p paint, d *pullPanel) {
	ui.Text(c, locale.T(c, "新建 PR")).FontSize(17).FontWeight(600)
	ui.Text(c, d.target()).SingleLine().Tooltip(d.target()).TextColor(p.ink2).FontSize(13)
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, locale.T(c, "目标分支")).FontSize(13)
		singleInput(c, &d.form.Base, m.currentDensity(), p).Label(locale.T(c, "目标分支")).Grow(1)
	})
	singleInput(c, &d.form.Title, m.currentDensity(), p).Label(locale.T(c, "标题")).Placeholder(locale.T(c, "标题"))
	ui.TextArea(c, &d.form.Body).Label(locale.T(c, "描述")).Placeholder(locale.T(c, "描述")).Grow(1).FontSize(14)
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		ui.Checkbox(c, &d.form.Draft, locale.T(c, "草稿"))
		ui.Spacer(c)
		m.reviewButton(c, p, d)
	})
}

func (m *Model) pullPreview(c *ui.Context, p paint, d *pullPanel) {
	title := d.detail.Title
	if d.form.Action == forge.Create {
		title = d.form.Title
		if d.form.Draft {
			title = locale.T(c, "草稿") + " · " + title
		}
	}
	ui.Text(c, actionName(c, d.form.Action)+"  ·  "+d.client.Repo).FontSize(15).FontWeight(600).SingleLine()
	ui.Text(c, d.target()).FontSize(13).TextColor(p.brand).Selectable().Tooltip(d.target())
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Text(c, title).FontSize(17).FontWeight(600).Selectable()
		p.fonts.Answer(c, d.form.Body, false)
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Spacer(c)
		m.actionButton(c, p, locale.T(c, "返回草稿"), iconBack, false, d.writing, func() { d.preview = false })
		m.actionButton(c, p, locale.T(c, "确认发送到 GitHub"), iconSend, true, d.writing, func() { m.submitPull(d) })
	})
}

func (m *Model) pullDetail(c *ui.Context, p paint, d *pullPanel) {
	pr := d.detail
	busy := d.cancel != nil
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, pr.Title).FontSize(17).FontWeight(600).SingleLine().Tooltip(pr.Title).Grow(1).Basis(0)
		if glyph(c, p, iconDuplicate, locale.T(c, "复制"), d.client.URL(pr.Number), false, false, true) {
			c.WriteClipboard(d.client.URL(pr.Number))
		}
	})
	ui.Text(c, d.target()).SingleLine().Tooltip(d.target()).FontSize(12).TextColor(p.ink2).Selectable()
	ui.Row(c).Gap(8).Children(func() {
		m.dispatchChip(c, p, locale.T(c, "讨论"), !d.files && !d.ci, func() { d.files, d.ci = false, false })
		m.dispatchChip(c, p, fmt.Sprintf("%s · %d", locale.T(c, "文件变更"), pr.Changed), d.files, func() { d.files, d.ci = true, false })
		m.dispatchChip(c, p, "CI", d.ci, func() {
			if !busy {
				m.inspectCI(d)
			}
		})
	})
	if d.ci {
		m.ciDetail(c, p, d)
		return
	}
	ui.Scroll(c.Key(fmt.Sprint(pr.Number, d.files))).Grow(1).Children(func() {
		if d.files {
			for _, file := range pr.Files {
				r := assets.Control(c.Key(file.Filename)).Label(file.Filename).Height(32).Gap(8).AlignItems(ui.Center).Padding(0, 6).Radius(6)
				if r.Hovered() {
					r.Background(p.hover)
				}
				r.Children(func() {
					assets.Inline(c, iconDiff).TextColor(p.ink2)
					ui.Text(c, file.Filename).FontSize(13).SingleLine().Grow(1).Basis(0).Tooltip(file.Filename)
					ui.Text(c, fmt.Sprintf("+%d", file.Additions)).TextColor(p.green).FontSize(12)
					ui.Text(c, fmt.Sprintf("−%d", file.Deletions)).TextColor(p.red).FontSize(12)
				})
				if r.Clicked() {
					if d.expanded == file.Filename {
						d.expanded = ""
					} else {
						d.expanded = file.Filename
					}
				}
				if d.expanded == file.Filename {
					if file.Patch == "" {
						ui.Text(c, locale.T(c, "请在 GitHub 查看完整内容")).FontSize(12).TextColor(p.amber)
					} else {
						p.fonts.Patch(c, file.Patch)
					}
				}
			}
			if len(pr.Files) < pr.Changed {
				if len(pr.Files)%100 == 0 && len(pr.Files) < 3000 && len(pr.Files) > 0 {
					m.actionButton(c, p, locale.T(c, "加载更多"), iconForward, false, busy, func() { m.moreFiles(d) })
				} else {
					ui.Text(c, locale.T(c, "请在 GitHub 查看完整内容")).TextColor(p.amber).FontSize(12)
				}
			}
			return
		}
		comment := func(name, body string) {
			ui.Column(c).Padding(10, 0).Gap(6).Children(func() {
				ui.Text(c, "@"+name).FontSize(12).FontWeight(550).TextColor(p.brand).SingleLine().Tooltip(name)
				if body != "" {
					p.fonts.Answer(c, body, false)
				}
			})
			ui.Box(c).Height(1).Background(p.line)
		}
		comment(pr.User.Login, pr.Body)
		for _, group := range [][]forge.Comment{pr.Comments, pr.Inline, pr.Reviews} {
			for _, v := range group {
				name := v.User.Login
				if v.State != "" {
					name += " · " + v.State
				}
				if v.Path != "" {
					name += " · " + v.Path
				}
				comment(name, v.Body)
			}
			if len(group) == 100 {
				ui.Text(c, locale.T(c, "请在 GitHub 查看完整内容")).FontSize(12).TextColor(p.amber)
			}
		}
	})
	ui.TextArea(c, &d.form.Body).FontSize(13).Height(76).Label(locale.T(c, "评论")).Placeholder(locale.T(c, "评论"))
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		options := []option{{string(forge.Discuss), actionName(c, forge.Discuss)}}
		if d.client.Valid(forge.Submission{Target: pr.Pull, Action: forge.Approve}) {
			for _, a := range []forge.Action{forge.Changes, forge.Approve} {
				options = append(options, option{string(a), actionName(c, a)})
			}
		}
		ui.Row(c).Width(188).Height(m.currentDensity().controlHeight()).Children(func() {
			choose(c, string(d.form.Action), options, func(value string) { d.form.Action = forge.Action(value) })
		})
		ui.Spacer(c)
		m.reviewButton(c, p, d)
	})
}
