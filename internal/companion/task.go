package companion

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

// taskTab marks the current view with a short rule below the label. The
// entire cell stays tappable, including the whitespace around the text.
func taskTab(c *ui.Context, label string, active bool) bool {
	t := c.Theme()
	b := assets.Control(c).Role(ui.RoleTab).AccessSelected(active).Label(label).Tooltip(label).
		Grow(1).Basis(0).MinHeight(48).Padding(5, 2).Center().Radius(5)
	fg := t.TextMuted
	if active || b.Hovered() || b.Focused() || b.Pressed() {
		fg = t.Accent
	}
	b.Children(func() {
		ui.Column(c).Shrink(1).Center().Gap(4).Children(func() {
			ui.Text(c, label).TextAlign(ui.Center).FontSize(assets.LabelSize(c, 13)).FontWeight(500).TextColor(fg)
			target := float32(0)
			if active {
				target = 1
			}
			k := target
			if !c.Preferences().ReduceMotion {
				k = b.Animate("underline", target, assets.ChangeTime)
			}
			ui.Box(c).Size(26, 2).Radius(1).Background(t.Accent).TransformOrigin(.5, .5).Scale(k, 1).Opacity(k)
		})
	})
	return b.Clicked()
}

func (m *Model) taskPage(c *ui.Context, h *host) {
	v, w, t := h.view, h.view.Work, c.Theme()
	if h.history == "GitHub" && w.GitHub {
		m.gitPage(c, h)
		return
	}
	_, height := viewport(c)
	if w.Permission != nil && height < 410 && (h.history == "" || h.history == "当前任务") {
		section(c, "permission", func() { m.permissionCard(c, h, w.Permission) })
		return
	}
	ui.Row(c).Padding(0, 10).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Role(ui.RoleTabList).Basis(0).Grow(1).Children(func() {
			for _, s := range []string{"当前任务", "协作板", "交付物"} {
				if taskTab(c, locale.T(c, s), h.history == s || s == "当前任务" && h.history == "") {
					h.focusedTask = ""
					if h.resumeHistory == s && (h.history == "" || h.history == "当前任务") {
						h.restoreHistory()
						h.armed = ""
						continue
					}
					h.resumeHistory, h.resumeRecord = "", ""
					if h.history != s {
						h.taskScroll = nil
					}
					h.history = s
					h.armed = ""
				}
			}
		})
		if w.GitHub {
			b := assets.Control(c).Label("GitHub").Tooltip("GitHub").Center().Size(48, 48).Radius(9)
			b.Children(func() {
				face := assets.Feedback(c, ui.Box(c).Size(28, 28).Radius(7).Center())
				assets.Selection(c, b, face, false)
				face.Children(func() { assets.ProviderMark(c, "github", false, 20) })
			})
			if b.Clicked() {
				h.enterGitHub(0)
			}
		}
	})
	if h.history != "" && h.history != "当前任务" {
		m.taskHistory(c, h)
		return
	}
	if w.Loop == nil || !w.Loop.Active {
		h.changeBar(c)
	}
	scroll := ui.Scroll(c).Key(fmt.Sprintf("run/%s/%d", v.State, h.runSequence)).Grow(1)
	h.patchPoint.Begin(scroll)
	sectionBody(c, scroll, 3, func() {
		if w.Conflict {
			ui.Text(c, locale.T(c, "工作区存在冲突，请先核对并处理文件。")).TextColor(t.Danger)
			muted(c, strings.Join(w.Conflicts, "\n"))
			if m.button(c, locale.T(c, "标记冲突已处理"), false, h.busy) {
				h.confirm(link.Operation{Kind: "resolve"})
			}
			return
		}
		if req := w.Permission; req != nil {
			m.permissionCard(c, h, req)
			return
		}
		if w.Cluster != nil && (v.State == "running" || w.Cluster.Warning != "") {
			activities(c, w.Cluster)
		}
		if v.Goal == "" && w.Review == nil {
			title(c, locale.T(c, "准备开始"))
			muted(c, locale.T(c, "从对话提交个人任务，或在协作中安排模块与依赖。"))
			if m.button(c, locale.T(c, "前往对话"), true, false) {
				h.goTo(chat)
			}
			if w.SavedReview && m.button(c, locale.T(c, "恢复审查"), false, h.busy) {
				h.confirm(link.Operation{Kind: "restore", Mode: "review"})
			}
			return
		}
		card(c, func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, v.Agent).SingleLine().Grow(1).Bold()
				tag(c, locale.T(c, h.taskStateLabel()), t.Accent)
			})
			ui.Text(c, v.Goal).LineHeight(1.4).Selectable()
			m.liveSteps(c, h)
			if v.Verification != "" {
				muted(c, locale.T(c, "验证 · ")+v.Verification)
			}
			if w.ScopedCode {
				languageServices(c, w)
				muted(c, locale.T(c, "输入文件或目录。允许模型检索和修改范围内的源码，目录内可新建和移动文件。最多 8 次模型调用。"))
				if w.AutoRepair {
					muted(c, locale.T(c, "测试失败时发送输出摘录，最多自动返修两次"))
				}
			}
			if len(v.Scope) > 0 {
				muted(c, locale.T(c, "引用 · ")+strings.Join(v.Scope, "，"))
			}
		})
		if r := w.Review; r != nil && fullAccess(h) && !r.Stale {
			report := r.Inspection
			if report == nil {
				report = r.History
			}
			assets.DeliverySummary(c, report, len(r.Files), h.view.Tests, true)
		}
		if w.Loop != nil && fullAccess(h) {
			var details func()
			if w.Review != nil && w.Review.CanInspect && len(w.Loop.Issues) > 0 {
				details = func() { h.reviewerOpen = true }
			}
			assets.RepairProgress(c, w.Loop, true, func() {
				if !h.busy {
					h.confirm(link.Operation{Kind: "stopLoop"})
				}
			}, func() {
				if !h.busy {
					h.confirm(link.Operation{Kind: "recheckLoop"})
				}
			}, details)
		}
		assets.TaskCost(c, w.TaskUsage)
		if len(w.Timeline) > 0 {
			if v.State == "running" || v.State == "planning" {
				title(c, locale.T(c, "工作时间线"))
				assets.Timeline(c, w.Timeline, &h.timelineRow, true)
			} else {
				reviewDisclosure(c, historyIcon, locale.T(c, "工作时间线"), &h.timelineOpen)
				if h.timelineOpen {
					assets.Timeline(c, w.Timeline, &h.timelineRow, true)
				}
			}
		}
		if w.Loop != nil && w.Loop.Active {
			return
		}
		for _, j := range w.Routes {
			if j.Dispatch != nil {
				card(c, func() {
					title(c, fmt.Sprintf("%02d  ·  %s", j.Index, j.Dispatch.Scope))
					ui.Text(c, j.Dispatch.Goal).FontSize(assets.ReadingSize(c, 14))
					m.dispatchCard(c, h, j.Index-1, j)
				})
			}
		}
		if w.Review != nil {
			m.review(c, h, w.Review)
			if len(w.Routes) == 0 {
				m.handoffPicker(c, h, "")
			}
			return
		}
		if len(w.Routes) == 0 && (w.Cluster == nil || len(w.Cluster.Tasks) == 0 || v.State != "running") && m.handoffPicker(c, h, "") {
			return
		}
		for i, s := range v.Steps {
			ui.Row(c).Gap(9).AlignItems(ui.Start).Children(func() {
				tag(c, fmt.Sprintf("%02d", i+1), t.Accent)
				ui.Text(c, s.Title).Grow(1).FontSize(assets.ReadingSize(c, 14))
				if s.Status != "" {
					muted(c, locale.T(c, label(s.Status)))
				}
			})
		}
		if !w.Ready && v.Notice != "" {
			muted(c, v.Notice)
		}
		m.runControls(c, h)
		if v.State == "planned" || v.State == "failed" || v.State == "cancelled" {
			if m.button(c, locale.T(c, "返回修改"), false, h.busy || h.outstanding != nil) {
				f := h.formFor()
				if f.text == "" {
					f.text = v.Goal
					f.mode = "execute"
				}
				h.confirm(link.Operation{Kind: "redraft"})
			}
		}
	})
}

