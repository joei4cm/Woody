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
