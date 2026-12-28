package companion

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

var resampleIcon = assets.Icon("dice")

func (e *canvasEditor) sampling(c *ui.Context, m *Model, n *workflow.CanvasNode, v *link.StudioView) {
	tr := func(k string) string { return locale.T(c, k) }
	s := &n.Sampling
	model := n.Model
	if n.Tool == "shot" {
		model = e.graph.Image
	}
	profile := workflow.VideoProfile(model)
	if model == "" {
		muted(c, tr("选择模型"))
		return
	}
	title(c, tr("采样参数"))
	muted(c, tr("全局画幅"))
	ui.Row(c).Gap(4).Children(func() {
		for _, k := range []string{"16:9", "9:16", "1:1"} {
			aspect := k
			if k == "16:9" {
				aspect = ""
			}
			if choice(c, k, e.graph.Aspect == aspect) {
				e.graph.Aspect = aspect
			}
		}
	})
	value := func(v int64) string {
		if v == 0 {
			return ""
		}
		return strconv.FormatInt(v, 10)
	}
	seed := value(s.Seed)
	placeholder := tr("随机")
	auto := v.AutoSeeds[n.ID]
	if !v.Incremental || auto < 1 || auto >= 1<<52 {
		auto = 0
	}
	if v.Incremental {
		placeholder = tr("自动")
	}
	if auto != 0 {
		placeholder = value(auto)
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		muted(c, "Seed")
		seedInput := assets.Field(c, &seed, 48).Grow(1).Basis(0).Label("Seed").Placeholder(placeholder).Autocorrect(false)
		e.composing = seedInput.Composing()
		if seedInput.Changed() {
			if seed == "" {
				s.Seed = 0
			} else if x, err := strconv.ParseInt(seed, 10, 64); err == nil && x >= 0 && x < 1<<52 {
				s.Seed = x
			}
		}
		if glyph(c, resampleIcon, tr("随机"), false, false) {
			s.Seed = 0
			s.Pin()
		}
	})
	if v.Incremental && s.Seed == 0 {
		muted(c, tr("自动固定，点骰子重采样"))
	}
	selectOne := func(label, v string, options []string, set func(string)) {
		if v == "0" {
			v = ""
		}
		if v != "" && !slices.Contains(options, v) {
			options = append(options, v)
		}
		current := v
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, label).FontSize(13).TextColor(c.Theme().TextMuted).Width(76)
			ui.Column(c).Basis(0).Grow(1).Children(func() {
				pick(c, &current, append([]string{""}, options...), append([]string{tr("自动")}, options...), tr("自动"))
			})
		})
		if current != v {
			set(current)
		}
	}
	selectOne("Steps", fmt.Sprint(s.Steps), []string{"8", "12", "16", "20", "24", "28", "30", "36", "40", "50", "60", "80"}, func(v string) { s.Steps, _ = strconv.Atoi(v) })
	selectOne("CFG", fmt.Sprint(s.CFG), []string{"1", "1.5", "2", "2.5", "3", "4", "5", "6", "7", "7.5", "8", "9", "10", "12", "15", "20"}, func(v string) { s.CFG, _ = strconv.ParseFloat(v, 64) })
	selectOne("Sampler", s.Sampler, []string{"euler", "euler_ancestral", "dpmpp_2m", "uni_pc"}, func(v string) { s.Sampler = v })
	selectOne("Scheduler", s.Scheduler, []string{"normal", "simple", "karras", "exponential"}, func(v string) { s.Scheduler = v })
	if profile.Name != "" && !profile.Wan {
		selectOne("Motion", fmt.Sprint(s.Motion), []string{"16", "32", "64", "96", "127", "160", "192", "224", "255"}, func(v string) { s.Motion, _ = strconv.Atoi(v) })
	} else {
		e.composing = ui.TextArea(c, &s.Negative).Label(tr("负面提示词")).Placeholder(tr("负面提示词")).Height(100).Composing() || e.composing
	}
	if s.Valid(model, e.graph.Aspect) {
		muted(c, s.Summary(model, e.graph.Aspect))
	} else {
		ui.Text(c, tr("请检查采样参数")).FontSize(13).TextColor(c.Theme().Danger)
	}
	if s.Seed == 0 && auto == 0 {
		muted(c, tr("复制 JSON 使用临时种子，不会修改画布。"))
	}
	if m.action(c, tr("复制")+" API JSON", copyIcon, false, !s.Valid(model, e.graph.Aspect)) {
		// Exporting is never an edit. Use the host's derived seed when known;
		// an unpublished node gets a temporary seed in the copied JSON only.
		fixed := *s
		if fixed.Seed == 0 {
			fixed.Seed = auto
		}
		fixed.Pin()
		data, err := fixed.API(model, n.Text, e.graph.Aspect)
		e.export(c, string(data), err)
	}
	e.showNotice(c)
	if m.button(c, tr("重置"), false, false) {
		n.Sampling = workflow.Sampling{Continuity: n.Sampling.Continuity}
		e.guide.undo, e.guide.redo = nil, nil
	}
}

