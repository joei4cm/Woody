package app

import (
	"crypto/rand"
	"errors"
	"os"
	"slices"
	"time"

	"woody/internal/link"
	"woody/internal/resume"
	"woody/internal/workflow"
)

const (
	maxLiveBoards  = 12
	maxLiveHistory = 30
)

// The project index only changes when a board is added or closed. Keep each
// head and each immutable revision separately sealed, so a single keystroke
// never rewrites all other boards or the entire undo history.
type liveSpace struct {
	temporaryBases         map[string]workflow.Canvas
	project, selected, dir string
	order                  []string
	rooms                  map[string]*liveRoom
	store                  *resume.Store
	key                    []byte
	failed                 bool
	cursors                map[string]liveCursor
}

type liveIndex struct {
	ID     string `json:",omitempty"` // previous single-board file
	Boards []string
}

func (l *liveSpace) file(id string) (*resume.Store, error) {
	return resume.New(l.dir, "live-workflow/"+l.project+"/board/"+id, l.key)
}

func (l *liveSpace) open() error {
	index, err := resume.New(l.dir, "live-workflow/"+l.project, l.key)
	if err != nil {
		return err
	}
	l.store = index
	var old liveIndex
	if err = index.Load(&old); errors.Is(err, os.ErrNotExist) {
		// A temporary session can acquire its first trusted editor later.
		if len(l.order) == 0 {
			return nil
		}
		for _, id := range l.order {
			r := l.rooms[id]
			for version, entry := range r.temporary {
				if err = l.write(id+"/"+version, entry); err != nil {
					return err
				}
			}
			if err = l.write(id, r); err != nil {
				return err
			}
		}
		for key, g := range l.temporaryBases {
			if err = l.write("base/"+key, g); err != nil {
				return err
			}
		}
		if err = index.Save(liveIndex{Boards: l.order}); err != nil {
			return err
		}
		l.temporaryBases = nil
		return nil
	} else if err != nil {
		return err
	}
	if old.ID != "" {
		// Copy then atomically replace the old file. An interrupted migration
		// leaves either a readable legacy board or a complete new index.
		var r liveRoom
		if err = index.Load(&r); err != nil || !r.valid() {
			return workflow.ErrStore
		}
		r.Name = "01"
		r.Created = time.Now().UTC()
		if err = l.write(r.ID, &r); err != nil {
			return err
		}
		old = liveIndex{Boards: []string{r.ID}}
		if err = index.Save(old); err != nil {
			return err
		}
	}
	if len(old.Boards) > maxLiveBoards {
		return workflow.ErrStore
	}
	rooms := map[string]*liveRoom{}
	for _, id := range old.Boards {
		f, err := l.file(id)
		var r liveRoom
		if err != nil || f.Load(&r) != nil || !r.valid() || r.ID != id || rooms[id] != nil {
			return workflow.ErrStore
		}
		if r.Meta == "" {
			r.Meta = rand.Text()
		}
		rooms[id] = &r
	}
	// Resolve old forks only inside the authenticated project index.
	for _, room := range rooms {
		if room.CacheFamily != "" {
			continue
		}
		root := room
		for i := 0; i < len(rooms) && root.CacheFamily == "" && rooms[root.OriginID] != nil; i++ {
			root = rooms[root.OriginID]
		}
		room.CacheFamily = root.cacheFamily()
	}
	l.rooms, l.order = rooms, old.Boards
	if len(l.order) > 0 {
		l.selected = l.order[0]
	}
	return nil
}

func (r *liveRoom) valid() bool {
	return r.ID != "" && r.Version != "" && len(r.Older) <= maxLiveHistory && r.Graph.ValidDraft() && len(r.Comments) <= maxLiveComments && r.pinCount() <= maxLivePins
}

