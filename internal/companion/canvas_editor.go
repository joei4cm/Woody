package companion

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/redact"
	"woody/internal/workflow"
)

// The viewport, inspector and brush are transient. Only the authored graph
// belongs to the shared draft. Switching form factors keeps the same editor.
type canvasEditor struct {
	monitor                  assets.CutMonitor
	cue                      *assets.CueEdit
	sweep                    workflow.Sweep
	storyID                  string
	switchModel              string
	switchID                 int
	composing                bool
	graph                    workflow.Canvas
	plane                    canvasPlane
	editing, split, removing bool
	page                     string
	guide                    canvasBrush
	motion                   map[int]string
	clipboard                string
	until                    time.Time
}

var (
	editorTrash   = assets.Icon("trash")
	editorEarlier = assets.Icon("move-earlier")
	editorLater   = assets.Icon("move-later")
	editorJoin    = assets.Icon("canvas")
)
var editorTools = []struct {
	key, name, short string
	icon             *ui.SVG
}{
	{"md", "Markdown", "MD", editQuestion},
	{"ics", "日历", "ICS", checks},
	{"shot", "分镜", "PNG", palette},
	{"video", "生视频", "MP4", play},
	{"join", "合成短片", "FFmpeg", editorJoin},
}

func editorTitle(c *ui.Context, tool string) string {
	for _, v := range editorTools {
		if v.key == tool {
			return locale.T(c, v.name)
		}
	}
	return ""
}

func (e *canvasEditor) back() bool {
	switch {
	case e.plane.source != 0:
		e.plane.cancel()
	case e.removing:
		e.removing = false
	case e.page != "":
		e.page = ""
		e.guide.painting = false
	case e.editing && !e.split:
		e.editing = false
	default:
		return false
	}
	return true
}

func (e *canvasEditor) inspect(id int) {
	if e.graph.Node(id) == nil {
		return
	}
	e.editing, e.graph.Selected, e.page, e.removing = true, id, "", false
	e.plane.focus(id)
}

func (e *canvasEditor) index(id int) int {
	return slices.IndexFunc(e.graph.Nodes, func(n workflow.CanvasNode) bool { return n.ID == id })
}

func (e *canvasEditor) body(c *ui.Context, h *host, v *link.StudioView, m *Model) {
	e.composing = false
	e.plane.holding = false
	shell := ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Clip()
	w, height := shell.Bounds().W, shell.Bounds().H
	if w <= 0 || height <= 0 {
		w, height = viewport(c)
		w -= m.sideWidth(w)
		height = max(100, height-235)
		c.After(time.Millisecond)
	}
	selected := e.graph.Node(e.graph.Selected)
	split := w >= 680 && selected != nil
	e.split = split
	e.monitor.Wide = split && height >= 350 && selected.Tool == "join" && e.page == ""
	show := selected != nil && (e.editing || split)
	shell.Children(func() {
		if !show || split {
			ui.Column(c).Basis(0).Grow(1).Children(func() {
				if e.monitor.Wide && e.monitor.Present(c, true, height, e.timeline(selected, v), m.cutPreview(h, &e.graph)) {
					return
				}
				e.tools(c, h, height < 260, m, v)
				if len(e.graph.Nodes) == 0 {
					e.starters(c, h, m)
					return
				}
				area := ui.Column(c).Basis(0).Grow(1).Clip()
				room := area.Bounds().H
				if room <= 0 {
					room = max(height-96, 90)
				}
				area.Children(func() {
					before := e.graph.Selected
					edit := e.plane.viewCards(c, &e.graph, room, m.phonePosters(h, &e.graph))
					if edit || e.graph.Selected != before {
						e.editing, e.page, e.removing = edit, "", false
					}
				})
				if !split && height >= 260 && e.graph.Node(e.graph.Selected) != nil {
					e.navigation(c, h, m, v, false)
				}
			})
		}
		if show {
			if split {
				ui.Box(c).Width(1).Background(c.Theme().Border)
			}
			col := ui.Column(c).Background(c.Theme().Surface)
			if split {
				col.Width(min(float32(375), max(float32(314), w*.39)))
			} else {
				col.Grow(1).Basis(0)
			}
			col.Children(func() {
				e.navigation(c, h, m, v, true)
				if n := e.graph.Node(e.graph.Selected); n != nil {
					key := fmt.Sprintf("node/%d/%s", n.ID, e.page)
					assets.Change(c, ui.Column(c).Grow(1).Basis(0), key).Children(func() {
						sectionBody(c, ui.Scroll(c).Key(key).Grow(1), 4, func() { e.inspector(c, h, v, m, n) })
					})
				}
			})
		}
	})
}

