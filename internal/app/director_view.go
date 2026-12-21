package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workflow"
)

var planTools = map[string]struct {
	name string
	icon *ui.SVG
}{
	"md": {"Markdown", iconComposeNote}, "ics": {"日历", iconPlan}, "shot": {"分镜", iconPalette},
	"video": {"图生视频", iconPlay}, "join": {"合成短片", iconCanvas},
}
var iconStepUp = assets.Icon("up")
var triggerNames = map[string]string{"device": "由指定设备启动并接收结果", "now": "立即执行", "once": "定时执行", "daily": "每天", "review": "下次代码审查"}
var routineNames = map[string]string{workflow.Finished: "已完成", workflow.Paused: "已停止", workflow.Running: "执行中", workflow.Waiting: "等待", workflow.Failed: "失败", workflow.Uncertain: "请核对任务"}

func (m *Model) directorView(c *ui.Context, p paint, w float32) {
	d := &m.director
	if d.problem != "" {
		ui.Text(c, locale.T(c, d.problem)).FontSize(13).TextColor(p.red)
	}
	if d.blocked {
		return
	}
	if d.reviewing {
		m.approveCanvas(c, p)
		return
	}
	if w >= 875 {
		ui.Row(c).AlignItems(ui.Stretch).Gap(24).Children(func() {
			ui.Column(c).Grow(.94).Basis(0).Gap(11).Children(func() { m.planSource(c, p) })
			ui.Box(c).Width(1).Background(p.line)
			ui.Column(c).Grow(1.1).Basis(0).Gap(10).Children(func() { m.planChain(c, p) })
		})
	} else {
		m.planSource(c, p)
		m.planChain(c, p)
	}
	if len(d.Tasks) > 0 {
		ui.Box(c).Height(1).Background(p.line)
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			assets.Symbol(c, iconHistory).TextColor(p.ink2)
			ui.Text(c, locale.T(c, "执行计划")).FontWeight(600).FontSize(14)
			mutedCount(c, p, len(d.Tasks), 24)
		})
		for _, r := range slices.Clone(d.Tasks) {
			m.routineRow(c, p, r)
		}
	}
}

func mutedCount(c *ui.Context, p paint, n, total int) {
	ui.Text(c, fmt.Sprintf("%d / %d", n, total)).FontSize(12).TextColor(p.ink3)
}

func (m *Model) planSource(c *ui.Context, p paint) {
	d, space := &m.director, &m.creative
	tr := func(k string) string { return locale.T(c, k) }
	ui.Column(c).Clip().Radius(10).Children(func() {
		assets.PanoramaActive(c, ui.Column(c).Height(84).Padding(16).Justify(ui.Center), m.appearance.landscape().ID, false).Children(func() {
			ui.Text(c, tr("创作画布")).FontSize(18).FontWeight(600).SingleLine()
			ui.Text(c, "MD   /   ICS   /   PNG   →   MP4").FontSize(11).TextColor(p.ink2)
		})
	})
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tr("草稿")).FontWeight(600).FontSize(14)
		ui.Spacer(c)
		m.actionButton(c, p, tr("本机记忆"), iconHistory, false, false, func() { d.showMemory = !d.showMemory })
	})
	if d.showMemory {
		m.memoryView(c, p)
	}
	if d.planning {
		ui.Text(c, d.source).MaxLines(6).FontSize(14)
	} else {
		ui.TextAreaBase(c.Key("director-draft"), &space.text).Label(tr("草稿")).Height(136).FontSize(14).LineHeight(1.5).Padding(12).Background(p.subtle).Border(1, p.line).Radius(9).Placeholder(tr("写下想法，或粘贴材料…"))
	}
	clean := strings.TrimSpace(space.text) != "" && len(space.text) <= 18000 && scrub(space.text) == space.text
	if space.text != "" && !clean {
		ui.Text(c, tr("请缩短内容并移除凭据")).FontSize(12).TextColor(p.red)
	}
	if len(d.proposal.Steps) == 0 {
		s, ok := m.readSpeaker(d.member)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			label := tr("选择模型")
			if ok {
				label = s.name
			}
			ui.Text(c, label).TextColor(p.ink2).FontSize(13).SingleLine().Grow(1).Basis(0).Tooltip(label)
			m.actionButton(c, p, tr("让 Agent 规划"), iconAgentWoody, true, !clean || space.cancel != nil || !ok || s.cli == "fake", func() { d.source = space.text; m.planWorkflow() })
		})
	}
	if len(d.proposal.Steps) > 0 {
		m.scheduleView(c, p)
	}
}

