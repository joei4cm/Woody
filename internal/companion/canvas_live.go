package companion

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/redact"
	"woody/internal/workflow"
)

// A private draft and the authorized live graph never share an editor,
// revision or undo history. Leaving the room parks unsent edits locally.
type canvasLive struct {
	mergedUntil time.Time
	drafts      map[int]*string
	reviewNode  int
	canvasSession
	current                             link.LiveCanvas
	pending                             *liveReply
	request                             *liveRequest
	next, settle, latest, until, synced time.Time
	conflicts                           []int
	retries, tracked, focused           int
	epoch                               uint64
	rejected, offline, readFirst        bool
}

type liveRequest struct {
	node   int
	cancel context.CancelFunc
	sent   *workflow.Canvas
}
type liveReply struct {
	data link.LiveCanvas
	sent *workflow.Canvas
}

func (ms *mobileStudio) activeLive() *canvasLive {
	if ms.live != nil && ms.live.open {
		return ms.live
	}
	return nil
}

func (ms *mobileStudio) activeCanvas() *canvasSession {
	if l := ms.activeLive(); l != nil {
		return &l.canvasSession
	}
	return &ms.canvas
}

func (ms *mobileStudio) authorizeLive(v *link.LiveCanvas) {
	if ms.live != nil && (v == nil || v.ID != ms.live.current.ID) {
		ms.closeResults()
		ms.live.pause()
		if ms.live.open {
			ms.stopDownload()
		}
		ms.live = nil
	}
}

func (ms *mobileStudio) joinLive(v *link.LiveCanvas) {
	if v == nil || v.ID == "" {
		return
	}
	ms.closeResults()
	ms.browser.close()
	if old := ms.live; old != nil && old.current.ID != v.ID {
		old.pause()
		old.open = false
		if ms.parked == nil {
			ms.parked = map[string]*canvasLive{}
		}
		ms.parked[old.current.ID] = old
		ms.live = nil
		ms.boardStamp++
	}
	if ms.live == nil && ms.parked[v.ID] != nil {
		ms.live = ms.parked[v.ID]
		delete(ms.parked, v.ID)
		ms.boardStamp++
	}
	ms.canvas.disarm()
	ms.stopDownload()
	if ms.live == nil {
		ms.live = &canvasLive{current: link.LiveCanvas{ID: v.ID, Name: v.Name, Members: v.Members}}
	}
	ms.live.open = true
	ms.live.pause()
}

func (ms *mobileStudio) leaveLive() {
	ms.closeResults()
	if l := ms.activeLive(); l != nil {
		ms.stopDownload()
		l.pause()
		l.open = false
	}
}

func (ms *mobileStudio) pauseCanvas() {
	ms.sound.Stop()
	ms.posters.Limit(nil)
	ms.closeResults()
	ms.browser.close()
	ms.canvas.disarm()
	if l := ms.activeLive(); l != nil {
		l.pause()
	}
}

// A route change may race an acknowledged or rejected write. Refresh the
// authoritative room before deciding what needs sending again. CAS prevents
// a late, duplicated mutation from overwriting another participant's work.
func (l *canvasLive) pause() {
	l.epoch++
	l.cancelRead()
	l.pending = nil
	l.focused = 0
	l.current.Editors = nil
	// A fresh invitation to the same room may start after part of its
	// discussion. Refetch the authorized thread before displaying it again.
	l.current.Comments, l.current.Meta = nil, ""
	l.current.Cached, l.current.AutoSeeds, l.current.NodeCache = nil, nil, nil
	l.editor.plane.comments = nil
	l.editor.plane.editors = nil
	l.current.Presence = ""
	l.disarm()
	l.readFirst = true
	l.next = time.Time{}
	l.settle, l.latest = time.Time{}, time.Time{}
}

// A local edit takes precedence over the long poll. Let writes complete,
// even across a route change. Their replies are scoped to the old epoch.
func (l *canvasLive) cancelRead() {
	if l.request != nil && l.request.sent == nil {
		l.request.cancel()
		l.request = nil
	}
}

