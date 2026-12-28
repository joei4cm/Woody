package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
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

// Keep the graph fingerprint separate from runtime model revisions, so
// preview estimates never read files or contact an engine on the UI thread.
func (r Routine) stepKey(i int) string {
	s := r.Steps[i]
	if r.CacheScope == "" || s.CacheNode <= 0 || s.Tool == "ics" {
		return "" // Calendar exports include a fresh generation timestamp.
	}
	model, aspect := s.Model, r.Aspect
	if s.Tool == "join" {
		// Rebuild older cuts whose MP4 timebase dropped the last frame duration.
		// All upstream render keys stay reusable.
		model = "woody-cut-cfr-v2"
	}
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
		inputs = append(inputs, r.cacheEdge(j))
	}
	data, err := json.Marshal([]any{r.CacheScope, s.CacheNode, s.Idea, s.Sampling, model, aspect, s.Reference.Digest, inputs})
	if err != nil {
		return ""
	}
	return digest(data)
}

// Stream both whole-file and transport block digests from one opened
// descriptor. Never follow a substituted link or read an unbounded file.
func inspectOutput(dir *os.Root, name, checksum string, manifest bool) (int64, [][32]byte, string) {
	if !namePattern.MatchString(name) || !shaPattern.MatchString(checksum) {
		return 0, nil, "changed"
	}
	info, err := dir.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil, "missing"
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > outputLimit(name) {
		return 0, nil, "changed"
	}
	f, err := dir.Open(name)
	if err != nil {
		return 0, nil, "missing"
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return 0, nil, "changed"
	}
	h := sha256.New()
	var blocks [][32]byte
	if manifest {
		buf := make([]byte, min(info.Size(), cacheBlock))
		for left := info.Size(); left > 0; {
			chunk := buf[:min(cacheBlock, left)]
			if _, err := io.ReadFull(f, chunk); err != nil {
				return 0, nil, "changed"
			}
			h.Write(chunk)
			blocks = append(blocks, sha256.Sum256(chunk))
			left -= int64(len(chunk))
		}
		if n, err := f.Read(buf[:1]); n != 0 || err != io.EOF {
			return 0, nil, "changed"
		}
	} else if n, err := io.Copy(h, io.LimitReader(f, info.Size()+1)); err != nil || n != info.Size() {
		return 0, nil, "changed"
	}
	if hex.EncodeToString(h.Sum(nil)) != checksum {
		return 0, nil, "changed"
	}
	return info.Size(), blocks, ""
}

// A job with an existing receipt must always be polled.
func (c Cache) reuse(ctx context.Context, dir *os.Root, r *Routine, i int, models *modelVersions) bool {
	s := &r.Steps[i]
	if s.Pending != nil || r.CacheScope == "" {
		return false
	}
	s.Cached = false
	s.CacheKey, s.CacheRevision = r.stepKey(i), ""
	hit, reason := c.resolve(*r, i)
	s.CacheResult = CacheResult{Reason: reason}
	if s.CacheKey == "" {
		return false
	}
	s.CacheRevision = models.revision(ctx, *r, i)
	if s.CacheRevision == "" {
		s.CacheResult.Reason = "unverified"
		return false
	}
	if reason != "hit" {
		return false
	}
	if hit.Revision != s.CacheRevision {
		s.CacheResult.Reason = "model"
		return false
	}
	size, _, problem := inspectOutput(dir, hit.Name, hit.Digest, false)
	if problem != "" {
		s.CacheResult.Reason = problem
		s.CacheResult.Invalidated = hit.Name
		return false
	}
	if s.Sampling.UsesFrame() {
		if _, err := s.Reference.Read(dir); err != nil {
			s.CacheResult.Reason = "reference"
			return false
		}
	}
	for _, j := range s.Inputs {
		parent := r.Steps[j]
		if _, _, problem := inspectOutput(dir, parent.Output, parent.Digest, false); problem != "" {
			s.CacheResult.Reason = "upstream"
			return false
		}
	}
	s.Output, s.Digest, s.Cached, s.Submitting = hit.Name, hit.Digest, true, false
	s.CacheResult = hit.result()
	s.CacheResult.Bytes = size
	s.CacheResult.Blocks = nil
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
		r.CacheScope, r.CacheOwner = "", ""
		for i := range r.Steps {
			s := &r.Steps[i]
			s.CacheNode, s.CacheKey, s.CacheRevision, s.Cached = 0, "", "", false
			s.CacheResult = CacheResult{}
		}
	}
}

// A trim changes how the join consumes a video. Editing it must never
// regenerate or charge for the original video.
func (r Routine) cacheEdge(j int) [2]string {
	parent := &r.Steps[j]
	key := parent.CacheKey
	if parent.Trim != (Trim{}) {
		if parent.Trim.Track == (Track{}) {
			key += "/trim/" + parent.Trim.String()
		} else {
			raw, _ := json.Marshal(parent.Trim)
			key += "/mix/" + digest(raw)
		}
	}
	return [2]string{key, parent.Digest}
}