type canvasBrush struct {
	item             link.Output
	picture          ui.ImageSource
	node, size, x, y int
	painting, erase  bool
	undo, redo       []workflow.MaskState
}

// Reuse the current grant's verified output download. Never consult host
// paths or publish a late result after switching devices, drafts or frames.
func (m *Model) canvasFrame(h *host, item link.Output) {
	s := &h.studio
	session := s.activeCanvas()
	if !item.Valid() || item.Format != "png" || !h.hasOutput(item) || m.selected != h || s.transfer != nil || m.suspended || !session.open {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	tr := &outputTransfer{cancel: cancel, id: item.ID}
	s.transfer, s.note = tr, ""
	client := h.client
	go func() {
		defer cancel()
		var picture ui.ImageSource
		err := func() error {
			var b bytes.Buffer
			if err := client.FetchOutput(ctx, item, &b, nil); err != nil {
				return err
			}
			data, err := workflow.Frame(b.Bytes())
			if err != nil {
				return err
			}
			picture, err = ui.DecodeBitmap(data)
			return err
		}()
		m.mu.Lock()
		if s.transfer == tr {
			s.transfer = nil
			active := &session.editor.guide
			if !m.suspended && h.panel == "studio" && session.open && m.selected == h && h.hasOutput(item) && active.item == item {
				if err != nil || ctx.Err() != nil {
					s.note = "下载或校验失败，请重试"
				} else {
					active.picture = picture
				}
			}
		}
		m.mu.Unlock()
		m.refresh()
	}()
}

func (e *canvasEditor) guidance(c *ui.Context, h *host, v *link.StudioView, m *Model, n *workflow.CanvasNode) {
	tr := func(k string) string { return locale.T(c, k) }
	s := &n.Sampling
	brush := &e.guide
	strength := func(name string, value *float64, high float64) {
		ui.Row(c).Height(48).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Slider(c, value, .05, high).Step(.05).Label(name).Height(48).Basis(0).Grow(1)
			ui.Text(c, fmt.Sprintf("%.2f", *value)).TextColor(c.Theme().Accent).FontSize(13)
		})
	}
	weight := func(name string, files []string, file *string, value *float64) {
		muted(c, name)
		old := *file
		pick(c, file, append([]string{""}, files...), append([]string{tr("无")}, files...), tr("无"))
		if old != *file {
			*value = 1
			if *file == "" {
				*value = 0
			}
		}
		if *file != "" {
			if !slices.Contains(files, *file) {
				ui.Text(c, tr("缺少文件")+" · "+*file).FontSize(13).TextColor(c.Theme().Warning)
			}
			strength(name, value, 2)
		}
	}
	weight("LoRA", v.LoRAs, &s.LoRA, &s.LoRAWeight)
	weight("ControlNet", v.Controls, &s.Control, &s.ControlWeight)
	if s.Control != "" {
		ui.Row(c).Gap(6).Children(func() {
			if choice(c, "RGB", !s.Edges) {
				s.Edges = false
			}
			if choice(c, "Canny", s.Edges) {
				s.Edges = true
			}
		})
	} else {
		s.Edges = false
	}
	line(c)
	title(c, tr("选择参考图"))
	ids, names := []string{""}, []string{tr("无")}
	var png []link.Output
	for _, item := range v.Items {
		if item.Format == "png" && item.Valid() {
			png = append(png, item)
			ids = append(ids, item.ID)
			names = append(names, fmt.Sprintf("%02d  %s  ·  %.5s", len(png), item.Created.Local().Format("01-02 15:04"), item.ID))
		}
	}
	old := n.Frame
	pick(c, &n.Frame, ids, names, tr("选择参考图"))
	if n.Frame != old && old != "" {
		s.Mask, s.Denoise = "", 0
	}
	var item link.Output
	if i := slices.Index(ids, n.Frame); i > 0 {
		item = png[i-1]
	}
	if brush.item != item || brush.node != n.ID {
		*brush = canvasBrush{item: item, node: n.ID, size: 5}
		if item.ID != "" && h.studio.frame == item.ID {
			brush.picture = h.studio.image
		}
	}
	if old != n.Frame && item.ID != "" && brush.picture == nil {
		m.canvasFrame(h, item)
	}
	if len(png) == 0 || n.Frame != "" && item.ID == "" {
		muted(c, tr("从交付物选择一张 PNG"))
	}
	if item.ID == "" {
		return
	}
	if brush.picture == nil {
		if h.studio.note != "" {
			muted(c, tr(h.studio.note))
		}
		if m.action(c, tr("预览"), previewIcon, false, h.studio.transfer != nil) {
			m.canvasFrame(h, item)
		}
		return
	}
	muted(c, tr("涂抹重绘区域或选择 ControlNet"))
	brush.sheet(c, s, e.graph.Aspect)
	ui.Row(c).Gap(4).Wrap().Children(func() {
		if choice(c, tr("画笔"), !brush.erase) {
			brush.erase = false
		}
		if choice(c, tr("橡皮擦"), brush.erase) {
			brush.erase = true
		}
		if glyph(c, back, tr("撤销笔画"), false, len(brush.undo) == 0) {
			s.RestoreMask(&brush.undo, &brush.redo)
		}
		if glyph(c, nextIcon, tr("重做笔画"), false, len(brush.redo) == 0) {
			s.RestoreMask(&brush.redo, &brush.undo)
		}
		if glyph(c, editorTrash, tr("清空"), false, s.Mask == "") {
			brush.store(s)
			s.Mask = ""
			brush.strength(s)
		}
	})
	ui.Row(c).Gap(6).Wrap().Children(func() {
		if m.action(c, tr("反选蒙版"), nil, false, false) {
			brush.store(s)
			s.InvertMask()
		}
		for _, i := range []int{2, 5, 9} {
			if choice(c, fmt.Sprint(i), brush.size == i) {
				brush.size = i
			}
		}
	})
	if s.Mask != "" {
		muted(c, "Denoise")
		strength("Denoise", &s.Denoise, 1)
	}
}

