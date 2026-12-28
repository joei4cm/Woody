package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workflow"
)

var iconRedoMask = assets.Icon("edit-redo")

func (m *Model) readyGuides(r workflow.Routine, scope *runScope) bool {
	d := &m.creative
	for i, n := range r.Steps {
		if n.Tool != "shot" {
			continue
		}
		s := n.Sampling
		if s.LoRA != "" && !slices.Contains(d.loras, s.LoRA) || s.Control != "" && !slices.Contains(d.controls, s.Control) {
			return false
		}
		if s.UsesFrame() && (!n.Reference.Valid() || !slices.Contains(d.files, n.Reference.Name) || m.director.sample[scope.slots[i]].refPreview == nil) {
			return false
		}
	}
	return true
}

func (m *Model) loadGuide(id int, name string) {
	if m.creative.cancel != nil {
		return
	}
	f := &m.director.sample[id]
	token := new(byte)
	f.loading = token
	dir, err := m.outputRoot(true)
	if err != nil {
		m.creative.problem = "保存失败，请检查目录权限"
		return
	}
	m.startCreative("选择文件", func(ctx context.Context) (func(), error) {
		defer dir.Close()
		var ref workflow.Reference
		if name == "" {
			data, err := pickPNG()
			if err != nil || len(data) == 0 || ctx.Err() != nil {
				return nil, err
			}
			ref, err = workflow.ImportReference(dir, data)
			if err != nil {
				return nil, err
			}
		} else {
			var err error
			ref, err = workflow.Identify(dir, name)
			if err != nil {
				return nil, err
			}
		}
		raw, err := ref.Read(dir)
		if err != nil {
			return nil, err
		}
		// An opaque miniature uses exactly the same normalized source as upload.
		b, err := workflow.GuidedFrame(raw, "", "")
		if err != nil {
			return nil, err
		}
		img, err := ui.DecodeBitmap(b)
		if err != nil {
			return nil, err
		}
		return func() {
			m.loadOutputs()
			if f.loading != token || ctx.Err() != nil {
				return
			}
			if f.reference.Valid() && f.reference != ref {
				f.Mask, f.Denoise, f.undo, f.redo = "", 0, nil, nil
			}
			f.loading, f.reference, f.refPreview = nil, ref, img
		}, nil
	})
}

func (d *personalDirector) maskSheet(c *ui.Context, p paint, f *nodeSettings, height float32, editable bool) {
	ratio := float32(16.0 / 9)
	if d.aspect == "9:16" {
		ratio = 9.0 / 16
	} else if d.aspect == "1:1" {
		ratio = 1
	}
	box := ui.Box(c).Height(height).Background(p.canvas).Clip().Radius(10)
	if f.refPreview == nil {
		box.Center().Children(func() {
			assets.Heading(c, iconPalette).TextColor(p.ink3)
			ui.Text(c, locale.T(c, "选择参考图")).TextColor(p.ink2).FontSize(13)
		})
		return
	}
	r := box.Bounds()
	width := min(r.W, r.H*ratio)
	h := width / ratio
	ox, oy := (r.W-width)/2, (r.H-h)/2
	if width <= 0 {
		c.After(16 * time.Millisecond)
		return
	}
	box.Children(func() {
		ui.Image(c, f.refPreview).Absolute().Left(ox).Top(oy).Size(width, h).Fit(ui.FillBox).IgnoreInput(true)
	})
	mask, _ := workflow.DecodeMask(f.Mask)
	const grid = workflow.Grid
	if editable {
		px, py, over := box.PointerPosition()
		_, _, held := box.Dragged()
		if (box.Clicked() || held || box.Pressed()) && over && px >= ox && py >= oy && px < ox+width && py < oy+h {
			x, y := int((px-ox)*grid/width), int((py-oy)*grid/h)
			if !d.painting {
				f.undo, f.redo = f.Remember(f.undo), nil
				d.lastX, d.lastY = x, y
			}
			rx := max(1, d.brush)
			ry := max(1, int(float32(rx)*ratio+.5))
			n := max(1, absInt(x-d.lastX), absInt(y-d.lastY))
			for i := 1; i <= n; i++ {
				mask.Paint(d.lastX+(x-d.lastX)*i/n, d.lastY+(y-d.lastY)*i/n, rx, ry, d.erase)
			}
			d.lastX, d.lastY, d.painting = x, y, held || box.Pressed()
			f.Mask = mask.Encode()
			f.updateStrength()
		} else {
			d.painting = false
		}
	}
	if f.Mask != "" {
		box.DrawOver(func(g *ui.Painter, b ui.Rect) {
			drawCanvasMask(g, ui.Rect{X: b.X + ox, Y: b.Y + oy, W: width, H: h}, mask, p.brand.Alpha(.5))
		})
	}
}

func drawCanvasMask(g *ui.Painter, b ui.Rect, mask workflow.Mask, col ui.Color) {
	const grid = workflow.Grid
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
			g.Fill(ui.Rect{X: b.X + float32(from)*b.W/grid, Y: b.Y + float32(y)*b.H/grid, W: float32(x-from) * b.W / grid, H: b.H/grid + .2}, col, 0)
		}
	}
}

