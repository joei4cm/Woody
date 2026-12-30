package companion

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

func appendGoal(draft, goal string) string {
	if strings.TrimSpace(draft) == "" {
		return goal
	}
	return draft + "\n" + goal
}

// Reusing history edits a draft. Preserve the user's mode and destination,
// including side questions and branches with a saved draft behind them.
func (h *host) reuseGoal(goal string) {
	w := h.view.Work
	if !w.Ready || h.busy || strings.TrimSpace(goal) == "" {
		return
	}
	if w.InRoom {
		h.goal = appendGoal(h.goal, goal)
		h.goTo(collab)
		return
	}
	f := h.formFor()
	f.text = appendGoal(f.text, goal)
	f.options = ""
	h.goTo(chat)
}

func taskMatches(c *ui.Context, q assets.Query, r link.Task) bool {
	if len(q) == 0 {
		return true
	}
	fields := []string{r.Owner, r.Goal, r.State, locale.T(c, label(r.State)), assets.TaskRefs(r.Issue, r.Pull)}
	for _, p := range r.Parts {
		fields = append(fields, p.Member, p.Goal)
	}
	return q.Matches(fields...)
}

func (m *Model) taskHistory(c *ui.Context, h *host) {
	w, t := h.view.Work, c.Theme()
	if h.focusedTask != "" {
		ui.Row(c).Gap(6).Padding(0, 12).AlignItems(ui.Center).Children(func() {
			if glyph(c, back, locale.T(c, "返回"), false, false) {
				h.focusedTask = ""
			}
			title(c, locale.T(c, "任务详情"))
		})
		section(c, "record/"+h.focusedTask, func() {
			for _, r := range w.Tasks {
				if r.ID == h.focusedTask {
					m.historyDetail(c, h, r)
					return
				}
			}
			muted(c, locale.T(c, "没有匹配的任务"))
		})
		return
	}
	if h.history == "交付物" && w.Studio != nil {
		label := locale.T(c, "工作流")
		if w.Studio.Active != "" {
			label += "  ·  " + locale.T(c, "执行中")
		} else if len(w.Studio.Items) > 0 {
			label += fmt.Sprintf("  ·  %d", len(w.Studio.Items))
		}
		if w.Studio.Canvas != nil && (w.Studio.Live != nil || h.studio.canvas.dirty || w.Studio.Incoming != nil || len(w.Studio.Canvas.Graph.Nodes) > 0) {
			name := locale.T(c, "创作画布")
			if w.Studio.Incoming != nil {
				name = locale.T(c, "接收画布") + " · " + w.Studio.Incoming.From
			}
			if gitActionRow(c, editorJoin, name, !fullAccess(h)) {
				h.openCanvas()
			}
		}
		if gitActionRow(c, studioIcon, label, !fullAccess(h)) {
			h.openStudio("")
		}
	}
	reset := func() { h.taskScroll = nil }
	ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(0, 14).Children(func() {
		name := locale.T(c, "搜索任务或负责人")
		if ui.TextInput(c, &h.filter).Label(name).Placeholder(name).Height(48).Border(1, assets.InputBorder(c)).Basis(0).Grow(1).Changed() {
			reset()
		}
		if h.filter != "" && glyph(c, xmark, locale.T(c, "清除搜索"), false, false) {
			h.filter = ""
			reset()
		}
	})
	board := h.history == "协作板"
	if board {
		ui.Row(c).Role(ui.RoleRadioGroup).Padding(4, 14).Gap(4).Children(func() {
			keys := []string{"全部", "未完成", "待验收"}
			if h.taskFilter == "需关注" || slices.ContainsFunc(w.Tasks, taskNeedsAttention) {
				keys = append(keys, "需关注")
			}
			for _, key := range keys {
				if choice(c, locale.T(c, key), h.taskFilter == key || key == "全部" && h.taskFilter == "") {
					h.taskFilter = key
					reset()
				}
			}
		})
	}
	q := assets.SearchTerms(h.filter)
	if h.taskScroll == nil {
		h.taskScroll = &ui.ScrollState{}
	}
	ui.Scroll(c).TrackScroll(h.taskScroll).Grow(1).Children(func() {
		ui.Column(c).Padding(8, 14).Gap(3).Children(func() {
			count := 0
			focus := -1
			if board && len(q) == 0 && (h.taskFilter == "" || h.taskFilter == "全部") {
				indices := assets.PendingTasks(w.Tasks, func(t link.Task) string { return t.State })
				records := make([]assets.PendingRecord, 0, len(indices))
				for _, i := range indices {
					r := w.Tasks[i]
					records = append(records, assets.PendingRecord{ID: r.ID, Goal: r.Goal, State: r.State, Owner: r.Owner, Label: locale.T(c, label(r.State)), Refs: assets.TaskRefs(r.Issue, r.Pull)})
				}
				pos, open := assets.PendingFocus(c, records, &h.pendingID, true)
				if pos >= 0 {
					focus = indices[pos]
					count++
					if open {
						h.focusedTask = w.Tasks[focus].ID
					}
				}
			}
			for i, r := range w.Tasks {
				if i == focus {
					continue
				}
				review := assets.ReviewStage(r.State)
				if !board && !review && r.State != "kept" && r.State != "reverted" {
					continue
				}
				if board && h.taskFilter == "待验收" && (!review || taskNeedsAttention(r)) {
					continue
				}
				if board && h.taskFilter == "需关注" && !taskNeedsAttention(r) {
					continue
				}
				if board && h.taskFilter == "未完成" {
					switch r.State {
					case "kept", "reverted", "cancelled", "done":
						continue
					}
				}
				if !taskMatches(c, q, r) {
					continue
				}
				if count > 0 {
					line(c)
				}
				count++
				state := locale.T(c, label(r.State))
				meta := r.Owner
				if refs := assets.TaskRefs(r.Issue, r.Pull); refs != "" {
					meta = strings.TrimSpace(meta + "  " + refs)
				}
				b := assets.Control(c).Key(r.ID).Label(r.Goal+" · "+meta+" · "+state).Gap(8).MinHeight(66).Padding(9, 6).Radius(8).AlignItems(ui.Center)
				if b.Hovered() {
					b.Background(t.SurfaceHover)
				}
				b.Children(func() {
					col := t.TextMuted
					switch r.State {
					case "failed", "blocked":
						col = t.Danger
					case "kept":
						col = t.Success
					case "review-pending", "review-findings", "reviewing", "assembled", "planned":
						col = t.Warning
					case "running", "planning":
						col = t.Accent
					}
					assets.RecordMark(c, b, r.State, col)
					ui.Column(c).Basis(0).Grow(1).Gap(4).Children(func() {
						ui.Text(c, r.Goal).FontSize(assets.ReadingSize(c, 14)).FontWeight(500).MaxLines(2)
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Text(c, state).TextColor(col).FontSize(12).SingleLine()
							ui.Text(c, meta).TextColor(t.TextMuted).FontSize(12).SingleLine().Basis(0).Grow(1)
						})
					})
					assets.Inline(c, nextIcon).TextColor(t.TextMuted)
				})
				if b.Clicked() {
					h.focusedTask = r.ID
				}
			}
			if count == 0 {
				ui.Column(c).Gap(12).Padding(22, 0).Center().Children(func() {
					assets.Feature(c, checks).TextColor(t.TextMuted)
					if len(w.Tasks) == 0 {
						muted(c, locale.T(c, "当前项目还没有任务"))
					} else {
						muted(c, locale.T(c, "没有匹配的任务"))
					}
					if h.filter != "" || board && h.taskFilter != "" && h.taskFilter != "全部" {
						if m.button(c, locale.T(c, "清除筛选"), false, false) {
							h.taskFilter = ""
							h.filter = ""
							reset()
						}
					}
				})
			}
		})
	})
}

