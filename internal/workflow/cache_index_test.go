package workflow

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func cachedDocument(t *testing.T, dir *os.Root, text string) Routine {
	t.Helper()
	g := Canvas{}
	id := g.Add("md")
	g.Node(id).Text = text
	r, _, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}
	r.BindCache("family", []int{101})
	r.CacheOwner = digest([]byte("owner"))
	r.State, r.Created = Running, time.Now()
	if err = Run(t.Context(), dir, &r, nil, func(Routine) error { return nil }); err != nil {
		t.Fatal(err)
	}
	r.Finish(time.Now())
	return r
}

func TestCacheIndexBoundaries(t *testing.T) {
	out := versionRoot(t, t.TempDir())
	storage := versionRoot(t, t.TempDir())
	var idx CacheIndex
	first := cachedDocument(t, out, "private first version")
	idx.Record(out, first)
	initial := idx
	var total int64 = int64(len(first.Steps[0].Text))
	for n := range 6 {
		next := cachedDocument(t, out, fmt.Sprintf("private edit number %d", n))
		total += int64(len(next.Steps[0].Text))
		var delta CacheIndex
		if !delta.Record(out, next) || !idx.Merge(delta) {
			t.Fatal("delta not admitted")
		}
	}
	if err := idx.Save(storage); err != nil {
		t.Fatal(err)
	}
	data, err := storage.ReadFile(cacheFile)
	if err != nil || bytes.Contains(data, []byte("private")) {
		t.Fatal("index exposed prompt", err)
	}
	restored, err := LoadCacheIndex(storage)
	if err != nil {
		t.Fatal(err)
	}
	owner, scope := first.CacheOwner, first.CacheScope
	preview := func(source CacheIndex) CacheResult { return source.Lookup(scope, []string{owner}).Preview(first)[0] }
	p := preview(restored)
	if !p.Hit || p.Name != first.Steps[0].Output || p.Bytes != total || len(p.History) != 4 || p.History[0].Name != p.Name || p.History[1].Digest != digest([]byte("private edit number 5")) {
		t.Fatal("wrong exact-first ordering, retention or byte budget")
	}
	p.History[0].Blocks[0][0] ^= 1
	if preview(restored).Blocks[0] != sha256.Sum256([]byte(first.Steps[0].Text)) {
		t.Fatal("block hashes aliased mutable view")
	}
	if len(preview(initial).History) != 1 {
		t.Fatal("merge mutated previous readers")
	}
	if n, b := restored.Stats([]string{owner}); n != 7 || b != total {
		t.Fatal("wrong ownership accounting", n, b)
	}
	if n, _ := restored.Stats(nil); n != 0 {
		t.Fatal("empty allowlist returned records")
	}
	guest := first
	guest.Steps = append([]Step(nil), first.Steps...)
	guest.CacheOwner = digest([]byte("guest"))
	shared := restored.Lookup(scope, []string{guest.CacheOwner, owner})
	if got := shared.Preview(guest)[0]; !got.Hit || got.Owner != owner || got.Bytes != int64(len(guest.Steps[0].Text)) || len(got.History) != 1 || got.History[0].Reason != "hit" {
		t.Fatal("cross-owner history leak")
	}
	if got := shared.Preview(first)[0]; got.Hit || len(got.History) > 0 {
		t.Fatal("replayed another owner's snapshot")
	}
	guest.Steps[0].Text = "new guess"
	if got := shared.Preview(guest)[0]; got.Hit || got.Bytes != 0 || got.Reason != "cold" || len(got.History) > 0 {
		t.Fatal("foreign history or diagnostic exposed")
	}
	if !restored.Remove(p.Name) || restored.Remove(p.Name) {
		t.Fatal("tombstone")
	}
	if gone := preview(restored); gone.Hit || gone.Reason != "missing" || gone.Bytes != total-int64(len(first.Steps[0].Text)) {
		t.Fatal("deletion not explained")
	}
	guest.Steps[0].Text = first.Steps[0].Text
	if got := restored.Lookup(scope, []string{guest.CacheOwner, owner}).Preview(guest)[0]; got.Reason != "cold" || len(got.History) > 0 {
		t.Fatal("foreign tombstone leaked")
	}
	if restored.Clear(owner) != 7 || preview(restored).Hit || !preview(idx).Hit {
		t.Fatal("clearing index crossed snapshots")
	}
	if _, err := Read(out, p.Name); err != nil {
		t.Fatal("clearing index removed user media")
	}
}

func TestCacheIndexCorruption(t *testing.T) {
	dir := versionRoot(t, t.TempDir())
	idx, err := LoadCacheIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := cachedDocument(t, dir, "retained")
	if !idx.Record(dir, r) || idx.Save(dir) != nil {
		t.Fatal("initial index")
	}
	data, _ := dir.ReadFile(cacheFile)
	if err := dir.WriteFile(cacheFile, bytes.Replace(data, []byte(r.Steps[0].Digest), []byte(strings.Repeat("0", 64)), 1), 0600); err != nil {
		t.Fatal(err)
	}
	assertInvalid := func() {
		t.Helper()
		bad, err := LoadCacheIndex(dir)
		if err == nil || len(bad.entries) != 0 {
			t.Fatal("bad index accepted")
		}
	}
	assertInvalid()
	malicious := idx
	malicious.entries = []cacheEntry{idx.entries[0]}
	malicious.entries[0].Name = "../" + r.Steps[0].Output
	if err := malicious.Save(dir); err != nil {
		t.Fatal(err)
	}
	assertInvalid()
	if err := dir.Remove(cacheFile); err != nil {
		t.Fatal(err)
	}
	if err := dir.WriteFile("target", data, 0600); err != nil {
		t.Fatal(err)
	}
	if os.Symlink(filepath.Join(dir.Name(), "target"), filepath.Join(dir.Name(), cacheFile)) == nil {
		assertInvalid()
	}
	if err := idx.Save(dir); err != nil {
		t.Fatal("could not repair index", err)
	}
	if _, err := LoadCacheIndex(dir); err != nil {
		t.Fatal(err)
	}
}