func (e *canvasEditor) tools(c *ui.Context, h *host, short bool, m *Model, v *link.StudioView) {
	tr := func(s string) string { return locale.T(c, s) }
	g := &e.graph
	var ideas, clips int
	var joined bool
	for _, n := range g.Nodes {
		switch n.Tool {
		case "join":
			joined = true
		case "video":
			clips++
		default:
			ideas++
		}
	}
	bar := ui.Row(c).Height(48)
	bar.Children(func() {
		if short && !e.split && v.NodeCache != nil && g.Node(g.Selected) != nil {
			m.resultButton(c, h, g.Selected)
		}
		for _, v := range editorTools {
			disabled := ideas >= workflow.MaxIdeas
			if v.key == "video" {
				disabled = clips >= workflow.MaxIdeas
			}
			if v.key == "join" {
				disabled = joined
			}
			name := tr(v.name)
			b := assets.Control(c).Height(48).Basis(0).Grow(1).Center().Label("+ " + name).Tooltip("+ " + name).Disabled(disabled)
			b.Children(func() {
				ui.Column(c).Center().Gap(2).Children(func() {
					face := assets.Feedback(c, ui.Box(c).Size(34, 23).Center().Radius(7))
					fg := assets.Selection(c, b, face, false)
					face.Children(func() {
						tone := planeTone(c, v.key)
						assets.PressIcon(c, b, v.icon).TextColor(tone)
						ui.Text(c, "+").FontWeight(600).FontSize(12).TextColor(tone).Absolute().Right(0).Top(0)
					})
					if short {
						return
					}
					width, _ := c.MeasureText(500, ui.Span{Font: c.Theme().Font, Size: assets.LabelSize(c, 11), Text: name})
					if width > bar.Bounds().W/5-6 {
						name = v.short
					}
					ui.Text(c, name).SingleLine().FontSize(assets.LabelSize(c, 11)).TextColor(fg)
				})
			})
			if !disabled && b.Clicked() {
				first := len(g.Nodes) == 0
				id := g.Add(v.key)
				if n := g.Node(id); n != nil {
					if first && (v.key == "md" || v.key == "shot" || v.key == "ics") {
						n.Text = h.studio.draft
					}
					e.inspect(id)
				}
			}
		}
	})
}