func (m *Model) historyDetail(c *ui.Context, h *host, r link.Task) {
	w := h.view.Work
	ui.Column(c).Gap(12).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, r.Owner).Bold().Basis(0).Grow(1).SingleLine()
			tag(c, locale.T(c, label(r.State)), c.Theme().Accent)
		})
		ui.Text(c, r.Goal).FontSize(assets.ReadingSize(c, 15)).Selectable()
		if r.ID != "" && r.ID == w.CurrentTask && h.view.Goal != "" {
			if m.button(c, locale.T(c, "继续当前任务"), true, false) {
				history, record := h.history, h.focusedTask
				h.goTo(task)
				h.resumeHistory, h.resumeRecord = history, record
				return
			}
		}
		if w.GitHub && (r.Issue > 0 || r.Pull > 0) {
			ui.Row(c).Gap(8).Wrap().Children(func() {
				for _, ref := range []struct {
					name   string
					number int
				}{{"Issue", r.Issue}, {"PR", r.Pull}} {
					if ref.number > 0 && m.button(c, fmt.Sprintf("%s #%d", ref.name, ref.number), false, false) {
						source := h.history
						h.enterGitHub(ref.number)
						h.hub.jumpPull = ref.name == "PR"
						h.hub.returnHistory = source
					}
				}
			})
		} else if refs := assets.TaskRefs(r.Issue, r.Pull); refs != "" {
			muted(c, refs)
		}
		if w.Ready && strings.TrimSpace(r.Goal) != "" && gitActionRow(c, dm, locale.T(c, "追加到草稿"), h.busy) {
			h.reuseGoal(r.Goal)
			if h.tab == chat {
				m.panels.Input.Hidden = false
			}
		}
		if r.ID != "" && strings.TrimSpace(r.Goal) != "" && m.handoffPicker(c, h, r.ID) {
			return
		}
		if len(r.Parts) > 0 {
			m.flow(c, r.Parts, w, nil, false)
		}
		for i, p := range r.Parts {
			muted(c, fmt.Sprintf("%02d   %s · %s   %s", i+1, p.Member, locale.T(c, label(p.Status)), p.Goal))
		}
	})
}

func taskNeedsAttention(task link.Task) bool {
	return assets.NeedsAttention(task.State)
}