func validCheckpointGraph(g workflow.Canvas) bool {
	if !g.ValidDraft() {
		return false
	}
	safe := redact.Environment()
	for _, n := range g.Nodes {
		if !checkpointText(n.Text) || !checkpointText(n.Sampling.Negative) || !n.Sampling.Continuity.Safe(safe.String) {
			return false
		}
	}
	return true
}

type liveCheckpoint struct {
	Center          ui.Point
	Zoom            float32
	ID, Base        string
	Graph, Original workflow.Canvas
}

func (ms *mobileStudio) recoverLive(v *link.LiveCanvas, d *liveCheckpoint, active bool) {
	if v == nil || v.ID == "" || ms.live != nil || d == nil || v.ID != d.ID {
		return
	}
	ms.joinLive(v)
	l := ms.live
	l.open = active
	if d.Base == "" || !validCheckpointGraph(d.Graph) || !validCheckpointGraph(d.Original) {
		return
	}
	l.load(&link.CanvasSlot{Version: d.Base, Graph: d.Original})
	if d.Zoom >= .12 && d.Zoom <= 2 && d.Center.X >= -65536 && d.Center.X <= 65536 && d.Center.Y >= -65536 && d.Center.Y <= 65536 {
		l.editor.plane = canvasPlane{manual: true, zoom: d.Zoom, center: d.Center}
	}
	l.last = d.Graph.Clone()
	l.editor.graph = d.Graph.Clone()
	l.dirty = !workflow.EqualContent(d.Graph, d.Original)
	// A restored editor has no remote images, submission state or approval.
	// Re-fetch even if the room version hasn't changed.
}

func (l *canvasLive) noteEdit(stamp uint64, now time.Time) {
	if stamp == l.stamp {
		return
	}
	l.dirty = !workflow.EqualContent(l.editor.graph, l.original)
	if l.dirty {
		l.cancelRead()
	}
	if l.latest.IsZero() {
		l.latest = now.Add(time.Second)
	}
	l.settle = now.Add(320 * time.Millisecond)
	if l.settle.After(l.latest) {
		l.settle = l.latest
	}
	l.rejected = false
}

func (l *canvasLive) touching() bool {
	e := &l.editor
	return e.composing || e.plane.holding || e.plane.dragging || e.plane.source != 0 || e.guide.painting
}

// Do not splice a graph under the user's finger, into an IME composition,
// or while a stroke can still roll back. At most one response waits.
func (l *canvasLive) schedule(c *ui.Context, h *host, m *Model) {
	if m.suspended || m.selected != h || !fullAccess(h) || h.client.ActiveEndpoint() == "" {
		return
	}
	now := time.Now()
	track := h.view.Work.Studio != nil && h.view.Work.Studio.MultiCanvas && h.panel == "studio" && h.studio.canvas.open && h.studio.browser.page == "" && h.studio.results == nil
	node := 0
	if !track || l.review != nil || l.compare != nil {
		l.focused = 0
	}
	if track {
		node = l.trackNode(now)
		if node != 0 {
			c.After(l.until.Sub(now))
		}
	}
	if l.request != nil && l.request.node != node {
		l.cancelRead()
	}
	if l.request != nil {
		return
	}
	if delay := l.settle.Sub(now); l.touching() || delay > 0 {
		if delay > 0 {
			c.After(delay)
		}
		// Report the source while a drag is in progress, but retain graph changes
		// until the user lifts their finger and the gesture can no longer roll back.
		if !l.readFirst && !h.busy && (node != l.tracked || node != 0 && now.Sub(l.synced) >= 4*time.Second) {
			m.requestCanvas(h, l, link.CanvasSync{ID: l.current.ID, Version: l.current.Version, Track: true, Node: node, Presence: l.current.Presence, Meta: l.current.Meta})
		}
		return
	}
	l.latest = time.Time{}
	if l.pending != nil {
		r := l.pending
		l.pending = nil
		l.accept(*r)
		c.After(time.Millisecond)
	}
	if h.busy {
		return
	}
	write := l.initialized && l.dirty && !l.rejected && !l.readFirst && len(l.conflicts) == 0 && l.compare == nil && l.review == nil
	if (!h.studio.canvas.open || h.panel != "studio") && !write && !(l.dirty && l.readFirst) {
		return
	}
	if wait := l.next.Sub(now); wait > 0 && !write && (l.readFirst || node == l.tracked) {
		c.After(wait)
		return
	}
	req := link.CanvasSync{ID: l.current.ID, Version: l.current.Version}
	if h.view.Work.Studio != nil && h.view.Work.Studio.MultiCanvas {
		req.Track = true
		req.Node = node
		req.Presence = l.current.Presence
		req.Meta = l.current.Meta
	}
	if write {
		g := l.editor.graph.Clone()
		g.Selected = 0 // viewport and selection are always local
		if !validCheckpointGraph(g) {
			l.rejected = true
			c.After(time.Millisecond)
			return
		}
		req.Version, req.Graph = l.base, &g
	} else if !l.readFirst && l.current.Version != "" {
		req.Wait = l.tracked == node
		req.Submitted = l.current.Submitted
	}
	m.requestCanvas(h, l, req)
}