func (e *canvasEditor) starters(c *ui.Context, h *host, m *Model) {
	tr := func(k string) string { return locale.T(c, k) }
	t := c.Theme()
	section(c, "canvas-start", func() {
		ui.Column(c).WidthPercent(100).MaxWidth(442).AlignSelf(ui.Center).Gap(10).Children(func() {
			e.storyPanel(c, h, m)
			if v := h.view.Work.Studio; v != nil && (v.Active == "storyboard" || e.storyID != "" && v.Story != nil && v.Story.Version == e.storyID) {
				return
			}
			for _, count := range []int{1, 2} {
				title, formats, ic := tr("分镜")+" → "+tr("图生视频"), "PNG   →   MP4", play
				if count == 2 {
					title, formats, ic = tr("分镜")+" → "+tr("合成短片"), "2 × PNG   →   2 × MP4   →   FFmpeg", editorJoin
				}
				b := assets.Control(c).Label(title).AlignItems(ui.Center).Gap(12).Padding(14).Radius(12).Background(t.Background).Border(1, t.Border)
				b.Children(func() {
					badge := assets.Feedback(c, ui.Box(c).Size(36, 36).Center().Radius(11).Background(t.Accent.Alpha(.11)))
					badge.Children(func() { assets.PressIcon(c, b, ic).TextColor(t.Accent) })
					ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
						ui.Text(c, title).FontSize(assets.LabelSize(c, 15)).FontWeight(550)
						ui.Text(c, formats).FontSize(11).TextColor(t.TextMuted)
					})
					assets.Inline(c, nextIcon).TextColor(t.TextMuted)
				})
				if b.Clicked() {
					e.motion = nil
					e.graph.Starter(count, h.studio.draft)
					e.plane = canvasPlane{}
					e.editing, e.page, e.removing = false, "", false
				}
			}
			if m.action(c, tr("组件库"), assets.LibraryIcon, h.shelf.Open, false) {
				m.toggleShelf(h)
			}
			if h.shelf.Open {
				e.components(c, h, m)
			}
			if m.action(c, tr("粘贴模板"), attach, false, false) {
				raw := c.ReadClipboard()
				g := workflow.Canvas{}
				if r, err := workflow.ParseTemplate(raw); err == nil && redact.Environment().String(raw) == raw {
					g = workflow.CanvasFromRoutine(r)
				}
				if len(g.Nodes) > 0 {
					*e = canvasEditor{graph: g}
				} else {
					e.report(c, "请检查工作流")
				}
			}
			e.showNotice(c)
		})
	})
}

func (e *canvasEditor) navigation(c *ui.Context, h *host, m *Model, v *link.StudioView, editing bool) {
	g := &e.graph
	n := g.Node(g.Selected)
	if n == nil {
		return
	}
	idx := e.index(n.ID)
	tr := func(k string) string { return locale.T(c, k) }
	ui.Row(c).Height(48).Padding(0, 4).AlignItems(ui.Center).Children(func() {
		if editing && (!e.split || e.page != "") {
			if glyph(c, ready, tr("完成"), false, false) {
				e.back()
			}
		}
		b := assets.Control(c).Label(tr("编辑")).Height(48).AlignItems(ui.Center).Padding(0, 8).Basis(0).Grow(1).Gap(8).Disabled(editing).DimDisabled(false)
		b.Children(func() {
			ui.Text(c, fmt.Sprintf("%02d / %02d", idx+1, len(g.Nodes))).FontSize(12).FontFeatures("tnum").TextColor(c.Theme().Accent)
			ui.Text(c, editorTitle(c, n.Tool)).SingleLine().FontSize(14).FontWeight(550).Grow(1).Basis(0)
			if !editing {
				assets.Inline(c, editQuestion).TextColor(c.Theme().TextMuted)
			}
		})
		if !editing && b.Clicked() {
			e.plane.cancel()
			e.editing, e.page, e.removing = true, "", false
		}
		if editing && glyph(c, assets.LibraryIcon, tr("组件库"), e.page == "library", false) {
			if e.page == "library" {
				e.page = ""
				h.shelf.Open = false
			} else {
				h.shelf.Open = false
				m.toggleShelf(h)
				e.page = "library"
			}
		}
		if v.NodeCache != nil {
			m.resultButton(c, h, n.ID)
		}
		for _, delta := range []int{-1, 1} {
			ic, label := back, tr("上一步")
			if delta > 0 {
				ic, label = nextIcon, tr("下一步")
			}
			j := idx + delta
			if glyph(c, ic, label, false, j < 0 || j >= len(g.Nodes)) {
				e.inspect(g.Nodes[j].ID)
				e.editing = editing
			}
		}
	})
}