func (m *Model) liveSpace() *liveSpace {
	p := &m.sharing
	if p.host == nil || m.repoPath == "" || m.opening {
		return nil
	}
	l := &p.live
	if l.project != m.repoPath {
		*l = liveSpace{project: m.repoPath, rooms: map[string]*liveRoom{}}
	}
	if l.failed {
		return nil
	}
	if l.store == nil && p.pool != nil && len(p.pool.config.ResumeKey) > 0 {
		dir, err := m.outputRoot(true)
		if err == nil {
			l.dir, l.key = dir.Name(), p.pool.config.ResumeKey
			dir.Close()
			err = l.open()
		}
		if err != nil {
			l.failed = true
			p.problem = "无法保存接续进度"
			return nil
		}
	}
	return l
}

func (l *liveSpace) write(id string, data any) error {
	f, err := l.file(id)
	if err != nil {
		return err
	}
	return f.Save(data)
}
func (l *liveSpace) drop(id string) {
	if f, err := l.file(id); err == nil {
		_ = f.Drop()
	}
}
func (l *liveSpace) dropBoard(r *liveRoom) {
	l.dropBase(r.ForkBase)
	for _, key := range r.Integrated {
		l.dropBase(key)
	}
	if parent := l.rooms[r.OriginID]; parent != nil {
		l.dropBase(parent.Integrated[r.ID])
		delete(parent.Integrated, r.ID)
	}
	if l.store == nil {
		return
	}
	for _, rev := range r.Older {
		l.drop(r.ID + "/" + rev.Version)
	}
	l.drop(r.ID)
}

// Drop the encrypted index first. On revocation even a failed file cleanup
// cannot make previous participants or revisions visible to a new grant.
func (l *liveSpace) forget() error {
	if l.store == nil {
		return nil
	}
	err := l.store.Drop()
	for _, r := range l.rooms {
		l.dropBoard(r)
		r.ForkBase, r.Integrated = "", nil
		r.Older = nil
		r.ArchivedAt = nil
		r.temporary = nil
	}
	l.store, l.key, l.failed = nil, nil, false
	return err
}

func (m *Model) liveByID(id string) *liveRoom {
	if l := m.liveSpace(); l != nil {
		return l.rooms[id]
	}
	return nil
}

func (m *Model) liveRoom() *liveRoom {
	if l := m.liveSpace(); l != nil {
		return l.rooms[l.selected]
	}
	return nil
}

func (m *Model) selectLive(id string) error {
	if m.liveByID(id) == nil {
		return changed
	}
	m.sharing.live.selected = id
	return nil
}

func (m *Model) saveLive(next liveRoom) error {
	l := m.liveSpace()
	if l == nil {
		return workflow.ErrStore
	}
	// Distinct from the execution and merge version. A stale metadata
	// action must not overwrite a collaborator's pin or comment.
	next.Meta = rand.Text()
	next.CacheFamily = next.cacheFamily()
	old := l.rooms[next.ID]
	if old == nil && len(l.order) >= maxLiveBoards {
		return changed
	}
	if l.store != nil {
		if err := l.write(next.ID, &next); err != nil {
			return err
		}
	}
	if old == nil {
		order := append(slices.Clone(l.order), next.ID)
		if l.store != nil && l.store.Save(liveIndex{Boards: order}) != nil {
			l.drop(next.ID)
			return workflow.ErrStore
		}
		l.order = order
		if l.selected == "" {
			l.selected = next.ID
		}
	}
	l.rooms[next.ID] = &next
	if old == nil || old.CacheGrant != next.CacheGrant {
		m.bumpCache()
	}
	m.sharing.host.CanvasChanged(next.ID)
	return nil
}

func (m *Model) endLive() error {
	r := m.liveRoom()
	if r == nil {
		return changed
	}
	l := &m.sharing.live
	order := slices.DeleteFunc(slices.Clone(l.order), func(id string) bool { return id == r.ID })
	if l.store != nil && l.store.Save(liveIndex{Boards: order}) != nil {
		return workflow.ErrStore
	}
	l.dropBoard(r)
	delete(l.rooms, r.ID)
	m.bumpCache()
	l.order, l.selected = order, ""
	if len(order) > 0 {
		l.selected = order[0]
	}
	for key, c := range l.cursors {
		if c.room == r.ID {
			delete(l.cursors, key)
		}
	}
	m.sharing.host.CanvasChanged(r.ID)
	return nil
}

