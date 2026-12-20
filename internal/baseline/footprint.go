package baseline

import (
	"bytes"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// ownedFile is the last content attributed to the agent. ok is false when
// the agent deleted the path.
type ownedFile struct {
	ok   bool
	file File
}

// Footprint separates an agent's writes from edits made while it ran.
//
// Two attribution paths meet here. When the agent is a traced subprocess,
// every successful write syscall inside the repository becomes a credit
// (NoteAgentWrite) and every filesystem write event becomes a disk record
// (RecordDiskWrite). Neither is judged when it arrives; after the run, each
// path is settled by pairing the two counts in order: the i-th credit
// belongs to the i-th disk write. More disk writes than credits means
// somebody else wrote the file too, and the file is a clash whose bytes
// stay untouched. More credits than disk events means events were missed or
// merged, and the last sampled bytes stay the agent's. This pairing is
// immune to the parser and the watch racing each other.
//
// When no trace runs (in-process agents, platforms without strace), the
// sample-and-step model decides alone: the first sample is the tree the run
// started from, a later change belongs to the agent only once a step has
// been reported, and a further change to a file the agent already owns is a
// clash. Two writes of one path inside one step are then impossible to
// tell from a concurrent user edit, so they are a clash too.
//
// A change to a file the agent never wrote, with no open step, is the
// user's and is left out of the footprint.
type Footprint struct {
	// Serialize capture AND publication across the watcher and step callbacks.
	// The event drain still needs mu while a scan is in flight.
	sampleMu  sync.Mutex
	published map[string]ownedFile
	mu        sync.Mutex
	base      map[string]File
	last      map[string]File
	ready     bool
	pending   bool
	owned     map[string]ownedFile
	clash     map[string]struct{}
	disk      map[string]int
	credits   map[string]int
	snap      map[string][]byte
	wave      map[string]int
	traceOn   bool
	// stepAttr gates the sample-and-step model. It stays on unless the
	// session turns it off for a run that has no process behind it: without
	// a process, a disk write inside a step boundary cannot be told from
	// the user's edit, so claiming it for the agent can wipe user bytes on
	// restore. With the gate off the run only samples the tree; nothing is
	// owned, so restore keeps every byte on disk.
	stepAttr bool
	overflow bool
	stray    map[string]struct{}
	moved    bool
	// flush reads the filesystem watch before a sample. The kernel merges
	// identical events that are still unread, so a second write is only
	// visible when the first event has been read. A content sample is the
	// moment that read has to happen.
	flush func()
}

// NewFootprint records base as the tree a run is allowed to restore to.
func NewFootprint(base Baseline) *Footprint {
	return &Footprint{
		base:     base.Files,
		owned:    map[string]ownedFile{},
		clash:    map[string]struct{}{},
		stray:    map[string]struct{}{},
		disk:     map[string]int{},
		credits:  map[string]int{},
		snap:     map[string][]byte{},
		wave:     map[string]int{},
		stepAttr: true,
	}
}

// SetStepAttribution turns the sample-and-step ownership model on or off.
// A run with no process behind it must turn it off: nothing then separates
// an agent's write from the user's, so nothing may be claimed.
func (f *Footprint) SetStepAttribution(on bool) {
	f.mu.Lock()
	f.stepAttr = on
	f.mu.Unlock()
}

// NeedsStepSample is false when publication or syscall records decide
// ownership. Those workers only require an exact final observation.
func (f *Footprint) NeedsStepSample() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stepAttr && !f.traceOn
}

// OpenStep orders the boundary with intermediate watcher scans. A slow
// scan started before a synchronous sample must never replace it afterwards.
func (f *Footprint) OpenStep(repo string) {
	f.sampleMu.Lock()
	defer f.sampleMu.Unlock()
	if !f.NeedsStepSample() {
		return
	}
	pending := f.PendingOpen()
	if !pending {
		f.NoteStep()
	}
	if cur, err := CaptureBaseline(repo); err == nil {
		f.Sync(cur)
	} else {
		// A failed scan is not evidence of a deletion.
		f.NoteOverflow()
	}
	if pending {
		f.NoteStep()
	}
}

// NoteStep opens an ownership boundary. The next observed change belongs
// to the agent, and the per-path write wave starts over, so a later step
// can own the next write of a file the previous step already wrote.
// Repeated calls leave the boundary open and keep the wave reset.
func (f *Footprint) NoteStep() {
	f.mu.Lock()
	f.pending = true
	f.wave = map[string]int{}
	f.mu.Unlock()
}

