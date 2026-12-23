package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"os"
	"slices"
	"time"

	"woody/internal/link"
	"woody/internal/resume"
	"woody/internal/workflow"
)

// One shared working copy per shared project. It never aliases a personal
// device slot, a handoff invitation or an execution journal. All admission,
// publication and membership changes run under the existing host lock.
type liveRoom struct {
	ID, Version, Author string
	Graph               workflow.Canvas
	Submitted           bool
	Grants              []string
	Frames              map[string]workflow.Reference
	Images              []studioEntry
}
type liveSpace struct {
	project string
	room    *liveRoom
	store   *resume.Store
	failed  bool
}

func (m *Model) liveRoom() *liveRoom {
	p := &m.sharing
	if p.host == nil || m.repoPath == "" || m.opening {
		return nil
	}
	l := &p.live
	if l.project != m.repoPath {
		*l = liveSpace{project: m.repoPath}
	}
	if p.pool == nil || len(p.pool.config.ResumeKey) == 0 {
		return l.room
	}
	if l.store != nil || l.failed {
		return l.room
	}
	dir, err := m.outputRoot(true)
	if err != nil {
		l.failed = true
		return nil
	}
	defer dir.Close()
	l.store, err = resume.New(dir.Name(), "live-workflow/"+m.repoPath, p.pool.config.ResumeKey)
	if err != nil {
		l.failed = true
		return nil
	}
	if l.room != nil {
		return l.room
	}
	var saved liveRoom
	if err = l.store.Load(&saved); err == nil {
		if saved.ID == "" || saved.Version == "" || !saved.Graph.ValidDraft() {
			l.failed = true
			return nil
		}
		l.room = &saved
	} else if !errors.Is(err, os.ErrNotExist) {
		l.failed = true
	}
	return l.room
}

// Copy on write. A failed checkpoint must leave the acknowledged graph and
// version intact. Temporary-only hosts intentionally keep no restart key.
func (m *Model) saveLive(next liveRoom) error {
	l := &m.sharing.live
	if l.failed || l.project != m.repoPath || l.store != nil && l.store.Save(next) != nil {
		return workflow.ErrStore
	}
	l.room = &next
	m.sharing.host.CanvasChanged()
	return nil
}

func (m *Model) endLive() error {
	if m.liveRoom() == nil {
		return changed
	}
	l := &m.sharing.live
	if l.store != nil && l.store.Drop() != nil {
		return workflow.ErrStore
	}
	l.room = nil
	m.sharing.host.CanvasChanged()
	return nil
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
	r := m.liveRoom()
	if r == nil {
		return false
	}
	id := m.liveGrant(dev)
	return id != "" && slices.Contains(r.Grants, id)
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
	for _, d := range m.sharing.host.Devices() {
		key := m.liveGrant(d)
		if key != "" && (dev == d && on || dev != d && slices.Contains(r.Grants, key)) {
			next.Grants = append(next.Grants, key)
		}
	}
	return m.saveLive(next)
}

func (m *Model) liveView(dev *link.Device, full bool) *link.LiveCanvas {
	if !m.liveMember(dev) {
		return nil
	}
	r := m.liveRoom()
	v := &link.LiveCanvas{ID: r.ID, Version: r.Version, Author: r.Author, Submitted: r.Submitted}
	for _, d := range m.sharing.host.Devices() {
		if m.liveMember(d) {
			v.Members = append(v.Members, scrub(deviceLabel(d)))
		}
	}
	if full {
		v.Slot = &link.CanvasSlot{Version: r.Version, Graph: r.Graph.Clone(), Submitted: r.Submitted}
		for _, img := range r.Images {
			v.Items = append(v.Items, img.Output)
		}
	}
	return v
}

func (m *Model) markLiveSubmitted(id, version string, submitted bool) error {
	r := m.liveRoom()
	if r == nil || r.ID != id || r.Version != version || r.Submitted == submitted {
		return changed
	}
	next := *r
	next.Submitted = submitted
	return m.saveLive(next)
}

func (m *Model) syncLive(dev *link.Device, q link.CanvasSync) (link.LiveCanvas, error) {
	r := m.liveRoom()
	if r == nil || r.ID != q.ID || !m.liveMember(dev) {
		return link.LiveCanvas{}, link.ErrAccess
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
	v := m.liveView(dev, q.Graph != nil || q.Version != r.Version)
	if v == nil {
		return link.LiveCanvas{}, link.ErrAccess
	}
	v.Applied = applied
	return *v, nil
}

func (m *Model) createLive(g workflow.Canvas, refs map[int]workflow.Reference) error {
	if m.liveRoom() != nil || m.sharing.host == nil || m.opening || m.repoPath == "" {
		return changed
	}
	return m.publishLive(liveRoom{ID: rand.Text()}, g, refs, nil, "Woody")
}
func (m *Model) writeLive(id, version string, g workflow.Canvas, refs map[int]workflow.Reference) error {
	r := m.liveRoom()
	if r == nil || r.ID != id || r.Version != version {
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
				row = sender.lookup(n.Frame)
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
	return m.saveLive(next)
}
