package app

import (
	"crypto/rand"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"woody/internal/link"
	"woody/internal/workflow"
)

const (
	maxLivePins     = 8
	maxLiveComments = 64
)

func (r *liveRoom) pinCount() int {
	count := 0
	if r.Pinned {
		count++
	}
	for _, entry := range r.Older {
		if entry.Pinned {
			count++
		}
	}
	return count
}

func validBoardText(s string, limit int, multiline bool) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit && strings.IndexFunc(s, func(c rune) bool {
		return unicode.Is(unicode.Bidi_Control, c) || unicode.IsControl(c) && !(multiline && c == '\n')
	}) < 0 && scrub(s) == s
}

// Comments belong to stable nodes, never to their visual positions.
// A deleted node's discussion must not return on rollback or ID reuse.
func (r *liveRoom) keepNodeComments(old *liveRoom) {
	r.CommentAt = make(map[string]uint64)
	r.Comments = nil
	for _, c := range old.Comments {
		n, prev := r.Graph.Node(c.Node), old.Graph.Node(c.Node)
		if n != nil && prev != nil && n.Tool == prev.Tool {
			r.Comments = append(r.Comments, c)
			r.CommentAt[c.ID] = old.CommentAt[c.ID]
		}
	}
}

func (m *Model) editLiveBoard(o link.Operation) (string, error) {
	return m.applyBoardEdit(o, "", "Woody")
}

func (m *Model) applyBoardEdit(o link.Operation, grant, author string) (string, error) {
	r := m.liveByID(o.Peer)
	if r == nil || (grant != "" && !r.allows(grant)) || r.Version != o.Target || r.Meta != o.Meta || o.Canvas != nil {
		return "", changed
	}
	next := *r
	text := strings.TrimSpace(o.Text)
	switch o.Mode {
	case "canvas-live-merge":
		return m.mergeBranch(r, o, grant, author)
	case "canvas-live-branch":
		return m.branchLive(r, o.CanvasVersion, text, grant, author)
	case "canvas-live-label":
		if !validBoardText(text, 40, false) {
			return "", changed
		}
		label, pinned := &next.Label, &next.Pinned
		if o.CanvasVersion != r.Version {
			i := slices.IndexFunc(r.history(grant), func(rev link.CanvasRevision) bool { return rev.Version == o.CanvasVersion })
			if i < 0 {
				return "", changed
			}
			next.Older = slices.Clone(r.Older)
			label, pinned = &next.Older[i].Label, &next.Older[i].Pinned
		}
		if o.Pinned && !*pinned && r.pinCount() >= maxLivePins {
			return "", changed
		}
		*label, *pinned = text, o.Pinned
	case "canvas-live-comment":
		if r.Graph.Node(o.CanvasNode) == nil || text == "" || !validBoardText(text, 500, true) {
			return "", changed
		}
		next.Comments = slices.Clone(r.Comments)
		next.CommentAt = maps.Clone(r.CommentAt)
		if next.CommentAt == nil {
			next.CommentAt = map[string]uint64{}
		}
		if len(next.Comments) >= maxLiveComments {
			i := slices.IndexFunc(next.Comments, func(c link.CanvasComment) bool { return c.Resolved })
			if i < 0 {
				return "", changed
			}
			delete(next.CommentAt, next.Comments[i].ID)
			next.Comments = slices.Delete(next.Comments, i, i+1)
		}
		next.CommentEpoch++
		c := link.CanvasComment{ID: rand.Text(), Node: o.CanvasNode, Created: time.Now().UTC(), Author: author, Text: text}
		next.CommentAt[c.ID] = next.CommentEpoch
		next.Comments = append(next.Comments, c)
	case "canvas-live-resolve", "canvas-live-reopen":
		i := slices.IndexFunc(r.Comments, func(c link.CanvasComment) bool { return c.ID == o.Text && c.Node == o.CanvasNode })
		resolved := o.Mode == "canvas-live-resolve"
		if i < 0 || r.Comments[i].Resolved == resolved || grant != "" && r.CommentAt[o.Text] <= r.CommentSince[grant] {
			return "", changed
		}
		next.Comments = slices.Clone(r.Comments)
		next.Comments[i].Resolved = resolved
	default:
		return "", changed
	}
	return r.ID, m.saveLive(next)
}

// A branch retains an immutable merge base but never inherits its parent's permissions,
// image handles, threads, run receipts or private revision history.
func (m *Model) branchLive(r *liveRoom, version, name, grant, author string) (string, error) {
	name, err := m.liveName(name, "")
	if err != nil || len(m.sharing.live.order) >= maxLiveBoards {
		return "", changed
	}
	source := liveSnapshot{Graph: r.Graph, Images: r.Images}
	if version != r.Version {
		source, err = m.revision(r, grant, version)
		if err != nil {
			return "", changed
		}
	}
	board := liveRoom{ID: rand.Text(), Name: name, OriginID: r.ID, CacheFamily: r.CacheFamily}
	if grant != "" {
		board.Grants = []string{grant}
	}
	// publishLive verifies each file against its digest and assigns fresh
	// per-board frame IDs. Never accept graph data from a branch request.
	old := deviceStudio{items: source.Images}
	refs := map[int]workflow.Reference{}
	for i, n := range source.Graph.Nodes {
		if n.Frame == "" {
			continue
		}
		ref, ok := old.canvasReference(n.Frame)
		if !ok || n.Frame != liveFrameID(r.ID, ref) {
			return "", changed
		}
		refs[i] = ref
	}
	board.ForkBase, err = m.sharing.live.saveBase(source.Graph)
	if err != nil {
		return "", err
	}
	if err = m.publishLive(board, source.Graph, refs, nil, author); err != nil {
		m.sharing.live.dropBase(board.ForkBase)
		return "", err
	}
	return board.ID, nil
}
