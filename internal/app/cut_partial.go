package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// A preview binds both the stable destination ID and the original editor
// slots. Compiling a subgraph renumbers its steps, including references.
type runScope struct {
	node  int
	slots [cutNode + 1]int
}

func (m *Model) compileSteps(scope *runScope) (workflow.Routine, error) {
	d := &m.director
	if !d.partial {
		r, err := d.Board.Compile(d.proposal, m.canvasModel())
		if err != nil || !d.configure(&r) {
			return workflow.Routine{}, workflow.ErrPlan
		}
		for i := range r.Steps {
			scope.slots[i] = d.stepID(i)
		}
		return r, nil
	}
	g, refs, err := m.desktopCanvas()
	if err != nil {
		return workflow.Routine{}, err
	}
	for i, ref := range refs {
		// Transient identities for local validation only. No private
		// reference is imported into the device's live image store.
		g.Nodes[i].Frame = liveFrameID("local", ref)
	}
	scope.node = g.Selected
	part, err := g.Subgraph(scope.node)
	if err != nil {
		return workflow.Routine{}, err
	}
	r, _, err := part.Compile()
	if err != nil {
		return workflow.Routine{}, err
	}
	for i, n := range part.Nodes {
		slot := slices.Index(d.canvasIDs[:], n.ID)
		if slot < 0 {
			return workflow.Routine{}, workflow.ErrPlan
		}
		scope.slots[i] = slot
		if n.Sampling.UsesFrame() {
			if slot >= cutNode {
				return workflow.Routine{}, workflow.ErrPlan
			}
			r.Steps[i].Reference = d.sample[slot].reference
		}
	}
	return r, nil
}

// Editor cards are already in dependency order. Include even incomplete
// inputs in this visual hint so the user can repair a dangling branch.
// Submission always uses Canvas.Subgraph, independently of these hints.
func executionPath(cards *[cutNode + 1]cutCard, target int) [cutNode + 1]bool {
	var path [cutNode + 1]bool
	path[target] = true
	for i := target; i >= 0; i-- {
		if path[i] {
			for _, in := range cards[i].inputs {
				path[in] = true
			}
		}
	}
	return path
}

// Use the same visible ordinals in the preview as on the canvas. The
// journal keeps its compact zero-based input references untouched.
func (d *personalDirector) previewOrdinal(j int) int {
	if d.reviewScope.node == 0 {
		return j
	}
	id := d.reviewScope.slots[j]
	if id == cutNode {
		return d.nodeCount() - 1
	}
	if id >= firstClip {
		return len(d.proposal.Steps) + id - firstClip
	}
	return id
}

func (d *personalDirector) previewLabel(c *ui.Context, i int, n workflow.Step) string {
	ordinal := d.previewOrdinal
	n.Inputs = slices.Clone(n.Inputs)
	for k, id := range n.Inputs {
		n.Inputs[k] = ordinal(id)
	}
	return routineStepLabel(c, ordinal(i), n)
}

func (m *Model) runScopePicker(c *ui.Context, p paint) {
	d := &m.director
	tr := func(k string) string { return locale.T(c, k) }
	ordinal := d.nodes(m.canvasModel())[d.selected].index
	ui.Row(c).Background(p.subtle).Radius(8).Padding(2).Gap(2).Children(func() {
		for i, label := range []string{tr("全部"), tr("运行到此节点")} {
			partial := i == 1
			title := label
			icon := iconCanvas
			if partial {
				title += " · " + tr("包含上游节点")
				icon = iconFlow
			}
			b := assets.Control(c).Label(label).Tooltip(title).Height(27).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Gap(5).Padding(0, 5).Grow(float32(i + 1)).Basis(0)
			col := p.ink2
			if partial == d.partial {
				col = p.brand
				b.Background(p.canvas).Border(1, p.line)
			} else if b.Hovered() || b.Focused() {
				b.Background(p.hover)
			}
			b.Children(func() {
				assets.PressIcon(c, b, icon).TextColor(col)
				ui.Text(c, label).FontSize(12).FontWeight(550).SingleLine().Shrink(1).TextColor(col)
				if partial {
					ui.Text(c, fmt.Sprintf("%02d", ordinal)).FontSize(12).FontFeatures("tnum").TextColor(col)
				}
			})
			if b.Clicked() {
				d.partial = partial
			}
		}
	})
}