var (
	reviewTest = assets.Icon("test-flask")
	reviewStop = assets.Icon("stop")
	reviewSave = assets.Icon("save")
	reviewUndo = assets.Icon("revert")
	reviewKeep = assets.Icon("check")
)

func (m *Model) review(c *ui.Context, h *host, r *link.Review) {
	busy := h.busy || h.outstanding != nil || h.view.Tests == "running" || r.Inspection != nil && r.Inspection.Running
	next := assets.NextReview(h.view.Tests, r.Stale, r.CanRetest, r.NeedsRiskAck, r.Inspection)
	t := c.Theme()
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Basis(0).Grow(1).AlignItems(ui.Start).Gap(4).Children(func() {
			title(c, fmt.Sprintf(locale.T(c, "第 %d 轮审查"), max(1, r.Round)))
			col := t.Accent
			if h.view.Tests == "passed" {
				col = t.Success
			}
			if h.view.Tests == "failed" {
				col = t.Danger
			}
			tag(c, locale.T(c, "测试 · ")+locale.T(c, label(h.view.Tests)), col)
		})
		if r.Stale {
			return
		}
		if h.view.Tests == "running" {
			if glyph(c, reviewStop, locale.T(c, "停止验证"), false, h.busy) {
				h.confirm(link.Operation{Kind: "stopTest"})
			}
		} else if r.CanRetest && next != assets.Verify && glyph(c, reviewTest, locale.T(c, "重新验证"), false, busy) {
			h.confirm(link.Operation{Kind: "retest"})
		}
		if glyph(c, reviewSave, locale.T(c, "保存审查"), false, busy) {
			h.confirm(link.Operation{Kind: "save"})
		}
	})
	if r.Stale {
		ui.Text(c, locale.T(c, "工作区有额外修改，为保护你的编辑已暂停此操作，请先核对文件")).TextColor(t.Danger)
		if m.button(c, locale.T(c, "保护外部编辑"), false, h.busy) {
			h.confirm(link.Operation{Kind: "protectEdits"})
		}
		return
	}
	if fullAccess(h) {
		switch next {
		case assets.Repair:
			if len(r.Files) > 0 && !r.Partial && m.action(c, locale.T(c, "起草返修"), quote, true, busy) {
				if strings.TrimSpace(h.feedback) == "" {
					h.withLog = false
				}
				assets.DraftRepair(c, &h.feedback)
				h.changes.revealFeedback = true
			}
		case assets.Verify:
			if m.action(c, locale.T(c, "重新验证"), reviewTest, true, busy) {
				h.confirm(link.Operation{Kind: "retest"})
			}
		}
	}
	if r.CanInspect && fullAccess(h) && (h.view.Work.Loop == nil || len(h.view.Work.Loop.Issues) == 0) {
		bg := t.Surface
		if next == assets.Inspect {
			bg = t.Warning.Alpha(.10)
		}
		b := assets.Control(c).MinHeight(48).Padding(0, 10).Gap(8).AlignItems(ui.Center).Radius(8).Background(bg).Label(locale.T(c, "独立复核"))
		b.Children(func() {
			assets.PressIcon(c, b, inspectIcon).TextColor(t.Accent)
			ui.Text(c, locale.T(c, "独立复核")).Grow(1).FontSize(13)
			if a := r.Inspection; a != nil {
				status := fmt.Sprint(len(a.Findings))
				if a.Running {
					status = locale.T(c, "进行中")
				} else if a.Error != "" {
					status = locale.T(c, "失败")
				}
				tag(c, status, t.Accent)
			}
			assets.Inline(c, nextIcon).TextColor(t.TextMuted)
		})
		if b.Clicked() {
			h.reviewerOpen = true
		}
	}
	if r.Notice != "" {
		muted(c, r.Notice)
	}
	if r.Answer != "" {
		ui.Text(c, r.Answer).Selectable()
	}
	longLog := len(r.Output) > 320 || strings.Count(r.Output, "\n") >= 5
	if longLog {
		reviewDisclosure(c, checks, locale.T(c, "测试输出"), &h.changes.logOpen)
	}
	if r.Output != "" && (!longLog || h.changes.logOpen) {
		card(c, func() {
			m.typePicker.Active.Monospace(ui.Text(c, r.Output).FontSize(m.typePicker.Active.CodeSize(c, 12))).Selectable()
		})
	}
	wasRound := h.round
	if r.Round > 1 {
		ui.Row(c).Gap(5).Children(func() {
			if choice(c, locale.T(c, "累计差异"), !h.round) {
				h.round = false
			}
			if choice(c, locale.T(c, "本轮差异"), h.round) {
				h.round = true
			}
		})
		if m.button(c, locale.T(c, "回到上一轮"), false, busy) {
			h.confirm(link.Operation{Kind: "previous"})
		}
	}
	if wasRound != h.round {
		h.file, h.hunk = "", ""
		h.changes.citation = ""
		h.jumpPatch = nil
		h.withLog = false
	}
	diff := r.Diff
	if h.round {
		diff = r.RoundDiff
	}
	if r.Partial {
		ui.Text(c, locale.T(c, "差异未完整显示，请在主机核对并验收。")).TextColor(t.Danger)
	}
	if len(r.Files) > 0 {
		if r.CanInspect {
			h.fileReview(c, r)
		} else if len(r.Files) > 5 {
			reviewDisclosure(c, filesChanged, fmt.Sprintf("%s · %d", locale.T(c, "文件变更"), len(r.Files)), &h.changes.filesOpen)
		}
		if !r.CanInspect && (len(r.Files) <= 5 || h.changes.filesOpen) {
			muted(c, strings.Join(r.Files, "\n"))
		}
		if diff != "" {
			if h.round {
				m.pagedDiff(c, h, "round", h.view.Work.Revision, diff, r.RoundPages)
			} else {
				m.pagedDiff(c, h, "work", h.view.Work.Revision, diff, r.Pages)
			}
		}
		if !r.Partial && !h.round {
			if r.Pages <= 1 && m.action(c, locale.T(c, "按文件或差异块处理"), filesChanged, false, busy) {
				if h.file == "" {
					h.selectChange(r)
				} else {
					h.file = ""
				}
			}
			if r.Pages <= 1 && h.file != "" {
				old := h.file
				pick(c, &h.file, r.Files, r.Files, locale.T(c, "选择文件"))
				if old != h.file {
					h.hunk = ""
				}
				ids, names := []string{"-1"}, []string{locale.T(c, "整个文件")}
				for i, name := range r.Hunks[h.file] {
					ids = append(ids, strconv.Itoa(i))
					names = append(names, fmt.Sprintf("%d  %s", i+1, name))
				}
				pick(c, &h.hunk, ids, names, locale.T(c, "选择范围"))
				i, invalid := strconv.Atoi(h.hunk)
				ui.Row(c).Gap(8).Children(func() {
					for _, pair := range [][2]string{{"keep", locale.T(c, "保留所选")}, {"revert", locale.T(c, "撤销所选")}} {
						if m.button(c, pair[1], false, busy || invalid != nil || i < -1 || i >= len(r.Hunks[h.file])) {
							h.confirm(link.Operation{Kind: "partial", Mode: pair[0], Target: h.file, Hunk: i})
						}
					}
				})
			}
			ui.Row(c).Gap(8).Children(func() {
				if m.action(c, locale.T(c, "回退变更"), reviewUndo, false, busy) {
					h.confirm(link.Operation{Kind: "revert"})
				}
				if m.action(c, locale.T(c, "保留变更"), reviewKeep, next == assets.Keep, busy) {
					h.confirm(link.Operation{Kind: "keep"})
				}
			})
		}
	} else if m.button(c, locale.T(c, "返回草稿"), false, busy) {
		h.confirm(link.Operation{Kind: "redraft"})
	}
	line(c)
	if h.changes.citation != "" {
		ui.Row(c).Padding(0, 4, 0, 10).Gap(6).Radius(8).AlignItems(ui.Center).Background(t.Surface).Children(func() {
			assets.Inline(c, quote).TextColor(t.Accent)
			ui.Text(c, h.changes.citation).Basis(0).Grow(1).FontSize(12)
			if glyph(c, xmark, locale.T(c, "取消引用"), false, false) {
				h.changes.citation = ""
			}
		})
	}
	height := float32(88)
	if strings.Count(h.feedback, "\n") >= 2 || len(h.feedback) > 120 {
		height = 146
	}
	feedback := ui.TextArea(c, &h.feedback).Height(height).Placeholder(locale.T(c, "写下修改意见，让成员继续处理…"))
	if h.changes.revealFeedback {
		feedback.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter})
		h.changes.revealFeedback = false
	}
	if r.Output != "" {
		ui.Checkbox(c, &h.withLog, locale.T(c, "附上测试输出"))
	}
	if m.button(c, locale.T(c, "继续修改"), false, busy || strings.TrimSpace(h.feedback) == "") {
		op := link.Operation{Kind: "revise", Text: h.feedback, Quote: h.changes.citation}
		if h.withLog && r.Output != "" {
			op.Mode = "log"
		}
		h.confirm(op)
	}
}

