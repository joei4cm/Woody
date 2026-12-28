package companion

import (
	"slices"
	"strconv"
	"time"

	"woody/internal/link"
	"woody/internal/workflow"
)

// Only unapproved content survives a lock. Neither a review nor a choice
// about overwriting a remote version is ever a resumable action.
type canvasCheckpoint struct {
	Base  string
	Graph workflow.Canvas
}

type canvasSession struct {
	trial                       workflow.TrialChoice
	cloudLimit                  *int
	share                       bool
	peer, shareVersion, offerID string
	editor                      canvasEditor
	open, initialized, dirty    bool
	base                        string
	original, last              workflow.Canvas
	undo, redo                  []workflow.Canvas
	stamp                       uint64
	lastEdit                    time.Time
	editKind                    string
	review, compare             *link.CanvasSlot
	workVersion                 string
}

func sameCanvas(a, b workflow.Canvas) bool {
	return a.Image == b.Image && a.Aspect == b.Aspect && a.Selected == b.Selected && slices.EqualFunc(a.Nodes, b.Nodes, func(x, y workflow.CanvasNode) bool {
		return x.ID == y.ID && x.X == y.X && x.Y == y.Y && x.Tool == y.Tool && x.Text == y.Text && x.Model == y.Model && x.Frame == y.Frame && x.Sampling == y.Sampling && x.Trim == y.Trim && slices.Equal(x.Inputs, y.Inputs)
	})
}

func (s *canvasSession) load(v *link.CanvasSlot) {
	*s = canvasSession{initialized: true, open: s.open, base: v.Version, original: v.Graph.Clone(), last: v.Graph.Clone(), stamp: s.stamp + 1}
	s.editor.graph = v.Graph.Clone()
}
func (s *canvasSession) recover(d *canvasCheckpoint, slot *link.CanvasSlot) {
	if d == nil || slot == nil || s.initialized || !d.Graph.ValidDraft() {
		return
	}
	s.load(slot)
	s.base = d.Base
	s.last = d.Graph.Clone()
	s.editor.graph = d.Graph.Clone()
	s.dirty = true
	s.sync(slot)
}
func (s *canvasSession) sync(v *link.CanvasSlot) {
	if v == nil {
		*s = canvasSession{}
		return
	}
	if !s.initialized {
		return
	}
	if sameCanvas(s.editor.graph, v.Graph) {
		if s.dirty || v.Version != s.base {
			s.base = v.Version
			s.original = v.Graph.Clone()
			s.dirty = false
			s.stamp++
		}
	} else if !s.dirty && s.base != v.Version && s.review == nil && s.compare == nil {
		s.load(v)
	}
	if s.compare != nil && s.compare.Version != v.Version {
		s.compare = nil
	}
	if s.review != nil && (s.review.Version != v.Version || v.Submitted) {
		s.review = nil
	}
}

// Coalesce typing and continuous motion only. Rapidly making two links or
// toggling model settings must still yield two separate undo steps.
func continuousEdit(a, b workflow.Canvas) string {
	if a.Selected == 0 || a.Selected != b.Selected || len(a.Nodes) != len(b.Nodes) || a.Image != b.Image || a.Aspect != b.Aspect {
		return ""
	}
	kind := ""
	for i, x := range a.Nodes {
		y := b.Nodes[i]
		if x.ID != y.ID || !slices.Equal(x.Inputs, y.Inputs) {
			return ""
		}
		if x.Trim != y.Trim {
			if kind != "" {
				return ""
			}
			kind = "trim" + strconv.Itoa(x.ID)
		}
		if x.ID == a.Selected {
			switch {
			case x.X != y.X || x.Y != y.Y:
				kind = "drag"
				x.X, x.Y = y.X, y.Y
			case x.Text != y.Text:
				kind = "text"
				x.Text = y.Text
			case x.Sampling.Negative != y.Sampling.Negative:
				kind = "negative"
				x.Sampling.Negative = y.Sampling.Negative
			case x.Sampling.Mask != y.Sampling.Mask:
				kind = "mask"
				x.Sampling.Mask = y.Sampling.Mask
			}
		}
		if x.X != y.X || x.Y != y.Y || x.Text != y.Text || x.Model != y.Model || x.Tool != y.Tool || x.Frame != y.Frame || x.Sampling != y.Sampling {
			return ""
		}
	}
	return kind
}
func (s *canvasSession) observe(now time.Time) {
	g := s.editor.graph
	if sameCanvas(s.last, g) {
		return
	}
	old := s.last
	old.Selected = g.Selected
	if !sameCanvas(old, g) {
		kind := continuousEdit(s.last, g)
		if len(s.undo) == 0 || kind == "" || kind != s.editKind || now.Sub(s.lastEdit) > 400*time.Millisecond {
			s.undo = append(s.undo, s.last)
			if len(s.undo) > 24 {
				s.undo = slices.Delete(s.undo, 0, 1)
			}
		}
		s.redo = nil
		s.lastEdit, s.editKind = now, kind
	}
	s.last = g.Clone()
	s.dirty = !sameCanvas(g, s.original)
	s.stamp++
}
func (s *canvasSession) stepHistory(redo bool) {
	from, to := &s.undo, &s.redo
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 {
		return
	}
	*to = append(*to, s.editor.graph)
	last := len(*from) - 1
	g := (*from)[last]
	*from = (*from)[:last]
	s.editor = canvasEditor{graph: g}
	s.last = g.Clone()
	s.lastEdit, s.editKind = time.Time{}, ""
	s.dirty = !sameCanvas(g, s.original)
	s.stamp++
}
func (ms *mobileStudio) canvasBack() {
	if r := ms.results; r != nil {
		if r.expanded {
			r.expanded = false
		} else {
			ms.closeResults()
		}
		return
	}
	if ms.browser.page != "" {
		ms.browser.back()
		return
	}
	s := ms.activeCanvas()
	ms.stopDownload()
	switch {
	case s.share:
		s.share, s.peer = false, ""
	case s.review != nil || s.compare != nil:
		s.review, s.compare = nil, nil
	case s.editor.back():
	default:
		ms.pauseCanvas()
		ms.canvas.open = false
	}
}

func (s *canvasSession) disarm() {
	s.review, s.compare = nil, nil
	s.share, s.peer = false, ""
	s.editor.guide = canvasBrush{}
	s.editor.removing = false
	s.editor.plane.cancel()
	s.editor.plane.holding = false
	s.editor.composing = false
}

func (h *host) openCanvas() {
	if !fullAccess(h) || h.view.Work.Studio == nil || h.view.Work.Studio.Canvas == nil {
		return
	}
	h.openStudio("")
	s := &h.studio.canvas
	if !s.initialized {
		s.load(h.view.Work.Studio.Canvas)
	}
	s.open = true
}
