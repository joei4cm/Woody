package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/workflow"
)

// Only this explicit editing session publishes the desktop board. The
// personal composer, schedules and pending approvals stay local.
type desktopLive struct {
	cameras              map[string]boardCamera
	activity             boardPresence
	discussion           nodeDiscussion
	room, version, image string
	base, last           workflow.Canvas
	changed, since       time.Time
	hold, dirty          bool
	problem              string
	conflict             *liveConflict
	private              *privateBoard
	flash                map[int]bool
	received             time.Time
}

type privateBoard struct {
	board                     cuttingRoom
	proposal                  workflow.Proposal
	trigger, recipient, title string
}

type liveConflict struct {
	local, remote workflow.Canvas
	ids           []int
	version       string
}

func (m *Model) canvasModel() string {
	if l := m.director.live; l != nil {
		return l.image
	}
	return m.creative.model[0]
}
func (m *Model) setCanvasModel(image string) {
	if l := m.director.live; l != nil {
		l.image = image
		return
	}
	m.creative.model[0] = image
}
func (m *Model) canvasSeedText() string {
	if m.director.live != nil {
		return ""
	}
	return m.creative.text
}
func (d *personalDirector) observeIME(e ui.Element) {
	if l := d.live; l != nil {
		l.hold = l.hold || e.Composing()
		l.activity.active = l.activity.active || e.Focused()
	}
}

func (m *Model) enterDesktopLive(start bool) error {
	d := &m.director
	if d.live != nil || d.planning || d.reviewing || m.creative.cancel != nil {
		return changed
	}
	if start {
		g, refs, err := m.desktopCanvas()
		if err != nil {
			return err
		}
		if err = m.createLive(g, refs); err != nil {
			return err
		}
	}
	r := m.liveRoom()
	if r == nil {
		return changed
	}
	l := &desktopLive{room: r.ID, version: r.Version, image: r.Graph.Image, base: r.Graph.Clone(), last: r.Graph.Clone()}
	d.live = l
	if !start {
		if d.nodeCount() > 0 {
			l.private = &privateBoard{d.cuttingRoom, d.proposal, d.trigger, d.recipient, d.title}
		}
		g := r.Graph.Clone()
		g.Selected = 0
		m.applyDesktopLive(g, r.Frames, false)
	}
	d.trigger, d.title, d.recipient = "now", "", ""
	d.transfer = canvasTransfer{open: true}
	d.armed, d.problem, d.draft = "", "", false
	return nil
}

func (m *Model) detachDesktopLive() {
	d := &m.director
	l := d.live
	if l == nil {
		return
	}
	m.desktopFocus(l.room, 0)
	if p := l.private; p != nil {
		d.cuttingRoom, d.proposal = p.board, p.proposal
		d.trigger, d.recipient, d.title = p.trigger, p.recipient, p.title
	} else if l.image != "" {
		m.creative.model[0] = l.image
	}
	d.live = nil
	d.armed, d.reviewing, d.dragging, d.linking, d.painting = "", false, false, 0, false
	d.approved = workflow.Routine{}
	d.transfer = canvasTransfer{}
}

func (m *Model) liveApprovalReady() bool {
	l := m.director.live
	if l == nil {
		return true
	}
	r := m.liveRoom()
	target := 0
	if m.director.partial {
		target = m.director.canvasIDs[m.director.selected]
		if target == 0 {
			return false
		}
	}
	if r == nil || r.ID != l.room || r.Version != l.version || m.partialSubmitted(l.room, l.version, target) || l.dirty || l.hold || l.conflict != nil || l.problem != "" {
		return false
	}
	g, refs, err := m.desktopCanvas()
	return err == nil && workflow.EqualContent(m.liveDesktopGraph(g, refs), l.base)
}

// A tab switch can happen inside the debounce window. Persist the final
// valid edit before the canvas unmounts, without replaying any confirmation.
func (m *Model) leaveLiveView(now time.Time) {
	d := &m.director
	l := d.live
	if l == nil {
		return
	}
	m.desktopFocus(l.room, 0)
	l.activity = boardPresence{}
	d.transfer = canvasTransfer{}
	d.dragging, d.linking, d.painting = false, 0, false
	d.reviewing, d.approved = false, workflow.Routine{}
	if !l.hold && m.creative.cancel == nil {
		m.syncDesktopLive(now, true)
	}
}