func (f *nodeSettings) updateStrength() {
	if f.Mask == "" {
		f.Denoise = 0
	} else if f.Denoise == 0 {
		f.Denoise = .75
	}
}

func (m *Model) maskBoard(c *ui.Context, p paint, height float32) {
	d := &m.director
	f := &d.sample[d.selected]
	tr := func(k string) string { return locale.T(c, k) }
	if d.brush == 0 {
		d.brush = 4
	}
	d.maskSheet(c, p, f, height, true)
	ui.Row(c).AlignItems(ui.Center).Gap(5).Wrap().Children(func() {
		for _, erase := range []bool{false, true} {
			key := "画笔"
			if erase {
				key = "橡皮擦"
			}
			m.actionButton(c, p, tr(key), nil, erase == d.erase, false, func() { d.erase = erase })
		}
		for _, size := range []int{1, 4, 9} {
			m.actionButton(c, p, fmt.Sprint(size), nil, size == d.brush, false, func() { d.brush = size })
		}
		m.actionButton(c, p, tr("撤销笔画"), iconBack, false, len(f.undo) == 0, func() {
			f.RestoreMask(&f.undo, &f.redo)
		})
		m.actionButton(c, p, tr("重做笔画"), iconRedoMask, false, len(f.redo) == 0, func() { f.RestoreMask(&f.redo, &f.undo) })
		m.actionButton(c, p, tr("反选蒙版"), nil, false, f.refPreview == nil, func() {
			f.undo, f.redo = f.Remember(f.undo), nil
			f.InvertMask()
		})
		m.actionButton(c, p, tr("清空"), iconTrash, false, f.Mask == "", func() {
			f.undo, f.redo = f.Remember(f.undo), nil
			f.Mask = ""
			f.updateStrength()
		})
	})
}

func (m *Model) guideEditor(c *ui.Context, p paint, id int) {
	d, s := &m.director, &m.creative
	f := &d.sample[id]
	tr := func(k string) string { return locale.T(c, k) }
	weights := func(label string, files []string, file *string, v *float64) {
		ui.Text(c, label).FontWeight(600).FontSize(13)
		opts := []option{{"", tr("无")}}
		for _, n := range files {
			opts = append(opts, option{n, n})
		}
		ui.Row(c).Height(32).Children(func() {
			choose(c, *file, opts, func(k string) {
				*file = k
				*v = 1
				if k == "" {
					*v = 0
				}
			})
		})
		if *file != "" {
			if !slices.Contains(files, *file) {
				ui.Text(c, tr("缺少文件")+" · "+*file).FontSize(12).TextColor(p.red)
			}
			strength(c, p, label, v, 2)
		}
	}
	weights("LoRA", s.loras, &f.LoRA, &f.LoRAWeight)
	weights("ControlNet", s.controls, &f.Control, &f.ControlWeight)
	if f.Control == "" {
		f.Edges = false
	} else {
		ui.Row(c).Height(32).Children(func() {
			choose(c, fmt.Sprint(f.Edges), []option{{"false", "RGB"}, {"true", "Canny"}}, func(k string) { f.Edges = k == "true" })
		})
	}
	ui.Box(c).Height(1).Background(p.line)
	ui.Text(c, tr("选择参考图")).FontWeight(600).FontSize(13)
	files := []option{{"", tr("选择参考图")}}
	for _, name := range s.files {
		if strings.HasSuffix(name, ".png") {
			files = append(files, option{name, name})
		}
	}
	ui.Row(c).Height(32).Children(func() {
		choose(c, f.reference.Name, files, func(k string) {
			if k != "" {
				m.loadGuide(id, k)
			} else {
				f.loading, f.reference, f.refPreview = nil, workflow.Reference{}, nil
				f.Mask, f.Denoise, f.undo, f.redo = "", 0, nil, nil
			}
		})
	})
	m.actionButton(c, p, tr("导入并保存 PNG"), iconClipFile, false, s.cancel != nil, func() { m.loadGuide(id, "") })
	if f.reference.Valid() && f.refPreview == nil {
		m.actionButton(c, p, tr("预览"), iconScan, false, s.cancel != nil, func() { m.loadGuide(id, f.reference.Name) })
	}
	if f.Mask != "" {
		strength(c, p, "Denoise", &f.Denoise, 1)
	}
	if f.refPreview != nil && !f.UsesFrame() {
		ui.Text(c, tr("涂抹重绘区域或选择 ControlNet")).TextColor(p.ink2).FontSize(12)
	}
	m.actionButton(c, p, tr("完成"), iconBack, false, false, func() { d.paintMask, d.painting = false, false })
}
func strength(c *ui.Context, p paint, name string, v *float64, high float64) {
	ui.Row(c).Gap(6).Height(29).AlignItems(ui.Center).Children(func() {
		ui.Slider(c, v, .05, high).Label(name).Grow(1).Step(.05)
		ui.Text(c, fmt.Sprintf("%.2f", *v)).FontSize(12).TextColor(p.brand)
	})
}
