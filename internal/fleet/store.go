// Package fleet keeps project-scoped checkpoints and immutable Git artifacts
// outside the checkout. No phone token, provider secret or CLI config belongs here.
package fleet

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"woody/internal/link"
)

const Limit = 24 << 20
const Quota = 512 << 20

var ErrStore = errors.New("无法保存交接制品")
var digest = regexp.MustCompile("^[a-f0-9]{64}$")
var key = regexp.MustCompile("^[a-zA-Z0-9-]{1,100}$")

type Store struct {
	mu   sync.Mutex
	dir  string
	size int64
}

func Path(home, project string) string {
	return filepath.Join(home, "fleet", fmt.Sprintf("%x", sha256.Sum256([]byte(project))))
}
func Open(dir string) (*Store, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	stat, e := os.Lstat(dir)
	if e != nil || !stat.IsDir() {
		return nil, ErrStore
	}
	s := &Store{dir: dir}
	if err := s.collect(); err != nil {
		return nil, err
	}
	return s, nil
}

// A resident service may not reopen this directory for months. Reclaim
// expired artifacts on quota pressure as well as at startup.
func (s *Store) collect() error {
	dir := s.dir
	var size int64
	files, e := os.ReadDir(dir)
	if e != nil {
		return e
	}
	for _, f := range files {
		info, e := f.Info()
		if e != nil || !info.Mode().IsRegular() {
			return ErrStore
		}
		if f.Name() != "config.json" && time.Since(info.ModTime()) > 7*24*time.Hour {
			if os.Remove(filepath.Join(dir, f.Name())) == nil {
				continue
			}
		}
		if filepath.Ext(f.Name()) != ".json" {
			size += info.Size()
		}
	}
	s.size = size
	return nil
}
func (s *Store) fits(n int) bool {
	return s.size+int64(n) <= Quota || s.collect() == nil && s.size+int64(n) <= Quota
}
func (s *Store) Size() int64 { s.mu.Lock(); defer s.mu.Unlock(); return s.size }
func (s *Store) atomic(name string, p []byte) error {
	tmp := filepath.Join(s.dir, "tmp-"+rand.Text())
	f, e := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer os.Remove(tmp)
	if _, e = f.Write(p); e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	if e = os.Rename(tmp, filepath.Join(s.dir, name)); e != nil {
		return e
	}
	if d, err := os.Open(s.dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}
func (s *Store) Save(name string, x any) error {
	if !key.MatchString(name) {
		return ErrStore
	}
	p, e := json.Marshal(x)
	if e != nil || len(p) > 4<<20 {
		return ErrStore
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.atomic(name+".json", p)
}
func (s *Store) Load(name string, x any) error {
	if !key.MatchString(name) {
		return ErrStore
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, e := os.ReadFile(filepath.Join(s.dir, name+".json"))
	if e != nil {
		return e
	}
	if len(b) > 4<<20 {
		return ErrStore
	}
	return json.Unmarshal(b, x)
}
func (s *Store) Drop(name string) error {
	if !key.MatchString(name) {
		return ErrStore
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e := os.Remove(filepath.Join(s.dir, name+".json"))
	if os.IsNotExist(e) {
		return nil
	}
	return e
}
func check(a link.Artifact) bool {
	return a.Size > 0 && a.Size <= Limit && digest.MatchString(a.Digest)
}
func (s *Store) Put(data []byte, files string) (link.Artifact, error) {
	a := link.Describe(data, files)
	if len(data) == 0 {
		return a, nil
	}
	if !check(a) {
		return link.Artifact{}, ErrStore
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	name := a.Digest + ".blob"
	path := filepath.Join(s.dir, name)
	if st, e := os.Stat(path); e == nil && st.Size() == int64(a.Size) {
		if b, e := os.ReadFile(path); e == nil && bytes.Equal(data, b) {
			return a, os.Chtimes(path, time.Now(), time.Now())
		}
		return link.Artifact{}, ErrStore
	}
	if !s.fits(len(data)) || s.atomic(name, data) != nil {
		return link.Artifact{}, ErrStore
	}
	s.size += int64(len(data))
	return a, nil
}
func (s *Store) Get(a link.Artifact) ([]byte, error) {
	if a == (link.Artifact{}) {
		return nil, nil
	}
	if !check(a) {
		return nil, ErrStore
	}
	b, e := os.ReadFile(filepath.Join(s.dir, a.Digest+".blob"))
	if e != nil || link.Describe(b, a.Files) != a {
		return nil, ErrStore
	}
	return b, nil
}
func (s *Store) Read(a link.Artifact, offset int) ([]byte, error) {
	if !check(a) || offset < 0 || offset >= a.Size {
		return nil, ErrStore
	}
	f, e := os.Open(filepath.Join(s.dir, a.Digest+".blob"))
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b := make([]byte, min(link.ChunkSize, a.Size-offset))
	_, e = f.ReadAt(b, int64(offset))
	return b, e
}

// A probe returns the last durable offset. The temporary file is scoped by
// sender and task. Never grant access to an artifact by digest alone.
func (s *Store) Append(owner string, a link.Artifact, off int, b []byte) (int, error) {
	if !check(a) || off < 0 || off > a.Size || len(b) > 0 && len(b) != min(link.ChunkSize, a.Size-off) {
		return 0, ErrStore
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.dir, fmt.Sprintf("%x.part", sha256.Sum256([]byte(owner+a.Digest))))
	final := filepath.Join(s.dir, a.Digest+".blob")
	if st, e := os.Stat(final); e == nil && st.Size() == int64(a.Size) {
		return a.Size, os.Chtimes(final, time.Now(), time.Now())
	}
	f, e := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if e != nil {
		return 0, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return 0, e
	}
	n := int(st.Size())
	if n > a.Size {
		return 0, ErrStore
	}
	if len(b) > 0 {
		switch {
		case off == n:
			if !s.fits(len(b)) {
				return 0, ErrStore
			}
			if _, e = f.WriteAt(b, int64(off)); e != nil || f.Sync() != nil {
				_ = f.Truncate(int64(n))
				return 0, ErrStore
			}
			n += len(b)
			s.size += int64(len(b))
		case off+len(b) <= n:
			prev := make([]byte, len(b))
			if _, e = f.ReadAt(prev, int64(off)); e != nil || !bytes.Equal(prev, b) {
				return 0, ErrStore
			}
		default:
			return 0, ErrStore
		}
	}
	if n == a.Size {
		h := sha256.New()
		_, e = io.Copy(h, f)
		f.Close()
		if e != nil || hex.EncodeToString(h.Sum(nil)) != a.Digest {
			if os.Remove(path) == nil {
				s.size -= int64(n)
			}
			return 0, ErrStore
		}
		if e = os.Rename(path, final); e != nil {
			return 0, e
		}
	}
	return n, nil
}
