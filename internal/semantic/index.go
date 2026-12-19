// Package semantic resolves Go symbols in a caller-supplied source snapshot.
// It never loads files, executes Go tools or downloads missing dependencies.
package semantic

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
)

const MaxFiles = 384
const MaxBytes = 6 << 20

type location struct {
	file             string
	line, col        int
	obj              types.Object
	definition, call bool
}
type Index struct {
	set         *token.FileSet
	packages    map[string][]*ast.File
	checked     map[string]*types.Package
	diagnostics map[string][]string
	positions   []location
	files       map[string]bool
	partial     bool
	ctx         context.Context
}

// Build uses the current platform's build constraints and ignores //line
// directives. Names, package imports and diagnostics cannot redirect reads.
func Build(ctx context.Context, files map[string][]byte, truncated bool) (*Index, error) {
	idx := &Index{set: token.NewFileSet(), packages: map[string][]*ast.File{}, checked: map[string]*types.Package{}, diagnostics: map[string][]string{}, files: map[string]bool{}, partial: truncated, ctx: ctx}
	var names []string
	for name := range files {
		if fs.ValidPath(name) && strings.HasSuffix(name, ".go") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var paths []string
	size := 0
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		src := files[name]
		if len(idx.files) >= MaxFiles || size+len(src) > MaxBytes {
			idx.partial = true
			break
		}
		size += len(src)
		bc := build.Default
		bc.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(src)), nil }
		match, err := bc.MatchFile(filepath.FromSlash(path.Dir(name)), path.Base(name))
		if err == nil && !match {
			continue
		}
		f, err := parser.ParseFile(idx.set, name, src, parser.ParseComments|parser.SkipObjectResolution|parser.AllErrors)
		idx.files[name] = true
		if err != nil {
			idx.partial = true
			if list, ok := err.(scanner.ErrorList); ok {
				for _, e := range list {
					idx.note(name, fmt.Sprintf("syntax at byte %d: %s", e.Pos.Offset, e.Msg))
				}
			}
		}
		if f == nil || f.Name == nil || f.Name.Name == "" {
			continue
		}
		dir := path.Dir(name)
		pkg := "snapshot/" + dir
		for d := dir; ; d = path.Dir(d) {
			if data, ok := files[path.Join(d, "go.mod")]; ok {
				if module := modfile.ModulePath(data); module != "" {
					sub := dir
					if d == dir {
						sub = ""
					} else if d != "." {
						sub = strings.TrimPrefix(dir, d+"/")
					}
					pkg = path.Join(module, sub)
				}
				break
			}
			if d == "." {
				break
			}
		}
		if strings.HasSuffix(name, "_test.go") && strings.HasSuffix(f.Name.Name, "_test") {
			pkg += "_test"
		}
		if _, ok := idx.packages[pkg]; !ok {
			paths = append(paths, pkg)
		}
		idx.packages[pkg] = append(idx.packages[pkg], f)
	}
	for _, p := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		snapshotImporter{idx}.Import(p)
	}
	slices.SortFunc(idx.positions, func(a, b location) int {
		if a.file != b.file {
			return strings.Compare(a.file, b.file)
		}
		if a.line != b.line {
			return a.line - b.line
		}
		return a.col - b.col
	})
	// The AST and import graph are no longer needed to answer lookups.
	idx.ctx = nil
	idx.packages = nil
	idx.checked = nil
	return idx, nil
}

func (idx *Index) note(name, s string) {
	if len(idx.diagnostics[name]) < 12 {
		idx.diagnostics[name] = append(idx.diagnostics[name], s)
	}
}

type snapshotImporter struct{ *Index }

