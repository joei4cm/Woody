package companion

import (
	"fmt"
	"maps"
	"slices"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

var diffBoard = assets.Icon("diff")

func (m *Model) compareEntry(c *ui.Context, h *host, v *link.StudioView, l *canvasLive) bool {
	if l == nil || l.current.OriginID == "" || l.current.OriginID == l.current.ID {
		return false
	}
	origin := boardFor(v, l.current.OriginID)
	if origin == nil {
		return false
	}
	tr := func(s string) string { return locale.T(c, s) }
	text := tr("与源画布比较")
	disabled := !fullAccess(h) || !l.readyForBoard() || h.studio.browser.request != nil
	button := assets.Control(c).Label(text).Disabled(disabled).AlignItems(ui.Center).MinHeight(54).Radius(11).Padding(7, 10).Gap(10).Background(c.Theme().Accent.Alpha(.06))
	button.Children(func() {
		assets.PressIcon(c, button, diffBoard).TextColor(c.Theme().Accent)
		ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
			ui.Text(c, text).FontSize(14).FontWeight(550).MaxLines(2)
			ui.Text(c, boardName(c, origin)).FontSize(12).SingleLine().TextColor(c.Theme().TextMuted)
		})
		assets.Inline(c, nextIcon).TextColor(c.Theme().Accent)
	})
	if button.Clicked() && !disabled {
		m.compareBranch(h, l)
		return true
	}
	return false
}

func branchSide(c *ui.Context, g workflow.Canvas, id int, caption string, tone ui.Color, moved bool) {
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Box(c).Size(7, 7).Radius(4).Background(tone)
		ui.Text(c, caption).FontSize(13).FontWeight(550).TextColor(c.Theme().TextMuted).Grow(1).Basis(0)
	})
	switch {
	case id == 0:
		aspect := g.Aspect
		if aspect == "" {
			aspect = "16:9"
		}
		muted(c, aspect+"  "+g.Image)
	case g.Node(id) == nil:
		muted(c, locale.T(c, "已删除"))
	default:
		canvasNodeSummary(c, g, id, moved, nil)
	}
}

func (s *branchReview) difference(c *ui.Context, disabled bool) {
	tr := func(k string) string { return locale.T(c, k) }
	t := c.Theme()
	d := s.data
	ids := branchChanges(d.Origin, d.Branch, d.Conflicts)
	section(c, "difference/"+d.OriginVersion+"/"+d.BranchVersion, func() {
		title(c, fmt.Sprintf("%s · %d", tr("差异"), len(ids)))
		if len(ids) == 0 {
			muted(c, tr("没有差异"))
		}
		for i, id := range ids {
			if i != 0 {
				line(c)
			}
			x, y := d.Origin.Node(id), d.Branch.Node(id)
			moved := x != nil && y != nil && (x.X != y.X || x.Y != y.Y)
			ui.Column(c).Key(id).Gap(7).Children(func() {
				branchSide(c, d.Origin, id, tr("源画布"), t.TextMuted, moved)
				branchSide(c, d.Branch, id, tr("分支画布"), t.Accent, moved)
				if d.Blocked || !d.HasBase || !slices.Contains(d.Conflicts, id) {
					return
				}
				pick, chosen := s.choices[id]
				ui.Row(c).Gap(4).Padding(0, 4).Radius(10).Background(t.Background).AlignItems(ui.Center).Children(func() {
					for _, use := range []bool{false, true} {
						caption := tr("保留源画布")
						if use {
							caption = tr("采用分支")
						}
						name := caption
						if len(d.Conflicts) > 1 {
							name += fmt.Sprintf(" · %d", i+1)
						}
						button := assets.TouchChoice(c, name, caption, chosen && use == pick, 13).Disabled(disabled)
						if button.Clicked() && !disabled {
							s.choices[id] = use
						}
					}
				})
			})
		}
	})
}

func (s *branchReview) merged(c *ui.Context, g workflow.Canvas, complete bool) {
	tr := func(k string) string { return locale.T(c, k) }
	d := s.data
	key := fmt.Sprintf("%v", s.choices)
	assets.Change(c, ui.Column(c).Basis(0).Grow(1), key).Children(func() {
		section(c, "proposal/"+d.OriginVersion+"/"+d.BranchVersion, func() {
			title(c, tr("合并预览"))
			if !complete {
				if len(s.choices) < len(d.Conflicts) {
					muted(c, fmt.Sprintf("%s · %d / %d", tr("同步冲突"), len(s.choices), len(d.Conflicts)))
				} else {
					muted(c, tr("请先在画布中解决结构冲突。"))
				}
				return
			}
			if workflow.EqualContent(g, d.Origin) {
				muted(c, tr("没有差异"))
				return
			}
			aspect := g.Aspect
			if aspect == "" {
				aspect = "16:9"
			}
			muted(c, fmt.Sprintf("%s · %d    %s  %s", tr("步骤"), len(g.Nodes), aspect, g.Image))
			canvasSummary(c, g)
		})
	})
}

