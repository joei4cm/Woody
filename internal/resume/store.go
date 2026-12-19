// Package resume stores a bounded, authenticated checkpoint outside the repo.
// Keys are supplied by the pairing layer. No credential is part of a snapshot.
package resume

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
)

const limit = 16 << 20

var ErrStore = errors.New("无法保存接续进度")

type Store struct {
	dir, name string
	aead      cipher.AEAD
}

func New(dir, scope string, secret []byte) (*Store, error) {
	if dir == "" || scope == "" || len(secret) < 24 {
		return nil, ErrStore
	}
	key, err := hkdf.Key(sha256.New, secret, nil, "woody/continuity/v1/"+scope, 32)
	if err != nil {
		return nil, ErrStore
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrStore
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, ErrStore
	}
	sum := sha256.Sum256(key)
	return &Store{dir: dir, name: hex.EncodeToString(sum[:16]) + ".sealed", aead: aead}, nil
}

func (s *Store) root() (*os.Root, error) {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return nil, err
	}
	stat, err := os.Lstat(s.dir)
	if err != nil || !stat.IsDir() {
		return nil, ErrStore
	}
	return os.OpenRoot(s.dir)
}

func (s *Store) Load(dst any) error {
	root, err := s.root()
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(s.name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > limit+64 {
		return ErrStore
	}
	f, err := root.Open(s.name)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+65))
	if err != nil || len(data) > limit+64 {
		return ErrStore
	}
	b, err := s.aead.Open(nil, nil, data, []byte(s.name))
	if err != nil || json.Unmarshal(b, dst) != nil {
		return ErrStore
	}
	return nil
}

func (s *Store) Save(src any) error {
	b, err := json.Marshal(src)
	if err != nil || len(b) > limit {
		return ErrStore
	}
	data := s.aead.Seal(nil, nil, b, []byte(s.name))
	root, err := s.root()
	if err != nil {
		return err
	}
	defer root.Close()
	sum := sha256.Sum256(data)
	tmp := "save-" + hex.EncodeToString(sum[:16])
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = root.Rename(tmp, s.name); err != nil {
		return err
	}
	if dir, e := root.Open("."); e == nil {
		_ = dir.Sync()
		dir.Close()
	}
	return nil
}

func (s *Store) Drop() error {
	root, err := s.root()
	if err != nil {
		return err
	}
	defer root.Close()
	err = root.Remove(s.name)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
