package fleet

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"woody/internal/link"
)

func TestResumeAndVerify(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	data := bytes.Repeat([]byte{0, 7, 6, 255}, link.ChunkSize+33)
	a := link.Describe(data, "asset.bin")
	if n, e := s.Append("task", a, 0, data[:link.ChunkSize]); n != link.ChunkSize || e != nil {
		t.Fatal(n, e)
	}
	if _, e = s.Get(a); e == nil {
		t.Fatal("published partial bytes")
	}
	if n, e := s.Append("other", a, 0, nil); n != 0 || e != nil {
		t.Fatal("resumed wrong owner")
	}
	s, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	n, e := s.Append("task", a, 0, nil)
	if n != link.ChunkSize || e != nil {
		t.Fatal(n, e)
	}
	for n < len(data) {
		n, e = s.Append("task", a, n, data[n:min(len(data), n+link.ChunkSize)])
		if e != nil {
			t.Fatal(e)
		}
	}
	if b, e := s.Get(a); e != nil || !bytes.Equal(b, data) {
		t.Fatal(e)
	}
	before := s.Size()
	if _, e = s.Put(data, "other.bin"); e != nil || before != s.Size() {
		t.Fatal("failed dedup")
	}
	if e = s.Save("../bad", a); e == nil {
		t.Fatal("invalid name")
	}
	file := filepath.Join(dir, a.Digest+".blob")
	data[0] = 1
	if e = os.WriteFile(file, data, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Get(a); e == nil {
		t.Fatal("corrupt artifact")
	}
	past := time.Now().Add(-8 * 24 * time.Hour)
	if e = os.Chtimes(file, past, past); e != nil {
		t.Fatal(e)
	}
	s, e = Open(dir)
	if e != nil || s.Size() != 0 {
		t.Fatal("expired artifact retained")
	}
}
func TestRejectInvalidChunk(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	a := link.Describe([]byte("some data"), "a")
	if _, e = s.Append("bad", a, 0, []byte("corrupted")); e == nil || s.Size() != 0 {
		t.Fatal("corrupt data stored")
	}
	if _, e = s.Append("bad", a, -1, nil); e == nil {
		t.Fatal("negative offset")
	}
	capacity := filepath.Join(s.dir, "capacity.blob")
	if e = os.WriteFile(capacity, nil, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.Truncate(capacity, Quota); e != nil {
		t.Fatal(e)
	}
	s.size = Quota
	if _, e = s.Put([]byte("abc"), ""); e == nil {
		t.Fatal("quota exceeded")
	}
	old := time.Now().Add(-8 * 24 * time.Hour)
	if e = os.Chtimes(capacity, old, old); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Put([]byte("new"), ""); e != nil {
		t.Fatal("resident store could not reclaim space", e)
	}
}
