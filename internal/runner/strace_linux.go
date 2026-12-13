//go:build linux

package runner

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// straceCommand wraps bin in strace so the caller's note function hears each
// successful write inside dir. The trace goes to a temp file, never a pipe:
// a pipe makes the child block whenever the parser falls behind, and a
// parser stuck on a pipe can hang the whole run. A goroutine tails the file
// while the child works; finish waits for it to drain the rest, and the
// caller may read whatever it wants from the note calls only afterwards.
// ok is false when strace cannot be used; the caller then runs bin
// directly. activate is called after Start, finish after Wait, and abandon
// instead of activate when Start fails.
func straceCommand(ctx context.Context, bin string, args []string, dir string, note func(string)) (cmd *exec.Cmd, activate, finish, abandon func(), ok bool) {
	if note == nil || !straceReady() {
		return nil, nil, nil, nil, false
	}
	tf, err := os.CreateTemp("", "woody-strace-*.log")
	if err != nil {
		return nil, nil, nil, nil, false
	}
	path := tf.Name()
	argv := append([]string{
		"--seccomp-bpf", "-f", "-y", "-s", "256",
		"-o", path,
		// clone/clone3/fork/vfork let the parser tell threads (which share
		// one descriptor table) from forked children (which get a copy), so
		// a write through /proc/self/fd/N resolves to the right directory.
		"-e", "trace=openat,open,creat,rename,renameat,renameat2,unlink,unlinkat,truncate,clone,clone3,fork,vfork",
		"--", bin,
	}, args...)
	cmd = exec.CommandContext(ctx, "strace", argv...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	cmd.WaitDelay = 3 * time.Second
	// The tracee tree runs in its own process group, so a cancelled context
	// kills strace and the child together and leaves no orphans behind.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	var (
		stopOnce sync.Once
		stop     = make(chan struct{})
		parsed   = make(chan struct{})
	)
	stopParsing := func() { stopOnce.Do(func() { close(stop) }) }
	abandon = func() {
		stopParsing()
		tf.Close()
		os.Remove(path)
	}
	activate = func() {
		go func() {
			defer close(parsed)
			defer tf.Close()
			tailer(tf, path, dir, note, stop)
			os.Remove(path)
		}()
	}
	finish = func() {
		stopParsing()
		<-parsed
	}
	return cmd, activate, finish, abandon, true
}

// tailer feeds every complete trace line through one stateful parser as it
// lands, and stops once the process is done and the file has been read to
// the end.
func tailer(tf *os.File, path, dir string, note func(string), stop <-chan struct{}) {
	parser := newTraceParser(dir)
	var pending []byte
	buf := make([]byte, 64*1024)
	offset := 0
	for {
		n, err := tf.ReadAt(buf, int64(offset))
		if n > 0 {
			offset += n
			pending = append(pending, buf[:n]...)
			for {
				i := bytes.IndexByte(pending, '\n')
				if i < 0 {
					break
				}
				line := pending[:i]
				pending = pending[i+1:]
				for _, p := range parser.Feed(string(line)) {
					note(p)
				}
			}
		}
		if err == io.EOF {
			select {
			case <-stop:
				// strace writes its exit line before the process is reaped,
				// so a stopped tailer only has to flush a trailing partial
				// line, if one exists.
				if len(pending) > 0 {
					for _, p := range parser.Feed(string(pending)) {
						note(p)
					}
				}
				return
			default:
				time.Sleep(2 * time.Millisecond)
			}
			continue
		}
		if err != nil {
			return
		}
	}
}

var (
	straceOnce sync.Once
	straceOK   bool
)

// straceReady checks once that strace exists and accepts the seccomp-bpf
// filter this kernel needs, writing its trace to a temp file the way real
// runs do.
func straceReady() bool {
	straceOnce.Do(func() {
		if _, err := exec.LookPath("strace"); err != nil {
			return
		}
		tf, err := os.CreateTemp("", "woody-strace-probe-*.log")
		if err != nil {
			return
		}
		path := tf.Name()
		tf.Close()
		defer os.Remove(path)
		cmd := exec.Command("strace", "--seccomp-bpf", "-f", "-o", path,
			"-e", "trace=openat", "--", "/bin/true")
		straceOK = cmd.Run() == nil
	})
	return straceOK
}