func (idx snapshotImporter) Import(p string) (*types.Package, error) {
	if err := idx.ctx.Err(); err != nil {
		return nil, err
	}
	if p == "unsafe" {
		return types.Unsafe, nil
	}
	if pkg, ok := idx.checked[p]; ok {
		if pkg == nil {
			return nil, errors.New("import cycle")
		}
		return pkg, nil
	}
	files := idx.packages[p]
	if len(files) == 0 {
		idx.partial = true
		return nil, errors.New("dependency outside snapshot")
	}
	idx.checked[p] = nil
	info := types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	cfg := types.Config{Importer: idx, Error: func(err error) {
		idx.partial = true
		if e, ok := err.(types.Error); ok && !strings.Contains(e.Msg, "dependency outside snapshot") {
			pos := idx.set.PositionFor(e.Pos, false)
			idx.note(pos.Filename, fmt.Sprintf("%d:%d %s", pos.Line, pos.Column, e.Msg))
		}
	}}
	pkg, _ := cfg.Check(p, idx.set, files, &info)
	idx.checked[p] = pkg
	calls := map[*ast.Ident]bool{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fun := ast.Unparen(c.Fun)
			switch a := fun.(type) {
			case *ast.IndexExpr:
				fun = a.X
			case *ast.IndexListExpr:
				fun = a.X
			}
			switch a := fun.(type) {
			case *ast.Ident:
				calls[a] = true
			case *ast.SelectorExpr:
				calls[a.Sel] = true
			}
			return true
		})
	}
	for i, entries := range []map[*ast.Ident]types.Object{info.Defs, info.Uses} {
		for ident, obj := range entries {
			if obj == nil || !obj.Pos().IsValid() || ident.Name == "_" {
				continue
			}
			if _, ok := obj.(*types.PkgName); ok {
				continue
			}
			switch o := obj.(type) {
			case *types.Func:
				obj = o.Origin()
			case *types.Var:
				obj = o.Origin()
			}
			pos := idx.set.PositionFor(ident.Pos(), false)
			idx.positions = append(idx.positions, location{file: pos.Filename, line: pos.Line, col: pos.Column, obj: obj, definition: i == 0, call: calls[ident]})
		}
	}
	return pkg, nil
}

func (idx *Index) header() string {
	if idx.partial {
		return "Go · partial snapshot (scope, build, type errors or missing imports); verify by testing\n"
	}
	return "Go · scoped snapshot; dynamic dispatch not inferred\n"
}
func (idx *Index) Diagnostics(file string) string {
	if !idx.files[file] {
		return "Not indexed (build constraints or index limit)"
	}
	if notes := idx.diagnostics[file]; len(notes) > 0 {
		return idx.header() + strings.Join(notes, "\n")
	}
	return idx.header() + "No local diagnostics. Not a build result."
}

// Lookup groups homonyms by declaration. With a position, never substitute
// lexical matches for an unresolved object.
func (idx *Index) Lookup(name, file string, line int, refs bool) string {
	targets := map[types.Object]bool{}
	for _, p := range idx.positions {
		if p.obj.Name() == name && (file == "" && p.definition || p.file == file && p.line == line) {
			targets[p.obj] = true
		}
	}
	if len(targets) == 0 {
		return idx.header() + "Unresolved. Try search_code and read_file."
	}
	var out strings.Builder
	out.WriteString(idx.header())
	if len(targets) > 1 {
		fmt.Fprintf(&out, "%d distinct objects. Disambiguate at a declaration.\n", len(targets))
	}
	byObject := map[types.Object][]location{}
	for _, p := range idx.positions {
		if refs && !p.definition && targets[p.obj] {
			byObject[p.obj] = append(byObject[p.obj], p)
		}
	}
	for _, p := range idx.positions {
		if !p.definition || !targets[p.obj] {
			continue
		}
		fmt.Fprintf(&out, "def %s:%d:%d %s\n", p.file, p.line, p.col, types.ObjectString(p.obj, types.RelativeTo(p.obj.Pkg())))
		for _, r := range byObject[p.obj] {
			label := "use"
			if r.call {
				label = "call"
			}
			if strings.HasSuffix(r.file, "_test.go") {
				label = "test " + label
			}
			fmt.Fprintf(&out, "  %s %s:%d:%d\n", label, r.file, r.line, r.col)
			if out.Len() > 5000 {
				break
			}
		}
		if out.Len() > 5000 {
			out.WriteString("… partial\n")
			break
		}
	}
	return out.String()
}

// Links reports file-level evidence without exporting any source text.
func (idx *Index) Links() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, p := range idx.positions {
		if p.definition {
			continue
		}
		owner := idx.set.PositionFor(p.obj.Pos(), false).Filename
		if owner == p.file || !idx.files[owner] {
			continue
		}
		if out[p.file] == nil {
			out[p.file] = map[string]bool{}
		}
		out[p.file][owner] = true
	}
	return out
}
func (idx *Index) HasFiles() bool { return len(idx.files) > 0 }
