package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
)

// Only the host binds an approved graph to a project, board and stable IDs.
// Versions, editor order and the selected target don't affect shared inputs.
// An empty seed follows its node. Explicit seeds always win, including rerolls.
func (r *Routine) BindCache(scope string, ids []int) {
	if scope == "" || len(ids) != len(r.Steps) || !r.Wired || r.Trigger == "daily" || r.Trigger == "review" {
		return
	}
	for i, id := range ids {
		if id <= 0 || slices.Contains(ids[:i], id) {
			return
		}
	}
	r.CacheScope = digest([]byte("woody/canvas/v1/" + scope))
	for i := range r.Steps {
		s := &r.Steps[i]
		s.CacheNode = ids[i]
		if (s.Tool == "shot" || s.Tool == "video") && s.Sampling.Seed == 0 {
			data, _ := json.Marshal([]any{r.CacheScope, s.CacheNode})
			hash := sha256.Sum256(data)
			s.Sampling.Seed = 1 + int64(binary.BigEndian.Uint64(hash[:8])%((1<<52)-1))
		}
	}
}

func (r Routine) CacheHits() int {
	count := 0
	for _, step := range r.Steps {
		if step.Cached {
			count++
		}
	}
	return count
}

type cacheItem struct{ name, digest, revision string }

// Cache is an immutable, per-admission snapshot of committed outputs. The
// director already serializes execution and bounds its journal to 24 tasks.
type Cache map[string]cacheItem

func CacheFor(tasks []Routine, scope string) Cache {
	var index Cache
	for _, r := range tasks {
		if scope == "" || r.CacheScope != scope || r.State != Finished {
			continue
		}
		for _, s := range r.Steps {
			if s.CacheKey == "" || s.CacheRevision == "" || s.Output == "" || s.Pending != nil {
				continue
			}
			if index == nil {
				index = Cache{}
			}
			if _, ok := index[s.CacheKey]; !ok {
				index[s.CacheKey] = cacheItem{s.Output, s.Digest, s.CacheRevision}
			}
		}
	}
	return index
}

// Keep the graph fingerprint separate from runtime model revisions, so
// preview estimates never read files or contact an engine on the UI thread.
func (r Routine) stepKey(i int) string {
	s := r.Steps[i]
	if r.CacheScope == "" || s.CacheNode <= 0 || s.Tool == "ics" {
		return "" // Calendar exports include a fresh generation timestamp.
	}
	model, aspect := s.Model, r.Aspect
	if s.Tool == "shot" {
		model = r.Image
	}
	if s.Tool == "md" {
		aspect = ""
	}
	if (s.Tool == "shot" || s.Tool == "video") && s.Sampling.Seed == 0 {
		return ""
	}
	var inputs [][2]string
	for _, j := range s.Inputs {
		if j < 0 || j >= i || r.Steps[j].CacheKey == "" || r.Steps[j].Digest == "" {
			return ""
		}
		inputs = append(inputs, [2]string{r.Steps[j].CacheKey, r.Steps[j].Digest})
	}
	data, err := json.Marshal([]any{r.CacheScope, s.CacheNode, s.Idea, s.Sampling, model, aspect, s.Reference.Digest, inputs})
	if err != nil {
		return ""
	}
	return digest(data)
}

func (c Cache) Estimate(r Routine) []bool {
	hits := make([]bool, len(r.Steps))
	if len(c) == 0 {
		return hits
	}
	r.Steps = slices.Clone(r.Steps)
	for i := range r.Steps {
		s := &r.Steps[i]
		s.CacheKey = r.stepKey(i)
		found, ok := c[s.CacheKey]
		hits[i] = ok && s.Pending == nil
		s.Digest = found.digest
	}
	return hits
}

func verifiedOutput(dir *os.Root, name, checksum string) bool {
	// A join may touch many 96 MiB clips. Stream their digests, and check
	// identity after opening so a replaced link cannot redirect the read.
	if !namePattern.MatchString(name) || !shaPattern.MatchString(checksum) {
		return false
	}
	limit := int64(MaxText)
	switch filepath.Ext(name) {
	case ".png":
		limit = MaxPNG
	case ".mp4":
		limit = MaxMP4
	}
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit {
		return false
	}
	f, err := dir.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return false
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, info.Size()+1))
	return err == nil && n == info.Size() && hex.EncodeToString(h.Sum(nil)) == checksum
}

// Reusing an output never bypasses validation of the inputs supplied by
// this approval. A job with an existing receipt must always be polled.
func (c Cache) reuse(ctx context.Context, dir *os.Root, r *Routine, i int, models *modelVersions) bool {
	s := &r.Steps[i]
	if s.Pending != nil || r.CacheScope == "" {
		return false
	}
	s.Cached = false
	s.CacheKey, s.CacheRevision = r.stepKey(i), ""
	if s.CacheKey == "" {
		return false
	}
	s.CacheRevision = models.revision(ctx, *r, i)
	hit, ok := c[s.CacheKey]
	if !ok || s.CacheRevision == "" || hit.revision != s.CacheRevision {
		return false
	}
	ext := map[string]string{"md": ".md", "shot": ".png", "video": ".mp4", "join": ".mp4"}[s.Tool]
	if ext == "" || filepath.Ext(hit.name) != ext || !verifiedOutput(dir, hit.name, hit.digest) {
		return false
	}
	if s.Sampling.UsesFrame() {
		if _, err := s.Reference.Read(dir); err != nil {
			return false
		}
	}
	for _, j := range s.Inputs {
		parent := r.Steps[j]
		if !verifiedOutput(dir, parent.Output, parent.Digest) {
			return false
		}
	}
	s.Output, s.Digest, s.Cached = hit.name, hit.digest, true
	return true
}

// The index is derived state. Ignore stale or inconsistent cache metadata
// on restart without discarding a valid job receipt or blocking the queue.
func (r *Routine) checkCache() {
	if r.CacheScope == "" {
		return
	}
	valid := r.Wired && shaPattern.MatchString(r.CacheScope) && r.Trigger != "daily" && r.Trigger != "review"
	seen := map[int]bool{}
	for i, s := range r.Steps {
		if s.CacheNode <= 0 || seen[s.CacheNode] || s.CacheKey != "" && r.stepKey(i) != s.CacheKey ||
			s.CacheRevision != "" && !shaPattern.MatchString(s.CacheRevision) ||
			s.Cached && (s.Output == "" || s.CacheKey == "" || s.CacheRevision == "") {
			valid = false
			break
		}
		seen[s.CacheNode] = true
	}
	if !valid {
		r.CacheScope = ""
		for i := range r.Steps {
			s := &r.Steps[i]
			s.CacheNode, s.CacheKey, s.CacheRevision, s.Cached = 0, "", "", false
		}
	}
}
