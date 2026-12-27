package companion

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"woody/internal/link"
	"woody/internal/workflow"
)

// Only one live editor runs on screen. Parked sessions retain their camera,
// undo stack, unsent changes and merge ancestor but never poll in background.
type boardBrowser struct {
	merge                         *branchReview
	page, room, version           string
	meta, source, requestedMeta   string
	node                          int
	pin, originalPin, all, reload bool
	name, originalName            string
	request                       *revisionQuery
	history                       []link.CanvasRevision
	preview                       *link.CanvasSlot
	armed, failed                 bool
	previous                      []string
}

type revisionQuery struct{ cancel context.CancelFunc }

func boardFor(v *link.StudioView, id string) *link.LiveCanvas {
	if v == nil || id == "" {
		return nil
	}
	if !v.MultiCanvas {
		if v.Live != nil && v.Live.ID == id {
			return v.Live
		}
		return nil
	}
	for i := range v.Boards {
		if v.Boards[i].ID == id {
			return &v.Boards[i]
		}
	}
	return nil
}

func (ms *mobileStudio) authorizeBoards(v *link.StudioView) {
	for id, l := range ms.parked {
		if boardFor(v, id) == nil {
			l.pause()
			delete(ms.parked, id)
			ms.boardStamp++
		}
	}
	if l := ms.live; l != nil {
		ms.authorizeLive(boardFor(v, l.current.ID))
	}
	b := &ms.browser
	if b.page == "" {
		return
	}
	if v == nil || !v.MultiCanvas || b.room != "" && boardFor(v, b.room) == nil {
		b.close()
		return
	}
	if s := b.merge; s != nil {
		if child := boardFor(v, b.room); child == nil || child.OriginID != s.origin || boardFor(v, s.origin) == nil || ms.activeLive() == nil || ms.live.current.OriginID != s.origin {
			b.close()
			return
		}
		if !s.current(v, ms.live) {
			b.armed = false
		}
		return
	}
	if meta := boardFor(v, b.room); meta != nil && b.armed && meta.Version != b.version {
		b.armed = false
	}
}

func (h *host) dismissBoard(id string) {
	if h.view.Work == nil || h.view.Work.Studio == nil {
		return
	}
	v := h.view.Work.Studio
	v.Boards = slices.DeleteFunc(slices.Clone(v.Boards), func(x link.LiveCanvas) bool { return x.ID == id })
	if v.Live != nil && v.Live.ID == id {
		v.Live = nil
	}
	h.studio.authorizeBoards(v)
	h.next = time.Time{}
	h.notice = "任务或权限已变化，请刷新后重新核对"
}

func (b *boardBrowser) stopRead() {
	if b.request != nil {
		b.request.cancel()
		b.request = nil
	}
}

func (b *boardBrowser) close() {
	b.stopRead()
	*b = boardBrowser{}
}

func (b *boardBrowser) back() {
	b.stopRead()
	switch {
	case b.armed:
		b.armed = false
	case b.merge != nil:
		if b.merge.preview {
			b.merge.preview = false
			return
		}
		if b.merge.from == "history" {
			b.page, b.failed, b.merge = "history", false, nil
		} else {
			*b = boardBrowser{page: "boards"}
		}
	case b.page == "mark" || b.page == "fork":
		b.page, b.source, b.name = "history", "", ""
	case b.preview != nil:
		b.preview = nil
		b.failed = false
	case b.page == "rename" || b.page == "new":
		*b = boardBrowser{page: "boards"}
	default:
		b.close()
	}
}

func (ms *mobileStudio) browseBoards() {
	ms.browser.close()
	ms.browser.page = "boards"
	if l := ms.activeLive(); l != nil {
		l.disarm()
		l.cancelRead()
	}
	ms.stopDownload()
}

