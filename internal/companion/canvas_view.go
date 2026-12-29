package companion

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

var canvasUndo = assets.Icon("edit-undo")
var canvasRedo = assets.Icon("edit-redo")

func canvasIssue(g workflow.Canvas, v *link.StudioView) (int, string) {
	if len(g.Nodes) == 0 {
		return 0, ""
	}
	_, id, err := g.Compile()
	if err != nil {
		if n := g.Node(id); n != nil {
			switch {
			case n.Tool == "shot" && g.Image == "":
				return id, "请选择图片模型"
			case n.Tool == "video" && n.Model == "":
				return id, "请选择视频模型"
			case n.Tool == "video" && !workflow.VideoProfile(n.Model).TextOnly && len(n.Inputs) == 0:
				return id, "请连接分镜"
			case n.Tool == "join" && len(n.Inputs) < 2:
				return id, "请连接至少两个视频"
			case n.Sampling.UsesFrame() && n.Frame == "":
				return id, "选择参考图"
			case n.Text == "":
				return id, "请填写节点内容"
			}
		}
		return id, "请检查工作流"
	}
	return canvasAssetsIssue(g, v)
}
func canvasAssetsIssue(g workflow.Canvas, v *link.StudioView) (int, string) {
	for _, node := range g.Nodes {
		if node.Tool != "join" {
			continue
		}
		for _, idx := range node.Inputs {
			if clip := g.Node(idx); clip != nil && clip.Trim.Track != (workflow.Track{}) {
				if !v.TrackSupport || clip.Trim.Track.Transition.Style != "" && !v.TransitionSupport || clip.Trim.Track.Motion.Enabled && !v.KeyframeSupport || clip.Trim.Track.Motion.CustomCurve() && !v.CurveSupport {
					return node.ID, "请检查工作流"
				}
				if id := clip.Trim.Track.Voice.ID; id != "" && !slices.ContainsFunc(v.Materials, func(o link.Output) bool { return o.ID == id && o.Format == "wav" }) {
					return node.ID, "缺少文件"
				}
			}
		}
	}
	for _, n := range g.Nodes {
		if n.Tool == "shot" && !slices.Contains(v.Models, g.Image) {
			return n.ID, "请选择图片模型"
		}
		if n.Tool == "video" && !slices.Contains(v.Models, n.Model) {
			return n.ID, "请选择视频模型"
		}
		if n.Sampling.LoRA != "" && !slices.Contains(v.LoRAs, n.Sampling.LoRA) || n.Sampling.Control != "" && !slices.Contains(v.Controls, n.Sampling.Control) {
			return n.ID, "缺少文件"
		}
		if n.Frame != "" && !slices.ContainsFunc(v.Items, func(o link.Output) bool { return n.Frame == o.ID && o.Format == "png" }) {
			return n.ID, "选择参考图"
		}
	}
	return 0, ""
}

