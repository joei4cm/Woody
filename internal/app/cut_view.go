package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workflow"
)

func (m *Model) nodeWorkbench(c *ui.Context, p paint, w float32) {
	d := &m.director
	if results := d.transfer.results; results != nil {
		defer func() {
			if results != d.transfer.results {
				results.clearPreview()
			}
		}()
	}
	tr := func(k string) string { return locale.T(c, k) }
	_, height := c.Size()
	if panel := d.transfer.comparison; panel != nil {
		m.compareBoardView(c, p, w, panel)
		return
	}
	if panel := d.transfer.history; panel != nil {
		m.boardHistory(c, p, w, panel)
		return
	}
	split := w >= 750
	room := min(795, max(350, height-218))
	if !split {
		room = min(310, room)
	}
	queueVisible := m.queueBar(c, p)
	if queueVisible {
		room -= 48
	}
	ui.Row(c).Gap(4).AlignItems(ui.Center).Wrap().Children(func() {
		if m.sharing.host != nil && m.repoPath != "" && !m.opening {
			m.boardTrigger(c, p)
		}
		for _, tool := range []string{"md", "ics", "shot", "video", "join"} {
			meta := planTools[tool]
			label := tr(meta.name)
			disabled := len(d.proposal.Steps) >= firstClip
			if tool == "video" {
				label = tr("生视频")
				disabled = len(d.Clips) >= firstClip
			}
			if tool == "join" {
				disabled = d.Cut != nil
			}
			tone := cutCard{kind: tool}.tone(p)
			b := assets.Control(c).Label("+ "+label).Tooltip("+ "+label).Height(30).Padding(0, 8).Gap(6).AlignItems(ui.Center).Radius(7).Disabled(disabled || d.planning)
			if b.Hovered() || b.FocusWithin() {
				b.Background(tone.Alpha(.1))
			}
			b.Children(func() {
				assets.PressIcon(c, b, meta.icon).TextColor(tone)
				ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(p.ink)
			})
			if b.Clicked() && !disabled && !d.planning {
				d.addNode(tool, m.canvasSeedText())
			}
		}
		ui.Spacer(c)
		if d.live != nil || m.liveRoom() != nil {
			m.liveBadge(c, p)
		} else if m.sharing.host != nil && m.repoPath != "" && !m.opening && len(m.sharing.host.Devices()) > 0 {
			if glyph(c, p, iconDevices, tr("跨设备接续"), tr("跨设备接续"), d.transfer.open, d.planning, true) {
				d.transfer = canvasTransfer{open: !d.transfer.open || d.transfer.boards != nil}
			}
		} else if d.transfer.boards == nil && d.transfer.results == nil {
			d.transfer = canvasTransfer{}
		}
		m.actionButton(c, p, tr("组件库"), assets.LibraryIcon, d.shelf.Open, d.planning, func() {
			m.cloud.open = false
			d.closeNodeResults()
			d.shelf.Toggle(m.loadComponents)
		})
		if glyph(c, p, assets.CloudIcon, tr("云端生成"), tr("云端生成")+" · Higgsfield / TapNow", m.cloud.open, false, true) {
			d.shelf.Open = false
			m.cloud.open = !m.cloud.open
			m.cloud.key = ""
		}
		if !queueVisible && d.media() {
			m.actionButton(c, p, tr("GPU 队列"), iconPanels, false, false, func() { d.gpu.opened = true; m.refreshGPU() })
		}
		if d.nodeCount() == 0 && d.live == nil {
			m.actionButton(c, p, tr("粘贴模板"), iconClipFile, false, d.planning, func() {
				r, err := workflow.ParseTemplate(c.ReadClipboard())
				if err != nil {
					d.problem = "请检查工作流"
					return
				}
				m.useTemplate(r)
			})
		} else if d.nodeCount() > 0 {
			m.actionButton(c, p, tr("复制模板"), iconFlow, false, d.planning, func() {
				r, err := d.Board.Compile(d.proposal, m.canvasModel())
				if err != nil || !d.configure(&r) {
					d.problem = "请检查工作流"
					return
				}
				raw, err := r.Template()
				if err != nil || scrub(raw) != raw {
					d.problem = "请检查工作流"
					return
				}
				c.WriteClipboard(raw)
				d.problem = ""
				m.creative.status = "已复制"
			})
		}
		if d.nodeCount() > 0 {
			if d.armed == "clear" {
				m.actionButton(c, p, tr("确认清空"), iconTrash, false, false, d.resetBoard)
				if glyph(c, p, iconClose, tr("取消"), tr("取消"), false, false, true) {
					d.armed = ""
				}
			} else if glyph(c, p, iconTrash, tr("清空"), tr("清空"), false, false, true) {
				d.armed = "clear"
			}
		}
	})

	if d.nodeCount() == 0 {
		d.closeNodeResults()
	}
	if d.live != nil {
		m.liveNotices(c, p)
		if split && d.live.conflict != nil {
			room = max(336, room-138)
		}
	}
	if d.transfer.open {
		m.canvasTransfers(c, p)
		if split && d.transfer.boards != nil {
			room = max(330, room-78-float32(min(4, len(m.liveBoards())))*36)
		} else if split && d.live != nil {
			room = max(336, room-108-float32(min(5, len(m.sharing.host.Devices())))*38)
		}
	}
	d.monitor.Wide = split && room >= 350 && d.selected == cutNode && d.Cut != nil && !d.draft && !m.cloud.open && !d.shelf.Open && d.transfer.results == nil && (d.live == nil || !d.live.discussion.open)
	board := func() {
		ui.Column(c).Gap(8).Children(func() {
			if d.gpu.enlarged && d.gpu.picture != nil {
				framePanel(c, p, d.gpu.picture, room-40)
				m.actionButton(c, p, tr("返回"), iconBack, false, false, func() { d.gpu.enlarged = false })
				return
			}
			if d.paintMask && !d.draft && d.selected < len(d.proposal.Steps) {
				m.maskBoard(c, p, room-40)
				return
			}
			empty := d.nodeCount() == 0 && d.active == ""
			if empty {
				m.cutSurface(c, p, room)
				return
			}
			if d.monitor.Wide && d.monitor.Present(c, false, room, d.timeline(d.nodes(m.canvasModel())), m.cutPreview()) {
				return
			}
			m.cutViewport(c, p, w, room-38)
		})
	}
	inspect := func() {
		shell := ui.Column(c).Gap(8)
		if split {
			shell.Height(room)
		}
		shell.Children(func() {
			if d.shelf.Open && !d.planning {
				panel := func() { m.componentShelf(c) }
				if split {
					ui.Scroll(c.Key("component-shelf")).Grow(1).Basis(0).Children(panel)
				} else {
					panel()
				}
				return
			}
			if m.cloud.open {
				m.cloudSettings(c, p, split)
				return
			}
			if d.nodeCount() == 0 {
				ui.Scroll(c).Grow(1).Gap(8).Children(func() {
					if i := d.index(d.active); i >= 0 && d.Tasks[i].Wired {
						r := d.Tasks[i]
						live := d.activeNodes(r)
						ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, tr("执行中")).TextColor(p.brand).FontWeight(600)
							mutedCount(c, p, r.Completed(), len(r.Steps))
							ui.Spacer(c)
							if d.cancel != nil {
								m.actionButton(c, p, tr("停止等待"), iconStop, false, false, d.cancel)
							}
						})
						assets.StepTrack(c, r.Completed(), len(r.Steps), live[0].Ordinal == 0)
						if k := r.Cursor(); live[0].Ordinal == 0 && k < len(r.Steps) {
							ui.Text(c, routineStepLabel(c, k, r.Steps[k])).FontSize(13)
						}
						assets.NodeMeters(c, live, len(r.Steps))
					}
					if d.gpu.picture != nil && !d.gpu.enlarged {
						framePanel(c, p, d.gpu.picture, 214)
					}
					if d.live == nil {
						m.planSource(c, p)
					} else {
						ui.Text(c, tr("选中设备可查看并编辑此画布和引用的图片，后续修改自动同步。")).FontSize(13).TextColor(p.ink2)
					}
				})
				return
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ordinal := d.nodes(m.canvasModel())[d.selected].index
				if glyph(c, p, iconBack, tr("上一步"), tr("上一步"), false, ordinal <= 1, true) {
					d.revealNode(d.stepID(ordinal - 2))
				}
				ui.Text(c, fmt.Sprintf("%02d / %02d", ordinal, d.nodeCount())).FontFeatures("tnum").FontSize(12).FontWeight(600).TextColor(p.ink2)
				if glyph(c, p, iconForward, tr("下一步"), tr("下一步"), false, ordinal == d.nodeCount(), true) {
					d.revealNode(d.stepID(ordinal))
				}
				ui.Spacer(c)
				if !d.draft {
					m.resultsButton(c, p)
				}
				if d.draft {
					m.actionButton(c, p, tr("返回"), iconBack, false, false, func() { d.draft = false })
				} else if d.live != nil {
					thread := &d.live.discussion
					id := d.canvasIDs[d.selected]
					if glyph(c, p, iconDM, tr("节点评论"), tr("节点评论"), thread.open, id == 0, true) {
						d.closeNodeResults()
						thread.open = !thread.open
					}
				} else if d.live == nil {
					m.actionButton(c, p, tr("草稿"), iconComposeNote, false, false, func() { d.closeNodeResults(); d.draft = true })
				}
			})
			if results := d.transfer.results; results != nil {
				m.nodeResultInspector(c, p, results, split)
				ui.Box(c).Height(1).Background(p.line)
				m.scheduleView(c, p)
				if d.reviewing {
					d.closeNodeResults()
				}
				return
			}
			if d.live != nil && d.live.discussion.open && d.canvasIDs[d.selected] != 0 {
				m.nodeComments(c, p, split)
				return
			}
			if d.draft && d.live == nil {
				ui.Scroll(c).Grow(1).Children(func() { m.planSource(c, p) })
				return
			}
			// Identity follows the node across remote insertions and reordering.
			inspector := d.selected
			if d.live != nil && d.canvasIDs[inspector] != 0 {
				inspector = d.canvasIDs[inspector]
			}
			inner := func() {
				assets.Change(c, ui.Column(c).Key(inspector).Gap(9).Padding(12).Radius(11).Border(1, p.line).Background(p.elevated), inspector).Children(func() { m.inspectNode(c, p) })
			}
			if split {
				ui.Scroll(c.Key(inspector)).Basis(0).Grow(1).Children(inner)
			} else {
				inner()
			}
			if d.sweep.Axis != "" || d.cue != nil {
				return
			}
			if provider := m.selectedCloud(); provider != "" {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					assets.Inline(c, assets.CloudIcon).TextColor(p.brand)
					ui.Text(c, provider).FontSize(12).TextColor(p.ink2).Grow(1).Basis(0).SingleLine()
					m.actionButton(c, p, tr("云端生成"), iconSettings, false, false, func() { m.cloud.open = true })
				})
			} else if d.media() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					col := p.ink3
					if m.creative.scanned {
						col = p.green
					}
					statusDot(c, col)
					ui.Text(c, "ComfyUI · 127.0.0.1").FontSize(12).TextColor(p.ink2).SingleLine().Grow(1).Basis(0)
					m.actionButton(c, p, tr("检查连接"), iconScan, false, m.creative.cancel != nil, m.discoverMedia)
				})
				for _, file := range m.creative.missing {
					ui.Text(c, tr("缺少文件")+" · "+file).FontSize(12).TextColor(p.red).Tooltip(file)
				}
			}
			ui.Box(c).Height(1).Background(p.line)
			m.scheduleView(c, p)
		})
	}
	if split {
		ui.Row(c).Gap(14).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(board)
			ui.Column(c).Width(max(265, min(354, w*.275))).Children(inspect)
		})
	} else {
		board()
		inspect()
	}
}

