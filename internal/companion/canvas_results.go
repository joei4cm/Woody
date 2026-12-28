package companion

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/workflow"
)

// A node grant is narrower than a studio output grant. Never promote a
// history entry to Items, a reference image, the clipboard or a checkpoint.
type resultScope struct {
	room, version, meta, tool string
	node                      int
}

type resultPin struct {
	scope  resultScope
	output link.Output
	take   assets.Take
}

func (p resultPin) valid(h *host) bool {
	if p.take.Image == nil {
		return false
	}
	k, entry, ok := h.resultEntry(p.scope.node)
	return ok && k == p.scope && slices.Contains(entry.Results, p.output)
}

type nodeInspector struct {
	frames            assets.Reel
	player            assets.ReelPlayer
	pin               resultPin
	scope             resultScope
	selected          link.Output
	picture           ui.ImageSource
	text, note        string
	expanded, expired bool
}

func (s *mobileStudio) closeResults() {
	if s.results != nil {
		s.results.expire(s)
		s.results = nil
	}
}

func (r *nodeInspector) expire(s *mobileStudio) {
	if s.results != r {
		return
	}
	s.stopDownload()
	*r = nodeInspector{scope: r.scope, expired: true}
}

// Read metadata only from the active, freshly authorized graph. A private
// draft and a shared room can legitimately contain the same stable node ID.
func (h *host) resultEntry(id int) (resultScope, link.NodeCache, bool) {
	var key resultScope
	var entry link.NodeCache
	if !fullAccess(h) || h.panel != "studio" || !h.studio.canvas.open || h.view.Work.Studio == nil {
		return key, entry, false
	}
	v := h.view.Work.Studio
	s := h.studio.activeCanvas()
	n := s.editor.graph.Node(id)
	if n == nil || !s.initialized || s.review != nil || s.compare != nil || s.share || h.studio.browser.page != "" {
		return key, entry, false
	}
	key.node, key.tool = id, n.Tool
	cache, slot := v.NodeCache, v.Canvas
	if l := h.studio.activeLive(); l != nil {
		a := l.current
		meta := boardFor(v, a.ID)
		if l.readFirst || l.offline || meta == nil || meta.Version != a.Version || meta.Meta != a.Meta {
			return key, entry, false
		}
		key.room, key.meta = a.ID, a.Meta
		slot, cache = a.Slot, a.NodeCache
		if p := l.pending; p != nil {
			if p.data.Version != a.Version || p.data.Meta != a.Meta || p.data.ID != a.ID {
				return key, entry, false
			}
			cache = p.data.NodeCache
		}
	}
	if cache == nil || slot == nil || slot.Version != s.base {
		return key, entry, false
	}
	key.version = slot.Version
	if old := slot.Graph.Node(id); old == nil || old.Tool != n.Tool {
		return key, link.NodeCache{Reason: "未同步"}, true
	}
	entry = cache[id]
	if !workflow.EqualRenderInputs(s.editor.graph, slot.Graph) && !workflow.SameVideoSource(s.editor.graph, slot.Graph, id) {
		// Historical outputs remain useful, but the forecast is for saved inputs.
		entry.Hit, entry.Shared, entry.PreviousMatch, entry.Reason = false, false, false, "未同步"
	}
	if entry.Reason == "" && !entry.Hit {
		entry.Reason = "暂无结果"
	}
	return key, entry, true
}

func (r *nodeInspector) authorized(h *host, item link.Output) bool {
	if r.expired || h.studio.results != r || r.selected != item {
		return false
	}
	key, entry, ok := h.resultEntry(r.scope.node)
	return ok && key == r.scope && slices.Contains(entry.Results, item)
}