func (m *Model) memoryView(c *ui.Context, p paint) {
	d := &m.director
	text := strings.TrimSpace(m.creative.text)
	tr := func(k string) string { return locale.T(c, k) }
	ui.Column(c).Gap(6).Padding(10).Radius(10).Background(p.subtle).Children(func() {
		ui.Text(c, tr("只在追加到草稿后使用")+" · "+tr("计划将以明文保存在本机")).FontSize(12).TextColor(p.ink2)
		for i, entry := range d.Memory {
			ui.Row(c).Key(i).AlignItems(ui.Center).Gap(5).Children(func() {
				ui.Text(c, entry).SingleLine().FontSize(13).Tooltip(entry).Grow(1).Basis(0)
				if glyph(c, p, iconPlus, tr("追加到草稿"), tr("追加到草稿"), false, d.planning, true) {
					m.creative.text = strings.TrimSpace(m.creative.text + "\n\n" + entry)
				}
				if glyph(c, p, iconTrash, tr("删除副本"), tr("删除副本"), false, false, true) {
					old := d.Memory
					d.Memory = slices.Delete(slices.Clone(old), i, i+1)
					if !m.saveDirector() {
						d.Memory = old
					}
				}
			})
		}
		m.actionButton(c, p, tr("记住草稿"), iconSave, false, len(d.Memory) >= 12 || text == "" || len(text) > 4096 || scrub(text) != text || slices.Contains(d.Memory, text), func() {
			d.Memory = append([]string{text}, d.Memory...)
			if !m.saveDirector() {
				d.Memory = d.Memory[1:]
			}
		})
	})
}

func (m *Model) planChain(c *ui.Context, p paint) {
	d := &m.director
	tr := func(k string) string { return locale.T(c, k) }
	steps := d.proposal.Steps
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, tr("执行计划")).FontWeight(600).FontSize(14)
		mutedCount(c, p, len(steps), workflow.MaxIdeas)
		ui.Spacer(c)
		if len(steps) > 0 {
			if d.armed == "clear" {
				m.actionButton(c, p, tr("确认清空"), iconTrash, false, false, func() { d.proposal = workflow.Proposal{}; d.armed = ""; d.video, d.join = false, false })
				if glyph(c, p, iconClose, tr("取消"), tr("取消"), false, false, true) {
					d.armed = ""
				}
			} else if glyph(c, p, iconTrash, tr("清空"), tr("清空"), false, false, true) {
				d.armed = "clear"
			}
		}
	})
	if len(steps) == 0 {
		ui.Text(c, tr("添加步骤，或让 Agent 根据草稿规划")).TextColor(p.ink2).FontSize(13)
	}
	if len(steps) < workflow.MaxIdeas {
		ui.Row(c).Gap(6).Wrap().Children(func() {
			for _, id := range []string{"md", "ics", "shot"} {
				tool := planTools[id]
				m.actionButton(c, p, "+ "+tr(tool.name), tool.icon, false, d.planning, func() {
					text := ""
					if len(steps) == 0 {
						text = m.creative.text
					}
					d.proposal.Steps = append(steps, workflow.Idea{Tool: id, Text: text})
					d.selected = len(steps)
					d.problem = ""
				})
			}
		})
	}
	if len(steps) == 0 {
		return
	}
	for i, n := range steps {
		if i != 0 {
			ui.Box(c).Size(2, 10).Margin(-10, 0, -10, 17).Background(p.lineStrong)
		}
		ui.Column(c).Key(i).Children(func() {
			active := d.selected == i
			tool := planTools[n.Tool]
			b := assets.Control(c).Label(fmt.Sprintf("%02d %s", i+1, tr(tool.name))).AlignItems(ui.Center).Gap(9).Padding(8).Radius(9).Background(p.subtle)
			if active {
				b.Background(p.active)
			} else if b.Hovered() {
				b.Background(p.hover)
			}
			b.Children(func() {
				assets.Symbol(c, tool.icon).TextColor(p.brand)
				ui.Text(c, fmt.Sprintf("%02d", i+1)).TextColor(p.ink3).FontSize(12)
				ui.Text(c, tr(tool.name)).FontWeight(550).FontSize(13)
				ui.Text(c, n.Text).SingleLine().Basis(0).Grow(1).TextColor(p.ink2).FontSize(12)
				if n.Tool == "shot" && d.video {
					assets.Inline(c, iconForward).TextColor(p.ink2)
					ui.Text(c, "MP4").FontSize(11).TextColor(p.brand)
				}
			})
			if b.Clicked() {
				d.selected = i
			}
		})
	}
	if d.selected < 0 || d.selected >= len(steps) {
		return
	}
	i := d.selected
	assets.Change(c, ui.Column(c).Gap(6), i).Children(func() {
		ui.TextAreaBase(c.Key(i+50), &steps[i].Text).Label(tr("编辑")).Height(110).LineHeight(1.45).FontSize(14).Padding(10).Radius(8).Background(p.canvas).Border(1, p.lineStrong)
		if steps[i].Tool == "ics" {
			if _, bad := workflow.Agenda(steps[i].Text); bad != 0 {
				ui.Text(c, fmt.Sprintf(tr("请检查第 %d 行的日期和时间"), bad)).FontSize(12).TextColor(p.red)
			}
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			if glyph(c, p, iconStepUp, tr("上移"), tr("上移"), false, i == 0, true) {
				steps[i-1], steps[i] = steps[i], steps[i-1]
				d.selected--
			}
			if glyph(c, p, iconDown, tr("下移"), tr("下移"), false, i == len(steps)-1, true) {
				steps[i+1], steps[i] = steps[i], steps[i+1]
				d.selected++
			}
			ui.Spacer(c)
			if glyph(c, p, iconTrash, tr("移除步骤"), tr("移除步骤"), false, false, true) {
				d.proposal.Steps = slices.Delete(steps, i, i+1)
				d.selected = max(0, min(i, len(d.proposal.Steps)-1))
			}
		})
	})
}