func (m *Model) requestCanvas(h *host, l *canvasLive, req link.CanvasSync) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	flight := &liveRequest{cancel: cancel, sent: req.Graph, node: req.Node}
	l.request = flight
	epoch := l.epoch
	client := h.client
	go func() {
		defer cancel()
		data, err := client.SyncCanvas(ctx, req)
		m.mu.Lock()
		defer m.refresh()
		defer m.mu.Unlock()
		if l.request != flight {
			return
		}
		l.request = nil
		if l.epoch != epoch || h.studio.activeLive() != l || m.selected != h || m.suspended {
			return
		}
		if !fullAccess(h) {
			l.pause()
			return
		}
		if errors.Is(err, link.ErrAccess) {
			h.dismissBoard(req.ID)
			return
		}
		if err != nil {
			l.disarm()
			if req.Graph != nil && !errors.Is(err, link.ErrNetwork) {
				l.rejected = true
				l.next = time.Now().Add(time.Second)
				return
			}
			l.current.Editors = nil
			l.current.Presence = ""
			h.studio.browser.armed = false
			l.readFirst, l.offline = true, true
			h.studio.closeResults()
			l.retries = min(7, l.retries+1)
			l.next = time.Now().Add(retryDelay(l.retries))
			if l.retries == 1 {
				h.next = time.Time{}
			}
			return
		}
		l.readFirst, l.offline = false, false
		l.retries = 0
		l.tracked = req.Node
		l.synced = time.Now()
		l.next = time.Now().Add(120 * time.Millisecond)
		if data.Version != l.current.Version || ranBoardNode(data, l.reviewNode) {
			l.review = nil
			if data.Version != l.current.Version {
				l.compare = nil
			}
		}
		// A presence refresh during a gesture must not replace a pending
		// graph (especially one acknowledging an in-flight edit).
		if l.pending != nil {
			if l.pending.data.Version == data.Version {
				mergeBoardMeta(&l.pending.data, data)
			}
			l.pending.data.Editors = data.Editors
			l.pending.data.Presence = data.Presence
			h.recheckResults()
			return
		}
		// Delay application until the current local edit has settled.
		l.pending = &liveReply{data: data, sent: flight.sent}
		h.recheckResults()
	}()
}

