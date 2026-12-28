package companion

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"woody/internal/link"
	"woody/internal/workflow"
)

// A long poll may omit the thread when the client already has that exact
// metadata revision. Never pair a new token with comments from another one.
func mergeBoardMeta(dst *link.LiveCanvas, src link.LiveCanvas) {
	if src.CommentsUnchanged && dst.Meta != src.Meta {
		return
	}
	dst.Meta, dst.Origin, dst.Label = src.Meta, src.Origin, src.Label
	dst.NodeCache = src.NodeCache
	dst.OriginID, dst.Cached, dst.AutoSeeds = src.OriginID, src.Cached, src.AutoSeeds
	dst.Pinned, dst.Enhanced, dst.Runs = src.Pinned, src.Enhanced, src.Runs
	if !src.CommentsUnchanged {
		dst.Comments = src.Comments
	}
}

func (l *canvasLive) readyForBoard() bool {
	return l != nil && l.open && l.initialized && l.current.Slot != nil && l.current.Enhanced &&
		l.base == l.current.Version && !l.readFirst && !l.offline && !l.dirty && !l.rejected && len(l.conflicts) == 0 &&
		(l.pending == nil || l.pending.data.Version == l.current.Version && l.pending.data.Meta == l.current.Meta) &&
		(l.request == nil || l.request.sent == nil)
}

func (b *boardBrowser) editRevision(l *canvasLive, page string, current bool) {
	b.page, b.armed = page, false
	b.source, b.name, b.pin = b.version, l.current.Label, l.current.Pinned
	if !current && b.preview != nil {
		b.source = b.preview.Version
		for _, r := range b.history {
			if r.Version == b.source {
				b.name, b.pin = r.Label, r.Pinned
				break
			}
		}
	}
	b.originalName, b.originalPin = b.name, b.pin
	if page == "fork" {
		b.name = ""
	}
}

func (b *boardBrowser) pinLimit(l *canvasLive) bool {
	if b.originalPin {
		return false
	}
	count := 0
	if l.current.Pinned {
		count++
	}
	for _, r := range b.history {
		if r.Pinned {
			count++
		}
	}
	return count >= 8
}

func validBoardText(s string, max int, multiline bool) bool {
	return utf8.RuneCountInString(s) <= max && checkpointText(s) &&
		strings.IndexFunc(s, func(r rune) bool {
			return unicode.IsControl(r) && !(multiline && r == '\n') || unicode.Is(unicode.Bidi_Control, r)
		}) < 0
}

// Always bind branch/label to the displayed source and the observed head.
// Neither an ID typed into a field nor the user's current selection can pick
// an unseen revision.
func (b *boardBrowser) revisionOp(v *link.StudioView, l *canvasLive) (link.Operation, bool) {
	meta := boardFor(v, b.room)
	if !l.readyForBoard() || b.failed || b.request != nil || meta == nil || meta.Version != b.version ||
		l.current.ID != b.room || b.version != l.current.Version || b.meta != l.current.Meta ||
		b.source == "" || b.source != b.version && (b.preview == nil || b.preview.Version != b.source ||
		!slices.ContainsFunc(b.history, func(r link.CanvasRevision) bool { return r.Version == b.source })) {
		return link.Operation{}, false
	}
	name := strings.TrimSpace(b.name)
	op := link.Operation{Peer: b.room, Target: b.version, Meta: b.meta, CanvasVersion: b.source, Text: name}
	switch b.page {
	case "fork":
		if len(v.Boards) >= 12 || !b.validName(v, name) {
			return link.Operation{}, false
		}
		b.rememberBoards(v)
		op.Mode = "canvas-live-branch"
	case "mark":
		if !validBoardText(name, 40, false) || name == b.originalName && b.pin == b.originalPin || b.pin && b.pinLimit(l) {
			return link.Operation{}, false
		}
		op.Mode, op.Pinned = "canvas-live-label", b.pin
	default:
		return link.Operation{}, false
	}
	return op, true
}

func (b *boardBrowser) rememberBoards(v *link.StudioView) {
	b.previous = b.previous[:0]
	for _, x := range v.Boards {
		b.previous = append(b.previous, x.ID)
	}
}