func (m *Model) scheduleView(c *ui.Context, p paint) {
	d, s := &m.director, &m.creative
	tr := func(k string) string { return locale.T(c, k) }
	shots := 0
	docs := 0
	for _, n := range d.proposal.Steps {
		if n.Tool == "shot" {
			shots++
		}
		if n.Tool == "md" {
			docs++
		}
	}
	if shots == 0 {
		d.video = false
	}
	if !d.video || shots < 2 {
		d.join = false
	}
	if shots > 0 {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "ComfyUI  ·  127.0.0.1").FontSize(12).TextColor(p.ink2)
			ui.Spacer(c)
			m.actionButton(c, p, tr("检查连接"), iconScan, false, s.cancel != nil, m.discoverMedia)
		})
		ui.Checkbox(c, &d.video, tr("图生视频"))
		if d.video && shots > 1 {
			ui.Checkbox(c, &d.join, tr("合成短片")+" · FFmpeg")
		}
		for i, label := range []string{"SDXL", "SVD"} {
			if i == 1 && !d.video {
				continue
			}
			options := []option{{"", tr("选择模型")}}
			for _, name := range s.models {
				options = append(options, option{name, name})
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Height(32).Children(func() {
				ui.Text(c, label).FontSize(12).Width(45)
				choose(c, s.model[i], options, func(v string) { s.model[i] = v })
			})
		}
	}
	all := []string{"now", "once"}
	if docs == len(d.proposal.Steps) {
		all = append(all, "daily")
		if docs == 1 && m.repoPath != "" && !m.opening {
			all = append(all, "review")
		}
	}
	devices := []option{{"", tr("选择设备")}}
	if m.sharing.host != nil && !m.opening && m.repoPath != "" {
		for _, dev := range m.sharing.host.Devices() {
			if key := planRecipient(dev); key != "" {
				devices = append(devices, option{key, deviceLabel(dev)})
			}
		}
	}
	if len(devices) > 1 || d.trigger == "device" {
		all = append(all, "device")
	}
	if !slices.Contains(all, d.trigger) {
		d.trigger = "now"
	}
	var options []option
	for _, id := range all {
		options = append(options, option{id, tr(triggerNames[id])})
	}
	ui.Row(c).Height(34).Children(func() { choose(c, d.trigger, options, func(v string) { d.trigger = v }) })
	if d.trigger == "device" {
		if !slices.ContainsFunc(devices, func(o option) bool { return o.key == d.recipient }) {
			d.recipient = ""
		}
		ui.Row(c).Height(34).Children(func() { choose(c, d.recipient, devices, func(v string) { d.recipient = v }) })
		ui.TextInput(c, &d.title).Label("Bullseye · "+tr("显示名称")).Placeholder("Bullseye · "+tr("显示名称")).Height(32).Border(1, p.line).Radius(6)
	}
	if d.trigger == "review" {
		ui.Text(c, m.currentProjectName()+" · "+tr("文件变更")+" + "+tr("测试")).SingleLine().FontSize(12).TextColor(p.ink2)
	}
	if d.trigger == "once" || d.trigger == "daily" {
		ui.TextInput(c, &d.when).Label(tr("定时执行")).Placeholder("YYYY-MM-DD HH:MM").Height(32).Border(1, p.line).Radius(6)
		ui.Text(c, "YYYY-MM-DD HH:MM  ·  "+time.Now().Format("MST")).FontSize(12).TextColor(p.ink2)
	}
	r, err := m.compileRoutine(time.Now())
	if len(d.Tasks) >= 24 {
		mutedCount(c, p, len(d.Tasks), 24)
	}
	if err != nil && d.proposal.Valid() && shots == 0 {
		ui.Text(c, tr("请检查工作流")).FontSize(12).TextColor(p.red)
	}
	m.actionButton(c, p, tr("预览"), iconPlay, true, err != nil || len(d.Tasks) >= 24 || d.planning, func() {
		d.approved = r
		d.reviewing = true
		d.problem = ""
	})
}