func (h *host) recheckResults() {
	if !fullAccess(h) || h.panel != "studio" || !h.studio.canvas.open || h.view.Work.Studio == nil || !h.view.Work.Studio.AudioPreview {
		h.studio.sound.Stop()
	}
	if !fullAccess(h) || h.panel != "studio" || !h.studio.canvas.open || h.view.Work.Studio == nil || !h.view.Work.Studio.NodePosters {
		h.studio.posters.Limit(nil)
	}
	r := h.studio.results
	if r == nil || r.expired {
		return
	}
	if !r.pin.valid(h) {
		r.pin = resultPin{}
	}
	key, entry, ok := h.resultEntry(r.scope.node)
	if !ok || key != r.scope || r.selected.ID != "" && !slices.Contains(entry.Results, r.selected) {
		r.expire(&h.studio)
	}
}

func previewableResult(item link.Output) bool {
	return item.Format == "png" || item.Format == "md" || item.Format == "ics" || item.Format == "mp4"
}

func (m *Model) chooseResult(h *host, r *nodeInspector, item link.Output, preview bool) {
	if m.selected != h || m.suspended || r != h.studio.results || !item.Valid() || preview && !previewableResult(item) {
		return
	}
	if !r.pin.valid(h) {
		r.pin = resultPin{}
	}
	key, entry, ok := h.resultEntry(r.scope.node)
	if !ok || key != r.scope || !slices.Contains(entry.Results, item) {
		r.expire(&h.studio)
		return
	}
	h.studio.stopDownload()
	if r.selected != item {
		r.picture, r.text, r.expanded = nil, "", false
		r.frames, r.player = nil, assets.ReelPlayer{}
	}
	r.selected, r.note = item, ""
	m.fetchOutput(h, item, preview)
}

func (m *Model) inspectResult(h *host, id int) {
	key, entry, ok := h.resultEntry(id)
	if !ok || m.selected != h || m.suspended {
		return
	}
	s := &h.studio
	s.posters.Pause()
	var pin resultPin
	if old := s.results; old != nil && old.pin.valid(h) {
		pin = old.pin
	}
	s.closeResults()
	s.stopDownload()
	if l := s.activeLive(); l != nil {
		l.focused = 0
		l.cancelRead()
		l.next = time.Time{}
	}
	r := &nodeInspector{scope: key, pin: pin}
	s.results = r
	// Load only the matching result on an explicit open. No automatic fetch
	// of history, binary exports or neighboring nodes while the editor idles.
	if (entry.Hit || entry.PreviousMatch) && len(entry.Results) > 0 && entry.Results[0].Valid() {
		item := entry.Results[0]
		r.selected = item
		if item.Format != "mp4" && previewableResult(item) && h.client.ActiveEndpoint() != "" {
			m.chooseResult(h, r, item, true)
		}
	}
}

// A node-cache ticket never grants permission to use a file as a new input.
// Resolve the same bytes in the active board or the device's own media list.
func (r *nodeInspector) reusableFrame(h *host) link.Output {
	if r.selected.Format != "png" || r.picture == nil || r.scope.tool != "shot" || !r.authorized(h, r.selected) {
		return link.Output{}
	}
	g := h.studio.activeCanvas().editor.graph
	if workflow.IsCloud(g.Image) || g.Image == "" {
		return link.Output{}
	}
	items := h.view.Work.Studio.Items
	if l := h.studio.activeLive(); l != nil {
		items = l.current.Items
	}
	for _, item := range items {
		if item.Valid() && item.Format == "png" && item.Digest == r.selected.Digest && item.Size == r.selected.Size {
			return item
		}
	}
	return link.Output{}
}

func (r *nodeInspector) paintCopy(h *host, ref link.Output) bool {
	if ref.ID == "" || r.reusableFrame(h) != ref {
		return false
	}
	s := h.studio.activeCanvas()
	e := &s.editor
	id := e.graph.Duplicate(r.scope.node)
	if id == 0 {
		return false
	}
	n := e.graph.Node(id)
	n.Frame, n.Sampling.Mask, n.Sampling.Denoise = ref.ID, "", 0
	e.inspect(id)
	e.page = "guide"
	e.guide = canvasBrush{item: ref, node: id, size: 5, picture: r.picture}
	h.studio.closeResults()
	return true
}