// PendingOpen reports whether a boundary is still waiting for its change.
// The step callback reads it to decide which of its writes the boundary
// still has to catch up on.
func (f *Footprint) PendingOpen() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pending
}

// Sync observes one sample without closing the open boundary. A step
// callback calls it while a boundary is still open, so the writes of the
// round being closed are attributed with their wave evidence intact, and
// the boundary stays open for the writes of the round just announced.
func (f *Footprint) Sync(cur Baseline) {
	f.observe(cur, false)
}

// Flush runs the filesystem watch reader, so events already queued are
// counted before the next content comparison.
func (f *Footprint) Flush() {
	f.mu.Lock()
	flush := f.flush
	f.mu.Unlock()
	if flush != nil {
		flush()
	}
}

// SetFlush records the function that reads the filesystem watch. Observe
// calls it before comparing content, so an event already queued is counted
// before the bytes are attributed.
func (f *Footprint) SetFlush(fn func()) {
	f.mu.Lock()
	f.flush = fn
	f.mu.Unlock()
}

// SetChildTracing reports that successful write syscalls of the agent
// process tree are being counted, and turns the step model into sampling
// only: ownership is decided once, after the run, by pairing credits with
// disk writes.
func (f *Footprint) SetChildTracing(on bool) {
	f.mu.Lock()
	f.traceOn = on
	f.mu.Unlock()
}