func (m *Model) liveBeforeFrame() {
	d := &m.director
	if d.live == nil {
		return
	}
	d.live.hold = false
	d.live.activity.active = false
	d.live.activity.peers = m.liveEditors(d.live.room)
	room := m.liveRoom()
	if room == nil || room.ID != d.live.room {
		m.detachDesktopLive()
		d.problem = "任务或权限已变化，请刷新后重新核对"
		return
	}
	d.live.discussion.comments = room.Comments
	for node := range d.live.discussion.drafts {
		if room.Graph.Node(node) == nil {
			delete(d.live.discussion.drafts, node)
		}
	}
	if d.reviewing && !m.liveApprovalReady() {
		d.reviewing = false
		d.approved = workflow.Routine{}
		d.problem = "主机状态已更新，请重新核对"
	}
}

func (m *Model) liveAfterFrame(c *ui.Context) {
	d := &m.director
	l := d.live
	if l != nil {
		defer m.boardFocus(c, l)
	}
	if l == nil || d.reviewing || d.painting || d.dragging || l.hold || m.creative.cancel != nil {
		return
	}
	r := m.liveRoom()
	if r == nil || r.ID != l.room {
		return
	}
	old, dirty, issue, conflict := l.version, l.dirty, l.problem, l.conflict
	delay := m.syncDesktopLive(c.Now(), false)
	if old != l.version || dirty != l.dirty || issue != l.problem || conflict != l.conflict {
		c.After(0)
	}
	if delay > 0 {
		c.After(delay)
	}
}

// Changes are coalesced at rest and bounded during continuous typing. The
// authority and the editor share the model lock, so reading a version and
// committing it cannot race with accepting a peer update.
func (m *Model) syncDesktopLive(now time.Time, flush bool) time.Duration {
	d := &m.director
	l := d.live
	r := m.liveRoom()
	if l == nil || r == nil || r.ID != l.room {
		return 0
	}
	g, refs, err := m.desktopCanvas()
	if err != nil {
		l.dirty = true
		l.problem = "请检查工作流"
		l.conflict = nil
		return 0
	}
	local := m.liveDesktopGraph(g, refs)
	if !local.ValidDraft() {
		l.dirty = true
		l.problem = "请检查工作流"
		l.conflict = nil
		return 0
	}
	if !workflow.EqualContent(local, l.last) {
		l.changed = now
		if l.since.IsZero() {
			l.since = now
		}
		l.problem = ""
		l.last = local.Clone()
	}
	if r.Version != l.version {
		if d.linking != 0 {
			return 0
		}
		if cf := l.conflict; cf != nil && cf.version == r.Version && workflow.EqualContent(cf.local, local) {
			return 0
		}
		merged, ids := workflow.MergeCanvas(l.base, local, r.Graph)
		if len(ids) != 0 {
			l.conflict = &liveConflict{local.Clone(), r.Graph.Clone(), ids, r.Version}
			l.dirty = true
			return 0
		}
		m.rebaseDesktopLive(r, local, merged, refs, now)
		if l.problem != "" {
			return 0
		}
		if l.dirty {
			if flush {
				return m.syncDesktopLive(now, true)
			}
			return time.Millisecond
		}
		return 0
	}
	l.dirty = !workflow.EqualContent(l.base, local)
	if !l.dirty {
		l.since = time.Time{}
		l.problem = ""
		return 0
	}
	if l.problem != "" {
		return 0
	}
	if !flush {
		if delay := min(l.changed.Add(220*time.Millisecond).Sub(now), l.since.Add(800*time.Millisecond).Sub(now)); delay > 0 {
			return delay
		}
	}
	if err = m.writeLive(l.room, l.version, g, refs); err != nil {
		l.problem = "保存失败，请检查目录权限"
		if err == changed {
			l.problem = "请检查工作流"
		}
		return 0
	}
	r = m.liveRoom()
	l.version, l.base, l.last = r.Version, r.Graph.Clone(), r.Graph.Clone()
	l.dirty, l.since = false, time.Time{}
	return 0
}