// Snapshot only the editable content and verified image descriptors. Access
// lists, execution flags and device identities never come back on rollback.
type liveSnapshot struct {
	Graph  workflow.Canvas
	Images []studioEntry
}

func (m *Model) commitLiveRevision(next liveRoom, restored string) error {
	l := m.liveSpace()
	if l == nil {
		return changed
	}
	old := l.rooms[next.ID]
	next.Created, next.RestoredFrom = time.Now().UTC(), restored
	if old == nil {
		return m.saveLive(next)
	}
	snap := liveSnapshot{Graph: old.Graph, Images: old.Images}
	if l.store == nil {
		if next.temporary == nil {
			next.temporary = map[string]liveSnapshot{}
		}
		next.temporary[old.Version] = snap
	} else if err := l.write(old.ID+"/"+old.Version, snap); err != nil {
		return err
	}
	next.Sequence = old.Sequence + 1
	next.Runs, next.Label, next.Pinned = nil, "", false
	next.keepNodeComments(old)
	head := link.CanvasRevision{Version: old.Version, Author: old.Author, Created: old.Created, Nodes: len(old.Graph.Nodes), RestoredFrom: old.RestoredFrom, Label: old.Label, Pinned: old.Pinned}
	next.Older = append([]link.CanvasRevision{head}, old.Older...)
	// Keep a bounded history, evicting only unpinned versions. Positions
	// cease to be contiguous once a pin outlives the rolling window.
	next.ArchivedAt = map[string]uint64{old.Version: old.Sequence}
	for i, rev := range old.Older {
		next.ArchivedAt[rev.Version] = old.archiveSequence(i)
	}
	var expired string
	if len(next.Older) > maxLiveHistory {
		i := len(next.Older) - 1
		for next.Older[i].Pinned {
			i--
		}
		expired = next.Older[i].Version
		next.Older = slices.Delete(next.Older, i, i+1)
		delete(next.ArchivedAt, expired)
	}
	if err := m.saveLive(next); err != nil {
		if l.store != nil {
			l.drop(old.ID + "/" + old.Version)
		}
		return err
	}
	if expired != "" {
		last := expired
		if l.store != nil {
			l.drop(old.ID + "/" + last)
		}
		delete(next.temporary, last)
	}
	return nil
}

func (r *liveRoom) history(grant string) []link.CanvasRevision {
	if grant == "" {
		return r.Older
	}
	start := r.Since[grant]
	if start >= r.Sequence {
		return nil
	}
	for i := range r.Older {
		if r.archiveSequence(i) < start {
			return r.Older[:i]
		}
	}
	return r.Older
}

func (r *liveRoom) archiveSequence(i int) uint64 {
	if seq, ok := r.ArchivedAt[r.Older[i].Version]; ok {
		return seq
	}
	// Older stores always had a contiguous newest-first history.
	if r.Sequence <= uint64(i) {
		return 0
	}
	return r.Sequence - 1 - uint64(i)
}
func (m *Model) liveHistory(id string) []link.CanvasRevision {
	if r := m.liveByID(id); r != nil {
		return slices.Clone(r.Older)
	}
	return nil
}

func (m *Model) revision(r *liveRoom, grant, version string) (liveSnapshot, error) {
	if r == nil || !slices.ContainsFunc(r.history(grant), func(v link.CanvasRevision) bool { return v.Version == version }) {
		return liveSnapshot{}, changed
	}
	l := &m.sharing.live
	if l.store == nil {
		if s, ok := r.temporary[version]; ok {
			return s, nil
		}
		return liveSnapshot{}, changed
	}
	var snap liveSnapshot
	f, err := l.file(r.ID + "/" + version)
	if err != nil || f.Load(&snap) != nil || !snap.Graph.ValidDraft() {
		return liveSnapshot{}, workflow.ErrStore
	}
	return snap, nil
}
func (m *Model) livePreview(id, version string) *link.CanvasSlot {
	snap, err := m.revision(m.liveByID(id), "", version)
	if err != nil {
		return nil
	}
	return &link.CanvasSlot{Version: version, Graph: snap.Graph.Clone()}
}
