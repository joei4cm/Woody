package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"woody/internal/link"
	"woody/internal/workflow"
)

// A board owns its content, grants, and bounded revision history.
// No operation uses the desktop selection as a remote target.
type liveRoom struct {
	CacheFamily, CacheGrant string            `json:",omitempty"`
	ForkBase                string            `json:",omitempty"`
	Integrated              map[string]string `json:",omitempty"`
	Meta, Label, OriginID   string
	Pinned                  bool
	Runs                    []int
	Comments                []link.CanvasComment
	// Keep visibility boundaries across re-invitations and pinned history gaps.
	CommentEpoch                            uint64
	CommentSince                            map[string]uint64
	CommentAt                               map[string]uint64
	ArchivedAt                              map[string]uint64
	ID, Name, Version, Author, RestoredFrom string
	Created                                 time.Time
	Graph                                   workflow.Canvas
	Submitted                               bool
	Grants                                  []string
	Since                                   map[string]uint64
	Sequence                                uint64
	Older                                   []link.CanvasRevision
	temporary                               map[string]liveSnapshot
	Frames                                  map[string]workflow.Reference
	Images                                  []studioEntry
}

func (m *Model) liveGrant(dev *link.Device) string {
	if !dev.CanReceiveDraft() {
		return ""
	}
	if id := planRecipient(dev); id != "" {
		return id
	}
	if s := m.studioFor(dev); s != nil {
		return s.peerID
	}
	return ""
}

func (m *Model) liveMember(dev *link.Device) bool {
	return m.liveRoom().allows(m.liveGrant(dev))
}
func (r *liveRoom) allows(key string) bool {
	return r != nil && key != "" && slices.Contains(r.Grants, key)
}

func (m *Model) setLiveMember(dev *link.Device, on bool) error {
	r := m.liveRoom()
	id := m.liveGrant(dev)
	if r == nil || id == "" || !slices.Contains(m.sharing.host.Devices(), dev) {
		return changed
	}
	// Discard expired temporary identities on each membership change.
	next := *r
	next.Grants = nil
	next.Since = map[string]uint64{}
	next.CommentSince = map[string]uint64{}
	for _, d := range m.sharing.host.Devices() {
		key := m.liveGrant(d)
		if key != "" && (dev == d && on || dev != d && slices.Contains(r.Grants, key)) {
			next.Grants = append(next.Grants, key)
			next.Since[key] = r.Since[key]
			next.CommentSince[key] = r.CommentSince[key]
			if !r.allows(key) {
				next.Since[key] = r.Sequence
				next.CommentSince[key] = r.CommentEpoch
			}
		}
	}
	if !slices.Equal(next.Grants, r.Grants) {
		next.CacheGrant = rand.Text()
	}
	if err := m.saveLive(next); err != nil {
		return err
	}
	if !on {
		m.clearLiveFocus(id, r.ID)
	}
	return nil
}

func (m *Model) boardInfo(r *liveRoom, grant string) link.LiveCanvas {
	v := link.LiveCanvas{ID: r.ID, Name: r.Name, Version: r.Version, Author: r.Author, Submitted: r.Submitted,
		Enhanced: true, Label: r.Label, Pinned: r.Pinned, Meta: r.Meta, Runs: slices.Clone(r.Runs)}
	if origin := m.sharing.live.rooms[r.OriginID]; origin != nil && (grant == "" || origin.allows(grant)) {
		v.Origin, v.OriginID = origin.Name, origin.ID
	}
	for _, d := range m.sharing.host.Devices() {
		if r.allows(m.liveGrant(d)) {
			v.Members = append(v.Members, scrub(deviceLabel(d)))
		}
	}
	return v
}

func (m *Model) liveBoards() []link.LiveCanvas { return m.boardsFor("") }
func (m *Model) boardsFor(grant string) []link.LiveCanvas {
	l := m.liveSpace()
	if l == nil {
		return nil
	}
	var boards []link.LiveCanvas
	for _, id := range l.order {
		r := l.rooms[id]
		if grant == "" || r.allows(grant) {
			boards = append(boards, m.boardInfo(r, grant))
		}
	}
	return boards
}

func (m *Model) markLiveSubmitted(id, version string, submitted bool) error {
	r := m.liveByID(id)
	if r == nil || r.Version != version || r.Submitted == submitted {
		return changed
	}
	next := *r
	next.Submitted = submitted
	return m.saveLive(next)
}