func (ms *mobileStudio) didEditBoard(v *link.StudioView, o link.Operation) {
	b := &ms.browser
	switch o.Mode {
	case "canvas-live-merge":
		if b.page == "merge" && b.merge != nil && b.room == o.Peer && b.merge.origin == o.OriginID {
			if parent := boardFor(v, o.OriginID); parent != nil {
				ms.joinLive(parent)
				ms.live.mergedUntil = time.Now().Add(3 * time.Second)
			} else {
				b.close()
			}
		}
	case "canvas-live-create", "canvas-live-branch":
		if v == nil || o.Mode == "canvas-live-create" && b.page != "new" || o.Mode == "canvas-live-branch" && (b.page != "fork" || b.room != o.Peer || b.source != o.CanvasVersion) {
			return
		}
		var created *link.LiveCanvas
		for i := range v.Boards {
			x := &v.Boards[i]
			if slices.Contains(b.previous, x.ID) || o.Text != "" && x.Name != o.Text {
				continue
			}
			if created != nil {
				created = nil
				break
			}
			created = x
		}
		b.close()
		if created != nil {
			ms.joinLive(created)
		} else {
			ms.browseBoards()
		}
	case "canvas-live-label", "canvas-live-comment", "canvas-live-resolve", "canvas-live-reopen":
		ms.didUpdateMeta(o)
	case "canvas-live-rename":
		if b.page == "rename" && o.Peer == b.room {
			b.back()
		}
	case "canvas-live-restore":
		if l := ms.activeLive(); l != nil && l.current.ID == o.Peer {
			l.pause()
			l.undo, l.redo = nil, nil
			if b.room == o.Peer {
				b.close()
			}
		}
	}
}

// History is opt-in, requested separately from presence and graph refreshes.
// Bind each preview to the exact editor and visible revision. A delayed read
// must not open another room, or resurrect a dismissed confirmation.
func (m *Model) queryHistory(h *host, l *canvasLive, preview string) {
	if l == nil || !fullAccess(h) || m.selected != h || m.suspended || h.studio.activeLive() != l || !l.initialized {
		return
	}
	b := &h.studio.browser
	if preview == "" {
		b.close()
		if meta := boardFor(h.view.Work.Studio, l.current.ID); meta != nil && meta.Version != l.current.Version {
			h.next = time.Time{}
		}
		l.disarm()
		l.cancelRead()
		*b = boardBrowser{page: "history", room: l.current.ID, version: l.current.Version}
	} else if b.page != "history" || b.room != l.current.ID || b.version != l.current.Version {
		return
	}
	b.stopRead()
	b.armed, b.failed, b.requestedMeta = false, false, l.current.Meta
	req := link.CanvasSync{ID: b.room, Version: b.version, Meta: l.current.Meta, History: true, Preview: preview}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	flight := &revisionQuery{cancel: cancel}
	b.request = flight
	client := h.client
	go func() {
		defer cancel()
		data, err := client.SyncCanvas(ctx, req)
		m.mu.Lock()
		defer m.refresh()
		defer m.mu.Unlock()
		if b.request != flight {
			return
		}
		b.request = nil
		if !fullAccess(h) || m.suspended || m.selected != h || h.studio.activeLive() != l || boardFor(h.view.Work.Studio, req.ID) == nil {
			b.close()
			return
		}
		if errors.Is(err, link.ErrAccess) {
			h.dismissBoard(req.ID)
			return
		}
		if err != nil || data.ID != req.ID || data.Version != req.Version || data.Version != l.current.Version ||
			preview != "" && (data.Preview == nil || data.Preview.Version != preview || !data.Preview.Graph.ValidDraft()) {
			b.failed = true
			l.cancelRead()
			l.next = time.Time{}
			return
		}
		b.history, b.meta = data.History, data.Meta
		if data.Meta != l.current.Meta {
			l.cancelRead()
			l.next = time.Time{}
		}
		if preview != "" {
			b.preview = data.Preview
		}
	}()
}

func (b *boardBrowser) restore(v *link.StudioView, l *canvasLive) (link.Operation, bool) {
	meta := boardFor(v, b.room)
	if b.page != "history" || b.failed || b.request != nil || meta == nil || meta.Version != b.version ||
		b.preview == nil || b.preview.Version == "" || b.preview.Version == b.version ||
		!slices.ContainsFunc(b.history, func(r link.CanvasRevision) bool { return r.Version == b.preview.Version }) {
		return link.Operation{}, false
	}
	if l == nil || !l.open || !l.initialized || l.current.ID != b.room || l.base != b.version || l.current.Version != b.version ||
		l.readFirst || l.offline || l.dirty || l.rejected || len(l.conflicts) > 0 ||
		l.pending != nil && l.pending.data.Version != b.version || l.request != nil && l.request.sent != nil {
		return link.Operation{}, false
	}
	return link.Operation{Mode: "canvas-live-restore", Peer: b.room, Target: b.version, Text: b.preview.Version}, true
}

