package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"woody/internal/agent"
	"woody/internal/baseline"
	"woody/internal/provider"
	"woody/internal/semantic"
	"woody/internal/team"
)

const maxSource = 1 << 20

var outsideCode = errors.New("替换越界、重复或无法唯一定位，未写入文件")

func privateCodePath(path string) bool {
	if sensitivePath(path) {
		return true
	}
	for _, part := range strings.Split(strings.ToLower(path), "/") {
		switch part {
		case "credentials", "credentials.json", "secrets", "secrets.json", "google-services.json", "fcm.json", "id_ed25519":
			return true
		}
		switch filepath.Ext(part) {
		case ".p8", ".p12", ".pfx", ".keystore", ".jks", ".env":
			return true
		}
	}
	return false
}
func sourcePath(path string) bool {
	if !filepath.IsLocal(path) || filepath.ToSlash(filepath.Clean(path)) != path || privateCodePath(path) || strings.ContainsAny(path, "\\:") || strings.IndexFunc(path, unicode.IsControl) >= 0 || scrub(path) != path {
		return false
	}
	for _, part := range strings.Split(strings.ToLower(path), "/") {
		if strings.TrimRight(part, ". ") != part {
			return false
		}
		switch part {
		case "node_modules", "dist", "target", "build", "coverage", "__pycache__":
			return false
		}
	}
	return true
}

// A directory grant is never inferred from an ordinary @ attachment.
func codeScope(repo, name string) (bool, error) {
	if name == "." {
		return true, nil
	}
	if !sourcePath(name) {
		return false, outsideCode
	}
	path := repo
	var info os.FileInfo
	for _, part := range strings.Split(name, "/") {
		path = filepath.Join(path, part)
		var err error
		info, err = os.Lstat(path)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return false, outsideCode
		}
	}
	if !info.IsDir() && (!info.Mode().IsRegular() || info.Size() > maxSource) {
		return false, outsideCode
	}
	return info.IsDir(), nil
}

// Persist the distinction through planning and confirmation. A grant for
// a file must not grow if a checkout turns that path into a directory.
func newCodeGrant(repo, raw string) (string, error) {
	name := strings.TrimSuffix(filepath.ToSlash(raw), "/")
	dir, err := codeScope(repo, name)
	if err != nil || !dir && name != filepath.ToSlash(raw) {
		return "", outsideCode
	}
	if dir && name != "." {
		name += "/"
	}
	return name, nil
}
func checkCodeGrant(repo, grant string) error {
	current, e := newCodeGrant(repo, grant)
	if e != nil || current != grant {
		return outsideCode
	}
	return nil
}

type codeView struct {
	goIndex *semantic.Index
	answers map[symbolAt]string
	base    baseline.Baseline
	paths   []string
	dirs    []string
	read    map[string]bool
}