// A successful write becomes the ancestor of edits made in flight. If CAS
// failed, only the last confirmed graph is a safe common ancestor.
func (l *canvasLive) accept(reply liveReply) {
	d := reply.data
	if ranBoardNode(d, l.reviewNode) || d.Version != l.current.Version {
		l.review = nil
	}
	if d.Slot == nil {
		mergeBoardMeta(&l.current, d)
		l.current.Author, l.current.Members, l.current.Submitted = d.Author, d.Members, d.Submitted
		l.current.Presence, l.current.Editors, l.current.Name = d.Presence, d.Editors, d.Name
		if l.current.Slot != nil {
			l.current.Slot.Submitted = d.Submitted
		}
		return
	}
	// A removed or repurposed node must never inherit an unsent draft.
	for id := range l.drafts {
		old, next := l.editor.graph.Node(id), d.Slot.Graph.Node(id)
		if old == nil || next == nil || old.Tool != next.Tool {
			delete(l.drafts, id)
		}
	}
	if d.CommentsUnchanged {
		if l.current.Meta == d.Meta {
			d.Comments = l.current.Comments
		} else {
			d.Meta = ""
		}
	}
	l.current = d
	if !l.initialized {
		l.load(d.Slot)
		l.ensureSelection()
		return
	}
	if d.Version != l.base {
		l.review, l.compare = nil, nil
	}
	remote := d.Slot.Graph
	local := l.editor.graph
	base := l.original
	if d.Applied && reply.sent != nil {
		base = *reply.sent
	}
	merged, conflicts := l.combine(base, local, remote)
	l.conflicts = conflicts
	if len(conflicts) > 0 {
		l.dirty = true
		l.review = nil
		return
	}
	l.install(merged, !d.Applied && !workflow.EqualContent(base, remote))
}

func (l *canvasLive) combine(base, local, remote workflow.Canvas) (workflow.Canvas, []int) {
	if !base.ValidDraft() || !local.ValidDraft() || !remote.ValidDraft() {
		return local.Clone(), []int{0}
	}
	result, ids := workflow.MergeCanvas(base, local, remote)
	if !result.ValidDraft() {
		return local.Clone(), []int{0}
	}
	return result, ids
}

func (l *canvasLive) ensureSelection() {
	g := &l.editor.graph
	if g.Node(g.Selected) == nil {
		g.Selected = 0
		if len(g.Nodes) > 0 {
			g.Selected = g.Nodes[0].ID
		}
		l.editor.page, l.editor.editing, l.editor.removing = "", false, false
		l.editor.guide = canvasBrush{}
	}
	l.last = g.Clone()
}

func (l *canvasLive) install(merged workflow.Canvas, remoteEdit bool) {
	before := l.editor.graph
	merged.Selected = before.Selected
	if remoteEdit {
		// Rebase history too. Stop at any conflicting entry so Undo cannot
		// silently resurrect a deleted node or overwrite a collaborator.
		l.undo = liveHistory(before, merged, l.undo)
		l.redo = liveHistory(before, merged, l.redo)
		l.editor.plane.animateRemote(before, merged)
		l.editor.removing = false
		l.editor.guide.undo = nil
		l.editor.motion = nil
		l.lastEdit = time.Time{}
	}
	l.editor.graph = merged
	l.ensureSelection()
	l.base = l.current.Version
	l.original = l.current.Slot.Graph.Clone()
	l.dirty = !workflow.EqualContent(l.editor.graph, l.original)
	l.conflicts = nil
	l.compare, l.review = nil, nil
	l.stamp++
}

func liveHistory(before, after workflow.Canvas, history []workflow.Canvas) []workflow.Canvas {
	for i := len(history) - 1; i >= 0; i-- {
		if !history[i].ValidDraft() {
			return slices.Clone(history[i+1:])
		}
		g, ids := workflow.MergeCanvas(before, history[i], after)
		if len(ids) > 0 || !g.ValidDraft() {
			return slices.Clone(history[i+1:])
		}
		history[i] = g
	}
	return history
}

// Present both choices after merging independent changes. Only the same
// fields edited differently on both sides require a human decision.
func (l *canvasLive) resolution(local bool) workflow.Canvas {
	mine, other := l.editor.graph, l.current.Slot.Graph
	if !local {
		mine, other = other, mine
	}
	g, _ := l.combine(l.original, mine, other)
	return g
}

func (l *canvasLive) resolve(mine bool) {
	if l.compare == nil || l.compare.Version != l.current.Version || l.pending != nil || l.readFirst || len(l.conflicts) == 0 {
		return
	}
	merged := l.resolution(mine)
	if !merged.ValidDraft() {
		return
	}
	l.install(merged, true)
	l.rejected = false
	l.settle = time.Now().Add(320 * time.Millisecond)
}