func (m *Model) approveCanvas(c *ui.Context, p paint) {
	d := &m.director
	r := d.approved
	tr := func(k string) string { return locale.T(c, k) }
	summary := tr(triggerNames[r.Trigger])
	if r.Trigger == "device" {
		summary += "  ·  " + r.Label
		if r.Title != "" {
			summary += "  →  " + r.Title
		}
	}
	if r.Trigger == "once" || r.Trigger == "daily" {
		summary += "  ·  " + r.Due.Format("2006-01-02 15:04 MST")
	}
	if r.Trigger == "review" {
		summary += "  ·  " + filepath.Base(r.Project) + "  ·  " + tr("文件变更") + " + " + tr("测试")
	}
	ui.Text(c, summary).FontWeight(600).FontSize(16)
	ui.Text(c, tr("计划将以明文保存在本机")).FontSize(13).TextColor(p.ink2)
	if r.Image != "" {
		ui.Text(c, "ComfyUI  ·  "+r.Image+"  "+r.Video).FontSize(13).TextColor(p.brand)
	}
	for i, node := range r.Steps {
		ui.Column(c).Gap(6).Padding(12).Radius(8).Background(p.subtle).Children(func() {
			ui.Text(c, routineStepLabel(c, i, node)).FontSize(13).FontWeight(600)
			if node.Text != "" {
				ui.Text(c, node.Text).FontSize(14).LineHeight(1.5).Selectable()
			}
		})
	}
	ui.Row(c).Gap(8).Wrap().Children(func() {
		m.actionButton(c, p, tr("返回"), iconBack, false, false, func() { d.reviewing = false })
		m.actionButton(c, p, tr("确认执行"), iconPlay, true, false, m.admitRoutine)
	})
}

func routineStepLabel(c *ui.Context, i int, node workflow.Step) string {
	label := fmt.Sprintf("%02d   %s", i+1, locale.T(c, planTools[node.Tool].name))
	if len(node.Inputs) > 0 {
		label += "  ←"
		for _, v := range node.Inputs {
			label += fmt.Sprintf(" %02d", v+1)
		}
	}
	return label
}

