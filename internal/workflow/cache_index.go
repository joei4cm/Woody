package workflow

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	cacheFile       = "node-cache-v1.json"
	maxCacheEntries = 512
	maxCacheBytes   = 1 << 30
	maxCacheFile    = 4 << 20
	cacheBlock      = 384 << 10
)

// CacheResult on a step describes execution. Preview additionally supplies
// the host with verified-at-indexing block manifests and a bounded history.
// These two fields must never bloat the journal or appear in remote views.
type CacheResult struct {
	Hit                 bool
	Reason              string
	Bytes               int64
	Created             time.Time
	Owner, Name, Digest string
	PreviousMatch       bool          `json:"-"` // Same inputs, owner and intact result. Display only, never reuse.
	Invalidated         string        `json:"-"`
	Blocks              [][32]byte    `json:"-"`
	History             []CacheResult `json:"-"`
}

type cacheEntry struct {
	Scope, Owner, Key, Revision      string
	Node                             int
	Tool, Reason                     string
	Prompt, Model, Reference, Inputs string
	Created                          time.Time
	Name, Digest                     string
	Bytes                            int64
	Blocks                           [][32]byte
	Missing                          bool `json:",omitempty"`
}

// CacheIndex is a copy-on-write value. The host can prepare a replacement
// off-thread while readers keep using the last successfully published copy.
// Eviction only unlinks index records. Media belong to the output library.
type CacheIndex struct {
	entries []cacheEntry // latest admission first
}

func (idx CacheIndex) Empty() bool { return len(idx.entries) == 0 }

func cacheExt(tool string) string {
	switch tool {
	case "md":
		return ".md"
	case "ics":
		return ".ics"
	case "shot":
		return ".png"
	case "video", "join":
		return ".mp4"
	}
	return ""
}

func outputLimit(name string) int64 {
	switch filepath.Ext(name) {
	case ".png":
		return MaxPNG
	case ".mp4":
		return MaxMP4
	}
	return MaxText
}

func (e cacheEntry) valid() bool {
	if e.Node <= 0 || e.Node > math.MaxInt32 || e.Created.IsZero() || cacheExt(e.Tool) == "" {
		return false
	}
	if e.Revision != "" && !shaPattern.MatchString(e.Revision) || e.Tool == "ics" && e.Revision != "" {
		return false
	}
	switch e.Reason {
	case "", "cold", "hit", "prompt", "parameters", "reference", "upstream", "missing", "model", "unverified", "disabled", "changed":
	default:
		return false
	}
	for _, hash := range []string{e.Scope, e.Owner, e.Key, e.Prompt, e.Model, e.Reference, e.Inputs} {
		if !shaPattern.MatchString(hash) {
			return false
		}
	}
	if e.Missing {
		return e.Name == "" && e.Digest == "" && e.Bytes == 0 && len(e.Blocks) == 0
	}
	return namePattern.MatchString(e.Name) && filepath.Ext(e.Name) == cacheExt(e.Tool) &&
		shaPattern.MatchString(e.Digest) && e.Bytes > 0 && e.Bytes <= outputLimit(e.Name) &&
		int64(len(e.Blocks)) == (e.Bytes+cacheBlock-1)/cacheBlock
}

// Keep only scoped fingerprints of the individual inputs, never raw
// prompts, private filenames, checkpoint names or model parameters.
func describeCache(r Routine, i int) cacheEntry {
	s := r.Steps[i]
	fingerprint := func(values ...any) string {
		b, _ := json.Marshal([]any{r.CacheScope, values})
		return digest(b)
	}
	model := s.Model
	if s.Tool == "shot" {
		model = r.Image
	}
	var edges [][2]string
	for _, j := range s.Inputs {
		if j >= 0 && j < i {
			edges = append(edges, r.cacheEdge(j))
		}
	}
	return cacheEntry{
		Scope: r.CacheScope, Owner: r.CacheOwner, Key: s.CacheKey, Revision: s.CacheRevision, Node: s.CacheNode, Tool: s.Tool,
		Prompt: fingerprint(s.Sampling.Continuity.Prompt(s.Text)), Model: fingerprint(model, s.Sampling.LoRA, s.Sampling.Control),
		Reference: fingerprint(s.Reference.Digest), Inputs: fingerprint(edges),
	}
}

func (idx *CacheIndex) Record(dir *os.Root, r Routine) bool {
	if dir == nil || !shaPattern.MatchString(r.CacheScope) || !shaPattern.MatchString(r.CacheOwner) ||
		r.State != Finished || !r.Wired || len(r.Steps) > 2*MaxIdeas+1 {
		return false
	}
	retired := idx.RetireInvalid(r)
	var add []cacheEntry
	for i, s := range r.Steps {
		if s.Output == "" || s.Pending != nil || s.CacheKey != r.stepKey(i) {
			continue
		}
		e := describeCache(r, i)
		e.Reason = s.CacheResult.Reason
		if e.Key == "" {
			// Calendar timestamps and legacy jobs without a key are
			// viewable only by the same owner. Never reuse their outputs.
			e.Key, e.Revision, e.Reason = digest([]byte(s.Output)), "", "disabled"
		} else if e.Revision == "" {
			e.Reason = "unverified"
		}
		e.Created = s.CacheResult.Created
		if e.Created.IsZero() {
			e.Created = r.Created
		}
		e.Name, e.Digest = s.Output, s.Digest
		var reason string
		e.Bytes, e.Blocks, reason = inspectOutput(dir, e.Name, e.Digest, true)
		if reason == "" && e.valid() {
			add = append(add, e)
		}
	}
	return idx.Merge(CacheIndex{entries: add}) || retired
}