func TestCacheIndexLimitsAndBlocks(t *testing.T) {
	dir := versionRoot(t, t.TempDir())
	var updates CacheIndex
	for n := range maxCacheEntries + 2 {
		updates.entries = append(updates.entries, cacheEntry{Name: fmt.Sprint(n), Bytes: 1})
	}
	var idx CacheIndex
	idx.Merge(updates)
	if len(idx.entries) != maxCacheEntries || idx.entries[0].Name != "0" {
		t.Fatal("entry budget")
	}
	for i := range updates.entries {
		updates.entries[i].Bytes = MaxMP4
	}
	idx.Merge(updates)
	if len(idx.entries) != maxCacheBytes/MaxMP4 {
		t.Fatal("byte budget")
	}
	data := bytes.Repeat([]byte{7}, 2*cacheBlock+1)
	name := filename(".mp4")
	if err := dir.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	size, blocks, why := inspectOutput(dir, name, digest(data), true)
	if why != "" || size != int64(len(data)) || len(blocks) != 3 || blocks[2] != sha256.Sum256(data[2*cacheBlock:]) {
		t.Fatal("bad transport block manifest")
	}
	b, err := json.Marshal(Step{CacheResult: CacheResult{Reason: "changed", Blocks: blocks, History: []CacheResult{{Name: "not in journal"}}}})
	if err != nil || bytes.Contains(b, []byte("Blocks")) || bytes.Contains(b, []byte("History")) {
		t.Fatal("manifest in journal")
	}
}

func TestCacheIndexMissReasons(t *testing.T) {
	g := canvasSample()
	r, _, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}
	r.BindCache("room", []int{1, 2, 3, 4, 5})
	r.CacheOwner = r.CacheScope
	var idx CacheIndex
	for i := range r.Steps {
		s := &r.Steps[i]
		s.CacheKey = r.stepKey(i)
		s.CacheRevision = digest([]byte("verified"))
		s.Digest = digest([]byte("output"))
		e := describeCache(r, i)
		e.Digest, e.Name = s.Digest, filename(cacheExt(s.Tool))
		idx.entries = append(idx.entries, e)
	}
	c := idx.Lookup(r.CacheScope, []string{r.CacheOwner})
	check := func(reason string) {
		t.Helper()
		p := c.Preview(r)
		if p[0].Reason != reason || p[2].Reason != "upstream" || !p[3].Hit || p[4].Reason != "upstream" {
			t.Fatal(reason, p[0].Reason, p[2].Reason, p[3].Reason, p[4].Reason)
		}
	}
	prev := r.Steps[0]
	r.Steps[0].Text = "changed"
	check("prompt")
	r.Steps[0] = prev
	r.Steps[0].Sampling.CFG = 5
	check("parameters")
	r.Steps[0] = prev
	r.Steps[0].Sampling.LoRA = "paint.safetensors"
	check("model")
	r.Steps[0] = prev
	r.Steps[0].Reference.Digest = digest([]byte("reference"))
	check("reference")
}

func TestCacheIndexCalendarIsHistoryOnly(t *testing.T) {
	dir := versionRoot(t, t.TempDir())
	r := Routine{State: Running, Wired: true, Steps: []Step{{Idea: Idea{Tool: "ics", Text: "2029-08-11 09:00-10:00 Test"}}}}
	r.BindCache("daily", []int{4})
	r.CacheOwner = r.CacheScope
	if err := Run(t.Context(), dir, &r, nil, func(Routine) error { return nil }); err != nil {
		t.Fatal(err)
	}
	r.Finish(time.Now())
	var idx CacheIndex
	if !idx.Record(dir, r) {
		t.Fatal("no calendar history")
	}
	p := idx.Lookup(r.CacheScope, []string{r.CacheOwner}).Preview(r)[0]
	if p.Hit || len(p.History) != 1 || p.Reason != "disabled" {
		t.Fatal("calendar export incorrectly reusable")
	}
}

func TestCacheIndexRecomputationReason(t *testing.T) {
	dir := versionRoot(t, t.TempDir())
	r := cachedDocument(t, dir, "replacement")
	r.Steps[0].CacheResult.Reason = "changed"
	var idx CacheIndex
	if !idx.Record(dir, r) {
		t.Fatal("record")
	}
	view := func() CacheResult { return idx.Lookup(r.CacheScope, []string{r.CacheOwner}).Preview(r)[0] }
	r.Steps[0].CacheResult.Reason = "hit"
	var delta CacheIndex
	if !delta.Record(dir, r) || !idx.Merge(delta) {
		t.Fatal("refresh")
	}
	if p := view(); len(p.History) != 1 || p.History[0].Reason != "changed" || p.Reason != "hit" {
		t.Fatal("reused output lost its original reason")
	}
	if idx.Invalidate(r.Steps[0].Output, "nonsense") || !idx.Invalidate(r.Steps[0].Output, "changed") {
		t.Fatal("invalidation")
	}
	if err := idx.Save(dir); err != nil {
		t.Fatal(err)
	}
	var err error
	idx, err = LoadCacheIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := view(); p.Hit || p.Reason != "changed" || len(p.History) > 0 || p.Bytes != 0 {
		t.Fatal("damaged output advertised")
	}
}