func (m *Model) diff(c *ui.Context, diff string) {
	ui.Column(c).Radius(9).Clip().Border(1, c.Theme().Border).Padding(6, 0).Children(func() { m.typePicker.Active.Patch(c, diff) })
}

func (m *Model) permissionCard(c *ui.Context, h *host, req *link.ToolRequest) {
	t := c.Theme()
	assets.Enter(c, ui.Column(c).Key(req.ID).Padding(15).Gap(12).Radius(14).Background(t.Background).Border(1, t.Accent.Alpha(.32))).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
			assets.Heading(c, localIcon).TextColor(t.Accent)
			ui.Text(c, locale.T(c, "工具审批")).FontWeight(600).Grow(1).Basis(0).SingleLine()
			assets.TimeLeft(c, h.permissionUntil)
		})
		if goal := h.view.Work.PermissionGoal; goal != "" {
			muted(c, req.Kind)
			ui.Text(c, goal).FontSize(assets.ReadingSize(c, 13)).MaxLines(3)
		} else {
			muted(c, h.view.Agent+" · "+req.Kind)
			ui.Text(c, h.view.Goal).FontSize(assets.ReadingSize(c, 13)).MaxLines(3)
		}
		line(c)
		ui.Text(c, req.Title).FontSize(assets.ReadingSize(c, 15)).FontWeight(600).Selectable()
		ui.Column(c).Padding(12).Radius(9).Background(t.Surface).Children(func() {
			m.typePicker.Active.Monospace(ui.Text(c, req.Input)).FontSize(m.typePicker.Active.CodeSize(c, 13)).Selectable()
		})
		ui.Row(c).Gap(10).Wrap().Children(func() {
			locked := !fullAccess(h) || h.busy || h.outstanding != nil || !time.Now().Before(h.permissionUntil)
			for _, kind := range []string{"denyOnce", "allowOnce"} {
				if m.button(c, locale.T(c, link.Actions[kind]), kind == "allowOnce", locked) {
					h.confirm(link.Operation{Kind: kind, Target: req.ID})
				}
			}
		})
	})
}

