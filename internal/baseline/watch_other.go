//go:build !linux

package baseline

import (
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Native kqueue / ReadDirectoryChangesW events wake a coalesced sampler.
// A final independent snapshot is mandatory even if notifications coalesce.
func Watch(repo string, fp *Footprint, stop <-chan struct{}, started ...func()) bool {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return false
	}
	defer w.Close()
	sampler := NewSampler(repo)
	add := func(root string) error {
		return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(repo, path)
			if err != nil {
				return err
			}
			if rel == ".git" || sampler.skip.contains(filepath.ToSlash(rel)) {
				return filepath.SkipDir
			}
			return w.Add(path)
		})
	}
	if add(repo) != nil {
		return false
	}
	if len(started) > 0 && started[0] != nil {
		started[0]()
	}
	defer func() {
		if cur, err := CaptureBaseline(repo); err == nil {
			fp.Observe(cur)
		} else {
			fp.NoteOverflow()
		}
	}()
	var wake <-chan time.Time
	for {
		select {
		case <-stop:
			return true
		case _, ok := <-w.Errors:
			fp.NoteOverflow()
			if !ok {
				<-stop
				return true
			}
		case ev, ok := <-w.Events:
			if !ok {
				fp.NoteOverflow()
				<-stop
				return true
			}
			if ev.Has(fsnotify.Create) {
				if info, e := os.Lstat(ev.Name); e == nil && info.IsDir() {
					if add(ev.Name) != nil {
						fp.NoteOverflow()
					}
				}
			}
			if wake == nil {
				wake = time.After(75 * time.Millisecond)
			}
		case <-wake:
			wake = nil
			if fp.NeedsStepSample() {
				sampler.Observe(fp)
			}
		}
	}
}
