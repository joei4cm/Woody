package baseline

import "sync"

// ownedFile is the last content attributed to the agent. ok is false when
// the agent deleted the path.
type ownedFile struct {
	ok   bool
	file File
}

// Footprint separates an agent's writes from edits made while it ran.
// The first sample is the tree the run started from. A later change is the
// agent's only when a step has been reported since the last attributed
// change; the step stays open across samples that see no change, so a
// write that lands just after its step is still attributed. A further
// change to a file the agent already owns, with no new step, is a
// concurrent edit: the owned bytes stay put and the file is a conflict.
// A change to a file the agent never owned, with no open step, is the
// user's and is left out of the footprint.
type Footprint struct {
	mu      sync.Mutex
	base    map[string]File
	last    map[string]File
	ready   bool
	pending bool
	owned   map[string]ownedFile
	clash   map[string]struct{}
}

// NewFootprint records base as the tree a run is allowed to restore to.
func NewFootprint(base Baseline) *Footprint {
	return &Footprint{
		base:  base.Files,
		owned: map[string]ownedFile{},
		clash: map[string]struct{}{},
	}
}

// NoteStep opens an ownership boundary. The next observed change belongs
// to the agent. Repeated calls leave the boundary open.
func (f *Footprint) NoteStep() {
	f.mu.Lock()
	f.pending = true
	f.mu.Unlock()
}

// Observe records one sample of the worktree.
func (f *Footprint) Observe(cur Baseline) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.ready {
		f.last = cur.Files
		f.ready = true
		return
	}
	attributed := false
	for _, name := range union(f.last, cur.Files) {
		if sameFile(f.last, cur.Files, name) {
			continue
		}
		if _, clash := f.clash[name]; clash {
			continue
		}
		if f.pending {
			if file, ok := cur.Files[name]; ok {
				f.owned[name] = ownedFile{ok: true, file: file}
			} else {
				f.owned[name] = ownedFile{}
			}
			attributed = true
			continue
		}
		if _, owned := f.owned[name]; owned {
			f.clash[name] = struct{}{}
		}
	}
	if attributed {
		f.pending = false
	}
	f.last = cur.Files
}

// Exit is the baseline Restore should treat as the agent's footprint:
// the run's base, with owned paths replaced by the last agent bytes.
// Concurrent edits are not included.
func (f *Footprint) Exit() Baseline {
	f.mu.Lock()
	defer f.mu.Unlock()
	files := make(map[string]File, len(f.base)+len(f.owned))
	for name, file := range f.base {
		files[name] = file
	}
	for name, owned := range f.owned {
		if !owned.ok {
			delete(files, name)
			continue
		}
		files[name] = owned.file
	}
	return Baseline{ID: fingerprint(files), Files: files}
}

func sameFile(a, b map[string]File, name string) bool {
	af, aok := a[name]
	bf, bok := b[name]
	if aok != bok {
		return false
	}
	if !aok {
		return true
	}
	return fileEqual(af, bf)
}