// Merge publishes an independently prepared delta without modifying any
// backing array held by an earlier reader or the rendering goroutine.
func (idx *CacheIndex) Merge(newer CacheIndex) bool {
	if len(newer.entries) == 0 {
		return false
	}
	// Refresh recency on reuse. Bound even shared references conservatively
	// so many owners of one large clip cannot inflate the manifest.
	var next []cacheEntry
	seen := map[[4]string]bool{}
	// The latest use refreshes recency, but a hit must not erase the
	// original generation reason or import another owner's diagnostics.
	original := map[[4]string]string{}
	for _, e := range idx.entries {
		original[[4]string{e.Scope, e.Owner, e.Key, e.Name}] = e.Reason
	}
	var total int64
	for _, e := range slices.Concat(newer.entries, idx.entries) {
		key := [4]string{e.Scope, e.Owner, e.Key, e.Name}
		if seen[key] {
			continue
		}
		seen[key] = true
		if e.Reason == "hit" && original[key] != "" {
			e.Reason = original[key]
		}
		if len(next) >= maxCacheEntries || total+e.Bytes > maxCacheBytes {
			break
		}
		total += e.Bytes
		next = append(next, e)
	}
	idx.entries = next
	return true
}

// Retire a failed candidate wherever the same file is referenced, even if
// the replacement render failed. Never trust a client-provided filename.
func (idx *CacheIndex) RetireInvalid(r Routine) bool {
	changed := false
	for _, s := range r.Steps {
		if idx.Invalidate(s.CacheResult.Invalidated, s.CacheResult.Reason) {
			changed = true
		}
	}
	return changed
}

// A tombstone permits the owner to explain a manual deletion without
// retaining a filename or advertising its former existence to a fork.
func (idx *CacheIndex) Remove(name string) bool {
	return idx.Invalidate(name, "missing")
}

func (idx *CacheIndex) Invalidate(name, reason string) bool {
	if name == "" || (reason != "missing" && reason != "changed") {
		return false
	}
	var next []cacheEntry
	for i, e := range idx.entries {
		if e.Name != name {
			continue
		}
		if next == nil {
			next = slices.Clone(idx.entries)
		}
		e.Missing, e.Reason = true, reason
		e.Name, e.Digest, e.Bytes, e.Blocks = "", "", 0, nil
		next[i] = e
	}
	if next == nil {
		return false
	}
	idx.entries = next
	return true
}

func (idx *CacheIndex) Clear(owner string) int {
	before := len(idx.entries)
	idx.entries = slices.DeleteFunc(slices.Clone(idx.entries), func(e cacheEntry) bool { return e.Owner == owner })
	return before - len(idx.entries)
}

func (idx CacheIndex) Stats(owners []string) (count int, bytes int64) {
	seen := map[string]bool{}
	for _, e := range idx.entries {
		if e.Missing || !slices.Contains(owners, e.Owner) {
			continue
		}
		count++
		if !seen[e.Name] {
			bytes += e.Bytes
			seen[e.Name] = true
		}
	}
	return
}

type cacheDisk struct {
	Entries  []cacheEntry
	Checksum string
}

func LoadCacheIndex(dir *os.Root) (CacheIndex, error) {
	var empty CacheIndex
	st, err := dir.Lstat(cacheFile)
	if errors.Is(err, os.ErrNotExist) {
		return empty, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxCacheFile {
		return empty, ErrStore
	}
	f, err := dir.Open(cacheFile)
	if err != nil {
		return empty, ErrStore
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(info, st) {
		return empty, ErrStore
	}
	b, err := io.ReadAll(io.LimitReader(f, maxCacheFile+1))
	var disk cacheDisk
	if err != nil || len(b) > maxCacheFile || json.Unmarshal(b, &disk) != nil || len(disk.Entries) > maxCacheEntries {
		return empty, ErrStore
	}
	data, err := json.Marshal(disk.Entries)
	if err != nil || digest(data) != disk.Checksum {
		return empty, ErrStore
	}
	var size int64
	for _, e := range disk.Entries {
		if !e.valid() {
			return empty, ErrStore
		}
		size += e.Bytes
		if size > maxCacheBytes {
			return empty, ErrStore
		}
	}
	return CacheIndex{entries: disk.Entries}, nil
}

func (idx CacheIndex) Save(dir *os.Root) error {
	data, err := json.Marshal(idx.entries)
	if err != nil {
		return ErrStore
	}
	b, err := json.Marshal(cacheDisk{idx.entries, digest(data)})
	if err != nil || len(b) > maxCacheFile {
		return ErrStore
	}
	tmp := rand.Text() + ".stage"
	if err = write(dir, tmp, b); err != nil {
		return err
	}
	if dir.Rename(tmp, cacheFile) != nil {
		dir.Remove(tmp)
		return ErrStore
	}
	if f, err := dir.Open("."); err == nil {
		_ = f.Sync()
		f.Close()
	}
	return nil
}