func (m *Model) syncLive(dev *link.Device, q link.CanvasSync) (link.LiveCanvas, error) {
	r := m.liveByID(q.ID)
	grant := m.liveGrant(dev)
	if !r.allows(grant) {
		return link.LiveCanvas{}, link.ErrAccess
	}
	if q.Compare {
		if q.Wait || q.Graph != nil || q.History || q.Preview != "" || q.Track || q.Version != r.Version {
			return link.LiveCanvas{}, changed
		}
		v := m.boardInfo(r, grant)
		if v.OriginID == "" {
			return link.LiveCanvas{}, changed
		}
		var err error
		v.Comparison, err = m.compareLive(r.ID)
		return v, err
	}
	if q.Graph != nil && (q.History || q.Preview != "") {
		return link.LiveCanvas{}, changed
	}
	applied := false
	if q.Graph != nil && q.Version == r.Version {
		s := m.studioFor(dev)
		if s == nil {
			return link.LiveCanvas{}, changed
		}
		if err := m.publishLive(*r, *q.Graph, nil, s, scrub(deviceLabel(dev))); err != nil {
			return link.LiveCanvas{}, err
		}
		applied = true
	}
	r = m.liveByID(q.ID)
	if q.Track {
		m.trackLive(r, grant, q.Node, scrub(deviceLabel(dev)))
	}
	v := m.boardInfo(r, grant)
	nodes := m.deviceNodeCache(dev, r.ID)
	v.Cached, v.NodeCache = nodes.hits, nodes.nodes
	v.AutoSeeds = canvasAutoSeeds(r.Graph, m.canvasScope(r.ID, ""))
	v.CommentsUnchanged = q.Meta != "" && q.Meta == r.Meta
	if !v.CommentsUnchanged {
		for _, c := range r.Comments {
			if r.CommentAt[c.ID] > r.CommentSince[grant] {
				v.Comments = append(v.Comments, c)
			}
		}
	}
	v.Editors, v.Presence = m.focusView(r, grant)
	if q.Graph != nil || q.Version != r.Version {
		v.Slot = &link.CanvasSlot{Version: r.Version, Graph: r.Graph.Clone(), Submitted: r.Submitted}
		for _, img := range r.Images {
			v.Items = append(v.Items, img.Output)
		}
	}
	if q.History {
		v.History = slices.Clone(r.history(grant))
		for i, entry := range v.History {
			if entry.RestoredFrom != "" && !slices.ContainsFunc(v.History, func(x link.CanvasRevision) bool { return x.Version == entry.RestoredFrom }) {
				v.History[i].RestoredFrom = ""
			}
		}
	}
	if q.Preview != "" {
		snap, err := m.revision(r, grant, q.Preview)
		if err != nil {
			return link.LiveCanvas{}, changed
		}
		v.Preview = &link.CanvasSlot{Version: q.Preview, Graph: snap.Graph.Clone()}
	}
	v.Applied = applied
	return v, nil
}

func (m *Model) liveName(name, id string) (string, error) {
	l := m.liveSpace()
	if l == nil {
		return "", changed
	}
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > 40 || strings.IndexFunc(name, func(c rune) bool { return unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c) }) >= 0 || scrub(name) != name {
		return "", changed
	}
	// Names are unique within a project. Numbers avoid embedding a UI locale.
	for i := 1; i <= maxLiveBoards+1; i++ {
		candidate := name
		if candidate == "" {
			candidate = fmt.Sprintf("%02d", i)
		}
		if !slices.ContainsFunc(l.order, func(key string) bool { return key != id && strings.EqualFold(l.rooms[key].Name, candidate) }) {
			return candidate, nil
		}
		if name != "" {
			break
		}
	}
	return "", changed
}

func (m *Model) createBlankLive(name string) error {
	return m.startLive(name, workflow.Canvas{}, nil, nil)
}
func (m *Model) createLive(g workflow.Canvas, refs map[int]workflow.Reference) error {
	return m.startLive("", g, refs, nil)
}

func (m *Model) startLive(name string, g workflow.Canvas, refs map[int]workflow.Reference, creator *link.Device) error {
	name, err := m.liveName(name, "")
	if err != nil {
		return err
	}
	r := liveRoom{ID: rand.Text(), Name: name}
	author := "Woody"
	if creator != nil {
		grant := m.liveGrant(creator)
		if grant == "" {
			return changed
		}
		r.Grants = []string{grant}
		author = scrub(deviceLabel(creator))
	}
	if err = m.publishLive(r, g, refs, nil, author); err != nil {
		return err
	}
	if creator == nil {
		return m.selectLive(r.ID)
	}
	return nil
}

func (m *Model) renameLive(id, version, name string) error {
	r := m.liveByID(id)
	if r == nil || r.Version != version || strings.TrimSpace(name) == "" {
		return changed
	}
	name, err := m.liveName(name, id)
	if err != nil || r.Name == name {
		return err
	}
	next := *r
	next.Name, next.Version = name, rand.Text()
	// A metadata rename invalidates stale dialogs but cannot rearm execution.
	return m.saveLive(next)
}

func (m *Model) restoreLive(id, current, target, author string) error {
	return m.restoreBoardVersion(id, current, target, author, "")
}

