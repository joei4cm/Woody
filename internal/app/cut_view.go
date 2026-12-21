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
	tr := func(k string) string { return locale.T(c, k) }
	ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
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
			m.actionButton(c, p, "+ "+label, meta.icon, false, disabled || d.planning, func() { d.addNode(tool, m.creative.text) })
		}
		ui.Spacer(c)
		if d.nodeCount() == 0 {
			m.actionButton(c, p, tr("粘贴模板"), iconClipFile, false, d.planning, func() {
				r, err := workflow.ParseTemplate(c.ReadClipboard())
				if err != nil {
					d.problem = "请检查工作流"
					return
				}
				m.useTemplate(r)
			})
		} else {
			m.actionButton(c, p, tr("复制模板"), iconFlow, false, d.planning, func() {
				r, err := d.Board.Compile(d.proposal, m.creative.model[0])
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
	_, height := c.Size()
	board := func() {
		ui.Column(c).Gap(8).Children(func() {
			if d.gpu.enlarged && d.gpu.picture != nil {
				framePanel(c, p, d.gpu.picture, min(710, max(370, height-310)))
				m.actionButton(c, p, tr("返回"), iconBack, false, false, func() { d.gpu.enlarged = false })
				return
			}
			if d.paintMask && !d.draft && d.selected < len(d.proposal.Steps) {
				m.maskBoard(c, p, min(710, max(370, height-290)))
				return
			}
			m.cutSurface(c, p, min(710, max(392, height-282)))
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				if glyph(c, p, iconCollapse, tr("缩小"), tr("缩小"), false, false, true) {
					d.zoom = max(.42, d.zoom-.1)
				}
				ui.Text(c, fmt.Sprintf("%.0f%%", d.zoom*100)).TextColor(p.ink2).FontSize(12)
				if glyph(c, p, iconExpand, tr("放大"), tr("放大"), false, false, true) {
					d.zoom = min(1.6, d.zoom+.1)
				}
				m.actionButton(c, p, tr("自动布局"), iconCanvas, false, false, func() { d.pan = ui.Point{}; d.offset = [cutNode + 1]ui.Point{}; d.zoom = 0 })
				ui.Spacer(c)
				if d.nodeCount() > 0 {
					ui.Text(c, tr("拖动端口连线，拖动画布平移")).SingleLine().Shrink(1).TextColor(p.ink3).FontSize(12)
				}
			})
		})
	}
	inspect := func() {
		ui.Column(c).Gap(12).Children(func() {
			if d.nodeCount() == 0 {
				if i := d.index(d.active); i >= 0 && d.Tasks[i].Wired {
					r := d.Tasks[i]
					ui.Text(c, tr("执行中")).TextColor(p.brand).FontWeight(600)
					assets.StepTrack(c, r.Cursor(), len(r.Steps), true)
					if k := r.Cursor(); k < len(r.Steps) {
						ui.Text(c, routineStepLabel(c, k, r.Steps[k])).FontSize(13)
					}
				}
				if d.gpu.picture != nil && !d.gpu.enlarged {
					framePanel(c, p, d.gpu.picture, 214)
				}
				m.planSource(c, p)
				return
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr("步骤")).FontWeight(600).FontSize(14)
				mutedCount(c, p, d.nodeCount(), cutNode+1)
				ui.Spacer(c)
				if d.draft {
					m.actionButton(c, p, tr("返回"), iconBack, false, false, func() { d.draft = false })
				} else {
					m.actionButton(c, p, tr("草稿"), iconComposeNote, false, false, func() { d.draft = true })
				}
			})
			if d.draft {
				m.planSource(c, p)
				return
			}
			assets.Change(c, ui.Column(c).Gap(10).Padding(12).Border(1, p.line).Background(p.subtle).Radius(10), d.selected).Children(func() {
				m.inspectNode(c, p)
			})
			if d.media() {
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
	if w >= 900 {
		ui.Row(c).Gap(18).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(board)
			ui.Column(c).Width(min(354, w*.275)).Children(inspect)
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
	nodes := d.nodes(s.model[0])
	n := nodes[id]
	ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
		assets.Symbol(c, planTools[n.kind].icon).TextColor(n.tone(p))
		ui.Text(c, fmt.Sprintf("%02d  %s", n.index, tr(n.title))).FontSize(14).FontWeight(600).Grow(1).Basis(0).SingleLine()
		if id < firstClip {
			if glyph(c, p, iconStepUp, tr("上移"), tr("上移"), false, id == 0, true) {
				d.moveSource(id, id-1)
			}
			if glyph(c, p, iconDown, tr("下移"), tr("下移"), false, id+1 >= len(d.proposal.Steps), true) {
				d.moveSource(id, id+1)
			}
		}
	})
	if n.kind == "shot" {
		if d.paintMask {
			m.guideEditor(c, p, id)
			return
		}
		m.actionButton(c, p, "LoRA · ControlNet · "+tr("局部重绘"), iconPalette, false, false, func() { d.paintMask = true; d.tuning = false })
	}
	if n.kind == "shot" || n.kind == "video" {
		disclosure(c, p, iconSettings, tr("采样参数"), &d.tuning)
		if d.tuning {
			m.sampleEditor(c, p, id)
			return
		}
	}
	selectModel := func(video bool, model string, set func(string)) {
		label := tr("图片模型") + "  ·  SDXL"
		if video {
			label = tr("视频模型")
		}
		ui.Text(c, label).FontSize(12).TextColor(p.ink2)
		opts := []option{{"", tr("选择模型")}}
		current := ""
		for _, file := range s.models {
			prof := workflow.VideoProfile(file)
			if video && prof.Name == "" || !video && !workflow.IsImage(file) {
				continue
			}
			if model == file {
				current = model
			}
			name := file
			if video {
				name = prof.Name + "  ·  " + file
			}
			opts = append(opts, option{file, name})
		}
		ui.Row(c).Height(32).Children(func() { choose(c, current, opts, set) })
		if s.scanned && len(opts) == 1 {
			ui.Text(c, tr("未找到兼容模型")).FontSize(12).TextColor(p.red)
		}
	}
	editor := func(text *string) {
		ui.TextAreaBase(c.Key(100+id), text).Label(tr("编辑")).Placeholder(tr("提示词")).Height(112).LineHeight(1.45).FontSize(14).Padding(10).Radius(8).Background(p.canvas).Border(1, p.lineStrong)
	}
	switch {
	case id < firstClip:
		idea := &d.proposal.Steps[id]
		if idea.Tool == "shot" {
			selectModel(false, s.model[0], func(v string) { s.model[0] = v })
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
		if prof.Name != "" {
			ui.Text(c, prof.Label()).TextColor(p.brand).FontSize(12).Tooltip(clip.Model)
		}
		if !prof.TextOnly {
			opts := []option{{"-1", tr("请连接分镜")}}
			for i, n := range d.proposal.Steps {
				if n.Tool == "shot" {
					opts = append(opts, option{fmt.Sprint(i), fmt.Sprintf("%02d  %s", i+1, limited(n.Text, 28))})
				}
			}
			ui.Text(c, tr("首帧")).FontSize(12).TextColor(p.ink2)
			ui.Row(c).Height(32).Children(func() { choose(c, fmt.Sprint(clip.Source), opts, func(v string) { fmt.Sscan(v, &clip.Source) }) })
		}
		if prof.Wan {
			editor(&clip.Prompt)
		}
	case id == cutNode:
		ui.Text(c, "FFmpeg  ·  H.264  /  MP4").FontSize(12).TextColor(p.ink2)
		for idx, src := range slices.Clone(d.Cut) {
			ui.Row(c).Key(src).Gap(4).AlignItems(ui.Center).Children(func() {
				clip := d.Clips[src]
				ui.Text(c, fmt.Sprintf("%02d  %s", nodes[firstClip+src].index, workflow.VideoProfile(clip.Model).Name)).FontSize(13).SingleLine().Grow(1).Basis(0)
				if glyph(c, p, iconStepUp, tr("上移"), tr("上移"), false, idx == 0, true) {
					d.Cut[idx-1], d.Cut[idx] = d.Cut[idx], d.Cut[idx-1]
				}
				if glyph(c, p, iconDown, tr("下移"), tr("下移"), false, idx+1 == len(d.Cut), true) {
					d.Cut[idx+1], d.Cut[idx] = d.Cut[idx], d.Cut[idx+1]
				}
				if glyph(c, p, iconClose, tr("断开连接"), tr("断开连接"), false, false, true) {
					d.Cut = slices.Delete(d.Cut, idx, idx+1)
				}
			})
		}
		ui.Row(c).Gap(5).Wrap().Children(func() {
			for i := range d.Clips {
				if !slices.Contains(d.Cut, i) {
					m.actionButton(c, p, fmt.Sprintf("+ %02d", nodes[firstClip+i].index), iconPlay, false, false, func() { d.connect(firstClip+i, cutNode) })
				}
			}
		})
	}
	ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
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
}