func (m *Model) routineRow(c *ui.Context, p paint, r workflow.Routine) {
	d := &m.director
	tr := func(k string) string { return locale.T(c, k) }
	active := r.ID == d.active
	color := p.ink2
	switch r.State {
	case workflow.Running:
		color = p.brand
	case workflow.Finished:
		color = p.green
	case workflow.Uncertain, workflow.Failed:
		color = p.red
	}
	ui.Column(c).Key(r.ID).Padding(10).Gap(8).Radius(10).Background(p.subtle).Children(func() {
		b := assets.Control(c).Height(32).AlignItems(ui.Center).Gap(8).Label(r.ID)
		b.Children(func() {
			assets.Symbol(c, planTools[r.Steps[0].Tool].icon).TextColor(color)
			ui.Text(c, r.Steps[0].Text).FontSize(13).SingleLine().Grow(1).Basis(0).Tooltip(limited(r.Steps[0].Text, 200))
			ui.Text(c, tr(routineNames[r.State])).TextColor(color).FontSize(12).SingleLine().Shrink(1)
			mutedCount(c, p, r.Cursor(), len(r.Steps))
			assets.Inline(c, iconDown).TextColor(p.ink2)
		})
		if b.Clicked() {
			if d.focus == r.ID {
				d.focus = ""
			} else {
				d.focus = r.ID
			}
			d.armed = ""
		}
		if active {
			assets.Activity(c, p.brand)
		}
		if d.focus != r.ID {
			return
		}
		label := tr(triggerNames[r.Trigger]) + "  ·  " + r.Created.Local().Format("01-02 15:04")
		if r.Trigger == "device" {
			label += "  ·  " + r.Label + "  ·  " + r.ID[:5] + "   " + r.Title
		}
		if r.Trigger == "review" {
			label += "  ·  " + filepath.Base(r.Project)
		}
		if r.Trigger == "daily" || r.Trigger == "once" {
			label = tr(triggerNames[r.Trigger]) + "  ·  " + r.Due.Local().Format("2006-01-02 15:04")
		}
		if r.Runs > 0 {
			label += fmt.Sprintf("  ·  ×%d", r.Runs)
		}
		ui.Text(c, label).FontSize(12).TextColor(p.ink2)
		for i, node := range r.Steps {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Height(30).Children(func() {
				ui.Text(c, routineStepLabel(c, i, node)).FontSize(12).TextColor(p.ink2)
				ui.Text(c, node.Text).FontSize(12).SingleLine().Grow(1).Basis(0).Tooltip(limited(node.Text, 500))
				if node.Output != "" {
					if glyph(c, p, iconSave, tr("另存为"), node.Output, false, m.creative.cancel != nil, true) {
						m.exportOutput(node.Output)
					}
				} else if node.Pending != nil {
					ui.Text(c, "ComfyUI").FontSize(12).TextColor(p.brand)
				}
			})
		}
		if r.State == workflow.Uncertain {
			ui.Text(c, tr("请先核对队列，重试可能重复执行")).FontSize(13).TextColor(p.red)
		}
		ui.Row(c).Gap(8).Wrap().Children(func() {
			if active {
				m.actionButton(c, p, tr("停止等待"), iconStop, false, false, d.cancel)
				return
			}
			if r.State != workflow.Finished {
				if r.State == workflow.Waiting {
					m.actionButton(c, p, tr("停止"), iconStop, false, false, func() { m.changeRoutine(r.ID, "pause") })
				} else {
					title := tr("继续执行")
					if d.armed == "retry"+r.ID {
						title = tr("确认执行")
					}
					m.actionButton(c, p, title, iconRetry, true, false, func() {
						if r.State == workflow.Uncertain && d.armed != "retry"+r.ID {
							d.armed = "retry" + r.ID
							return
						}
						m.changeRoutine(r.ID, "resume")
					})
				}
			}
			if d.armed == "remove"+r.ID {
				m.actionButton(c, p, tr("确认清空"), iconTrash, false, false, func() { m.changeRoutine(r.ID, "remove") })
				m.actionButton(c, p, tr("取消"), nil, false, false, func() { d.armed = "" })
			} else if glyph(c, p, iconTrash, tr("删除副本"), tr("删除副本"), false, false, true) {
				d.armed = "remove" + r.ID
			}
		})
	})
}

func (m *Model) changeRoutine(id, op string) {
	d := &m.director
	i := d.index(id)
	if i < 0 || id == d.active {
		return
	}
	old := slices.Clone(d.Tasks)
	switch op {
	case "remove":
		d.Tasks = slices.Delete(slices.Clone(d.Tasks), i, i+1)
	case "pause":
		d.Tasks[i].State = workflow.Paused
	case "resume":
		d.Tasks[i].State = workflow.Waiting
	default:
		return
	}
	d.armed = ""
	if !m.saveDirector() {
		d.Tasks = old
		return
	}
	m.wakeDirector()
}