func (m *Model) canvasPage(c *ui.Context, h *host, v *link.StudioView) {
	h.studio.authorizeBoards(v)
	h.studio.album.Recheck(v.Materials)
	if len(v.Materials) > 0 {
		augmented := *v
		augmented.Items = append(slices.Clone(v.Items), v.Materials...)
		v = &augmented
	}
	l := h.studio.activeLive()
	s := h.studio.activeCanvas()
	tr := func(k string) string { return locale.T(c, k) }
	if l != nil {
		defer l.afterBody(c, m, h, l.stamp)
		v = l.projection(v)
	} else {
		s.sync(v.Canvas)
	}
	e := &s.editor
	g := &e.graph
	conflict := s.base != v.Canvas.Version
	if l != nil {
		conflict = len(l.conflicts) > 0
	}
	if conflict || len(g.Nodes) == 0 || s.share || s.compare != nil || s.review != nil || e.page != "" || v.Problem != "" || h.studio.results != nil || h.studio.browser.page != "" {
		e.canvasFocus = false
	}
	busy := !fullAccess(h) || h.busy || h.outstanding != nil || h.view.Receipt == nil || v.Active != ""
	if h.studio.results != nil {
		m.nodeResultsPage(c, h)
		return
	}
	if v.MultiCanvas && h.studio.browser.page != "" {
		m.boardPage(c, h, h.view.Work.Studio, l, busy)
		return
	}
	e.plane.editors, e.plane.comments = nil, nil
	if l != nil && fullAccess(h) && !l.offline {
		e.plane.editors, e.plane.comments = l.current.Editors, l.current.Comments
	}
	offerID := ""
	if v.Incoming != nil {
		offerID = v.Incoming.ID
	}
	if s.share && (s.shareVersion != v.Canvas.Version || s.offerID != offerID || !fullAccess(h)) {
		s.share, s.peer = false, ""
		h.notice = "主机状态已更新，请重新核对"
	}
	submitted := v.Canvas.Submitted
	if l != nil && l.reviewNode != 0 {
		submitted = ranBoardNode(l.current, l.reviewNode)
	}
	if s.review != nil && (!fullAccess(h) || h.view.Work.Revision != s.workVersion || v.Active != "" || submitted) {
		s.review = nil
		h.notice = "主机状态已更新，请重新核对"
	}
	ui.Row(c).Padding(0, 6).AlignItems(ui.Center).Children(func() {
		backLabel := tr("关闭画布")
		if e.canvasFocus || s.share || s.compare != nil || s.review != nil || e.editing && !e.split || e.page != "" {
			backLabel = tr("返回")
		}
		if glyph(c, back, backLabel, false, false) {
			h.studio.canvasBack()
		}
		ui.Column(c).Grow(1).Basis(0).Children(func() {
			name := "创作画布"
			if l != nil {
				name = "共享画布"
			}
			ui.Text(c, tr(name)).FontSize(16).FontWeight(600).SingleLine()
			status := tr("草稿")
			switch {
			case l != nil:
				status = tr(l.label(h))
				if remain := time.Until(l.mergedUntil); remain > 0 && !l.offline && !l.dirty {
					status = tr("合并完成")
					c.After(remain)
				}
			case conflict:
				status = tr("主机状态已更新，请重新核对")
			case v.Incoming != nil:
				status = tr("接收画布")
			case s.dirty:
				status = tr("未同步")
			case v.Canvas.Submitted:
				status = tr("主机已接收操作")
			case s.base != "":
				status = tr("已同步")
			}
			ui.Text(c, status).TextColor(c.Theme().TextMuted).FontSize(12).SingleLine()
		})
		if s.review == nil && s.compare == nil && !s.share {
			if glyph(c, canvasUndo, tr("撤销编辑"), false, len(s.undo) == 0) {
				s.stepHistory(false)
			}
			if glyph(c, canvasRedo, tr("重做编辑"), false, len(s.redo) == 0) {
				s.stepHistory(true)
			}
			if e.canvasFocus {
				assets.CanvasFocus(c, &e.canvasFocus, true)
				return
			}
			if (v.Incoming != nil || len(v.CanvasPeers) > 0) && glyph(c, devices, tr("跨设备接续"), v.Incoming != nil, false) {
				s.share, s.peer, s.shareVersion, s.offerID = true, "", v.Canvas.Version, offerID
			}
			if glyph(c, reload, tr("检查连接"), v.Active == "scan", busy) {
				m.studioSend(h, link.Operation{Mode: "scan"})
			}
		}
	})
	line(c)
	if !h.studio.canvas.open {
		return
	}
	if (v.Live != nil || v.MultiCanvas) && !s.share && s.compare == nil && s.review == nil {
		if m.liveStrip(c, h, v, l) {
			c.After(time.Millisecond)
			return
		}
		if l != nil && !l.initialized {
			ui.Column(c).Grow(1).Center().Children(func() { muted(c, tr(l.label(h))) })
			return
		}
	}
	if s.share {
		m.canvasHandoff(c, h, v, busy)
		return
	}
	if s.review != nil || s.compare != nil {
		section(c, "canvas-review", func() {
			if s.compare != nil && l != nil {
				l.compareView(c)
			} else if s.compare != nil {
				title(c, tr("主机状态已更新，请重新核对"))
				title(c, tr("从桌面接续"))
				canvasSummary(c, s.compare.Graph)
				title(c, tr("草稿"))
				canvasSummary(c, *g)
			} else {
				context := hostIdentity(h)
				if l != nil {
					context += " · " + boardName(c, &l.current)
				} else if h.view.Project != "" && h.view.Project != context {
					context += " · " + h.view.Project
				}
				muted(c, context)
				if r, _, err := s.review.Graph.Compile(); err == nil {
					ord := func(i int) int {
						if l != nil && l.reviewNode > 0 {
							return l.editor.index(s.review.Graph.Nodes[i].ID)
						}
						return i
					}
					assets.CloudReview(c, r, ord)
					if v.TrialSupport {
						assets.TrialPicker(c, r, &s.trial, true, v.Planner, v.PlannerName, ord)
					}
					if v.BudgetSupport {
						assets.BudgetPicker(c, r, &s.cloudLimit, true)
					}
				}
				if l != nil && l.reviewNode > 0 {
					partialSummary(c, l, v)
				} else {
					title(c, tr("预览"))
					if v.Incremental {
						cacheEstimate(c, s.review.Graph, v.Cached)
					}
					canvasNodeSummary(c, s.review.Graph, 0, false, v.Cached)
				}
			}
		})
		line(c)
		ui.Row(c).Gap(6).Padding(0, 10).AlignItems(ui.Center).Wrap().Children(func() {
			if l != nil && s.compare != nil {
				if m.button(c, tr("使用共享版本"), false, !l.canResolve(false)) {
					l.resolve(false)
					return
				}
				ui.Spacer(c)
				if m.button(c, tr("保留我的版本"), true, !l.canResolve(true)) {
					l.resolve(true)
				}
			} else if old := s.compare; old != nil {
				if m.button(c, tr("使用主机版本"), false, busy) {
					local := g.Clone()
					s.load(old)
					s.undo = []workflow.Canvas{local}
					return
				}
				ui.Spacer(c)
				if m.button(c, tr("保留我的版本"), true, busy) {
					s.original = old.Graph.Clone()
					s.base = old.Version
					s.compare = nil
					s.dirty = true
					s.stamp++
				}
			} else if r := s.review; r != nil {
				if m.button(c, tr("取消"), false, false) {
					s.review = nil
				}
				ui.Spacer(c)
				_, issue := canvasIssue(r.Graph, v)
				op := link.Operation{Mode: "canvas-run", Target: r.Version, Revision: s.workVersion}
				ready := true
				if l != nil {
					if l.reviewNode > 0 {
						op, ready = l.reviewedPart(v)
					} else {
						op.Mode, op.Peer = "canvas-live-run", l.current.ID
						ready = l.canReview()
					}
				}
				label := tr("确认执行")
				if plan, _, err := r.Graph.Compile(); err == nil {
					if s.trial.Node > 0 {
						ready = ready && v.TrialSupport && s.trial.Node == plan.TrialTarget() && (s.trial.Judge == "" || s.trial.Judge == v.Planner)
						op.Mode = "canvas-trial-" + strings.TrimPrefix(op.Mode, "canvas-")
						op.Audition = s.trial
					}
					if _, count, _ := plan.CloudNodes(); count > 0 {
						label = tr("确认云端生成")
						op.CloudApproved = true
						if s.cloudLimit != nil {
							ready = ready && v.BudgetSupport
							op.Mode = "canvas-capped-" + strings.TrimPrefix(op.Mode, "canvas-")
							op.CloudLimit = *s.cloudLimit
						}
					}
				} else {
					ready = false
				}
				if m.action(c, label, play, true, busy || issue != "" || s.review == nil || !ready) {
					s.review = nil
					m.studioSend(h, op)
				}
			}
		})
		return
	}
	editing, page, source := e.editing, e.page, e.plane.source
	e.body(c, h, v, m)
	if l != nil && v.MultiCanvas {
		l.markInteraction(time.Now(), editing, page, source)
	}
	s.observe(c.Now())
	if l != nil {
		s.dirty = !workflow.EqualContent(*g, s.original)
	}
	if e.canvasFocus {
		return
	}
	line(c)
	id, issue := canvasIssue(*g, v)
	if v.Problem != "" {
		muted(c, tr(v.Problem))
	}
	ui.Row(c).Padding(0, 8).Gap(6).AlignItems(ui.Center).Children(func() {
		if conflict {
			if l != nil {
				ui.Text(c, l.conflictLabel(c)).TextColor(c.Theme().Warning).FontSize(13).Grow(1).Basis(0).MaxLines(2)
			}
			if m.action(c, tr("查看更改"), previewIcon, true, false) {
				s.compare = v.Canvas
			}
			return
		}
		nodeTools := l != nil && l.current.Enhanced && !l.offline && !l.rejected && g.Node(g.Selected) != nil
		if nodeTools {
			m.nodeActions(c, h, v, l, busy, issue != "")
		}
		if issue != "" {
			label := tr(issue)
			if id > 0 {
				label = fmt.Sprintf("%02d · %s", e.index(id)+1, label)
			}
			b := assets.Control(c).Label(label).Height(48).Basis(0).Grow(1).AlignItems(ui.Center).Gap(4)
			b.Children(func() {
				ui.Text(c, label).FontSize(13).MaxLines(2).TextColor(c.Theme().Warning).Grow(1).Basis(0)
				assets.Inline(c, nextIcon).TextColor(c.Theme().Warning)
			})
			if b.Clicked() {
				e.inspect(id)
			}
		} else {
			if len(g.Nodes) > 0 && !nodeTools {
				label := fmt.Sprintf("%s · %d", tr("步骤"), len(g.Nodes))
				if !e.editing && !e.split && !e.plane.manual && e.plane.zoom < .72 && e.plane.source == 0 && len(g.Nodes) > 1 && slices.ContainsFunc(g.Nodes, func(n workflow.CanvasNode) bool { return planeOutput(&n) }) {
					label = tr("长按节点连线")
				}
				ui.Text(c, label).MaxLines(2).Shrink(1).FontSize(13).TextColor(c.Theme().TextMuted)
			}
			ui.Spacer(c)
		}
		if l != nil {
			if l.rejected || l.offline {
				if m.action(c, tr("重新同步"), reload, false, false) {
					l.rejected = false
					l.readFirst = true
					l.next = time.Time{}
					h.next = time.Time{}
					c.After(time.Millisecond)
				}
			} else if m.action(c, tr("预览"), previewIcon, true, busy || !l.canReview() || issue != "" || len(g.Nodes) == 0) {
				l.reviewNode = 0
				s.cloudLimit = nil
				s.trial = workflow.TrialChoice{}
				s.review = v.Canvas
				s.workVersion = h.view.Work.Revision
			}
		} else if s.dirty || v.Canvas.Submitted {
			if m.action(c, tr("保存到主机"), reviewSave, true, busy || !g.ValidDraft()) {
				m.studioSend(h, link.Operation{Mode: "canvas-save", Canvas: &link.CanvasSlot{Graph: g.Clone(), Version: s.base}})
			}
		} else if m.action(c, tr("预览"), previewIcon, true, busy || issue != "" || s.base == "" || len(g.Nodes) == 0) {
			s.cloudLimit = nil
			s.trial = workflow.TrialChoice{}
			s.review = v.Canvas
			s.workVersion = h.view.Work.Revision
		}
	})
}

