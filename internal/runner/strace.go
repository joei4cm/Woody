package runner

import (
	"path/filepath"
	"strconv"
	"strings"
)

// parseStraceWrites returns repository-relative paths a traced syscall wrote,
// or nil. A write is an open or openat whose flags include O_WRONLY, O_RDWR,
// O_CREAT, O_TRUNC or O_APPEND, or a creat, rename, unlink or truncate, and
// only when the syscall returned >= 0. Paths outside the repository and
// under .git are ignored. The line is one strace -y record; a relative path
// is resolved against the AT_FDCWD annotation on the line when there is
// one, and against the repository (the child's working directory) when not.
func parseStraceWrites(line, repo string) []string {
	line = strings.TrimSpace(line)
	if line == "" || strings.Contains(line, "unfinished") || strings.Contains(line, "resumed") || strings.Contains(line, "exited with") {
		return nil
	}
	if line[0] >= '0' && line[0] <= '9' {
		if i := strings.IndexByte(line, ' '); i > 0 {
			line = strings.TrimSpace(line[i+1:])
		}
	}
	name, rest, ok := cutCall(line)
	if !ok {
		return nil
	}
	code, ok := callResult(line)
	if !ok || code < 0 {
		return nil
	}
	quotes := quotedPathsWithCwd(rest)
	if len(quotes) == 0 {
		return nil
	}
	switch name {
	case "open", "openat":
		if !writeFlags(line) {
			return nil
		}
		if rel, ok := insideRepo(quotes[0].path, repo, quotes[0].cwd); ok {
			return []string{rel}
		}
	case "creat", "truncate", "unlink":
		if rel, ok := insideRepo(quotes[0].path, repo, quotes[0].cwd); ok {
			return []string{rel}
		}
	case "unlinkat":
		q := quotes[len(quotes)-1]
		if rel, ok := insideRepo(q.path, repo, q.cwd); ok {
			return []string{rel}
		}
	case "rename", "renameat", "renameat2":
		var out []string
		seen := map[string]struct{}{}
		for _, q := range quotes {
			rel, ok := insideRepo(q.path, repo, q.cwd)
			if !ok {
				continue
			}
			if _, dup := seen[rel]; dup {
				continue
			}
			seen[rel] = struct{}{}
			out = append(out, rel)
		}
		return out
	}
	return nil
}

// quotedPath is a quoted argument plus the directory its AT_FDCWD
// annotation resolves it against, or "" for the child's working directory.
type quotedPath struct {
	path string
	cwd  string
}

func cutCall(line string) (name, rest string, ok bool) {
	i := strings.IndexByte(line, '(')
	if i <= 0 {
		return "", "", false
	}
	return line[:i], line[i:], true
}

func callResult(line string) (int, bool) {
	i := strings.LastIndex(line, "=")
	if i < 0 || i+1 >= len(line) {
		return 0, false
	}
	rest := strings.TrimSpace(line[i+1:])
	j := 0
	if j < len(rest) && (rest[j] == '-' || rest[j] == '+') {
		j++
	}
	start := j
	for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
		j++
	}
	if j == start {
		return 0, false
	}
	n, err := strconv.Atoi(rest[:j])
	if err != nil {
		return 0, false
	}
	return n, true
}

func writeFlags(line string) bool {
	for _, flag := range []string{"O_WRONLY", "O_RDWR", "O_CREAT", "O_TRUNC", "O_APPEND"} {
		if strings.Contains(line, flag) {
			return true
		}
	}
	return false
}

// quotedPathsWithCwd walks the argument text left to right, updating the
// resolved directory whenever an AT_FDCWD<dir> annotation passes by, and
// collecting each quoted string with the directory in force at its place.
func quotedPathsWithCwd(s string) []quotedPath {
	var out []quotedPath
	cwd := ""
	for i := 0; i < len(s); i++ {
		if strings.HasPrefix(s[i:], "AT_FDCWD<") {
			body := s[i+len("AT_FDCWD<"):]
			if j := strings.IndexByte(body, '>'); j >= 0 {
				cwd = body[:j]
				i += len("AT_FDCWD<") + j
				continue
			}
		}
		if s[i] != '"' {
			continue
		}
		var b strings.Builder
		i++
		for i < len(s) {
			if s[i] == '\\' && i+1 < len(s) {
				b.WriteByte(s[i+1])
				i += 2
				continue
			}
			if s[i] == '"' {
				break
			}
			b.WriteByte(s[i])
			i++
		}
		out = append(out, quotedPath{path: b.String(), cwd: cwd})
	}
	return out
}

func insideRepo(path, repo, cwd string) (string, bool) {
	if path == "" || repo == "" {
		return "", false
	}
	if !filepath.IsAbs(path) {
		base := repo
		if cwd != "" {
			base = cwd
		}
		path = filepath.Join(base, path)
	}
	path = filepath.Clean(path)
	repo = filepath.Clean(repo)
	rel, err := filepath.Rel(repo, path)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	if rel == ".git" || strings.HasPrefix(rel, ".git/") {
		return "", false
	}
	return rel, true
}
