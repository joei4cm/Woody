package runner

import "testing"

func TestParseStraceWrites(t *testing.T) {
	repo := "/tmp/repo"
	cases := []struct {
		line string
		want []string
	}{
		{"123 openat(AT_FDCWD</tmp/repo>, \"add.go\", O_WRONLY|O_CREAT|O_APPEND, 0666) = 3</tmp/repo/add.go>", []string{"add.go"}},
		{"123 openat(AT_FDCWD</tmp/repo>, \"/etc/ld.so.cache\", O_RDONLY|O_CLOEXEC) = 3", nil},
		{"123 openat(AT_FDCWD</tmp/repo>, \".git/index\", O_WRONLY|O_CREAT, 0666) = 3", nil},
		{"123 openat(AT_FDCWD</tmp/repo>, \"add.go\", O_WRONLY) = -1 ENOENT (No such file or directory)", nil},
		{"123 creat(\"/tmp/repo/add.go\", 0666) = 3", []string{"add.go"}},
		{"123 rename(\"/tmp/repo/add.go.tmp\", \"/tmp/repo/add.go\") = 0", []string{"add.go.tmp", "add.go"}},
		{"123 unlink(\"/tmp/repo/add.go\") = 0", []string{"add.go"}},
		{"123 truncate(\"/tmp/outside/add.go\", 0) = 0", nil},
		{"123 openat(AT_FDCWD, \"add.go\", O_WRONLY|O_APPEND <unfinished ...>", nil},
	}
	for _, tc := range cases {
		got := parseStraceWrites(tc.line, repo)
		if len(got) != len(tc.want) {
			t.Fatalf("%s: got %v want %v", tc.line, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("%s: got %v want %v", tc.line, got, tc.want)
			}
		}
	}
}

// The shapes below reproduce the real-cli blind spot of 2026-12-13: node
// opens the repository directory as an O_PATH descriptor and writes
// through /proc/self/fd, which the quoted-argument text never matches.

const fdRepo = "/tmp/woody-inner/repo"

// feed runs the lines through one parser, the way a trace file arrives.
func feed(t *testing.T, lines []string) []string {
	t.Helper()
	p := newTraceParser(fdRepo)
	var out []string
	for _, line := range lines {
		out = append(out, p.Feed(line)...)
	}
	return out
}