type pageView struct {
	key, body, problem, source string
	request                    *int
	page                       int
	loading                    bool
}

func (m *Model) pagedDiff(c *ui.Context, h *host, source, key, first string, pages int) {
	review := source == "work" || source == "round"
	draw := func(page int, body string) {
		if !review || !h.view.Work.SupportsPositions {
			m.diff(c, body)
			return
		}
		r := h.view.Work.Review
		if h.patchStamp != r.PatchID || h.patchPage != page || h.patchRound != h.round {
			h.patchPoint.ResetMark()
		}
		h.patchPage, h.patchStamp, h.patchRound = page, r.PatchID, h.round
		if target := h.jumpPatch; target != nil && target.Matches(h.view.Work) && target.Page == page && target.RoundOnly == h.round {
			h.patchPoint.Jump = target.Line
			h.jumpPatch = nil
		}
		ui.Column(c).Radius(9).Clip().Border(1, c.Theme().Border).Padding(6, 0).Children(func() { m.reviewPatch(c, h, body) })
	}
	if pages <= 1 {
		draw(1, first)
		return
	}
	p := &h.diffView
	if p.key != key || p.source != source {
		*p = pageView{key: key, source: source, body: first, page: 1}
	}
	request := func(n int) {
		if p.loading || n < 1 || n > pages {
			return
		}
		p.loading = true
		p.request = &n
		client := h.client
		go func() {
			v, e := client.GitHub(context.Background(), link.GitHubRequest{Action: "diff-page", Base: source, Body: key, Number: n})
			m.mu.Lock()
			defer func() { m.mu.Unlock(); m.refresh() }()
			if p.key != key || p.request != &n {
				return
			}
			p.loading = false
			if e != nil || v.DiffPages != pages {
				p.problem = "主机状态已更新，请重新核对"
				h.jumpPatch = nil
				return
			}
			p.body, p.page, p.problem = v.Patch, n, ""
		}()
	}
	if target := h.jumpPatch; review && target != nil && target.Matches(h.view.Work) && target.RoundOnly == h.round && target.Page != p.page {
		request(target.Page)
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		if glyph(c, back, locale.T(c, "上一页"), false, p.loading || p.page <= 1) {
			request(p.page - 1)
		}
		ui.Text(c, fmt.Sprintf("%d / %d", p.page, pages)).FontSize(13)
		if m.button(c, locale.T(c, "下一页"), false, p.loading || p.page >= pages) {
			request(p.page + 1)
		}
	})
	if p.problem != "" {
		muted(c, locale.T(c, p.problem))
	}
	draw(p.page, p.body)
}