func (e *canvasEditor) inspector(c *ui.Context, h *host, v *link.StudioView, m *Model, n *workflow.CanvasNode) {
	tr := func(k string) string { return locale.T(c, k) }
	g := &e.graph
	trialModel := g.Image
	if n.Tool == "video" {
		trialModel = n.Model
	}
	switch e.page {
	case "cue":
		closed, applied := e.cue.Panel(c, true, g, func(field ui.Element) { e.composing = e.composing || field.Composing() }, m.cueLibrary(h, v))
		if applied {
			if o, ok := e.cue.Reference(g.Selected); ok {
				e.guide = canvasBrush{node: g.Selected, item: o, size: 5, picture: h.studio.album.Picture}
			}
		}
		if closed {
			e.page = ""
			e.cue = nil
		}
		return
	case "sweep":
		if assets.SweepPanel(c, true, &e.sweep, trialModel, g.SweepCapacity(n.ID)) {
			if g.AddSweep(n.ID, e.sweep) != nil {
				e.report(c, "请检查工作流")
			} else {
				e.inspect(g.Selected)
			}
		}
		return

	case "library":
		e.components(c, h, m)
		return
	case "sample":
		e.sampling(c, m, n, v)
		return
	case "guide":
		e.guidance(c, h, v, m, n)
		return
	}
	video := n.Tool == "video"
	shot := n.Tool == "shot"
	if video || shot {
		title, model := tr("图片模型"), g.Image
		if video {
			title, model = tr("视频模型"), n.Model
		}
		ids, names := []string{}, []string{}
		for _, file := range v.Models {
			profile := workflow.VideoProfile(file)
			if video && profile.Name != "" {
				ids = append(ids, file)
				name := file
				if !workflow.IsCloud(file) {
					name = profile.Name + " · " + file
				}
				names = append(names, name)
			}
			if !video && workflow.IsImage(file) {
				ids = append(ids, file)
				names = append(names, file)
			}
		}
		ui.Text(c, title).FontSize(14).FontWeight(550)
		current := model
		if len(ids) > 0 {
			pick(c, &current, ids, names, tr("选择模型"))
		} else {
			muted(c, tr("未找到兼容模型"))
			if m.action(c, tr("检查连接"), reload, false, h == nil || v.Active != "" || h.outstanding != nil || h.busy || h.view.Receipt == nil) {
				m.studioSend(h, link.Operation{Mode: "scan"})
			}
		}
		if e.switchID != n.ID {
			e.switchModel = ""
		}
		if current != model {
			e.switchModel = ""
			if workflow.IsCloud(current) || n.Sampling.Continuity != n.Sampling.ForModel(current).Continuity {
				for _, dst := range g.Nodes {
					if (dst.ID == n.ID || shot && dst.Tool == "shot") && dst.Sampling != dst.Sampling.ForModel(current) {
						e.switchID, e.switchModel = n.ID, current
						current = model
						break
					}
				}
			}
		}
		if next := e.switchModel; next != "" && slices.Contains(ids, next) {
			warning := tr("切换会重置同类节点的本地采样参数")
			if !workflow.IsCloud(next) {
				warning = tr("移除卡片") + " · " + tr("角色卡") + " / " + tr("场景卡")
			}
			muted(c, next+" · "+warning)
			ui.Row(c).Gap(6).Wrap().Children(func() {
				if m.button(c, tr("取消"), false, false) {
					e.switchModel = ""
				}
				if m.button(c, tr("重置"), true, false) {
					current = next
					e.switchModel = ""
				}
			})
		}
		if current != model {
			if video && workflow.VideoProfile(model).AcceptsPrompt() && n.Text != "" {
				if e.motion == nil {
					e.motion = map[int]string{}
				}
				e.motion[n.ID] = n.Text
			}
			g.SetModel(n.ID, current)
			if video && workflow.VideoProfile(current).AcceptsPrompt() && n.Text == "" {
				n.Text = e.motion[n.ID]
			}
		}
		if current != "" && !slices.Contains(ids, current) {
			ui.Text(c, tr("缺少文件")+" · "+current).FontSize(12).TextColor(c.Theme().Warning)
		}
	}
	prof := workflow.VideoProfile(n.Model)
	if video {
		if prof.Name != "" && !workflow.IsCloud(n.Model) {
			muted(c, prof.Label())
		}
		if !prof.TextOnly {
			ids, names := []string{""}, []string{tr("请连接分镜")}
			old := ""
			if len(n.Inputs) > 0 {
				old = strconv.Itoa(n.Inputs[0])
			}
			for i, src := range g.Nodes {
				if src.Tool == "shot" && (len(n.Inputs) < 2 || src.ID != n.Inputs[1]) {
					ids = append(ids, strconv.Itoa(src.ID))
					names = append(names, fmt.Sprintf("%02d  %.24s", i+1, strings.Join(strings.Fields(src.Text), " ")))
				}
			}
			input := old
			muted(c, tr("首帧"))
			pick(c, &input, ids, names, tr("请连接分镜"))
			if old != input {
				if input == "" {
					g.Disconnect(n.Inputs[0], n.ID)
				} else {
					id, _ := strconv.Atoi(input)
					g.Connect(id, n.ID)
				}
			}
		}
	}
	if video && n.Model == workflow.SeedanceFrame && len(n.Inputs) > 0 {
		ids, names := []string{""}, []string{"—"}
		end := ""
		if len(n.Inputs) > 1 {
			end = strconv.Itoa(n.Inputs[1])
		}
		for j, src := range g.Nodes {
			if src.Tool == "shot" && src.ID != n.Inputs[0] {
				ids = append(ids, strconv.Itoa(src.ID))
				names = append(names, fmt.Sprintf("%02d  %.24s", j+1, strings.Join(strings.Fields(src.Text), " ")))
			}
		}
		muted(c, tr("尾帧（可选）"))
		pick(c, &end, ids, names, "—")
		if end == "" {
			n.Inputs = n.Inputs[:1]
		} else if id, err := strconv.Atoi(end); err == nil && (len(n.Inputs) == 1 || n.Inputs[1] != id) {
			n.Inputs = []int{n.Inputs[0], id}
		}
	}
	if n.Tool == "join" {
		e.joinInputs(c, n, m, h, v)
	}
	if n.Tool != "join" && (!video || prof.AcceptsPrompt()) {
		hint := tr("提示词")
		if n.Tool == "md" {
			hint = tr("写下想法，或粘贴材料…")
		}
		if n.Tool == "ics" {
			hint = time.Now().Format("2006-01-02") + " 09:00-09:30  " + tr("标题")
		}
		e.composing = ui.TextAreaBase(c.Key(n.ID), &n.Text).Label(tr("提示词")).Placeholder(hint).Height(118).Padding(12).FontSize(15).LineHeight(1.4).Background(c.Theme().Background).Radius(9).Border(1, assets.InputBorder(c)).Composing()
		if n.Tool == "ics" && n.Text != "" {
			if _, bad := workflow.Agenda(n.Text); bad != 0 {
				ui.Text(c, fmt.Sprintf(tr("请检查第 %d 行的日期和时间"), bad)).FontSize(13).TextColor(c.Theme().Danger)
			}
		}
	}
	if n.AcceptsCards() {
		assets.CueButtons(c, true, n.Sampling.Continuity, func(scene bool) { e.cue = assets.EditCue(*g, scene); e.page = "cue" })
	}
	currentModel := n.Model
	if shot {
		currentModel = g.Image
	}
	if (shot || video) && workflow.IsCloud(currentModel) {
		assets.Change(c, ui.Column(c).Gap(6).Padding(10).Radius(9).Background(c.Theme().Accent.Alpha(.07)), currentModel).Children(func() {
			if workflow.IsSeedance(currentModel) {
				sec, res := n.Sampling.ClipSettings()
				seconds := fmt.Sprintf("%d s", sec)
				choices := []string{}
				for k := 4; k <= 15; k++ {
					choices = append(choices, fmt.Sprintf("%d s", k))
				}
				sizes := []string{"480p", "720p", "1080p"}
				ui.Row(c).Gap(6).Children(func() {
					ui.Column(c).Basis(0).Grow(1).Children(func() { pick(c, &seconds, choices, choices, seconds) })
					ui.Column(c).Basis(0).Grow(1).Children(func() { pick(c, &res, sizes, sizes, res) })
				})
				if seconds != fmt.Sprintf("%d s", sec) {
					fmt.Sscan(seconds, &n.Sampling.Seconds)
					if n.Sampling.Seconds == 5 {
						n.Sampling.Seconds = 0
					}
				}
				_, prev := n.Sampling.ClipSettings()
				if res != prev {
					n.Sampling.Resolution = res
					if res == "720p" {
						n.Sampling.Resolution = ""
					}
				}
			}
			if currentModel == workflow.SeedanceFrame {
				if len(n.Inputs) == 2 {
					muted(c, tr("首尾帧将上传到 Higgsfield"))
				} else {
					muted(c, tr("首帧将上传到 Higgsfield"))
				}
			} else {
				muted(c, tr("全局画幅"))
				ui.Row(c).Gap(4).Wrap().Children(func() {
					for _, k := range []string{"16:9", "9:16", "1:1"} {
						aspect := k
						if k == "16:9" {
							aspect = ""
						}
						if choice(c, k, g.Aspect == aspect) {
							g.Aspect = aspect
						}
					}
				})
			}
			if m.action(c, tr("下次运行时重新生成"), resampleIcon, false, false) {
				n.Sampling.Seed = 0
				n.Sampling.Pin()
			}
		})
	} else if shot || video {
		editorPageLink(c, tune, tr("采样参数"), func() { e.page = "sample" })
		if shot {
			editorPageLink(c, palette, "LoRA · ControlNet · "+tr("局部重绘"), func() { e.page = "guide" })
		}
	}
	if axes := workflow.SweepAxes(trialModel); len(axes) > 0 && g.SweepCapacity(n.ID) >= 2 {
		editorPageLink(c, assets.SweepIcon, tr("批量试验"), func() { e.sweep = workflow.NewSweep(axes[0], n.Sampling); e.page = "sweep" })
	}
	line(c)
	if e.removing {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			if m.button(c, tr("取消"), false, false) {
				e.removing = false
			}
			ui.Spacer(c)
			if m.action(c, tr("移除步骤"), editorTrash, true, false) {
				delete(e.motion, n.ID)
				g.Remove(n.ID)
				e.editing, e.removing = false, false
				e.plane = canvasPlane{}
				e.guide = canvasBrush{}
			}
		})
		return
	}
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		if n.Tool != "join" {
			index := e.index(n.ID)
			for _, delta := range []int{-1, 1} {
				ic, name := editorEarlier, tr("上移步骤")
				if delta > 0 {
					ic, name = editorLater, tr("下移步骤")
				}
				j := index + delta
				blocked := j < 0 || j >= len(g.Nodes) || g.Nodes[j].Tool == "join" || (g.Nodes[j].Tool == "video") != video
				if glyph(c, ic, name, false, blocked) {
					g.Move(n.ID, delta)
					return
				}
			}
			count := 0
			for _, item := range g.Nodes {
				if item.Tool != "join" && (item.Tool == "video") == video {
					count++
				}
			}
			if glyph(c, copyIcon, tr("复制节点"), false, count >= workflow.MaxIdeas) {
				if id := g.Duplicate(n.ID); id > 0 {
					e.inspect(id)
				}
				return
			}
		}
		ui.Spacer(c)
		if glyph(c, editorTrash, tr("移除步骤"), false, false) {
			e.removing = true
		}
	})
	if video {
		models := workflow.TakeModels(n.Model, v.Models)
		if len(models) > 0 {
			take := ""
			pick(c, &take, models, models, "+  "+tr("并行试片"))
			if take != "" {
				if g.AddTake(n.ID, take) != nil {
					e.report(c, "请检查工作流")
				} else {
					e.inspect(g.Selected)
				}
				return
			}
		}
	}
	ui.Row(c).Gap(4).Wrap().Children(func() {
		if m.action(c, tr("复制子工作流"), copyIcon, false, false) {
			text, err := g.Fragment(n.ID)
			e.export(c, text, err)
		}
		if m.action(c, tr("插入子工作流"), attach, false, false) {
			raw := c.ReadClipboard()
			if len(raw) > 512<<10 || redact.Environment().String(raw) != raw || g.InsertFragment(raw) != nil {
				e.report(c, "请检查工作流")
			} else {
				e.inspect(g.Selected)
			}
		}
	})
	if m.action(c, tr("复制模板"), nodes, false, false) {
		r, _, err := g.Compile()
		if err != nil {
			e.report(c, "请检查工作流")
		} else {
			// Routine.Template omits grant IDs, paths and execution receipts.
			text, err := r.Template()
			e.export(c, text, err)
		}
	}
	e.showNotice(c)
}

