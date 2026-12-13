package runner

import (
	"path/filepath"
	"strconv"
	"strings"
)

// The strace write parser turns one -y trace line, or a stream of them,
// into repository-relative paths the agent wrote.
//
// Three shapes need state beyond a single line:
//
//   - node opens the repository directory as an O_PATH descriptor and then
//     writes through /proc/self/fd/N/... paths. A quoted argument under
//     /proc/self/fd does not textually match the repository root, so the
//     parser keeps a per-process map of directory descriptors to their real
//     paths (from the -y suffix, which strace resolves) and expands such
//     arguments before the repository check. Threads share one descriptor
//     table; forked children start from a copy of it.
//   - strace splits a slow syscall into an <unfinished ...> line and a
//     <... name resumed> line. Both halves are paired per pid and call and
//     reassembled before parsing; dropping either half can hide a write.
//   - the clone family decides who shares whose descriptor table.

// traceParser holds the per-run state needed to attribute writes across a
// whole trace file. Feed the lines in order.
type traceParser struct {
	repo    string
	tables  map[int]*fdTable
	pending map[int]map[string][]string
}

// fdTable maps descriptor numbers to the directory paths strace reported
// for them. Threads share one table, so a table is referenced by several
// pids.
type fdTable map[int]string

func newTraceParser(repo string) *traceParser {
	return &traceParser{
		repo:    repo,
		tables:  map[int]*fdTable{},
		pending: map[int]map[string][]string{},
	}
}

// parseStraceWrites parses one line with no memory of the lines before it.
// It keeps working for the common shapes, but a write through
// /proc/self/fd needs the descriptor a previous line opened, so whole
// traces must go through traceParser.Feed.
func parseStraceWrites(line, repo string) []string {
	return newTraceParser(repo).Feed(line)
}

// Feed parses one trace line and returns the repository-relative paths it
// wrote, if any.
func (p *traceParser) Feed(line string) []string {
	line = strings.TrimSpace(line)
	if line == "" || strings.Contains(line, "exited with") {
		// "123 +++ exited with 0 +++": the process is gone; drop its
		// descriptor table and any unfinished pairing it still owed.
		if pid, _, ok := splitPid(line); ok {
			delete(p.tables, pid)
			delete(p.pending, pid)
		}
		return nil
	}
	pid := 0
	if got, rest, ok := splitPid(line); ok {
		pid = got
		line = rest
	}
	if strings.Contains(line, "<unfinished ...>") {
		name, rest, ok := cutCall(line)
		if !ok {
			return nil
		}
		// Store the arguments up to the marker; the resumed line brings the
		// result. Several calls of the same name can be in flight on one
		// pid (multithreaded node), so pair them in order. rest keeps the
		// opening parenthesis; store without it, and the rebuilt line
		// becomes name + "(" + args + the resumed tail.
		args := strings.TrimSuffix(strings.TrimSpace(rest), "<unfinished ...>")
		args = strings.TrimPrefix(args, "(")
		if m := p.pending[pid]; m == nil {
			p.pending[pid] = map[string][]string{}
			p.pending[pid][name] = []string{args}
		} else {
			m[name] = append(m[name], args)
		}
		return nil
	}
	if i := strings.Index(line, "resumed>"); i >= 0 {
		// The resumed line looks like "123 <... openat resumed>) = 3</path>".
		// The call name sits before the marker, the result after it.
		marker := strings.TrimPrefix(strings.TrimSpace(line[:i]), "<...")
		name := strings.TrimSpace(marker)
		tail := strings.TrimSpace(line[i+len("resumed>"):])
		q := p.pending[pid][name]
		if len(q) == 0 {
			return nil
		}
		args := q[0]
		p.pending[pid][name] = q[1:]
		return p.parseLine(pid, name+"("+args+tail)
	}
	return p.parseLine(pid, line)
}

// splitPid splits a leading "123 " pid prefix.
func splitPid(line string) (int, string, bool) {
	if len(line) == 0 || line[0] < '0' || line[0] > '9' {
		return 0, line, false
	}
	i := strings.IndexByte(line, ' ')
	if i <= 0 {
		return 0, line, false
	}
	pid, err := strconv.Atoi(line[:i])
	if err != nil {
		return 0, line, false
	}
	return pid, strings.TrimSpace(line[i+1:]), true
}