// Show what is running on this host without putting a confirmation in chat.
func (m *Model) taskShortcut(c *ui.Context, h *host) {
	t := c.Theme()
	title := locale.T(c, "查看当前任务")
	state := locale.T(c, h.taskStateLabel())
	goal := h.view.Goal
	if goal == "" {
		goal = title
	}
	col := t.Accent
	if h.attention() {
		col = t.Warning
	}
	row := assets.Control(c).Label(title).MinHeight(52).Padding(6, 12).Margin(4, 12, 8).AlignItems(ui.Center).Radius(10).Gap(10).Background(col.Alpha(.08))
	row.Children(func() {
		assets.PressIcon(c, row, checks).TextColor(col)
		ui.Column(c).Basis(0).Grow(1).Gap(2).Children(func() {
			if state != "" {
				ui.Text(c, state).FontSize(12).SingleLine().TextColor(t.TextMuted)
			}
			ui.Text(c, goal).FontWeight(500).FontSize(14).SingleLine()
		})
		assets.Inline(c, nextIcon).TextColor(t.TextMuted)
	})
	if row.Clicked() {
		h.goTo(task)
	}
}

// Show only the host's step counts. A paused run keeps the last precise
// progress instead of looping an indeterminate animation behind a prompt.
func (m *Model) liveSteps(c *ui.Context, h *host) {
	v := &h.view
	if v.State != "running" && v.State != "planning" {
		return
	}
	active := !m.open && h.pending == nil && !h.positionMenu && (v.Work == nil || v.Work.Permission == nil && !v.Work.Conflict)
	done := 0
	current, next := "", ""
	for _, step := range v.Steps {
		switch step.Status {
		case "pending", "":
			if next == "" {
				next = locale.T(c, step.Title)
			}
		case "done":
			done++
		case "started":
			if current == "" {
				current = locale.T(c, step.Title)
			}
		}
	}
	if len(v.Steps) > 0 {
		if current == "" {
			current = locale.T(c, "步骤")
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			assets.Change(c, ui.Text(c, current).FontSize(12).TextColor(c.Theme().TextMuted).SingleLine().Basis(0).Grow(1), current)
			ui.Text(c, fmt.Sprintf("%d / %d", done, len(v.Steps))).FontFeatures("tnum").FontSize(12).FontWeight(600).TextColor(c.Theme().Accent)
		})
	}
	assets.StepTrack(c, done, len(v.Steps), active)
	assets.NextStep(c, next, v.Work != nil && v.Work.Permission != nil)
}
