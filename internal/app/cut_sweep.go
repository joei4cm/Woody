package app

import (
	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workflow"
)

func (m *Model) sweepControls(c *ui.Context, p paint, id int, model string, open bool) {
	d := &m.director
	tr := func(k string) string { return locale.T(c, k) }
	capacity := firstClip - len(d.proposal.Steps)
	if id >= firstClip {
		capacity = firstClip - len(d.Clips)
	}
	if !open {
		if axes := workflow.SweepAxes(model); len(axes) > 0 && capacity >= 2 {
			m.actionButton(c, p, tr("批量试验"), assets.SweepIcon, false, false, func() {
				s, ok := d.sample[id].values(model, d.aspect)
				if !ok {
					d.problem = "请检查工作流"
					return
				}
				d.sweep = workflow.NewSweep(axes[0], s)
			})
		}
		return
	}
	m.actionButton(c, p, tr("返回"), iconBack, false, false, func() { d.sweep = workflow.Sweep{} })
	if d.sweep.Axis != "" && assets.SweepPanel(c, false, &d.sweep, model, capacity) {
		original := d.sample[id]
		size := firstClip - capacity
		m.extendCanvas(func(g *workflow.Canvas) error { return g.AddSweep(g.Selected, d.sweep) })
		if d.problem == "" && id < firstClip {
			for i := size; i < len(d.proposal.Steps); i++ {
				d.sample[i].reference, d.sample[i].refPreview = original.reference, original.refPreview
			}
		}
	}
}