// parseLine processes one complete syscall line. pid is only needed for
// /proc/<pid>/fd/N arguments; /proc/self/fd is how node spells it.
func (p *traceParser) parseLine(pid int, line string) []string {
	name, rest, ok := cutCall(line)
	if !ok {
		return nil
	}
	code, ok := callResult(line)
	if !ok || code < 0 {
		return nil
	}
	switch {
	case name == "clone" || name == "clone3" || name == "fork" || name == "vfork":
		// The result is the child pid. Threads (CLONE_THREAD) and
		// CLONE_FILES share the parent's descriptor table; fork and plain
		// clone start the child from a copy of it.
		if code == 0 {
			return nil
		}
		parent := p.tableFor(pid)
		switch {
		case strings.Contains(line, "CLONE_THREAD") || strings.Contains(line, "CLONE_FILES"):
			p.tables[code] = parent
		default:
			copied := fdTable{}
			for fd, dir := range *parent {
				copied[fd] = dir
			}
			p.tables[code] = &copied
		}
		return nil
	case name == "open" || name == "openat":
		return p.parseOpen(pid, line, rest)
	case name == "creat" || name == "truncate" || name == "unlink":
		q := quotedPathsWithCwd(rest)
		if len(q) == 0 {
			return nil
		}
		if rel, ok := insideRepo(p.expand(pid, q[0].path), p.repo, q[0].cwd); ok {
			return []string{rel}
		}
	case name == "unlinkat":
		q := quotedPathsWithCwd(rest)
		if len(q) == 0 {
			return nil
		}
		last := q[len(q)-1]
		if rel, ok := insideRepo(p.expand(pid, last.path), p.repo, last.cwd); ok {
			return []string{rel}
		}
	case name == "rename" || name == "renameat" || name == "renameat2":
		var out []string
		seen := map[string]struct{}{}
		for _, q := range quotedPathsWithCwd(rest) {
			rel, ok := insideRepo(p.expand(pid, q.path), p.repo, q.cwd)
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

// parseOpen handles open and openat: descriptor tracking first (an O_PATH
// open of the repository directory is exactly what makes later
// /proc/self/fd writes work), then write attribution from the expanded
// argument or, failing that, from the real path in the -y suffix.
func (p *traceParser) parseOpen(pid int, line, rest string) []string {
	fd, _ := callResult(line)
	suffix := resultPath(line)
	if fd > 0 && suffix != "" {
		t := p.tableFor(pid)
		switch {
		case strings.Contains(line, "O_PATH") || strings.Contains(line, "O_DIRECTORY") || strings.Contains(line, "O_SEARCH"):
			(*t)[fd] = suffix
		default:
			// The descriptor number was reused for something that is not a
			// tracked directory; drop a stale mapping rather than expand a
			// later /proc/self/fd argument to the wrong directory.
			delete(*t, fd)
		}
	}
	if !writeFlags(line) {
		return nil
	}
	q := quotedPathsWithCwd(rest)
	if len(q) > 0 {
		if rel, ok := insideRepo(p.expand(pid, q[0].path), p.repo, q[0].cwd); ok {
			return []string{rel}
		}
	}
	// The quoted argument can sit under /proc/self/fd with a descriptor the
	// parser never saw opened; the -y suffix still names the real path.
	if suffix != "" {
		if rel, ok := insideRepo(suffix, p.repo, ""); ok {
			return []string{rel}
		}
	}
	return nil
}

// tableFor returns the pid's descriptor table, creating an empty one when
// the parser has not seen the process before.
func (p *traceParser) tableFor(pid int) *fdTable {
	t, ok := p.tables[pid]
	if !ok || t == nil {
		t = &fdTable{}
		p.tables[pid] = t
	}
	return t
}

// expand rewrites a /proc/self/fd/N or /proc/<pid>/fd/N argument prefix to
// the real directory the descriptor holds, so the repository check sees
// the path the kernel resolved. An unknown descriptor leaves the argument
// alone; nothing is then attributed from it.
func (p *traceParser) expand(pid int, path string) string {
	for _, prefix := range []string{"/proc/self/fd/", "/proc/" + strconv.Itoa(pid) + "/fd/"} {
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		rest := path[len(prefix):]
		slash := strings.IndexByte(rest, '/')
		if slash <= 0 {
			return path
		}
		fd, err := strconv.Atoi(rest[:slash])
		if err != nil {
			return path
		}
		dir, ok := (*p.tableFor(pid))[fd]
		if !ok || dir == "" {
			return path
		}
		return filepath.Join(dir, rest[slash+1:])
	}
	return path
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

// resultPath extracts the real path strace appends to a descriptor result:
// "= 19</tmp/repo>" yields "/tmp/repo". Empty when there is no suffix.
func resultPath(line string) string {
	i := strings.LastIndex(line, "=")
	if i < 0 {
		return ""
	}
	rest := line[i+1:]
	open := strings.IndexByte(rest, '<')
	if open < 0 {
		return ""
	}
	closeIdx := strings.LastIndexByte(rest, '>')
	if closeIdx <= open {
		return ""
	}
	return rest[open+1 : closeIdx]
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