func (m *Model) comparePage(c *ui.Context, h *host, v *link.StudioView, l *canvasLive, busy, wide bool) {
	b := &h.studio.browser
	s := b.merge
	tr := func(k string) string { return locale.T(c, k) }
	if s == nil || l == nil {
		b.close()
		return
	}
	if b.request != nil || s.data == nil {
		ui.Column(c).Grow(1).Center().Gap(8).Padding(14).Children(func() {
			if b.request != nil {
				assets.Activity(c, c.Theme().Accent)
				muted(c, tr("正在同步"))
			} else {
				muted(c, tr("主机状态已更新，请重新核对"))
			}
		})
		return
	}
	d := s.data
	result, complete := d.Result(s.choices)
	stale := !s.current(v, l) || b.failed || !fullAccess(h)
	blocked := !d.HasBase || d.Blocked
	ok := !stale && !blocked && complete && !s.waiting(&h.studio) && l.readyForBoard() && !workflow.EqualContent(result, d.Origin)
	if !ok || !maps.Equal(s.approved, s.choices) {
		b.armed = false
	}
	notice := ""
	switch {
	case stale:
		notice = tr("主机状态已更新，请重新核对")
	case !d.HasBase:
		notice = tr("缺少共同版本，仅可比较。")
	case d.Blocked || !complete && len(s.choices) == len(d.Conflicts):
		notice = tr("请先在画布中解决结构冲突。")
	case s.waiting(&h.studio):
		notice = tr("源画布") + " · " + tr("未同步")
	case !l.readyForBoard():
		notice = tr(l.label(h))
	case b.armed:
		notice = tr("合并将在源画布中创建新版本，分支仍保留。")
	case len(d.Conflicts) > 0 && !s.preview:
		state := "同步冲突"
		if complete {
			state = "已解决"
		}
		notice = fmt.Sprintf("%s · %d / %d", tr(state), len(s.choices), len(d.Conflicts))
	}
	if notice != "" {
		assets.Change(c, ui.Column(c).Padding(9, 14).Background(c.Theme().Accent.Alpha(.055)), notice).Children(func() { muted(c, notice) })
	}
	if wide && !blocked {
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(func() { s.difference(c, stale || b.armed) })
			ui.Box(c).Width(1).Background(c.Theme().Border)
			s.merged(c, result, complete)
		})
	} else {
		assets.Change(c, ui.Column(c).Grow(1).Basis(0), s.preview).Children(func() {
			if !s.preview && !b.armed || blocked {
				s.difference(c, stale || b.armed)
			} else {
				s.merged(c, result, complete)
			}
		})
	}
	line(c)
	ui.Row(c).Padding(0, 8).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		if b.armed {
			if m.button(c, tr("取消"), false, false) {
				b.armed = false
				return
			}
			ui.Spacer(c)
			if m.action(c, tr("确认合并"), reviewKeep, true, busy || !ok) {
				op, allowed := h.studio.mergeOperation(v)
				b.armed = false
				if allowed {
					m.studioSend(h, op)
				}
			}
			return
		}
		if s.preview && !wide {
			if m.action(c, tr("差异"), diffBoard, false, false) {
				s.preview = false
				return
			}
		} else {
			w, _ := viewport(c)
			open := false
			if blocked || wide || w >= 370 && c.Preferences().TextScale <= 1.15 {
				open = m.action(c, tr("打开源画布"), editorJoin, false, busy)
			} else {
				open = glyph(c, editorJoin, tr("打开源画布"), false, busy)
			}
			if open {
				h.studio.joinLive(boardFor(v, s.origin))
				return
			}
		}
		ui.Spacer(c)
		if !stale && !blocked {
			switch {
			case complete && workflow.EqualContent(result, d.Origin):
				muted(c, tr("没有差异"))
			case !s.preview && !wide:
				if m.action(c, tr("合并预览"), previewIcon, true, !complete) {
					s.preview = true
				}
			default:
				if m.action(c, tr("合并到源画布"), branch, true, busy || !ok) {
					s.approved = maps.Clone(s.choices)
					b.armed = true
				}
			}
		}
	})
}
