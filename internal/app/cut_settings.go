package app

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/redact"
	"woody/internal/workflow"
)

var iconCanvasDice = assets.Icon("dice")

type nodeSettings struct {
	workflow.Sampling
	reference  workflow.Reference
	refPreview ui.ImageSource
	loading    *byte
	undo, redo []workflow.MaskState
	seed       string
}

func (n nodeSettings) values(model, aspect string) (workflow.Sampling, bool) {
	s := n.Sampling
	s.Seed = 0
	if n.seed != "" {
		v, err := strconv.ParseInt(n.seed, 10, 64)
		if err != nil || v <= 0 {
			return s, false
		}
		s.Seed = v
	}
	if p := workflow.VideoProfile(model); p.Name != "" && !p.Wan {
		s.Negative = ""
	} else {
		s.Motion = 0
	}
	safe := redact.Environment().String
	return s, s.Valid(model, aspect) && safe(s.Negative) == s.Negative && s.Continuity.Safe(safe)
}

func (d *personalDirector) sampleIndex(i int) int {
	if l := len(d.proposal.Steps); i >= l {
		return firstClip + i - l
	}
	return i
}

func (d *personalDirector) configure(r *workflow.Routine) bool {
	if !d.media() {
		return true
	}
	r.Aspect = d.aspect
	total := 0
	for i, n := range r.Steps {
		model := n.Model
		if n.Tool == "shot" {
			model = r.Image
		} else if n.Tool != "video" {
			total += len(n.Text)
			continue
		}
		s, ok := d.sample[d.sampleIndex(i)].values(model, d.aspect)
		size := len(s.Continuity.Prompt(n.Text))
		total += size
		if !ok || size > 8192 {
			return false
		}
		r.Steps[i].Sampling = s
		if s.UsesFrame() {
			r.Steps[i].Reference = d.sample[d.sampleIndex(i)].reference
		}
	}
	return total <= 48000
}
func (d *personalDirector) restoreDraft(r workflow.Routine) {
	d.proposal, d.Board = r.Draft()
	d.aspect = r.Aspect
	for i, n := range r.Steps {
		if n.Tool == "shot" || n.Tool == "video" {
			f := &d.sample[d.sampleIndex(i)]
			f.Sampling = n.Sampling
			f.reference = n.Reference
			if n.Sampling.Seed != 0 {
				f.seed = fmt.Sprint(n.Sampling.Seed)
			}
		}
	}
}
func (d *personalDirector) canDuplicate(id int) bool {
	return id >= 0 && id < len(d.proposal.Steps) && len(d.proposal.Steps) < firstClip || id >= firstClip && id < firstClip+len(d.Clips) && len(d.Clips) < firstClip
}
func (d *personalDirector) duplicate(id int) {
	if !d.canDuplicate(id) {
		return
	}
	if id >= firstClip {
		i := id - firstClip
		d.selectNode(firstClip + len(d.Clips))
		d.Clips = append(d.Clips, d.Clips[i])
		d.pausedPrompt[d.selected-firstClip] = d.pausedPrompt[i]
	} else {
		d.selectNode(len(d.proposal.Steps))
		d.proposal.Steps = append(d.proposal.Steps, d.proposal.Steps[id])
	}
	d.sample[d.selected] = d.sample[id]
	d.sample[d.selected].undo, d.sample[d.selected].redo = nil, nil
	d.sample[d.selected].loading = nil
	d.zoom, d.pan, d.manualView = 0, ui.Point{}, false
}

func samplingLabel(c *ui.Context, p paint, node workflow.Step, r workflow.Routine) {
	model := node.Model
	if node.Tool == "shot" {
		model = r.Image
	} else if node.Tool != "video" {
		return
	}
	ui.Text(c, node.Sampling.Summary(model, r.Aspect)).FontSize(12).TextColor(p.ink2).Selectable()
	if node.Trim != (workflow.Trim{}) {
		ui.Text(c, locale.T(c, "时间轴")+" · "+locale.T(c, "保留区间")+" · "+node.Trim.String()).FontSize(12).TextColor(p.ink2).Selectable()
	}
	if node.Sampling.Negative != "" {
		ui.Text(c, "−  "+node.Sampling.Negative).FontSize(13).TextColor(p.ink2).Selectable()
	}
}