func (l *canvasLive) draftComment(id int) *string {
	if l.drafts == nil {
		l.drafts = make(map[int]*string)
	}
	if l.drafts[id] == nil {
		l.drafts[id] = new(string)
	}
	return l.drafts[id]
}

func (ms *mobileStudio) discuss(l *canvasLive) {
	ms.browser.close()
	l.disarm()
	l.cancelRead()
	ms.browser = boardBrowser{page: "comments", room: l.current.ID, version: l.current.Version, node: l.editor.graph.Selected}
}

func commentsFull(list []link.CanvasComment) bool {
	return len(list) >= 64 && !slices.ContainsFunc(list, func(x link.CanvasComment) bool { return x.Resolved })
}

func (b *boardBrowser) commentOp(l *canvasLive, item *link.CanvasComment) (link.Operation, bool) {
	if !l.readyForBoard() || b.page != "comments" || l.current.ID != b.room || b.version != l.current.Version {
		return link.Operation{}, false
	}
	op := link.Operation{Peer: b.room, Target: b.version, Meta: l.current.Meta, CanvasNode: b.node}
	if item != nil {
		if item.ID == "" || !slices.Contains(l.current.Comments, *item) {
			return link.Operation{}, false
		}
		op.CanvasNode, op.Text, op.Mode = item.Node, item.ID, "canvas-live-resolve"
		if item.Resolved {
			op.Mode = "canvas-live-reopen"
		}
	} else {
		text := strings.TrimSpace(*l.draftComment(b.node))
		if commentsFull(l.current.Comments) || text == "" || !validBoardText(text, 500, true) || l.current.Slot.Graph.Node(b.node) == nil {
			return link.Operation{}, false
		}
		op.Mode, op.Text = "canvas-live-comment", text
	}
	return op, true
}

// Keep drafts local to a room and stable node. A delayed receipt may clear
// only the exact message sent; input typed after tapping Send survives.
func (ms *mobileStudio) didUpdateMeta(o link.Operation) {
	l := ms.live
	if l == nil || l.current.ID != o.Peer {
		l = ms.parked[o.Peer]
	}
	if l == nil {
		return
	}
	if o.Mode == "canvas-live-comment" {
		if value := l.drafts[o.CanvasNode]; value != nil && strings.TrimSpace(*value) == o.Text {
			delete(l.drafts, o.CanvasNode)
		}
	}
	if ms.activeLive() != l {
		return
	}
	l.cancelRead()
	l.next = time.Time{}
	if b := &ms.browser; b.room == o.Peer && b.page == "mark" && b.source == o.CanvasVersion && o.Mode == "canvas-live-label" {
		b.back()
		b.reload = true
	}
}

func ranBoardNode(v link.LiveCanvas, id int) bool {
	if id == 0 {
		return v.Submitted
	}
	return slices.Contains(v.Runs, id)
}

func (l *canvasLive) partial(id int, v *link.StudioView) (workflow.Canvas, bool) {
	if id <= 0 || !l.readyForBoard() || ranBoardNode(l.current, id) {
		return workflow.Canvas{}, false
	}
	g, err := l.current.Slot.Graph.Subgraph(id)
	if err != nil {
		return workflow.Canvas{}, false
	}
	_, issue := canvasAssetsIssue(g, v)
	return g, issue == ""
}

func (l *canvasLive) reviewPart(id int, v *link.StudioView, revision string) {
	if g, ok := l.partial(id, v); ok {
		l.cloudLimit = nil
		l.trial = workflow.TrialChoice{}
		l.review = &link.CanvasSlot{Version: l.current.Version, Graph: g}
		l.reviewNode, l.workVersion = id, revision
	}
}

func (l *canvasLive) reviewedPart(v *link.StudioView) (link.Operation, bool) {
	if l.review == nil || l.reviewNode <= 0 || l.review.Version != l.current.Version {
		return link.Operation{}, false
	}
	g, ok := l.partial(l.reviewNode, v)
	if !ok || !workflow.EqualContent(g, l.review.Graph) {
		return link.Operation{}, false
	}
	return link.Operation{Mode: "canvas-live-partial", Target: l.current.Version, Peer: l.current.ID, Revision: l.workVersion, CanvasNode: l.reviewNode}, true
}