func (d *personalDirector) media() bool {
	return len(d.Clips) > 0 || slices.ContainsFunc(d.proposal.Steps, func(s workflow.Idea) bool { return s.Tool == "shot" })
}

func (m *Model) inspectNode(c *ui.Context, p paint) {
	d, s := &m.director, &m.creative
	id := d.selected
	tr := func(k string) string { return locale.T(c, k) }
	nodes := d.nodes(m.canvasModel())
	n := nodes[id]
	trialModel := m.canvasModel()
	if n.kind == "video" {
		trialModel = d.Clips[id-firstClip].Model
	}
	ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
		assets.Symbol(c, planTools[n.kind].icon).TextColor(n.tone(p))
		ui.Text(c, fmt.Sprintf("%02d  %s", n.index, tr(n.title))).FontSize(14).FontWeight(600).Grow(1).Basis(0).SingleLine()
		if id == cutNode {
			ui.Text(c, "H.264   /   MP4").FontSize(11).TextColor(p.ink3).Tooltip("FFmpeg")
		}
		if d.cue == nil && d.sweep.Axis == "" && !d.tuning && !d.paintMask && (n.kind == "shot" || n.kind == "video") {
			m.sweepControls(c, p, id, trialModel, false)
		}
		if id < firstClip {
			if glyph(c, p, iconStepUp, tr("上移"), tr("上移"), false, id == 0, true) {
				d.moveSource(id, id-1)
			}
			if glyph(c, p, iconDown, tr("下移"), tr("下移"), false, id+1 >= len(d.proposal.Steps), true) {
				d.moveSource(id, id+1)
			}
		}
	})
	if d.cue != nil {
		g, refs, err := m.desktopCanvas()
		if err != nil {
			d.cue = nil
			d.problem = "请检查工作流"
			return
		}
		for i, ref := range refs {
			g.Nodes[i].Frame = liveFrameID("editor", ref)
		}
		closed, applied := d.cue.Panel(c, false, &g, d.observeIME, m.cueLibrary())
		if applied {
			d.cardRestore = map[int]referenceChange{}
			for i, n := range g.Nodes {
				if n.AcceptsCards() {
					f := &d.sample[d.stepID(i)]
					before := *f
					f.Continuity = n.Sampling.Continuity
					if o, ok := d.cue.Reference(n.ID); ok {
						item := m.materialLibrary().find(o.ID)
						f.reference = workflow.Reference{Name: item.Name, Digest: o.Digest}
						f.Mask, f.Denoise, f.undo, f.redo = n.Sampling.Mask, n.Sampling.Denoise, nil, nil
						f.loading, f.refPreview = nil, d.album.Picture
						d.cardRestore[n.ID] = referenceChange{before: before, after: f.Sampling, source: f.reference}
					}
				}
			}
			d.problem = ""
		}
		if closed {
			d.cue = nil
		}
		return
	}
	if d.sweep.Axis != "" && (n.kind == "shot" || n.kind == "video") {
		m.sweepControls(c, p, id, trialModel, true)
		return
	}
	if n.kind == "shot" && d.paintMask {
		m.guideEditor(c, p, id)
		return
	}
	if d.tuning && (n.kind == "shot" || n.kind == "video") {
		m.actionButton(c, p, tr("返回"), iconBack, false, false, func() { d.tuning = false })
		m.sampleEditor(c, p, id)
		return
	}
	selectModel := func(video bool, model string, set func(string)) {
		label := tr("图片模型")
		if video {
			label = tr("视频模型")
		}
		ui.Row(c).AlignItems(ui.Center).Gap(4).Wrap().Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(p.ink2)
			ui.Spacer(c)
			m.actionButton(c, p, tr("组件库"), assets.LibraryIcon, d.shelf.Open, d.planning, func() {
				m.cloud.open = false
				d.closeNodeResults()
				d.shelf.Toggle(m.loadComponents)
			})
			if glyph(c, p, assets.CloudIcon, tr("云端生成"), "Higgsfield · TapNow", workflow.IsCloud(model), false, true) {
				m.cloud.open = true
			}
		})
		opts := []option{{"", tr("选择模型")}}
		current := ""
		for _, file := range m.canvasModels(s.models) {
			prof := workflow.VideoProfile(file)
			if video && prof.Name == "" || !video && !workflow.IsImage(file) {
				continue
			}
			if model == file {
				current = model
			}
			name := file
			if video && !workflow.IsCloud(file) {
				name = prof.Name + "  ·  " + file
			}
			opts = append(opts, option{file, name})
		}
		dests := []int{id}
		if !video {
			dests = nil
			for i, n := range d.proposal.Steps {
				if n.Tool == "shot" {
					dests = append(dests, i)
				}
			}
		}
		apply := func(v string) {
			for _, idx := range dests {
				f := &d.sample[idx]
				f.Sampling = f.Sampling.ForModel(v)
			}
			set(v)
			m.cloud.switchModel = ""
		}
		q := &m.cloud
		if q.switchID != id {
			q.switchModel = ""
		}
		ui.Row(c).Height(32).Children(func() {
			choose(c, current, opts, func(v string) {
				for _, idx := range dests {
					f := d.sample[idx].Sampling
					next := f.ForModel(v)
					if workflow.IsCloud(v) && f != next || f.Continuity != next.Continuity {
						q.switchID, q.switchModel = id, v
						return
					}
				}
				apply(v)
			})
		})
		if v := q.switchModel; v != "" && slices.ContainsFunc(opts, func(opt option) bool { return opt.key == v }) {
			warning := tr("切换会重置同类节点的本地采样参数")
			if !workflow.IsCloud(v) {
				warning = tr("移除卡片") + " · " + tr("角色卡") + " / " + tr("场景卡")
			}
			ui.Text(c, v+" · "+warning).FontSize(12).TextColor(p.amber)
			ui.Row(c).Gap(4).Wrap().Children(func() {
				m.actionButton(c, p, tr("取消"), iconClose, false, false, func() { q.switchModel = "" })
				m.actionButton(c, p, tr("重置"), iconCheck, false, false, func() { apply(v) })
			})
		}
		if workflow.IsCloud(model) && current == "" {
			ui.Text(c, model).FontSize(12).TextColor(p.amber)
		}
		if s.scanned && len(opts) == 1 {
			ui.Text(c, tr("未找到兼容模型")).FontSize(12).TextColor(p.red)
		}
	}
	editor := func(text *string) {
		d.observeIME(ui.TextAreaBase(c.Key("node-text"), text).Label(tr("编辑")).Placeholder(tr("提示词")).Height(92).LineHeight(1.45).FontSize(14).Padding(10).Radius(8).Background(p.canvas).Border(1, p.lineStrong))
	}
	switch {
	case id < firstClip:
		idea := &d.proposal.Steps[id]
		if idea.Tool == "shot" {
			selectModel(false, m.canvasModel(), m.setCanvasModel)
		}
		editor(&idea.Text)
		if idea.Tool == "ics" {
			if _, bad := workflow.Agenda(idea.Text); bad != 0 {
				ui.Text(c, fmt.Sprintf(tr("请检查第 %d 行的日期和时间"), bad)).FontSize(12).TextColor(p.red)
			}
		}
	case id < cutNode:
		clip := &d.Clips[id-firstClip]
		selectModel(true, clip.Model, func(v string) {
			d.setClipModel(id-firstClip, v)
		})
		prof := workflow.VideoProfile(clip.Model)
		if prof.Name != "" && !workflow.IsCloud(clip.Model) {
			ui.Text(c, prof.Label()).TextColor(p.brand).FontSize(12).Tooltip(clip.Model)
		}
		if !prof.TextOnly {
			opts := []option{{"-1", tr("请连接分镜")}}
			for i, n := range d.proposal.Steps {
				if n.Tool == "shot" && clip.End != i+1 {
					opts = append(opts, option{fmt.Sprint(i), fmt.Sprintf("%02d  %s", i+1, limited(n.Text, 28))})
				}
			}
			ui.Text(c, tr("首帧")).FontSize(12).TextColor(p.ink2)
			ui.Row(c).Height(32).Children(func() {
				choose(c, fmt.Sprint(clip.Source), opts, func(v string) {
					fmt.Sscan(v, &clip.Source)
					if clip.Source < 0 || clip.End == clip.Source+1 {
						clip.End = 0
					}
				})
			})
		}
		if clip.Model == workflow.SeedanceFrame && clip.Source >= 0 {
			endShotPicker(c, p, clip, d.proposal.Steps)
		}
		if prof.AcceptsPrompt() {
			editor(&clip.Prompt)
		}
	case id == cutNode:

		clips := d.timeline(nodes)
		assets.CutTracks(c, false, clips, d.Cut, func(i int) { d.Cut = slices.Delete(d.Cut, i, i+1) }, m.materialLibrary().outputs(), true, true, m.cutPreview())
		ui.Row(c).Gap(5).Wrap().Children(func() {
			for i := range d.Clips {
				if !slices.Contains(d.Cut, i) {
					m.actionButton(c, p, fmt.Sprintf("+ %02d", nodes[firstClip+i].index), iconPlay, false, false, func() { d.connect(firstClip+i, cutNode) })
				}
			}
		})
	}
	model := m.canvasModel()
	if n.kind == "video" {
		model = d.Clips[id-firstClip].Model
	}
	if n.kind == "shot" || n.kind == "video" && (model == "" || workflow.VideoProfile(model).AcceptsPrompt()) {
		assets.CueButtons(c, false, d.sample[id].Continuity, func(scene bool) {
			g, _, err := m.desktopCanvas()
			if err != nil {
				d.problem = "请检查工作流"
				return
			}
			d.cue = assets.EditCue(g, scene)
		})
		if _, ok := d.cardRestore[d.canvasIDs[id]]; ok && d.undoReference(false) {
			m.actionButton(c, p, tr("撤销编辑")+" · "+tr("应用参考图"), iconBack, false, false, func() { d.undoReference(true) })
		}
	}
	if (n.kind == "shot" || n.kind == "video") && workflow.IsCloud(model) {
		assets.Change(c, ui.Column(c).Gap(6).Padding(8).Radius(7).Background(p.active), model).Children(func() {
			if workflow.IsSeedance(model) {
				f := &d.sample[id]
				sec, res := f.ClipSettings()
				choices := []option{}
				for k := 4; k <= 15; k++ {
					choices = append(choices, option{fmt.Sprint(k), fmt.Sprintf("%d s", k)})
				}
				ui.Row(c).Height(30).Gap(6).Children(func() {
					ui.Box(c).Grow(1).Basis(0).Children(func() {
						choose(c, fmt.Sprint(sec), choices, func(v string) {
							fmt.Sscan(v, &f.Seconds)
							if f.Seconds == 5 {
								f.Seconds = 0
							}
						})
					})
					ui.Box(c).Grow(1).Basis(0).Children(func() {
						choose(c, res, []option{{"480p", "480p"}, {"720p", "720p"}, {"1080p", "1080p"}}, func(v string) {
							f.Resolution = v
							if v == "720p" {
								f.Resolution = ""
							}
						})
					})
				})
			}
			if model == workflow.SeedanceFrame {
				label := tr("首帧将上传到 Higgsfield")
				if d.Clips[id-firstClip].End > 0 {
					label = tr("首尾帧将上传到 Higgsfield")
				}
				ui.Text(c, label).FontSize(12).TextColor(p.amber)
			} else {
				ui.Row(c).Height(30).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, tr("全局画幅")).FontSize(12)
					choose(c, d.aspect, []option{{"", "16:9"}, {"9:16", "9:16"}, {"1:1", "1:1"}}, func(v string) { d.aspect = v })
				})
			}
			m.actionButton(c, p, tr("下次运行时重新生成"), iconCanvasDice, false, false, func() { s := workflow.Sampling{}; s.Pin(); d.sample[id].seed = fmt.Sprint(s.Seed) })
		})
	} else if n.kind == "shot" || n.kind == "video" {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Wrap().Children(func() {
			m.actionButton(c, p, tr("采样参数"), iconSettings, false, false, func() { d.tuning = true })
			if n.kind == "shot" {
				m.actionButton(c, p, "LoRA · ControlNet · "+tr("局部重绘"), iconPalette, false, false, func() { d.paintMask = true; d.tuning = false })
			}
		})
	}
	ui.Row(c).AlignItems(ui.Center).Gap(5).Wrap().Children(func() {
		if n.kind == "shot" && len(d.Clips) < firstClip {
			m.actionButton(c, p, tr("图生视频"), iconPlay, false, false, func() { d.addNode("video", "") })
		}
		if n.kind == "shot" || n.kind == "video" {
			if glyph(c, p, iconPlus, tr("复制节点"), tr("复制节点"), false, !d.canDuplicate(id), true) {
				d.duplicate(id)
				return
			}
		}
		ui.Spacer(c)
		if glyph(c, p, iconTrash, tr("移除步骤"), tr("移除步骤"), false, false, true) {
			d.removeNode(id)
		}
	})
	if d.selected == id && (id < firstClip || id >= cutNode || id-firstClip < len(d.Clips)) {
		m.takeControls(c, p, id)
	}
}