func (b *canvasBrush) store(s *workflow.Sampling) {
	b.undo, b.redo = s.Remember(b.undo), nil
}

func (b *canvasBrush) strength(s *workflow.Sampling) {
	if s.Mask == "" {
		s.Denoise = 0
	} else if s.Denoise == 0 {
		s.Denoise = .75
	}
}

func (b *canvasBrush) sheet(c *ui.Context, s *workflow.Sampling, aspect string) {
	ratio := float32(16.0 / 9)
	if aspect == "1:1" {
		ratio = 1
	} else if aspect == "9:16" {
		ratio = 9.0 / 16
	}
	box := ui.Box(c).Label(locale.T(c, "局部重绘")).Direction(ui.LeftToRight).Height(min(float32(324), 265/ratio)).Radius(9).Clip().Background(c.Theme().Background)
	rect := box.Bounds()
	w := min(rect.W, rect.H*ratio)
	if w <= 0 {
		c.After(time.Millisecond)
		return
	}
	h := w / ratio
	ox, oy := (rect.W-w)/2, (rect.H-h)/2
	box.Children(func() {
		ui.Image(c, b.picture).Absolute().Left(ox).Top(oy).Size(w, h).Fit(ui.FillBox).IgnoreInput(true)
	})
	const grid = workflow.Grid
	mask, _ := workflow.DecodeMask(s.Mask)
	px, py, over := box.PointerPosition()
	_, _, held := box.Dragged()
	if over && (held || box.Clicked() || box.Pressed()) && px >= ox && py >= oy && px < ox+w && py < oy+h {
		x, y := int((px-ox)*grid/w), int((py-oy)*grid/h)
		if !b.painting {
			b.store(s)
			b.x, b.y = x, y
		}
		dx, dy := x-b.x, y-b.y
		steps := max(1, dx, -dx, dy, -dy)
		for i := 1; i <= steps; i++ {
			mask.Paint(b.x+dx*i/steps, b.y+dy*i/steps, b.size, max(1, int(float32(b.size)*ratio+.5)), b.erase)
		}
		b.x, b.y, b.painting = x, y, held || box.Pressed()
		s.Mask = mask.Encode()
		b.strength(s)
	} else {
		b.painting = false
	}
	if s.Mask != "" {
		fill := c.Theme().Accent.Alpha(.54)
		box.DrawOver(func(g *ui.Painter, r ui.Rect) {
			for y := 0; y < grid; y++ {
				for x := 0; x < grid; {
					if !mask.At(x, y) {
						x++
						continue
					}
					from := x
					for mask.At(x, y) {
						x++
					}
					g.Fill(ui.Rect{X: r.X + ox + float32(from)*w/grid, Y: r.Y + oy + float32(y)*h/grid, W: float32(x-from) * w / grid, H: h/grid + .2}, fill, 0)
				}
			}
		})
	}
}