func (e *canvasEditor) export(c *ui.Context, text string, err error) bool {
	if err != nil || text == "" || redact.Environment().String(text) != text {
		e.report(c, "请检查工作流")
		return false
	}
	c.WriteClipboard(text)
	e.report(c, "已复制")
	return true
}

func (e *canvasEditor) report(c *ui.Context, key string) {
	e.clipboard = key
	e.until = c.Now().Add(2 * time.Second)
	c.After(2 * time.Second)
}
func (e *canvasEditor) showNotice(c *ui.Context) {
	if c.Now().Before(e.until) {
		muted(c, locale.T(c, e.clipboard))
	}

}

func editorPageLink(c *ui.Context, icon *ui.SVG, title string, open func()) {
	b := assets.Control(c).Label(title).MinHeight(48).Padding(6, 12).AlignItems(ui.Center).Radius(8).Background(c.Theme().Background).Gap(9)
	b.Children(func() {
		assets.PressIcon(c, b, icon).TextColor(c.Theme().Accent)
		ui.Text(c, title).FontSize(assets.LabelSize(c, 14)).Basis(0).Grow(1)
		assets.Inline(c, nextIcon).TextColor(c.Theme().TextMuted)
	})
	if b.Clicked() {
		open()
	}
}

func (e *canvasEditor) joinInputs(c *ui.Context, n *workflow.CanvasNode, m *Model, h *host, v *link.StudioView) {
	tr := func(k string) string { return locale.T(c, k) }
	g := &e.graph

	if len(n.Inputs) < 2 {
		muted(c, tr("请连接至少两个视频"))
	}
	clips := e.timeline(n, v)
	assets.CutTracks(c, true, clips, n.Inputs, func(i int) { g.Disconnect(n.Inputs[i], n.ID) }, v.Materials, v.TrackSupport, v.KeyframeSupport, m.cutPreview(h, g))
	ui.Row(c).Gap(5).Wrap().Children(func() {
		for i, src := range g.Nodes {
			if src.Tool == "video" && !slices.Contains(n.Inputs, src.ID) && m.button(c, fmt.Sprintf("+ %02d", i+1), false, false) {
				g.Connect(src.ID, n.ID)
			}
		}
	})
}

func (e *canvasEditor) timeline(n *workflow.CanvasNode, v *link.StudioView) []assets.TimelineClip {
	g := &e.graph
	var clips []assets.TimelineClip
	for _, id := range n.Inputs {
		if src := g.Node(id); src != nil {
			clips = append(clips, assets.TimelineClip{Curves: v.CurveSupport, Transitions: v.TransitionSupport, ID: id, Number: e.index(id) + 1, Model: src.Model, Sample: src.Sampling, Trim: &src.Trim})
		}
	}
	return clips
}
