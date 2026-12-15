package companion

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
)

func (m *Model) taskPage(c *ui.Context, h *host) {
	v, w, t := h.view, h.view.Work, c.Theme()
	ui.Row(c).Gap(5).Padding(10, 14).Children(func() {
		for _, s := range []string{"当前任务", "协作板", "交付物"} {
			if choice(c, s, h.history == s || s == "当前任务" && h.history == "") {
				h.history = s
				h.armed = ""
			}
		}
	})
	if h.history != "" && h.history != "当前任务" {
		section(c, h.history, func() {
			ui.TextInput(c, &h.filter).Height(44).Placeholder("搜索任务或负责人")
			count := 0
			for _, r := range w.Tasks {
				if h.history == "交付物" && r.State != "kept" && r.State != "reviewing" && r.State != "reverted" {
					continue
				}
				if !strings.Contains(strings.ToLower(r.Goal+" "+r.Owner), strings.ToLower(h.filter)) {
					continue
				}
				count++
				card(c, func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, r.Owner).Bold().Grow(1).SingleLine()
						tag(c, label(r.State), t.Accent)
					})
					ui.Text(c, r.Goal).Selectable()
					if len(r.Parts) > 0 {
						flow(c, r.Parts, w, nil)
					}
					for i, p := range r.Parts {
						muted(c, fmt.Sprintf("%02d   %s · %s   %s", i+1, p.Member, label(p.Status), p.Goal))
					}
					if button(c, "复用任务", false, !w.Ready) {
						if w.InRoom {
							h.goal = r.Goal
							h.goTo(collab)
						} else {
							f := h.formFor()
							f.text = r.Goal
							f.mode = "execute"
							h.goTo(chat)
						}
					}
				})
			}
			if count == 0 {
				muted(c, "没有匹配的任务")
			}
		})
		return
	}
	section(c, "run/"+v.State, func() {
		if w.Conflict {
			ui.Text(c, "工作区存在冲突，请先核对并处理文件。").TextColor(t.Danger)
			muted(c, strings.Join(w.Conflicts, "\n"))
			if button(c, "标记冲突已处理", false, h.busy) {
				h.confirm(link.Operation{Kind: "resolve"})
			}
			return
		}
		if v.Goal == "" && w.Review == nil {
			title(c, "准备开始")
			muted(c, "从对话提交个人任务，或在协作中安排模块与依赖。")
			if button(c, "前往对话", true, false) {
				h.goTo(chat)
			}
			if w.SavedReview && button(c, "恢复审查", false, h.busy) {
				h.confirm(link.Operation{Kind: "restore", Mode: "review"})
			}
			return
		}
		card(c, func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, v.Agent).SingleLine().Grow(1).Bold()
				tag(c, label(v.State), t.Accent)
			})
			ui.Text(c, v.Goal).LineHeight(1.4).Selectable()
			muted(c, "验证 · "+v.Verification)
			if len(v.Scope) > 0 {
				muted(c, "引用 · "+strings.Join(v.Scope, "，"))
			}
		})
		if w.Review != nil {
			m.review(c, h, w.Review)
			return
		}
		for i, s := range v.Steps {
			ui.Row(c).Gap(9).AlignItems(ui.Start).Children(func() {
				tag(c, fmt.Sprintf("%02d", i+1), t.Accent)
				ui.Text(c, s.Title).Grow(1).FontSize(14)
				if s.Status != "" {
					muted(c, label(s.Status))
				}
			})
		}
		if !w.Ready && v.Notice != "" {
			muted(c, v.Notice)
		}
		m.runControls(c, h)
		if v.State == "planned" || v.State == "failed" || v.State == "cancelled" {
			if button(c, "返回修改", false, h.busy) {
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

func (m *Model) review(c *ui.Context, h *host, r *link.Review) {
	busy := h.busy || h.view.Tests == "running"
	t := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		title(c, fmt.Sprintf("第 %d 轮审查", max(1, r.Round)))
		ui.Box(c).Grow(1)
		col := t.Accent
		if h.view.Tests == "passed" {
			col = t.Success
		}
		if h.view.Tests == "failed" {
			col = t.Danger
		}
		tag(c, "测试 · "+label(h.view.Tests), col)
	})
	if r.Notice != "" {
		muted(c, r.Notice)
	}
	if r.Answer != "" {
		ui.Text(c, r.Answer).Selectable()
	}
	if r.Output != "" {
		card(c, func() { ui.Text(c, r.Output).FontSize(12).Font(assets.FontMono).Selectable() })
	}
	ui.Row(c).Gap(8).Children(func() {
		if r.CanRetest && button(c, "重新验证", false, busy) {
			h.confirm(link.Operation{Kind: "retest"})
		}
		if button(c, "保存审查", false, busy) {
			h.confirm(link.Operation{Kind: "save"})
		}
	})
	if r.Round > 1 {
		ui.Row(c).Gap(5).Children(func() {
			if choice(c, "累计差异", !h.round) {
				h.round = false
			}
			if choice(c, "本轮差异", h.round) {
				h.round = true
			}
		})
		if button(c, "回到上一轮", false, busy) {
			h.confirm(link.Operation{Kind: "previous"})
		}
	}
	diff := r.Diff
	if h.round {
		diff = r.RoundDiff
	}
	if r.Partial {
		ui.Text(c, "差异未完整显示，请在主机核对并验收。").TextColor(t.Danger)
	}
	if len(r.Files) > 0 {
		muted(c, strings.Join(r.Files, "\n"))
		if diff != "" {
			m.diff(c, diff)
		}
		if !r.Partial && !h.round {
			if button(c, "按文件或差异块处理", false, busy) {
				if h.file == "" {
					h.file = r.Files[0]
					h.hunk = "-1"
				} else {
					h.file = ""
				}
			}
			if h.file != "" {
				old := h.file
				pick(c, &h.file, r.Files, r.Files, "选择文件")
				if old != h.file {
					h.hunk = "-1"
				}
				ids, names := []string{"-1"}, []string{"整个文件"}
				for i, name := range r.Hunks[h.file] {
					ids = append(ids, strconv.Itoa(i))
					names = append(names, fmt.Sprintf("%d  %s", i+1, name))
				}
				pick(c, &h.hunk, ids, names, "选择范围")
				i, _ := strconv.Atoi(h.hunk)
				ui.Row(c).Gap(8).Children(func() {
					for _, pair := range [][2]string{{"keep", "保留所选"}, {"revert", "撤销所选"}} {
						if button(c, pair[1], false, busy) {
							h.confirm(link.Operation{Kind: "partial", Mode: pair[0], Target: h.file, Hunk: i})
						}
					}
				})
			}
			ui.Row(c).Gap(8).Children(func() {
				if button(c, "回退变更", false, busy) {
					h.confirm(link.Operation{Kind: "revert"})
				}
				if button(c, "保留变更", true, busy) {
					h.confirm(link.Operation{Kind: "keep"})
				}
			})
		}
	} else if button(c, "返回草稿", false, busy) {
		h.confirm(link.Operation{Kind: "redraft"})
	}
	line(c)
	ui.TextArea(c, &h.feedback).Height(88).Placeholder("写下修改意见，让成员继续处理…")
	if r.Output != "" {
		ui.Checkbox(c, &h.withLog, "附上测试输出")
	}
	if button(c, "继续修改", false, busy || strings.TrimSpace(h.feedback) == "") {
		op := link.Operation{Kind: "revise", Text: h.feedback}
		if h.withLog {
			op.Mode = "log"
		}
		h.confirm(op)
	}
}

