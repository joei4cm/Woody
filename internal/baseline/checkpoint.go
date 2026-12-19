package baseline

import (
	"errors"
	"maps"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Delta contains only the preimages needed to reconstruct an older tree.
// A nil value means the path was absent in that tree.
type Delta struct {
	ID    string
	Files map[string]*File
}

func validCheckpointPath(name string) bool {
	return utf8.ValidString(name) && filepath.IsLocal(name) && name != "." && filepath.ToSlash(filepath.Clean(name)) == name && !strings.ContainsRune(name, 0) && name != ".git" && !strings.HasPrefix(name, ".git/")
}

func ChangesSince(older, newer Baseline) (Delta, error) {
	d := Delta{older.ID, make(map[string]*File)}
	for _, name := range union(older.Files, newer.Files) {
		before, had := older.Files[name]
		after, has := newer.Files[name]
		if had && has && fileEqual(before, after) {
			continue
		}
		if !validCheckpointPath(name) || before.IsLink || after.IsLink {
			return Delta{}, errors.New("审查包含链接或不支持的路径，无法保存")
		}
		if had {
			d.Files[name] = &before
		} else {
			d.Files[name] = nil
		}
	}
	if err := d.validate(newer); err != nil {
		return Delta{}, err
	}
	return d, nil
}

// Rebuild never touches disk. Reject traversal and transitions through links
// or non-directories before a snapshot can participate in a later undo.
func (d Delta) Rebuild(newer Baseline) (Baseline, error) {
	if err := d.validate(newer); err != nil {
		return Baseline{}, err
	}
	files := maps.Clone(newer.Files)
	for name, f := range d.Files {
		if f == nil {
			delete(files, name)
		} else {
			files[name] = *f
		}
	}
	if fingerprint(files) != d.ID {
		return Baseline{}, errors.New("审查快照内容已损坏")
	}
	return Baseline{ID: d.ID, Root: newer.Root, Files: files}, nil
}

func (d Delta) validate(newer Baseline) error {
	invalid := errors.New("审查快照不完整或文件路径无效")
	for name, f := range d.Files {
		if !validCheckpointPath(name) || newer.Files[name].IsLink {
			return invalid
		}
		for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
			if _, exists := newer.Files[filepath.ToSlash(dir)]; exists {
				return invalid
			}
			if _, exists := d.Files[filepath.ToSlash(dir)]; exists {
				return invalid
			}
		}
		if f != nil && (f.IsLink || f.Symlink != "" || f.Mode & ^uint32(0777) != 0) {
			return invalid
		}
	}
	return nil
}