// RecordDiskWrite records one independent filesystem write: a close after a
// write, a rename onto or away from the path, or a delete. The matching
// create event is not counted again. file is the content read right after
// the event, or nil when there is none. Until the run settles, the
// step model treats the second event of a path inside one step as a clash.
func (f *Footprint) RecordDiskWrite(rel string, file []byte) {
	rel = cleanRel(rel)
	if rel == "" {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disk[rel]++
	if file != nil {
		f.snap[rel] = file
	}
	f.wave[rel]++
	if f.wave[rel] >= 2 && f.stepAttr && !f.traceOn {
		f.clash[rel] = struct{}{}
	}
}

// NoteAgentWrite records one credit: a successful write syscall inside the
// repository by the traced agent process tree. Credits are paired with disk
// writes when the run settles, so their arrival order does not matter.
func (f *Footprint) NoteAgentWrite(rel string) {
	rel = cleanRel(rel)
	if rel == "" {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.credits[rel]++
}

// Published guards against a later concurrent edit even on systems whose
// notifications cannot count individual writes.
func (f *Footprint) Published(name string, data []byte, exists bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.published == nil {
		f.published = map[string]ownedFile{}
	}
	f.published[filepath.ToSlash(name)] = ownedFile{ok: exists, file: File{Content: data}}
}

// NoteOverflow records that the filesystem watch dropped events. Later
// content changes are clashes: a missed second write must not be restored
// over.
func (f *Footprint) NoteOverflow() {
	f.mu.Lock()
	f.overflow = true
	f.mu.Unlock()
}

// Reconcile settles every traced path after the process and the watch have
// both stopped. The i-th credit is the i-th disk write. A path with more
// disk writes than credits was written by somebody else as well: it is a
// clash and leaves the owned set, so restore keeps the bytes on disk. A
// path whose credits cover its disk writes stays the agent's, at the last
// sampled bytes. Paths the child never wrote are left as the user's.
func (f *Footprint) Reconcile() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.traceOn || f.overflow {
		return
	}
	for name, credits := range f.credits {
		if expected, ok := f.published[name]; ok {
			cur, exists := f.last[name]
			if exists != expected.ok || cur.IsLink || !bytes.Equal(cur.Content, expected.file.Content) {
				f.clash[name] = struct{}{}
				delete(f.owned, name)
				continue
			}
		}
		disks := f.disk[name]
		// A staging path that existed only mid-run and is gone at the end was
		// created and consumed by the trace itself; it is nobody's conflict.
		if _, inBase := f.base[name]; !inBase {
			if _, onDisk := f.last[name]; !onDisk {
				continue
			}
		}
		if disks > credits {
			f.clash[name] = struct{}{}
			delete(f.owned, name)
			continue
		}
		delete(f.clash, name)
		if file, ok := f.last[name]; ok {
			// The last sample can land inside a truncate-then-write and hold
			// empty bytes. The snapshot taken at close time is complete; use
			// it when the sampled content is empty and the snapshot is not.
			if raw, hasSnap := f.snap[name]; hasSnap && !file.IsLink && len(file.Content) == 0 && len(raw) > 0 {
				file.Content = raw
				if file.Mode == 0 {
					if base, inBase := f.base[name]; inBase {
						file.Mode = base.Mode
					}
				}
			}
			f.owned[name] = ownedFile{ok: true, file: file}
		} else {
			// The path is gone at the end: the agent deleted or renamed it
			// away. A snapshot left from an earlier write must not bring it
			// back.
			f.owned[name] = ownedFile{}
		}
	}
}

// Clashes lists paths Restore must not write back, in order.
func (f *Footprint) Clashes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.clash)+len(f.stray))
	for name := range f.clash {
		out = append(out, name)
	}
	// A stray path is only a conflict once a step tries to own it. A file the
	// run never claimed stays the user's and is left alone.
	for name := range f.stray {
		if _, owned := f.owned[name]; !owned {
			continue
		}
		if _, clash := f.clash[name]; clash {
			continue
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func cleanRel(rel string) string {
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == "." || rel == "" || rel == ".." || strings.HasPrefix(rel, "../") || strings.HasPrefix(rel, "/") {
		return ""
	}
	if rel == ".git" || strings.HasPrefix(rel, ".git/") {
		return ""
	}
	return rel
}

// Observe records one sample of the worktree. An attribution closes the
// open boundary.
func (f *Footprint) Observe(cur Baseline) {
	f.observe(cur, true)
}

func (f *Footprint) observe(cur Baseline, closePending bool) {
	f.mu.Lock()
	flush := f.flush
	f.mu.Unlock()
	if flush != nil {
		flush()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.ready {
		f.last = cur.Files
		f.ready = true
		return
	}
	if f.traceOn || !f.stepAttr {
		// With a trace running, ownership is decided once, by Reconcile.
		// With no process behind the run, nothing may be claimed at all.
		// Both only sample: keep the last bytes current, and mark strays or
		// step ownership never. Overflow clash-marking also only applies to
		// a tracing run; with nothing owned nothing is ever written back.
		if f.overflow && f.traceOn {
			for _, name := range union(f.last, cur.Files) {
				if !sameFile(f.last, cur.Files, name) {
					f.clash[name] = struct{}{}
				}
			}
		}
		f.last = cur.Files
		return
	}
	// A write that lands before any step is not the agent's, and it is not a
	// file the user already owned either: it appeared while the run was going.
	// Remember it, so a later step cannot quietly take it over and a restore
	// cannot quietly undo it.
	if !f.pending {
		for _, name := range union(f.last, cur.Files) {
			if sameFile(f.last, cur.Files, name) || sameFile(f.base, cur.Files, name) {
				continue
			}
			if _, owned := f.owned[name]; owned {
				continue
			}
			// The first sample is the tree the run started from. A file that
			// already differed from the baseline there is the user's own edit,
			// made before the run, and stays theirs.
			if !f.moved && !sameFile(f.base, f.last, name) {
				continue
			}
			f.stray[name] = struct{}{}
		}
	}
	f.moved = true
	attributed := false
	for _, name := range union(f.last, cur.Files) {
		if sameFile(f.last, cur.Files, name) {
			continue
		}
		if f.overflow {
			f.clash[name] = struct{}{}
			continue
		}
		if _, clash := f.clash[name]; clash {
			continue
		}
		if f.pending {
			// A second disk write already arrived before this sample, or the
			// path changed before any step opened. The bytes belong to
			// whichever write closed last, so they cannot be given to the step.
			if _, stray := f.stray[name]; stray || f.wave[name] > 1 {
				f.clash[name] = struct{}{}
				continue
			}
			// A write that truncates first (open O_TRUNC, then write) shows a
			// momentary empty file, and the sample can land inside that
			// window while the close has already been counted by the time the
			// comparison runs. Event counts cannot tell the two apart, so the
			// content does: an empty sample over previously non-empty bytes
			// is deferred, the boundary stays open, and the next sample
			// attributes the complete content. A file legitimately emptied
			// and left empty therefore stays unowned, which restore treats as
			// user content — conservative, never destructive.
			if file, ok := cur.Files[name]; ok && !file.IsLink && len(file.Content) == 0 {
				prev, prevOK := f.last[name]
				if !prevOK {
					prev, prevOK = f.base[name]
				}
				if prevOK && !prev.IsLink && len(prev.Content) > 0 {
					continue
				}
			}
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
	if closePending && attributed {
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