func (m *Model) sampleEditor(c *ui.Context, p paint, id int) {
	d := &m.director
	f := &d.sample[id]
	tr := func(k string) string { return locale.T(c, k) }
	model, prompt := m.canvasModel(), ""
	if id >= firstClip {
		clip := d.Clips[id-firstClip]
		model, prompt = clip.Model, clip.Prompt
	} else {
		prompt = d.proposal.Steps[id].Text
	}
	prof := workflow.VideoProfile(model)
	if !workflow.IsImage(model) && prof.Name == "" {
		ui.Text(c, tr("选择模型")).TextColor(p.red)
		return
	}
	row := func(title string, content func()) {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Height(32).Children(func() {
			ui.Text(c, title).Width(78).FontSize(12).TextColor(p.ink2).SingleLine().Tooltip(title)
			content()
		})
	}
	selectOne := func(title, value string, values []string, set func(string)) {
		opts := []option{{"", tr("自动")}}
		for _, k := range values {
			opts = append(opts, option{k, k})
		}
		if value == "0" {
			value = ""
		}
		row(title, func() { choose(c, value, opts, set) })
	}
	row(tr("全局画幅"), func() {
		choose(c, d.aspect, []option{{"", "16:9"}, {"9:16", "9:16"}, {"1:1", "1:1"}}, func(v string) { d.aspect = v })
	})
	row("Seed", func() {
		d.observeIME(ui.TextInput(c.Key("node-seed"), &f.seed).Label("Seed").Placeholder(tr("自动")).Tooltip(tr("自动固定，点骰子重采样")).Height(31).Grow(1).Basis(0).Border(1, p.line).Radius(6))
		if glyph(c, p, iconCanvasDice, tr("随机"), tr("自动固定，点骰子重采样"), false, false, true) {
			s := workflow.Sampling{}
			s.Pin()
			f.seed = fmt.Sprint(s.Seed)
		}
	})
	selectOne("Steps", fmt.Sprint(f.Steps), []string{"8", "12", "16", "20", "24", "28", "30", "36", "40", "50", "60", "80"}, func(v string) { f.Steps, _ = strconv.Atoi(v) })
	selectOne("CFG", fmt.Sprint(f.CFG), []string{"1", "1.5", "2", "2.5", "3", "4", "5", "6", "7", "7.5", "8", "9", "10", "12", "15", "20"}, func(v string) { f.CFG, _ = strconv.ParseFloat(v, 64) })
	selectOne("Sampler", f.Sampler, []string{"euler", "euler_ancestral", "dpmpp_2m", "uni_pc"}, func(v string) { f.Sampler = v })
	selectOne("Scheduler", f.Scheduler, []string{"normal", "simple", "karras", "exponential"}, func(v string) { f.Scheduler = v })
	if prof.Name != "" && !prof.Wan {
		selectOne("Motion", fmt.Sprint(f.Motion), []string{"16", "32", "64", "96", "127", "160", "192", "224", "255"}, func(v string) { f.Motion, _ = strconv.Atoi(v) })
	} else {
		d.observeIME(ui.TextAreaBase(c.Key("node-negative"), &f.Negative).Label(tr("负面提示词")).Placeholder(tr("负面提示词")).Height(64).FontSize(13).Padding(8).Background(p.canvas).Border(1, p.line).Radius(7))
	}
	s, ok := f.values(model, d.aspect)
	if ok && s.Seed == 0 {
		// Use the exact seed that admission will derive even if unrelated
		// nodes are incomplete. Inspecting or copying a node is never an edit.
		tool := "shot"
		if id >= firstClip {
			tool = "video"
		}
		one := workflow.Routine{Wired: true, Steps: []workflow.Step{{Idea: workflow.Idea{Tool: tool}}}}
		var scope runScope
		scope.slots[0] = id
		m.bindDesktopCache(&one, &scope)
		s.Seed = one.Steps[0].Sampling.Seed
	}
	if !ok {
		ui.Text(c, tr("请检查采样参数")).FontSize(12).TextColor(p.red)
	} else {
		ui.Text(c, s.Summary(model, d.aspect)).FontSize(12).TextColor(p.brand)
	}
	if prof.Name != "" && !prof.TextOnly || s.UsesFrame() {
		ui.Text(c, "LoadImage → woody-frame.png").FontSize(12).TextColor(p.ink2)
	}
	ui.Row(c).Wrap().Gap(6).Children(func() {
		m.actionButton(c, p, tr("复制")+" API JSON", iconClipFile, false, !ok || scrub(prompt) != prompt, func() {
			data, err := s.API(model, prompt, d.aspect)
			if err != nil {
				d.problem = "请检查工作流"
				return
			}
			c.WriteClipboard(string(data))
			d.problem = ""
			m.creative.status = "已复制"
		})
		m.actionButton(c, p, tr("重置"), iconRetry, false, false, func() { *f = nodeSettings{Sampling: workflow.Sampling{Continuity: f.Continuity}} })
	})
}

func (m *Model) useTemplate(r workflow.Routine) {
	d := &m.director
	if d.live != nil {
		return
	}
	d.resetBoard()
	d.restoreDraft(r)
	if len(d.proposal.Steps) == 0 {
		d.selected = firstClip
	}
	d.trigger, d.recipient, d.title = "now", "", ""
	if r.Image != "" {
		m.setCanvasModel(r.Image)
	}
}