func (d *personalDirector) scaleView(delta float32) {
	if d.zoom <= 0 {
		return
	}
	z := max(.24, min(1.6, d.zoom+delta))
	d.pan.X *= z / d.zoom
	d.pan.Y *= z / d.zoom
	d.manualView, d.zoom = true, z
}

func (d *personalDirector) timeline(nodes [cutNode + 1]cutCard) []assets.TimelineClip {
	var clips []assets.TimelineClip
	for _, src := range d.Cut {
		clip := &d.Clips[src]
		clips = append(clips, assets.TimelineClip{Curves: true, Transitions: true, ID: src + 1, Number: nodes[firstClip+src].index, Model: clip.Model, Sample: d.sample[firstClip+src].Sampling, Trim: &clip.Trim})
	}
	return clips
}

// Keep the same viewport and pointer handlers in both layouts. Approvals,
// sync conflicts and output inspectors always reclaim the normal workspace.
func (m *Model) canFocusCanvas() bool {
	d := &m.director
	return d.nodeCount() > 0 && !d.reviewing && !d.blocked && !d.planning && d.problem == "" &&
		!d.paintMask && !d.gpu.enlarged && !d.transfer.open && d.transfer.history == nil && d.transfer.results == nil &&
		d.transfer.comparison == nil && d.transfer.device == nil && !d.shelf.Open && !m.cloud.open &&
		(d.live == nil || d.live.conflict == nil && !d.live.discussion.open)
}
func (m *Model) cutViewport(c *ui.Context, p paint, w, height float32) {
	d := &m.director
	tr := func(k string) string { return locale.T(c, k) }
	m.cutSurface(c, p, height)
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		if glyph(c, p, iconCollapse, tr("缩小"), tr("缩小"), false, d.zoom <= .24, true) {
			d.scaleView(-.1)
		}
		fit := assets.Control(c).Label(tr("适应画布")).Tooltip(tr("适应画布")).Width(52).Height(28).Center().Radius(6)
		if fit.Hovered() {
			fit.Background(p.hover)
		}
		fit.Children(func() {
			ui.Text(c, fmt.Sprintf("%.0f%%", d.zoom*100)).TextColor(p.ink2).FontSize(12).FontFeatures("tnum")
		})
		if fit.Clicked() {
			d.manualView = false
		}
		if glyph(c, p, iconExpand, tr("放大"), tr("放大"), false, d.zoom >= 1.6, true) {
			d.scaleView(.1)
		}
		assets.MapButton(c, &d.mapOpen, false)
		m.actionButton(c, p, tr("自动布局"), iconCanvas, false, false, func() { d.offset = [cutNode + 1]ui.Point{}; d.manualView = false; d.linking = 0 })
		ui.Spacer(c)
		if d.linking != 0 {
			ui.Text(c, tr("拖到下游模块，或点击后选择下游")).FontSize(12).TextColor(p.brand).SingleLine().Shrink(1)
			if glyph(c, p, iconClose, tr("取消"), tr("取消"), false, false, true) {
				d.linking, d.dragging = 0, false
			}
		} else if !d.boardEditors(c, p) && w >= 1000 && d.nodeCount() > 0 {
			ui.Text(c, tr("拖动端口连线，拖动画布平移")).SingleLine().Shrink(1).TextColor(p.ink3).FontSize(12)
		}
	})
}