func wantPaths(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

// The exact trio from the failing trace: the directory descriptor is
// opened on one thread (line 16461), the staging file is created through
// /proc/self/fd on another (25313, the -y suffix names the real path),
// and the rename uses fd paths on a third (25314, no suffix at all). The
// clone lines are what the trace set now includes, so the three threads
// resolve to one descriptor table.
func TestFdPathRenameAttributed(t *testing.T) {
	got := feed(t, []string{
		"2820380 clone3({flags: CLONE_VM|CLONE_FS|CLONE_FILES|CLONE_SIGHAND|CLONE_THREAD|CLONE_SYSVSEM, stack: 0x0}, 88) = 2820422",
		"2820380 clone3({flags: CLONE_VM|CLONE_FS|CLONE_FILES|CLONE_SIGHAND|CLONE_THREAD|CLONE_SYSVSEM, stack: 0x0}, 88) = 2820564",
		"2820380 openat(AT_FDCWD<" + fdRepo + ">, \"" + fdRepo + "\", O_RDONLY|O_LARGEFILE|O_CLOEXEC|O_PATH) = 19<" + fdRepo + ">",
		"2820422 openat(AT_FDCWD<" + fdRepo + ">, \"/proc/self/fd/19/mul.go.tmp.2820380.27ad4356f3b4\", O_WRONLY|O_CREAT|O_EXCL|O_LARGEFILE|O_NOFOLLOW|O_CLOEXEC, 0666) = 20<" + fdRepo + "/mul.go.tmp.2820380.27ad4356f3b4>",
		"2820564 rename(\"/proc/self/fd/19/mul.go.tmp.2820380.27ad4356f3b4\", \"/proc/self/fd/19/mul.go\") = 0",
	})
	wantPaths(t, got, "mul.go.tmp.2820380.27ad4356f3b4", "mul.go.tmp.2820380.27ad4356f3b4", "mul.go")
}

// The rename is the only line, and the descriptor map is what carries it.
// Nothing may be attributed before the directory descriptor is known.
// (Threads sharing a table need the clone line; see the thread test.)
func TestFdPathRenameNeedsDirfd(t *testing.T) {
	before := feed(t, []string{
		"2820380 rename(\"/proc/self/fd/19/mul.go.tmp\", \"/proc/self/fd/19/mul.go\") = 0",
	})
	wantPaths(t, before)

	after := feed(t, []string{
		"2820380 openat(AT_FDCWD<" + fdRepo + ">, \"" + fdRepo + "\", O_RDONLY|O_LARGEFILE|O_CLOEXEC|O_PATH) = 19<" + fdRepo + ">",
		"2820380 rename(\"/proc/self/fd/19/mul.go.tmp\", \"/proc/self/fd/19/mul.go\") = 0",
	})
	wantPaths(t, after, "mul.go.tmp", "mul.go")
}

// A write openat whose quoted argument is an fd path of an unknown
// descriptor still credits the real path from the -y suffix.
func TestOpenSuffixFallback(t *testing.T) {
	got := feed(t, []string{
		"2820422 openat(AT_FDCWD<" + fdRepo + ">, \"/proc/self/fd/19/mul.go\", O_WRONLY|O_CREAT|O_TRUNC|O_CLOEXEC, 0666) = 20<" + fdRepo + "/mul.go>",
	})
	wantPaths(t, got, "mul.go")
}

// A slow syscall is split by strace into an unfinished and a resumed
// line; the pair must be reassembled and judged as one.
func TestUnfinishedResumedPairing(t *testing.T) {
	got := feed(t, []string{
		"2820422 openat(AT_FDCWD<" + fdRepo + ">, \"add.go\", O_WRONLY|O_TRUNC|O_CLOEXEC <unfinished ...>",
		"2820999 openat(AT_FDCWD<" + fdRepo + ">, \"/etc/ld.so.cache\", O_RDONLY|O_CLOEXEC <unfinished ...>",
		"2820999 <... openat resumed>) = 4</etc/ld.so.cache>",
		"2820422 <... openat resumed>) = 5<" + fdRepo + "/add.go>",
	})
	wantPaths(t, got, "add.go")
}

// A directory descriptor opened on one thread resolves on a thread spawned
// later only when the clone shares the table (CLONE_THREAD); a forked
// child starts from a copy of the table as it was at the fork.
func TestThreadSharedDescriptorTable(t *testing.T) {
	got := feed(t, []string{
		"100 clone3({flags: CLONE_VM|CLONE_FS|CLONE_FILES|CLONE_SIGHAND|CLONE_THREAD|CLONE_SYSVSEM, stack: 0x0}, 88) = 200",
		"100 openat(AT_FDCWD<" + fdRepo + ">, \"" + fdRepo + "\", O_RDONLY|O_LARGEFILE|O_CLOEXEC|O_PATH) = 19<" + fdRepo + ">",
		"200 rename(\"/proc/self/fd/19/mul.go.tmp\", \"/proc/self/fd/19/mul.go\") = 0",
	})
	wantPaths(t, got, "mul.go.tmp", "mul.go")

	forked := feed(t, []string{
		"100 openat(AT_FDCWD<" + fdRepo + ">, \"" + fdRepo + "\", O_RDONLY|O_LARGEFILE|O_CLOEXEC|O_PATH) = 19<" + fdRepo + ">",
		"100 clone3({flags: CLONE_VM|CLONE_FS|CLONE_SIGHAND, stack: 0x0}, 88) = 300",
		"300 rename(\"/proc/self/fd/19/mul.go\", \"/proc/self/fd/19/other.go\") = 0",
	})
	// The fork happened after the descriptor was opened, and fork copies
	// the table, so the child resolves it too.
	wantPaths(t, forked, "mul.go", "other.go")
}

// When a process exits, its descriptor numbers are gone; a later line
// with the same pid and descriptor must not reuse the old mapping.
func TestExitCleansDescriptorTable(t *testing.T) {
	got := feed(t, []string{
		"2820380 openat(AT_FDCWD<" + fdRepo + ">, \"" + fdRepo + "\", O_RDONLY|O_LARGEFILE|O_CLOEXEC|O_PATH) = 19<" + fdRepo + ">",
		"2820380 +++ exited with 0 +++",
		"2820380 rename(\"/proc/self/fd/19/mul.go\", \"/proc/self/fd/19/mul.go.new\") = 0",
	})
	wantPaths(t, got)
}

// A descriptor number reused for a non-directory drops the stale mapping
// instead of expanding later fd arguments to the wrong directory.
func TestDescriptorReuseDropsStaleMapping(t *testing.T) {
	got := feed(t, []string{
		"2820380 openat(AT_FDCWD<" + fdRepo + ">, \"" + fdRepo + "\", O_RDONLY|O_LARGEFILE|O_CLOEXEC|O_PATH) = 19<" + fdRepo + ">",
		"2820380 openat(AT_FDCWD<" + fdRepo + ">, \"/tmp/other/file.txt\", O_RDONLY|O_CLOEXEC) = 19</tmp/other/file.txt>",
		"2820380 rename(\"/proc/self/fd/19/mul.go\", \"/proc/self/fd/19/other.go\") = 0",
	})
	wantPaths(t, got)
}

// A plain write whose quoted path is outside the repository is not
// rescued by a suffix that is outside either.
func TestSuffixOutsideRepoIgnored(t *testing.T) {
	got := feed(t, []string{
		"2820422 openat(AT_FDCWD</tmp>, \"/proc/self/fd/19/notes.txt\", O_WRONLY|O_CREAT|O_TRUNC|O_CLOEXEC, 0666) = 20</tmp/notes.txt>",
	})
	wantPaths(t, got)
}

func TestStraceFailureSignatures(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"strace: ptrace(PTRACE_LISTEN): Input/output error\n", "strace ptrace error"},
		{"agent log line\nptrace(PTRACE_DETACH): No such process\n", "strace ptrace error"},
		{"strace: exit status 1\n", "strace error"},
		{"normal claude stderr\n", ""},
	}
	for _, tc := range cases {
		if got := straceFailure(tc.in); got != tc.want {
			t.Fatalf("straceFailure(%q) = %q want %q", tc.in, got, tc.want)
		}
	}
}