func openCode(ctx context.Context, q agent.Request) (*codeView, error) {
	v := &codeView{read: map[string]bool{}}
	allowed := map[string]bool{}
	for _, p := range append(slices.Clone(q.Scopes), q.Allowed...) {
		if err := checkCodeGrant(q.Repo, p); err != nil {
			return nil, err
		}
		if p == "." || strings.HasSuffix(p, "/") {
			if !slices.Contains(q.Scopes, p) {
				return nil, outsideCode
			}
			v.dirs = append(v.dirs, strings.TrimSuffix(p, "/"))
		} else {
			allowed[p] = true
		}
	}
	b, err := baseline.CaptureBaseline(q.Repo)
	if err != nil || q.BaselineID == "" || b.ID != q.BaselineID {
		return nil, errors.New("等待回复时工作区已改变，请重新核对")
	}
	v.base = b
	cmd := exec.CommandContext(ctx, "git", "-c", "core.fsmonitor=false", "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	cmd.Dir = q.Repo
	data, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	for _, name := range strings.Split(string(data), "\x00") {
		if !allowed[name] && !v.inDir(name) {
			continue
		}
		f, ok := b.Files[name]
		if !ok || f.IsLink || !sourcePath(name) || !textSource(f.Content) {
			continue
		}
		v.paths = append(v.paths, name)
	}
	slices.Sort(v.paths)
	v.paths = slices.Compact(v.paths)
	return v, nil
}
func textSource(b []byte) bool {
	return len(b) <= maxSource && utf8.Valid(b) && bytes.IndexByte(b, 0) < 0
}
func (v *codeView) inDir(path string) bool {
	for _, d := range v.dirs {
		if d == "." || strings.HasPrefix(path, d+"/") {
			return true
		}
	}
	return false
}
func (v *codeView) source(name string) (string, bool) {
	if _, ok := slices.BinarySearch(v.paths, name); !ok {
		return "", false
	}
	txt := string(v.base.Files[name].Content)
	return txt, scrub(txt) == txt
}

var definition = regexp.MustCompile(`\b(func|type|var|const|class|interface|enum|def|function|struct|fn|trait|let|export|module)\b`)

// Index only approved, exportable text. A repair creates a fresh codeView.
func (v *codeView) index(ctx context.Context) (*semantic.Index, error) {
	if v.goIndex != nil {
		return v.goIndex, nil
	}
	files := map[string][]byte{}
	total := 0
	partial := false
	for _, p := range v.paths {
		if !strings.HasSuffix(p, ".go") && path.Base(p) != "go.mod" {
			continue
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		data := v.base.Files[p].Content
		if total+len(data) > semantic.MaxBytes || len(files) >= semantic.MaxFiles {
			partial = true
			break
		}
		if _, ok := v.source(p); !ok {
			partial = true
			continue
		}
		total += len(data)
		files[p] = data
	}
	idx, e := semantic.Build(ctx, files, partial)
	if e == nil {
		v.goIndex = idx
	}
	return idx, e
}

func (v *codeView) query(ctx context.Context, a provider.Action) (string, error) {
	switch a.Name {
	case "read_file", "diagnostics", "inspect_symbol":
		text, ok := v.source(a.Path)
		if !ok {
			return "", outsideCode
		}
		if a.Name != "read_file" {
			if !strings.HasSuffix(a.Path, ".go") {
				return v.externalSymbol(ctx, a)
			}
			idx, e := v.index(ctx)
			if e != nil {
				return "", e
			}
			if a.Name == "inspect_symbol" {
				if a.Line < 1 || !token.IsIdentifier(a.Query) || len(a.Query) > 200 {
					return "", outsideCode
				}
				return limited(idx.Lookup(a.Query, a.Path, a.Line, true), 5400), nil
			}
			return limited(idx.Diagnostics(a.Path), 3500), nil
		}
		lines := strings.Split(text, "\n")
		if a.Line <= 0 || a.Line > len(lines) {
			return "Line outside file", nil
		}
		v.read[a.Path] = true
		return limited(strings.Join(lines[a.Line-1:min(a.Line-1+100, len(lines))], "\n"), 6000), nil
	case "git_status":
		cmd := exec.CommandContext(ctx, "git", "-c", "core.fsmonitor=false", "--no-optional-locks", "status", "--porcelain=v1", "--no-renames", "-z", "-uall")
		cmd.Dir = v.base.Root
		data, err := cmd.Output()
		if err != nil {
			return "", err
		}
		var out strings.Builder
		for _, line := range strings.Split(string(data), "\x00") {
			if len(line) < 4 {
				continue
			}
			if _, ok := slices.BinarySearch(v.paths, line[3:]); ok {
				fmt.Fprintln(&out, line)
			}
		}
		return limited(out.String(), 2000), nil
	case "list_directory", "search_code", "find_symbol", "find_references":
	default:
		return "", outsideCode
	}
	var out strings.Builder
	q := a.Query
	if len(q) > 200 || a.Name != "list_directory" && strings.TrimSpace(q) == "" {
		return "", outsideCode
	}
	typed := (a.Name == "find_symbol" || a.Name == "find_references") && token.IsIdentifier(q)
	if typed {
		idx, e := v.index(ctx)
		if e != nil {
			return "", e
		}
		if idx.HasFiles() {
			out.WriteString(limited(idx.Lookup(q, "", 0, a.Name == "find_references"), 3800))
		}
	}
	if a.Name == "find_symbol" || a.Name == "find_references" {
		out.WriteString("Lexical candidates (other languages, unverified):\n")
	}
	exact := regexp.MustCompile(`\b` + regexp.QuoteMeta(q) + `\b`)
	scanned := 0
	for _, p := range v.paths {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if out.Len() >= 5000 || scanned >= 32<<20 {
			out.WriteString("\n… (partial)")
			break
		}
		if a.Name == "list_directory" {
			if a.Path == "." || strings.HasPrefix(p, strings.TrimSuffix(a.Path, "/")+"/") {
				fmt.Fprintln(&out, p)
			}
			continue
		}
		if typed && strings.HasSuffix(p, ".go") {
			continue
		}
		data := v.base.Files[p].Content
		scanned += len(data)
		if !bytes.Contains(data, []byte(q)) {
			continue
		}
		text, ok := v.source(p)
		if !ok {
			continue
		}
		for n, line := range strings.Split(text, "\n") {
			if !strings.Contains(line, q) || a.Name != "search_code" && !exact.MatchString(line) || a.Name == "find_symbol" && !definition.MatchString(line) {
				continue
			}
			fmt.Fprintf(&out, "%s:%d %s\n", p, n+1, limited(line, 250))
			if out.Len() >= 5000 {
				break
			}
		}
	}
	return out.String(), nil
}

// Resolve all occurrences against the same immutable version. One edit
// cannot introduce a second edit's target or change its offsets.
func replacements(files map[string]string, edits []provider.Edit) ([]team.Edit, error) {
	type part struct {
		start, end int
		value      string
	}
	changes := map[string][]part{}
	if len(edits) > 64 {
		return nil, outsideCode
	}
	for _, e := range edits {
		original, ok := files[e.Path]
		if !ok || e.Old == "" || e.Old == e.New || strings.ContainsRune(e.New, 0) || scrub(e.New) != e.New {
			return nil, outsideCode
		}
		pos := strings.Index(original, e.Old)
		if pos < 0 || strings.Contains(original[pos+1:], e.Old) {
			return nil, outsideCode
		}
		changes[e.Path] = append(changes[e.Path], part{pos, pos + len(e.Old), e.New})
	}
	var batch []team.Edit
	for path, pieces := range changes {
		slices.SortFunc(pieces, func(a, b part) int { return a.start - b.start })
		src := files[path]
		var out strings.Builder
		at := 0
		for _, piece := range pieces {
			if piece.start < at {
				return nil, outsideCode
			}
			out.WriteString(src[at:piece.start])
			out.WriteString(piece.value)
			at = piece.end
		}
		out.WriteString(src[at:])
		if out.Len() > maxSource || out.String() == src || scrub(out.String()) != out.String() {
			return nil, outsideCode
		}
		batch = append(batch, team.Edit{Path: path, Before: []byte(src), After: []byte(out.String())})
	}
	return batch, nil
}

func (v *codeView) edits(ctx context.Context, actions []provider.Action, edits []provider.Edit) ([]team.Edit, error) {
	var batch []team.Edit
	for _, a := range actions {
		switch a.Name {
		case "apply_patch":
			edits = append(edits, a.Edits...)
			continue
		case "create_file", "move_file":
		default:
			return nil, outsideCode
		}
		path, content := a.Path, a.Content
		if a.Name == "move_file" {
			if !v.read[path] || !v.inDir(path) {
				return nil, outsideCode
			}
			content = string(v.base.Files[path].Content)
			batch = append(batch, team.Edit{Path: path, Before: []byte(content), Delete: true})
			path = a.Destination
		}
		if !sourcePath(path) || !v.inDir(path) || !textSource([]byte(content)) || scrub(content) != content {
			return nil, outsideCode
		}
		cmd := exec.CommandContext(ctx, "git", "check-ignore", "-q", "--", path)
		cmd.Dir = v.base.Root
		if e := cmd.Run(); e == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
			return nil, outsideCode
		}
		batch = append(batch, team.Edit{Path: path, After: []byte(content), Create: true})
	}
	files := map[string]string{}
	for path := range v.read {
		files[path] = string(v.base.Files[path].Content)
	}
	updates, err := replacements(files, edits)
	if err != nil {
		return nil, err
	}
	return append(batch, updates...), nil
}
