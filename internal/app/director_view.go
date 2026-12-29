package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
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
	m.liveBeforeFrame()
	defer m.liveAfterFrame(c)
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
	m.nodeWorkbench(c, p, w)
	if d.transfer.history == nil && d.transfer.comparison == nil && len(d.Tasks) > 0 {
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
			ui.Text(c, tr("智能编排")+"    ·    MD   /   ICS   /   PNG   →   MP4").FontSize(11).TextColor(p.ink2)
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
	if d.nodeCount() == 0 && d.live == nil {
		s, ok := m.readSpeaker(d.member)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			label := tr("选择模型")
			if ok {
				label = s.name
			}
			ui.Text(c, label).TextColor(p.ink2).FontSize(13).SingleLine().Grow(1).Basis(0).Tooltip(label)
			m.actionButton(c, p, tr("让 Agent 规划"), iconAgentWoody, true, !clean || space.cancel != nil || !ok || s.cli == "fake", func() { d.source = space.text; m.planWorkflow() })
		})
		if ok && s.cli != "fake" {
			ui.Text(c, tr("仅发送草稿，生成前需确认")).FontSize(12).TextColor(p.ink2)
		}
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

func (m *Model) scheduleView(c *ui.Context, p paint) {
	d := &m.director
	tr := func(k string) string { return locale.T(c, k) }
	m.runScopePicker(c, p)
	docs := 0
	for _, n := range d.proposal.Steps {
		if n.Tool == "md" {
			docs++
		}
	}
	all := []string{"now", "once"}
	count := d.nodeCount()
	if d.partial {
		docs, count = 0, 1
		if d.selected < len(d.proposal.Steps) && d.proposal.Steps[d.selected].Tool == "md" {
			docs = 1
		}
	}
	if docs == count {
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
	var scope runScope
	r, err := m.compileScoped(time.Now(), &scope)
	m.updateForecast(c, r, scope, err)
	if len(d.Tasks) >= 24 {
		mutedCount(c, p, len(d.Tasks), 24)
	}
	if err != nil && d.partial {
		ui.Text(c, tr("请检查工作流")+" · "+tr("包含上游节点")).TextColor(p.amber).FontSize(12)
	} else if err != nil && d.nodeCount() > 0 {
		id, problem := d.issue(m.canvasModels(m.creative.models), m.canvasModel())
		if id >= 0 {
			label := fmt.Sprintf("%02d · %s", d.nodes(m.canvasModel())[id].index, tr(problem))
			hint := assets.Control(c).Height(26).Padding(0, 6).Gap(6).Radius(6).AlignItems(ui.Center).Label(label).Tooltip(label).Background(p.amberBg)
			hint.Children(func() {
				assets.Inline(c, iconUnverified).TextColor(p.amber)
				ui.Text(c, label).SingleLine().Grow(1).Basis(0).TextColor(p.amber).FontSize(12)
				assets.Inline(c, iconForward).TextColor(p.amber)
			})
			if hint.Clicked() {
				d.revealNode(id)
			}
		} else {
			ui.Text(c, tr(problem)).FontSize(12).TextColor(p.red)
		}
	}
	label := tr("预览")
	if l := d.live; l != nil && m.partialSubmitted(l.room, l.version, scope.node) {
		label = tr("已提交")
	}
	m.actionButton(c, p, label, iconPlay, true, err != nil || len(d.Tasks) >= 24 || d.planning || !m.liveApprovalReady(), func() {
		d.transfer.estimate = m.cacheEstimate(r)
		d.reviewScope = scope
		d.cloudLimit = nil
		d.trial = workflow.TrialChoice{}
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
	if d.reviewScope.node != 0 {
		assets.Enter(c, ui.Row(c)).Gap(7).Wrap().AlignItems(ui.Center).Padding(8, 10).Background(p.active).Radius(8).Children(func() {
			assets.Inline(c, iconFlow).TextColor(p.brand)
			ui.Text(c, tr("局部执行")).FontSize(13).FontWeight(600).TextColor(p.brand)
			ui.Text(c, fmt.Sprintf("%s %02d · %s", tr("运行到此节点"), d.nodes(m.canvasModel())[d.selected].index, tr("包含上游节点"))).FontSize(13).TextColor(p.ink2)
			mutedCount(c, p, len(r.Steps), d.nodeCount())
		})
	}
	ui.Text(c, summary).FontWeight(600).FontSize(16)
	ui.Text(c, tr("计划将以明文保存在本机")).FontSize(13).TextColor(p.ink2)
	assets.CloudReview(c, r, d.previewOrdinal)
	assets.BudgetPicker(c, r, &d.cloudLimit, false)
	if r.TrialTarget() != 0 {
		judge := ""
		if r.Trigger == "now" && d.member != "fake" {
			judge = d.member
		}
		assets.TrialPicker(c, r, &d.trial, false, judge, m.agentDisplayName(judge), d.previewOrdinal)
	}
	if r.Image != "" {
		name := r.Image
		if !workflow.IsCloud(name) {
			name = "ComfyUI  ·  " + name
		}
		ui.Text(c, name).FontSize(13).TextColor(p.brand)
	}
	cachePreview(c, p, d.transfer.estimate)
	for i, node := range r.Steps {
		ui.Column(c).Gap(6).Padding(12).Radius(8).Background(p.subtle).Children(func() {
			ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
				ui.Text(c, d.previewLabel(c, i, node)).FontSize(13).FontWeight(600)
				if i < len(d.transfer.estimate) && d.transfer.estimate[i] {
					cacheMark(c, p, true, 0)
				}
			})
			if node.Model != "" {
				name := node.Model
				if !workflow.IsCloud(name) {
					name = workflow.VideoProfile(name).Label() + "  ·  " + name
				}
				ui.Text(c, name).FontSize(13).TextColor(p.brand)
			}
			samplingLabel(c, p, node, r)
			if node.Sampling.UsesFrame() {
				ui.Text(c, tr("参考图将发送至本机 ComfyUI")+" · "+node.Reference.Name).FontSize(12).TextColor(p.ink2)
				d.maskSheet(c, p, &d.sample[d.reviewScope.slots[i]], 190, false)
			}
			if text := node.Sampling.Continuity.Prompt(node.Text); text != "" {
				ui.Text(c, text).FontSize(14).LineHeight(1.5).Selectable()
			}
		})
	}
	ui.Row(c).Gap(8).Wrap().Children(func() {
		m.actionButton(c, p, tr("返回"), iconBack, false, false, func() { d.reviewing = false })
		label := tr("确认执行")
		if _, count, _ := r.CloudNodes(); count > 0 {
			label = tr("确认云端生成")
		}
		m.actionButton(c, p, label, iconPlay, true, false, m.admitRoutine)
	})
}

func routineStepLabel(c *ui.Context, i int, node workflow.Step) string {
	name := planTools[node.Tool].name
	if node.Tool == "video" && workflow.VideoProfile(node.Model).TextOnly {
		name = "文生视频"
	}
	label := fmt.Sprintf("%02d   %s", i+1, locale.T(c, name))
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
			if hits := r.CacheHits(); hits > 0 {
				cacheMark(c, p, false, hits)
			}
			ui.Text(c, tr(routineNames[r.State])).TextColor(color).FontSize(12).SingleLine().Shrink(1)
			mutedCount(c, p, r.Completed(), len(r.Steps))
			assets.Inline(c, iconDown).TextColor(p.ink2)
		})
		if b.Clicked() {
			d.preview, d.previewName = nil, ""
			if d.focus == r.ID {
				d.focus = ""
			} else {
				d.focus = r.ID
			}
			d.armed = ""
		}
		if active {
			live := d.activeNodes(r)
			if live[0].Ordinal == 0 {
				assets.Activity(c, p.brand)
			} else {
				assets.NodeMeters(c, live, len(r.Steps))
			}
		}
		if d.focus != r.ID {
			return
		}
		if hasIncident(r) {
			planner := ""
			if d.member != "" && d.member != "fake" {
				planner = m.agentDisplayName(d.member)
			}
			if assets.RepairCard(c, m.repairStatus(r, nil), len(r.Steps), r.State == workflow.Uncertain, false, planner, d.repair.cancel != nil, func() {
				if m.reviewRun(nil, r.ID, r.Incident.ID, d.member, c.Locale()) != nil {
					d.problem = "请先绑定模型"
				}
			}, func() {
				if m.applyRemedy(nil, link.Operation{Confirmed: true, Target: r.ID, OriginVersion: r.Incident.ID, Node: r.Remedy().Kind, AcceptRisk: r.State == workflow.Uncertain}) != nil {
					d.problem = "请核对任务"
				}
			}) {
				d.armed = ""
				return
			}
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
		if r.State == workflow.Finished {
			assets.QualityPanel(c, r.Trial, r.Quality, m.reviewPair(r), false)
		}
		for i, node := range r.Steps {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Height(30).Children(func() {
				stepLabel := routineStepLabel(c, i, node)
				if i+1 == r.Trial.A {
					stepLabel = "A   " + stepLabel
				}
				if i+1 == r.Trial.B {
					stepLabel = "B   " + stepLabel
				}
				if r.Trial.Pick == i+1 {
					stepLabel += "   ✓"
				}
				ui.Text(c, stepLabel).FontSize(12).TextColor(p.ink2)
				ui.Text(c, strings.TrimSpace(workflow.VideoProfile(node.Model).Name+" "+node.Text)).FontSize(12).SingleLine().Grow(1).Basis(0).Tooltip(limited(node.Text, 500))
				if node.Cached {
					cacheMark(c, p, false, 0)
				}
				if node.Output != "" {
					if node.Tool == "shot" || node.Tool == "video" || node.Tool == "join" {
						if glyph(c, p, iconScan, tr("预览"), tr("预览"), d.previewName == node.Output, m.creative.cancel != nil, true) {
							m.previewNode(node)
						}
					}
					if glyph(c, p, iconSave, tr("另存为"), node.Output, false, m.creative.cancel != nil, true) {
						m.exportOutput(node.Output)
					}
				} else if node.Pending != nil {
					model := node.Model
					if node.Tool == "shot" {
						model = r.Image
					}
					provider := workflow.CloudProvider(model)
					if provider == "" {
						provider = "ComfyUI"
					}
					ui.Text(c, provider).FontSize(12).TextColor(p.brand).Tooltip(node.Pending.ID)
				}
			})
			if node.Output != "" && node.Output == d.previewName && d.preview != nil {
				framePanel(c, p, d.preview, 282)
				samplingLabel(c, p, node, r)
			}
		}
		assets.BudgetStatus(c, r.Budget)
		if r.State == workflow.Uncertain && !hasIncident(r) {
			ui.Text(c, tr("请先核对队列，重试可能重复执行")).FontSize(13).TextColor(p.red)
		}
		ui.Row(c).Gap(8).Wrap().Children(func() {
			if active {
				m.actionButton(c, p, tr("停止等待"), iconStop, false, false, d.cancel)
				return
			}
			if d.live == nil && r.Wired && d.nodeCount() == 0 && !d.planning && !d.reviewing {
				m.actionButton(c, p, tr("重新编辑"), iconComposeNote, false, false, func() {
					m.useTemplate(r)
					if hasIncident(r) && r.Incident.Findings[0].Node > 0 {
						d.revealNode(d.stepID(r.Incident.Findings[0].Node - 1))
					}
				})
			}
			if r.State != workflow.Finished {
				if r.Budget.Blocked && r.State == workflow.Paused {
					_, count, _ := r.CloudNodes()
					if d.armed == "budget"+r.ID {
						assets.CloudReview(c, r, func(i int) int { return i })
						m.actionButton(c, p, tr("确认云端生成"), iconPlay, true, false, func() {
							if m.raiseCloudBudget(nil, r.ID, count) != nil {
								d.problem = "请检查云端授权"
							}
							d.armed = ""
						})
						m.actionButton(c, p, tr("取消"), nil, false, false, func() { d.armed = "" })
					} else {
						m.actionButton(c, p, tr("预览"), iconScan, false, false, func() { d.armed = "budget" + r.ID })
					}
				} else if r.State == workflow.Waiting {
					if gpuRoutine(r) && !r.Due.IsZero() && !r.Due.After(time.Now()) {
						m.actionButton(c, p, tr("优先执行"), iconStepUp, false, d.NextGPU == r.ID, func() { m.changeRoutine(r.ID, "promote") })
					}
					m.actionButton(c, p, tr("停止"), iconStop, false, false, func() { m.changeRoutine(r.ID, "pause") })
				} else {
					title := tr("继续执行")
					confirm := r.State == workflow.Uncertain || hasIncident(r) && r.CloudApproved
					if confirm && d.armed == "retry"+r.ID+r.Incident.ID {
						title = tr("确认执行")
						if r.CloudApproved {
							title = tr("确认云端生成")
						}
					}
					m.actionButton(c, p, title, iconRetry, true, false, func() {
						if confirm && d.armed != "retry"+r.ID+r.Incident.ID {
							d.armed = "retry" + r.ID + r.Incident.ID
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
	priority := d.NextGPU
	if d.NextGPU == id {
		d.NextGPU = ""
	}
	switch op {
	case "promote":
		r := d.Tasks[i]
		if !gpuRoutine(r) || r.State != workflow.Waiting || r.Due.IsZero() || r.Due.After(time.Now()) {
			d.NextGPU = priority
			return
		}
		d.NextGPU = id
	case "remove":
		d.Tasks = slices.Delete(slices.Clone(d.Tasks), i, i+1)
	case "pause":
		d.Tasks[i].State = workflow.Paused
	case "resume":
		if d.Tasks[i].CloudApproved && !m.cloud.client.Ready(d.Tasks[i]) {
			d.NextGPU = priority
			d.problem = "请检查云端授权"
			m.cloud.open = true
			return
		}
		d.Tasks[i].State = workflow.Waiting
		d.Tasks[i].Incident = workflow.Incident{}
	default:
		return
	}
	d.armed = ""
	if !m.saveDirector() {
		d.NextGPU = priority
		d.Tasks = old
		return
	}
	m.wakeDirector()
}