func (m *Model) restoreBoardVersion(id, current, target, author, grant string) error {
	r := m.liveByID(id)
	if r == nil || r.Version != current || target == current {
		return changed
	}
	snap, err := m.revision(r, grant, target)
	if err != nil {
		return changed
	}
	source := deviceStudio{items: snap.Images}
	if !source.acceptsCanvas(snap.Graph) {
		return changed
	}
	next := *r
	next.Frames = map[string]workflow.Reference{}
	if len(snap.Images) > 0 {
		dir, err := m.outputRoot(false)
		if err != nil {
			return changed
		}
		defer dir.Close()
		for _, row := range snap.Images {
			ref, valid := source.canvasReference(row.Output.ID)
			if !valid || row.Output.ID != liveFrameID(id, ref) {
				return changed
			}
			if _, err := ref.Read(dir); err != nil {
				return changed
			}
			next.Frames[row.Output.ID] = ref
		}
	}
	next.Version, next.Author, next.Submitted = rand.Text(), author, false
	next.Graph, next.Images = snap.Graph, snap.Images
	return m.commitLiveRevision(next, target)
}

func (m *Model) manageBoard(dev *link.Device, o link.Operation) error {
	if o.Canvas != nil || o.CanvasNode != 0 && o.Mode != "canvas-live-comment" && o.Mode != "canvas-live-resolve" && o.Mode != "canvas-live-reopen" {
		return changed
	}
	if o.Mode == "canvas-live-create" {
		if o.Peer != "" || o.Target != "" {
			return changed
		}
		return m.startLive(o.Text, workflow.Canvas{}, nil, dev)
	}
	r := m.liveByID(o.Peer)
	key := m.liveGrant(dev)
	if !r.allows(key) || r.Version != o.Target {
		return changed
	}
	switch o.Mode {
	case "canvas-live-rename":
		return m.renameLive(r.ID, r.Version, o.Text)
	case "canvas-live-restore":
		return m.restoreBoardVersion(r.ID, r.Version, o.Text, scrub(deviceLabel(dev)), key)
	}
	_, err := m.applyBoardEdit(o, key, scrub(deviceLabel(dev)))
	return err
}

func (m *Model) writeLive(id, version string, g workflow.Canvas, refs map[int]workflow.Reference) error {
	r := m.liveByID(id)
	if r == nil || r.Version != version {
		return changed
	}
	return m.publishLive(*r, g, refs, nil, "Woody")
}

func liveFrameID(id string, ref workflow.Reference) string {
	sum := sha256.Sum256([]byte(id + "/" + ref.Name + "/" + ref.Digest))
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:16])
}
func (m *Model) liveDesktopGraph(g workflow.Canvas, refs map[int]workflow.Reference) workflow.Canvas {
	g = g.Clone()
	if r := m.liveRoom(); r != nil {
		for i, ref := range refs {
			if i >= 0 && i < len(g.Nodes) {
				g.Nodes[i].Frame = liveFrameID(r.ID, ref)
			}
		}
	}
	return g
}

// Each room has its own opaque PNG namespace. Only explicitly referenced
// images enter it. No device gets the sender's inbox IDs, paths or grants.
func (m *Model) publishLive(next liveRoom, g workflow.Canvas, refs map[int]workflow.Reference, sender *deviceStudio, author string) error {
	if !g.ValidDraft() {
		return changed
	}
	g = g.Clone()
	g.Selected = 0 // camera, inspector and selection are local to each surface
	known := deviceStudio{items: next.Images}
	frames := map[string]workflow.Reference{}
	var images []studioEntry
	for i, n := range g.Nodes {
		ref, desktop := refs[i]
		if n.Frame == "" && !desktop {
			continue
		}
		if n.Tool != "shot" {
			return changed
		}
		var row studioEntry
		if desktop {
			if !ref.Valid() {
				return changed
			}
			id := liveFrameID(next.ID, ref)
			row = known.lookup(id)
			if _, seen := frames[id]; seen {
				g.Nodes[i].Frame = id
				continue
			}
			if row.Name == "" {
				dir, err := m.outputRoot(false)
				if err != nil {
					return err
				}
				data, err := ref.Read(dir)
				dir.Close()
				if err != nil {
					return err
				}
				content := describeStudio(data)
				row = studioEntry{Output: link.Output{Format: "png", Digest: ref.Digest, Created: time.Now().UTC(), Size: len(data)}, Name: ref.Name, Blocks: content.blocks}
			}
		} else {
			row = known.lookup(n.Frame)
			if row.Name == "" && sender != nil {
				row = sender.canvasItem(n.Frame)
			}
			ref = workflow.Reference{Name: row.Name, Digest: row.Output.Digest}
		}
		if row.Output.Format != "png" || !ref.Valid() {
			return changed
		}
		row.Output.ID = liveFrameID(next.ID, ref)
		g.Nodes[i].Frame = row.Output.ID
		if _, seen := frames[row.Output.ID]; !seen {
			frames[row.Output.ID] = ref
			images = append(images, row)
		}
	}
	view := deviceStudio{items: images}
	if !view.acceptsCanvas(g) {
		return changed
	}
	// Retries, selection-only changes and no-op updates must not reset the
	// one-shot execution guard or force another device to rebase.
	if next.Version != "" && workflow.EqualContent(next.Graph, g) {
		return nil
	}
	next.Version, next.Author, next.Submitted = rand.Text(), author, false
	next.Graph, next.Frames, next.Images = g, frames, images
	return m.commitLiveRevision(next, "")
}