func (m *Model) rebaseDesktopLive(r *liveRoom, local, merged workflow.Canvas, refs map[int]workflow.Reference, now time.Time) {
	l := m.director.live
	// A local image may have been imported while the peer edited another node.
	// Retain both reference sets in memory until the new version is accepted.
	frames := make(map[string]workflow.Reference)
	for k, v := range r.Frames {
		frames[k] = v
	}
	for i, ref := range refs {
		frames[local.Nodes[i].Frame] = ref
	}
	for _, n := range merged.Nodes {
		if n.Frame != "" && !frames[n.Frame].Valid() {
			l.problem = "选择参考图"
			return
		}
	}
	merged.Selected = local.Selected
	if merged.Node(merged.Selected) == nil {
		merged.Selected = 0
	}
	l.flash = map[int]bool{}
	for _, n := range merged.Nodes {
		o := local.Node(n.ID)
		if o == nil || !workflow.EqualContent(workflow.Canvas{Nodes: []workflow.CanvasNode{n}}, workflow.Canvas{Nodes: []workflow.CanvasNode{*o}}) || n.Tool == "shot" && local.Image != merged.Image {
			l.flash[n.ID] = true
		}
	}
	l.received = now
	if !workflow.EqualContent(local, merged) {
		m.applyDesktopLive(merged, frames, true)
	}
	l.base, l.version, l.last = r.Graph.Clone(), r.Version, merged.Clone()
	l.conflict = nil
	l.problem = ""
	l.dirty = !workflow.EqualContent(merged, r.Graph)
	if l.dirty {
		l.changed, l.since = now, now
	} else {
		l.since = time.Time{}
	}
}

func (m *Model) resolveDesktopLive(cf *liveConflict, localFirst bool, now time.Time) {
	l := m.director.live
	r := m.liveRoom()
	if l == nil || cf == nil || l.conflict != cf || r == nil || l.room != r.ID || r.Version != cf.version {
		return
	}
	g, refs, err := m.desktopCanvas()
	if err != nil {
		return
	}
	local := m.liveDesktopGraph(g, refs)
	if !workflow.EqualContent(local, cf.local) {
		return
	}
	a, b := local, r.Graph
	if !localFirst {
		a, b = b, a
	}
	merged, _ := workflow.MergeCanvas(l.base, a, b)
	m.rebaseDesktopLive(r, local, merged, refs, now)
}

// Preserve which node is being edited, the camera, and any unaffected brush
// history by ID, including when another device moves a node in the list.
func (m *Model) applyDesktopLive(g workflow.Canvas, frames map[string]workflow.Reference, preserve bool) {
	d := &m.director
	old := d.cuttingRoom
	prev := d.problem
	d.live.image = g.Image
	m.restoreCanvas(g, func(k string) (workflow.Reference, bool) { v, ok := frames[k]; return v, ok })
	if !preserve {
		return
	}
	d.problem = prev
	d.manualView, d.pan, d.viewCenter, d.zoom = old.manualView, old.pan, old.viewCenter, old.zoom
	d.partial = old.partial
	if g.Selected != 0 && g.Selected == old.canvasIDs[old.selected] {
		d.tuning, d.paintMask, d.brush, d.erase = old.tuning, old.paintMask, old.brush, old.erase
	}
	for _, n := range g.Nodes {
		i, j := slices.Index(old.canvasIDs[:], n.ID), slices.Index(d.canvasIDs[:], n.ID)
		if i < 0 || i >= cutNode || j < 0 || j >= cutNode {
			continue
		}
		a, b := old.sample[i], &d.sample[j]
		if a.reference == b.reference {
			b.refPreview = a.refPreview
			if a.Mask == b.Mask {
				b.undo = a.undo
			}
		}
		if i >= firstClip && j >= firstClip && old.Clips[i-firstClip].Model == d.Clips[j-firstClip].Model {
			d.pausedPrompt[j-firstClip] = old.pausedPrompt[i-firstClip]
		}
	}
}
