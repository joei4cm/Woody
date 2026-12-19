//go:build linux

package baseline

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

// Watch follows repo with inotify until stop is closed. It counts each
// close-after-write, rename onto or away from the path, and delete as one
// disk write, and it skips .git. A create is watched so a new directory is
// followed, and is not itself a second write: the close that finishes the
// create is the write.
//
// IN_MODIFY is in the mask as a separator only, and is never counted as a
// write: a write() lands before its close(), so two writes of one file
// queue modify, close, modify, close. The kernel merges only adjacent
// identical unread events, and no two of those are adjacent, so both
// closes survive even when nothing is read between them. Without
// IN_MODIFY the two closes are adjacent and the second is merged away.
// The read blocks until the kernel has an event. Watch reports false when
// inotify cannot be started; the caller then polls.
func Watch(repo string, fp *Footprint, stop <-chan struct{}, started ...func()) bool {
	repo, err := filepath.Abs(repo)
	if err != nil {
		return false
	}
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		return false
	}
	wakeR, wakeW, err := os.Pipe()
	if err != nil {
		syscall.Close(fd)
		return false
	}
	samples := NewSampler(repo)
	wds := map[int32]string{}
	if err := addTree(fd, repo, repo, wds, samples.skip); err != nil || len(wds) == 0 {
		wakeR.Close()
		wakeW.Close()
		syscall.Close(fd)
		return false
	}
	buf := make([]byte, 64*1024)
	var drainMu sync.Mutex
	drain := func() {
		drainMu.Lock()
		defer drainMu.Unlock()
		drainEvents(fd, buf, repo, wds, fp)
	}
	fp.SetFlush(drain)
	changes := make(chan struct{}, 1)
	ready := make(chan struct{})
	var sampler sync.WaitGroup
	sampler.Add(1)
	go func() {
		defer sampler.Done()
		<-ready

		for {
			select {
			case <-stop:
				observeRepo(repo, fp)
				return
			case <-changes:
				// Traced writers already have per-path events. Only untraced
				// workers need an intermediate sample for step attribution.
				if fp.NeedsStepSample() {
					samples.Observe(fp)
				}
			}
		}
	}()
	go func() {
		<-ready
		<-stop
		wakeW.Write([]byte{1})
	}()
	close(ready)
	if len(started) > 0 && started[0] != nil {
		started[0]()
	}
	defer func() {
		fp.SetFlush(nil)
		wakeR.Close()
		wakeW.Close()
		syscall.Close(fd)
	}()
	for {
		poll := []unix.PollFd{
			{Fd: int32(fd), Events: unix.POLLIN},
			{Fd: int32(wakeR.Fd()), Events: unix.POLLIN},
		}
		_, err := unix.Poll(poll, -1)
		if err != nil && err != syscall.EINTR {
			continue
		}
		if poll[1].Revents&unix.POLLIN != 0 {
			drain()
			sampler.Wait()
			return true
		}
		if poll[0].Revents&(unix.POLLIN|unix.POLLERR|unix.POLLHUP) != 0 {
			drain()
			select {
			case changes <- struct{}{}:
			default:
			}
		}
	}
}

// IN_MODIFY and a bare IN_CREATE are separators: they break up adjacent
// identical events so nothing coalesces, but only the close, the rename,
// and the delete say a write finished.
const inotifyMask = syscall.IN_CLOSE_WRITE | syscall.IN_MODIFY | syscall.IN_MOVED_TO | syscall.IN_MOVED_FROM | syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_ISDIR

func addTree(fd int, repo, dir string, wds map[int32]string, skip exclusions) error {
	return filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(repo, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == ".git" || skip.contains(rel) {
			return filepath.SkipDir
		}
		wd, err := syscall.InotifyAddWatch(fd, path, inotifyMask)
		if err != nil {
			wd, err = syscall.InotifyAddWatch(fd, path, inotifyMask&^syscall.IN_ISDIR)
		}
		if err != nil {
			return err
		}
		if rel == "." {
			rel = ""
		}
		wds[int32(wd)] = rel
		return nil
	})
}

func drainEvents(fd int, buf []byte, repo string, wds map[int32]string, fp *Footprint) {
	for {
		n, err := syscall.Read(fd, buf)
		if n <= 0 || err != nil {
			return
		}
		for off := 0; off+syscall.SizeofInotifyEvent <= n; {
			wd := int32(binary.LittleEndian.Uint32(buf[off : off+4]))
			mask := binary.LittleEndian.Uint32(buf[off+4 : off+8])
			length := int(binary.LittleEndian.Uint32(buf[off+12 : off+16]))
			total := syscall.SizeofInotifyEvent + length
			if length < 0 || off+total > n {
				return
			}
			name := string(bytes.TrimRight(buf[off+syscall.SizeofInotifyEvent:off+total], "\x00"))
			off += total
			handleEvent(syscall.InotifyEvent{Wd: wd, Mask: mask}, name, fd, repo, wds, fp)
		}
	}
}

func handleEvent(ev syscall.InotifyEvent, name string, fd int, repo string, wds map[int32]string, fp *Footprint) {
	if ev.Mask&syscall.IN_Q_OVERFLOW != 0 {
		fp.NoteOverflow()
		return
	}
	if name == "" {
		return
	}
	dir := wds[ev.Wd]
	rel := name
	if dir != "" {
		rel = dir + "/" + name
	}
	if ev.Mask&syscall.IN_ISDIR != 0 {
		if ev.Mask&syscall.IN_CREATE != 0 {
			full := filepath.Join(repo, filepath.FromSlash(rel))
			_ = addTree(fd, repo, full, wds, nil)
		}
		return
	}
	const writeBits = syscall.IN_CLOSE_WRITE | syscall.IN_MOVED_TO | syscall.IN_MOVED_FROM | syscall.IN_DELETE
	if ev.Mask&writeBits == 0 {
		return
	}
	// The event says the write finished; the snapshot is best effort. A
	// rename away or a delete leaves nothing to read.
	var file []byte
	if ev.Mask&(syscall.IN_MOVED_FROM|syscall.IN_DELETE) == 0 {
		file, _ = os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
	}
	fp.RecordDiskWrite(rel, file)
}

func observeRepo(repo string, fp *Footprint) {
	cur, err := CaptureBaseline(repo)
	if err != nil {
		return
	}
	fp.Observe(cur)
}