func (b *boardBrowser) validName(v *link.StudioView, name string) bool {
	if v == nil || !v.MultiCanvas || !validBoardText(name, 40, false) {
		return false
	}
	return !slices.ContainsFunc(v.Boards, func(x link.LiveCanvas) bool {
		return (b.page != "rename" || x.ID != b.room) && strings.EqualFold(x.Name, name)
	})
}
func (b *boardBrowser) rename(v *link.StudioView) (link.Operation, bool) {
	name := strings.TrimSpace(b.name)
	if !b.validName(v, name) || b.page == "new" && len(v.Boards) >= 12 {
		return link.Operation{}, false
	}
	if b.page == "new" {
		b.rememberBoards(v)
		return link.Operation{Mode: "canvas-live-create", Text: name}, true
	}
	meta := boardFor(v, b.room)
	if meta == nil || b.page != "rename" || meta.Version != b.version || b.originalName != meta.Name || name == "" || name == meta.Name {
		return link.Operation{}, false
	}
	return link.Operation{Mode: "canvas-live-rename", Peer: b.room, Target: b.version, Text: name}, true
}

// A selected card is not proof of editing. Never publish the initial selection,
// restored camera, collaborator locator or passive tablet inspector.
func (l *canvasLive) markInteraction(now time.Time, editing bool, page string, source int) {
	e := &l.editor
	if e.composing || e.guide.painting || e.plane.moving || e.plane.dragging ||
		e.plane.source != source && e.plane.source != 0 ||
		e.editing && (!editing || e.graph.Selected != l.last.Selected) ||
		e.page != "" && e.page != page || !workflow.EqualContent(l.last, e.graph) {
		l.focused = e.graph.Selected
		l.until = now.Add(6 * time.Second)
	}
}
func (l *canvasLive) trackNode(now time.Time) int {
	if n := l.focused; l.initialized && l.open && n != 0 && l.editor.graph.Selected == n && l.editor.graph.Node(n) != nil && now.Before(l.until) {
		return n
	}
	return 0
}

func (l *canvasLive) locate(id int) {
	if l.editor.graph.Node(id) == nil {
		return
	}
	l.focused = 0
	l.editor.graph.Selected = id
	l.editor.page, l.editor.editing, l.editor.removing = "", false, false
	l.editor.guide = canvasBrush{}
	l.editor.plane.follow(id)
	l.cancelRead()
	l.next = time.Time{}
	l.last.Selected = id
	l.stamp++
}

func (l *canvasLive) checkpoint() (*liveCheckpoint, bool) {
	d := &liveCheckpoint{ID: l.current.ID}
	if !l.initialized || !validCheckpointGraph(l.editor.graph) || !validCheckpointGraph(l.original) {
		return d, !l.dirty
	}
	d.Base, d.Graph, d.Original = l.base, l.editor.graph, l.original
	if p := &l.editor.plane; p.manual {
		d.Center, d.Zoom = p.center, p.zoom
	}
	return d, true
}

func (ms *mobileStudio) recoverBoards(v *link.StudioView, s *phoneCheckpoint) {
	if s.Live != nil {
		ms.recoverLive(boardFor(v, s.Live.ID), s.Live, s.LiveActive)
	}
	for _, d := range s.Parked {
		if d == nil || ms.live != nil && ms.live.current.ID == d.ID || ms.parked[d.ID] != nil {
			continue
		}
		var parked mobileStudio
		parked.recoverLive(boardFor(v, d.ID), d, false)
		if parked.live != nil && parked.live.initialized {
			if ms.parked == nil {
				ms.parked = map[string]*canvasLive{}
			}
			ms.parked[d.ID] = parked.live
		}
	}
}

// A dismissed editor no longer has a foreground poll to clear the marker.
// Best effort only. The host expires focus even if this request is lost.
func (m *Model) blurBoard(h *host, l *canvasLive) {
	if l.tracked == 0 || m.suspended || m.selected != h || !fullAccess(h) || h.client.ActiveEndpoint() == "" || h.view.Work.Studio == nil || !h.view.Work.Studio.MultiCanvas {
		return
	}
	client := h.client
	q := link.CanvasSync{ID: l.current.ID, Version: l.current.Version, Track: true}
	l.tracked = 0
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = client.SyncCanvas(ctx, q)
	}()
}
