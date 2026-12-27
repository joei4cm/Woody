package companion

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"woody/internal/link"
	"woody/internal/workflow"
)

// Comparison is read-only and scoped to the two grants. No source content,
// choices, in-flight request or confirmation belongs in the draft checkpoint.
type branchReview struct {
	origin, from      string
	data              *link.CanvasComparison
	choices, approved map[int]bool
	preview           bool
}

func (s *branchReview) current(v *link.StudioView, l *canvasLive) bool {
	d := s.data
	if d == nil || l == nil || l.current.ID != d.BranchID || l.current.OriginID != s.origin || d.OriginID != s.origin {
		return false
	}
	origin, child := boardFor(v, d.OriginID), boardFor(v, d.BranchID)
	return origin != nil && child != nil && child.OriginID == s.origin && child.Version == d.BranchVersion && child.Meta == d.BranchMeta &&
		origin.Version == d.OriginVersion && origin.Meta == d.OriginMeta &&
		l.current.Version == d.BranchVersion && l.current.Meta == d.BranchMeta
}

func (s *branchReview) waiting(ms *mobileStudio) bool {
	parent := ms.parked[s.origin]
	return parent != nil && (parent.dirty || parent.request != nil && parent.request.sent != nil)
}

// Recheck both sides even on the second tap. The host independently rebuilds
// the merge; the phone sends only the compared revision IDs and choices.
func (ms *mobileStudio) mergeOperation(v *link.StudioView) (link.Operation, bool) {
	b, l := &ms.browser, ms.activeLive()
	s := b.merge
	if b.page != "merge" || s == nil || b.failed || b.request != nil || !l.readyForBoard() || !s.current(v, l) || s.waiting(ms) ||
		!s.data.HasBase || s.data.Blocked || b.armed && !maps.Equal(s.approved, s.choices) {
		return link.Operation{}, false
	}
	g, ok := s.data.Result(s.choices)
	if !ok || !g.ValidDraft() || workflow.EqualContent(g, s.data.Origin) {
		return link.Operation{}, false
	}
	return s.data.Operation(s.choices), true
}

func (m *Model) compareBranch(h *host, l *canvasLive) {
	if !fullAccess(h) || m.suspended || m.selected != h || h.studio.activeLive() != l || !l.readyForBoard() {
		return
	}
	v := h.view.Work.Studio
	origin := l.current.OriginID
	if origin == l.current.ID || boardFor(v, origin) == nil || boardFor(v, l.current.ID) == nil {
		return
	}
	b := &h.studio.browser
	from := b.page
	if b.merge != nil {
		from = b.merge.from
	}
	b.stopRead()
	l.disarm()
	l.cancelRead()
	s := &branchReview{origin: origin, from: from, choices: map[int]bool{}}
	b.page, b.room, b.merge = "merge", l.current.ID, s
	b.failed, b.armed = false, false
	req := link.CanvasSync{ID: l.current.ID, Version: l.current.Version, Compare: true, Meta: l.current.Meta}
	client := h.client
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	flight := &revisionQuery{cancel: cancel}
	b.request = flight
	go func() {
		defer cancel()
		reply, err := client.SyncCanvas(ctx, req)
		m.mu.Lock()
		defer m.refresh()
		defer m.mu.Unlock()
		if b.request != flight || b.merge != s {
			return
		}
		b.request = nil
		if !fullAccess(h) || m.suspended || m.selected != h || h.studio.activeLive() != l ||
			boardFor(h.view.Work.Studio, origin) == nil || boardFor(h.view.Work.Studio, req.ID) == nil {
			b.close()
			return
		}
		d := reply.Comparison
		if errors.Is(err, link.ErrAccess) {
			// The root grant alone may have been withdrawn. Recheck the list
			// instead of removing the branch or keeping its source visible.
			b.close()
			h.next = time.Time{}
			h.notice = "任务或权限已变化，请刷新后重新核对"
			return
		}
		if err != nil || reply.Version != req.Version || d == nil || d.BranchID != req.ID || d.BranchVersion != req.Version ||
			d.OriginID != origin || d.OriginVersion == "" || !d.Origin.ValidDraft() || !d.Branch.ValidDraft() {
			b.failed = true
		} else {
			s.data = d
		}
		if b.failed || !s.current(h.view.Work.Studio, l) {
			h.next = time.Time{}
			l.cancelRead()
			l.next = time.Time{}
		}
	}()
}

// Include removed nodes and global settings. Stable IDs, not display ordinals,
// identify the two versions being compared. Put conflicts first on phones.
func branchChanges(a, b workflow.Canvas, conflicts []int) []int {
	ids := slices.Clone(conflicts)
	add := func(id int) {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if a.Aspect != b.Aspect || a.Image != b.Image {
		add(0)
	}
	// Insertion or deletion alone can shift every later display ordinal.
	// Compare relative order only among nodes present on both sides.
	rank := make(map[int]int, len(a.Nodes))
	for _, n := range a.Nodes {
		if b.Node(n.ID) != nil {
			rank[n.ID] = len(rank)
		}
	}
	index := 0
	for _, n := range b.Nodes {
		old := a.Node(n.ID)
		if old == nil {
			add(n.ID)
			continue
		}
		if rank[n.ID] != index || !workflow.EqualContent(workflow.Canvas{Nodes: []workflow.CanvasNode{*old}}, workflow.Canvas{Nodes: []workflow.CanvasNode{n}}) {
			add(n.ID)
		}
		index++
	}
	for _, n := range a.Nodes {
		if b.Node(n.ID) == nil {
			add(n.ID)
		}
	}
	return ids
}
