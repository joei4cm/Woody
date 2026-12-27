package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// Project the addition back into sparse desktop slots. Preserve the private
// references, brush history and pending motion text of existing nodes.
func (m *Model) extendCanvas(add func(*workflow.Canvas) error) {
	d := &m.director
	g, _, err := m.desktopCanvas()
	if err != nil || add(&g) != nil {
		d.problem = "请检查工作流"
		return
	}
	before := d.cuttingRoom
	m.restoreCanvas(g, func(string) (workflow.Reference, bool) { return workflow.Reference{}, false })
	d.partial = before.partial
	d.zoom, d.pan, d.viewCenter, d.manualView = before.zoom, before.pan, before.viewCenter, before.manualView
	for slot, id := range d.canvasIDs {
		if id == 0 || slot >= cutNode {
			continue
		}
		if prev := slices.Index(before.canvasIDs[:], id); prev >= 0 && prev < cutNode {
			d.sample[slot] = before.sample[prev]
			if slot >= firstClip && prev >= firstClip {
				d.pausedPrompt[slot-firstClip] = before.pausedPrompt[prev-firstClip]
			}
		}
	}
	d.problem = ""
	d.reveal = true
}

func (m *Model) takeControls(c *ui.Context, p paint, id int) {
	d := &m.director
	tr := func(k string) string { return locale.T(c, k) }
	if id >= firstClip && id < cutNode && len(d.Clips) < firstClip {
		clip := d.Clips[id-firstClip]
		models := workflow.TakeModels(clip.Model, m.canvasModels(m.creative.models))
		if len(models) > 0 {
			opts := []option{{"", "+  " + tr("并行试片")}}
			for _, model := range models {
				opts = append(opts, option{model, model})
			}
			ui.Row(c).Height(31).Children(func() {
				choose(c, "", opts, func(v string) {
					if v != "" {
						m.extendCanvas(func(g *workflow.Canvas) error { return g.AddTake(g.Selected, v) })
					}
				})
			})
		}
	}
	ui.Row(c).Gap(4).Wrap().Children(func() {
		m.actionButton(c, p, tr("复制子工作流"), iconFlow, false, d.planning, func() {
			g, refs, err := m.desktopCanvas()
			for i, ref := range refs {
				g.Nodes[i].Frame = liveFrameID("local", ref)
			}
			text, bad := g.Fragment(g.Selected)
			if err != nil || bad != nil || scrub(text) != text {
				d.problem = "请检查工作流"
				return
			}
			c.WriteClipboard(text)
			m.creative.status = "已复制"
			d.problem = ""
		})
		m.actionButton(c, p, tr("插入子工作流"), iconClipFile, false, d.planning, func() {
			raw := c.ReadClipboard()
			if len(raw) > 512<<10 || scrub(raw) != raw {
				d.problem = "请检查工作流"
				return
			}
			m.extendCanvas(func(g *workflow.Canvas) error { return g.InsertFragment(raw) })
		})
	})
}

func endShotPicker(c *ui.Context, p paint, clip *workflow.Clip, shots []workflow.Idea) {
	opts := []option{{"0", "—"}}
	for i, n := range shots {
		if n.Tool == "shot" && i != clip.Source {
			opts = append(opts, option{fmt.Sprint(i + 1), fmt.Sprintf("%02d  %s", i+1, limited(n.Text, 28))})
		}
	}
	ui.Text(c, locale.T(c, "尾帧（可选）")).FontSize(12).TextColor(p.ink2)
	ui.Row(c).Height(32).Children(func() { choose(c, fmt.Sprint(clip.End), opts, func(v string) { fmt.Sscan(v, &clip.End) }) })
}
