// Package baseline fingerprints a worktree and restores it.
//
// The fingerprint is the whole tree at one moment, including untracked
// files and excluding .git and ignored build caches. Revert puts back only the paths a task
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
	return captureTree(root, generated(root), nil)
}

func captureTree(root string, skip exclusions, s *Sampler) (Baseline, error) {
	files := map[string]File{}
	var next map[string]sample
	if s != nil {
		next = make(map[string]sample, len(s.previous))
	}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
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
		if rel == ".git" || d.IsDir() && skip[rel] {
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
		var info os.FileInfo
		if s != nil {
			info, err = d.Info()
			if err != nil {
				return err
			}
			if old, ok := s.previous[rel]; ok && old.info.Size() == info.Size() && old.info.ModTime() == info.ModTime() && old.info.Mode() == info.Mode() && os.SameFile(old.info, info) {
				next[rel] = old
				files[rel] = old.file
				return nil
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[rel] = File{Mode: uint32(d.Type().Perm()), Content: data}
		if s != nil {
			next[rel] = sample{info, files[rel]}
		}
		return nil
	})
	if err != nil {
		return Baseline{}, err
	}
	if s != nil {
		s.previous = next
		return Baseline{Root: root, Files: files}, nil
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

// mergeNames adds the keys of files to names, keeping the slice sorted
// and free of duplicates.
func mergeNames(names []string, files map[string]File) []string {
	seen := map[string]struct{}{}
	for _, name := range names {
		seen[name] = struct{}{}
	}
	for name := range files {
		seen[name] = struct{}{}
	}
	merged := make([]string, 0, len(seen))
	for name := range seen {
		merged = append(merged, name)
	}
	sort.Strings(merged)
	return merged
}

// Report describes a restore.
type Report struct {
	// ConflictFiles are task-touched paths that were changed again after
	// the exit snapshot, so the user's edit and the undo cannot be
	// separated. They are left exactly as they are for review.
	ConflictFiles []string
	// TouchedFiles are the task's own paths restore acted on: they were
	// part of the task's footprint and differed from the baseline when
	// restore began.
	TouchedFiles []string
	// PreservedFiles differ from the baseline but were never touched by
	// the task. They are the user's edits and are left alone.
	PreservedFiles []string
	// Restored is true when no conflict was reported and every
	// TouchedFile matches the baseline afterwards.
	Restored bool
}

// Restore puts root back to base. exit is the tree observed when the
// agent stopped, so the paths the task touched are the ones exit and
// base disagree on. Only those are put back, and only when their bytes
// still match exit; a touched path that matches neither exit nor base
// was edited again afterwards and is reported instead of overwritten.
// Paths the task never touched are left alone even when they differ
// from base: those changes are the user's. A nil exit means the task's
// footprint is unknown; every path that differs from the baseline is
// put back and no conflict can be detected.
func Restore(root string, base Baseline, exit *Baseline) (Report, error) {
	return RestoreKeeping(root, base, exit, nil)
}

// RestoreKeeping is Restore, and it also refuses to write paths in clashes.
// A clash was recorded while the agent ran, before the bytes were compared,
// so the path is a conflict even when the exit snapshot never owned it.
// Clash paths are not written. A clash path that already matches the
// baseline is not reported.
func RestoreKeeping(root string, base Baseline, exit *Baseline, clashes []string) (Report, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return Report{}, err
	}
	cur, err := CaptureBaseline(root)
	if err != nil {
		return Report{}, err
	}
	blocked := map[string]struct{}{}
	for _, name := range clashes {
		blocked[name] = struct{}{}
	}
	var rep Report
	names := union(base.Files, cur.Files)
	if exit != nil {
		names = mergeNames(names, exit.Files)
	}
	for _, name := range names {
		bf, bok := base.Files[name]
		cf, cok := cur.Files[name]
		if bok && cok && fileEqual(bf, cf) {
			continue
		}
		if _, clash := blocked[name]; clash {
			rep.ConflictFiles = append(rep.ConflictFiles, name)
			continue
		}
		if exit != nil {
			ef, eok := exit.Files[name]
			curMatchesExit := eok && cok && fileEqual(ef, cf) || !eok && !cok
			exitMatchesBase := bok && eok && fileEqual(bf, ef) || !bok && !eok
			if exitMatchesBase {
				// Never part of the task's footprint: the change is
				// the user's, wherever it was made.
				rep.PreservedFiles = append(rep.PreservedFiles, name)
				continue
			}
			if !curMatchesExit {
				// The task touched it and it changed again afterwards.
				rep.ConflictFiles = append(rep.ConflictFiles, name)
				continue
			}
		}
		if !cok {
			// An ignore rule or directory type could have changed since capture.
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); !os.IsNotExist(err) {
				rep.ConflictFiles = append(rep.ConflictFiles, name)
				continue
			}
		}
		rep.TouchedFiles = append(rep.TouchedFiles, name)
		if err := restoreOne(root, name, bf, bok); err != nil {
			return rep, err
		}
	}
	rep.Restored = settledOnBase(root, base, rep)
	if rep.ConflictFiles == nil {
		rep.ConflictFiles = []string{}
	}
	if rep.TouchedFiles == nil {
		rep.TouchedFiles = []string{}
	}
	if rep.PreservedFiles == nil {
		rep.PreservedFiles = []string{}
	}
	return rep, nil
}

// settledOnBase reports whether the restore has nothing left to answer
// for: no conflict, and every path it acted on now matches the baseline.
// Paths outside the task's footprint are not checked; they belong to the
// user and may differ.
func settledOnBase(root string, base Baseline, rep Report) bool {
	if len(rep.ConflictFiles) > 0 {
		return false
	}
	cur, err := CaptureBaseline(root)
	if err != nil {
		return false
	}
	for _, name := range rep.TouchedFiles {
		bf, bok := base.Files[name]
		cf, cok := cur.Files[name]
		if !bok && !cok {
			continue
		}
		if !bok || !cok || !fileEqual(bf, cf) {
			return false
		}
	}
	return true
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
	return DiffSnapshots(base, cur)
}

// DiffSnapshots compares immutable snapshots without re-reading the worktree.
func DiffSnapshots(base, cur Baseline) (text string, files []string, err error) {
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