// Bound the number of layout nodes for large patches. The complete text
// remains selectable even when line highlighting is skipped.
func (m *Model) diff(c *ui.Context, diff string) {
	t, colors := c.Theme(), m.colors.Semantic
	ui.Column(c).Radius(12).Clip().Border(1, t.Border).Padding(6, 0).Children(func() {
		if strings.Count(diff, "\n") >= 150 {
			ui.Text(c, diff).Padding(4, 10).Font(assets.FontMono).FontSize(12).LineHeight(1.35).Selectable()
			return
		}
		for line := range strings.SplitSeq(strings.TrimSuffix(diff, "\n"), "\n") {
			bg, fg := t.Surface, t.Text
			switch {
			case strings.HasPrefix(line, "@@"), strings.HasPrefix(line, "diff --git "):
				bg, fg = t.SurfaceHover, t.Accent
			case strings.HasPrefix(line, "+++ "), strings.HasPrefix(line, "--- "):
				fg = t.TextMuted
			case strings.HasPrefix(line, "+"):
				bg, fg = ui.Hex(colors.DiffAddBg), t.Success
			case strings.HasPrefix(line, "-"):
				bg, fg = ui.Hex(colors.DiffDelBg), t.Danger
			}
			ui.Text(c, line).Padding(3, 10).Font(assets.FontMono).FontSize(12).TextColor(fg).Background(bg).Selectable()
		}
	})
}