func canvasSummary(c *ui.Context, g workflow.Canvas) {
	canvasSummaryWhere(c, g, 0)
}
func canvasSummaryWhere(c *ui.Context, g workflow.Canvas, id int) {
	canvasNodeSummary(c, g, id, id != 0, nil)
}
func canvasNodeSummary(c *ui.Context, g workflow.Canvas, id int, coordinates bool, cached []int) {
	for i, n := range g.Nodes {
		if id != 0 && n.ID != id {
			continue
		}
		card(c, func() {
			label := fmt.Sprintf("%02d  %s", i+1, editorTitle(c, n.Tool))
			if len(n.Inputs) > 0 {
				label += "   ←"
				for _, in := range n.Inputs {
					label += fmt.Sprintf(" %02d", slices.IndexFunc(g.Nodes, func(x workflow.CanvasNode) bool { return x.ID == in })+1)
				}
			}
			if coordinates {
				label += fmt.Sprintf("   ·   X %.1f   Y %.1f", n.X, n.Y)
			}
			if slices.Contains(cached, n.ID) {
				ui.Row(c).AlignItems(ui.Center).Gap(7).Wrap().Children(func() {
					ui.Text(c, label).FontWeight(550).FontSize(14)
					tag(c, locale.T(c, "预计复用"), c.Theme().Accent)
				})
			} else {
				ui.Text(c, label).FontWeight(550).FontSize(14)
			}
			if text := n.Sampling.Continuity.Prompt(n.Text); text != "" {
				ui.Text(c, text).FontSize(14).Selectable()
			}
			model := n.Model
			if n.Tool == "shot" {
				model = g.Image
			}
			if model != "" {
				muted(c, model)
				if n.Sampling.Valid(model, g.Aspect) {
					muted(c, n.Sampling.Summary(model, g.Aspect))
				}
			}
			if n.Frame != "" {
				muted(c, "PNG · "+n.Frame[:min(len(n.Frame), 6)])
			}
			if n.Trim != (workflow.Trim{}) {
				muted(c, locale.T(c, "时间轴")+" · "+locale.T(c, "保留区间")+" · "+n.Trim.String())
			}
			if n.Sampling.Negative != "" {
				muted(c, n.Sampling.Negative)
			}
		})
	}
}
