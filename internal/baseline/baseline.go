// Package baseline fingerprints a worktree and restores it.
//
// The fingerprint is the whole tree at one moment, including untracked
// files and excluding .git. Revert puts back only the paths a task
// changed; a file the user also changed after that snapshot, so the two
// edits cannot be separated, is left in place and reported.
package baseline

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// File is one path in a baseline. Directories are not stored; a symlink
// stores its target instead of the file it points at.
type File struct {
	Mode    uint32
	Content []byte
	Symlink string
	IsLink  bool
}

// Baseline is the fingerprint of a worktree.
type Baseline struct {
	ID    string
	Root  string
	Files map[string]File
}

// CaptureBaseline walks root and returns its fingerprint. root must be a
// directory. The walk skips the .git directory and does not follow
// symlinked directories.
func CaptureBaseline(root string) (Baseline, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return Baseline{}, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return Baseline{}, err
	}
	if !info.IsDir() {
		return Baseline{}, fmt.Errorf("baseline: %s is not a directory", root)
	}
	files := map[string]File{}
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == ".git" || strings.HasPrefix(rel, ".git/") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			files[rel] = File{Mode: uint32(d.Type()), Symlink: target, IsLink: true}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[rel] = File{Mode: uint32(d.Type().Perm()), Content: data}
		return nil
	})
	if err != nil {
		return Baseline{}, err
	}
	return Baseline{ID: fingerprint(files), Root: root, Files: files}, nil
}

func fingerprint(files map[string]File) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, name := range names {
		f := files[name]
		fmt.Fprintf(h, "%s\x00%o\x00", name, f.Mode)
		if f.IsLink {
			fmt.Fprintf(h, "link\x00%s\x00", f.Symlink)
			continue
		}
		h.Write(f.Content)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// BaselineEqual reports whether root still matches b. report is empty when
// it does, and a line per differing path when it does not.
func BaselineEqual(root string, b Baseline) (bool, string) {
	cur, err := CaptureBaseline(root)
	if err != nil {
		return false, err.Error()
	}
	if cur.ID == b.ID {
		return true, ""
	}
	return false, diffReport(b.Files, cur.Files)
}

func diffReport(base, cur map[string]File) string {
	names := union(base, cur)
	var lines []string
	for _, name := range names {
		bf, bok := base[name]
		cf, cok := cur[name]
		switch {
		case bok && !cok:
			lines = append(lines, name+": missing")
		case !bok && cok:
			lines = append(lines, name+": unexpected")
		case !fileEqual(bf, cf):
			lines = append(lines, name+": content differs")
		}
	}
	return strings.Join(lines, "\n")
}

func fileEqual(a, b File) bool {
	if a.IsLink != b.IsLink || a.Mode != b.Mode {
		return false
	}
	if a.IsLink {
		return a.Symlink == b.Symlink
	}
	return bytes.Equal(a.Content, b.Content)
}

func union(a, b map[string]File) []string {
	seen := map[string]struct{}{}
	for name := range a {
		seen[name] = struct{}{}
	}
	for name := range b {
		seen[name] = struct{}{}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Report describes a restore.
type Report struct {
	// ConflictFiles could not be separated from an edit made after the
	// exit snapshot. They are left as they are.
	ConflictFiles []string
	// TouchedFiles differed from the baseline when restore began.
	TouchedFiles []string
	// Restored is true when the tree matches the baseline afterwards.
	Restored bool
}

// Restore puts root back to base. exit is the tree observed when the
// agent stopped; a path whose bytes now match neither exit nor base was
// edited again and is reported instead of overwritten. A nil exit restores
// every difference.
func Restore(root string, base Baseline, exit *Baseline) (Report, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return Report{}, err
	}
	cur, err := CaptureBaseline(root)
	if err != nil {
		return Report{}, err
	}
	var rep Report
	names := union(base.Files, cur.Files)
	for _, name := range names {
		bf, bok := base.Files[name]
		cf, cok := cur.Files[name]
		if bok && cok && fileEqual(bf, cf) {
			continue
		}
		rep.TouchedFiles = append(rep.TouchedFiles, name)
		if exit != nil {
			ef, eok := exit.Files[name]
			exitSame := eok && cok && fileEqual(ef, cf) || !eok && !cok
			baseSame := bok && cok && fileEqual(bf, cf) || !bok && !cok
			if !exitSame && !baseSame {
				rep.ConflictFiles = append(rep.ConflictFiles, name)
				continue
			}
		}
		if err := restoreOne(root, name, bf, bok); err != nil {
			return rep, err
		}
	}
	eq, _ := BaselineEqual(root, base)
	rep.Restored = eq
	if rep.ConflictFiles == nil {
		rep.ConflictFiles = []string{}
	}
	if rep.TouchedFiles == nil {
		rep.TouchedFiles = []string{}
	}
	return rep, nil
}

func restoreOne(root, rel string, f File, exists bool) error {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if !exists {
		if err := os.Remove(abs); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	if f.IsLink {
		_ = os.Remove(abs)
		return os.Symlink(f.Symlink, abs)
	}
	mode := os.FileMode(f.Mode)
	if mode == 0 {
		mode = 0o644
	}
	return os.WriteFile(abs, f.Content, mode)
}

// UnifiedDiff is the combined unified diff of root against base. files is
// the sorted list of paths that differ.
func UnifiedDiff(root string, base Baseline) (text string, files []string, err error) {
	cur, err := CaptureBaseline(root)
	if err != nil {
		return "", nil, err
	}
	names := union(base.Files, cur.Files)
	var b strings.Builder
	for _, name := range names {
		bf, bok := base.Files[name]
		cf, cok := cur.Files[name]
		if bok && cok && fileEqual(bf, cf) {
			continue
		}
		if bf.IsLink || cf.IsLink {
			files = append(files, name)
			fmt.Fprintf(&b, "diff --git a/%s b/%s\n", name, name)
			fmt.Fprintf(&b, "symlink %q -> %q\n", bf.Symlink, cf.Symlink)
			continue
		}
		files = append(files, name)
		oldb, newb := []byte{}, []byte{}
		if bok {
			oldb = bf.Content
		}
		if cok {
			newb = cf.Content
		}
		chunk, err := unified(name, oldb, newb)
		if err != nil {
			return "", files, err
		}
		b.WriteString(chunk)
		if !strings.HasSuffix(chunk, "\n") && chunk != "" {
			b.WriteByte('\n')
		}
	}
	if files == nil {
		files = []string{}
	}
	return b.String(), files, nil
}

func unified(name string, oldB, newB []byte) (string, error) {
	dir, err := os.MkdirTemp("", "woody-diff")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	oldPath := filepath.Join(dir, "old")
	newPath := filepath.Join(dir, "new")
	if err := os.WriteFile(oldPath, oldB, 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(newPath, newB, 0o644); err != nil {
		return "", err
	}
	cmd := exec.Command("diff", "-u", "--label", "a/"+name, "--label", "b/"+name, oldPath, newPath)
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return string(out), nil
		}
		if len(out) == 0 {
			return "", fmt.Errorf("diff %s: %w", name, err)
		}
	}
	return string(out), nil
}
