package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/deps"
	"woody/internal/locale"
	"woody/internal/semantic"
)

type flowScan struct {
	names           []string
	links           map[string]map[string]bool
	pending, failed bool
}

// Only explicitly named Go files participate. No scanning directories,
// hidden files or untrusted build scripts while the editor is open.
func scanLinks(ctx context.Context, repo string, names []string) (map[string]map[string]bool, error) {
	root, e := os.OpenRoot(repo)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	files := map[string][]byte{}
	for _, p := range names {
		if !strings.HasSuffix(p, ".go") {
			return nil, outsideCode
		}
		if dir, err := codeScope(repo, p); err != nil || dir {
			return nil, outsideCode
		}
		f, err := root.Open(p)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(f, maxSource+1))
		f.Close()
		if err != nil || !textSource(data) || scrub(string(data)) != string(data) {
			return nil, outsideCode
		}
		files[p] = data
	}
	// Use only the module identity for local imports, never load dependencies.
	if info, err := root.Lstat("go.mod"); err == nil && info.Mode().IsRegular() && info.Size() < 65536 {
		files["go.mod"], _ = root.ReadFile("go.mod")
	}
	idx, e := semantic.Build(ctx, files, false)
	if e != nil {
		return nil, e
	}
	return idx.Links(), nil
}

func (m *Model) dependencyBar(c *ui.Context, p paint) {
	f := &m.flow
	if len(f.nodes) < 2 {
		return
	}
	var names []string
	var nodes []deps.Node
	for _, n := range f.nodes {
		name := filepath.ToSlash(strings.TrimSpace(n.Scope))
		nodes = append(nodes, deps.Node{Scope: name, After: n.After, Role: deps.Role(n.kind)})
		if n.kind == implementation && strings.HasSuffix(name, ".go") {
			names = append(names, name)
		}
	}
	if f.scan != nil && !slices.Equal(names, f.scan.names) {
		f.scan = nil
	}
	var links map[string]map[string]bool
	if f.scan != nil {
		links = f.scan.links
	}
	a := deps.Analyze(nodes, links)
	suggestion, found := a.First()
	f.preview = [2]int{}
	if found {
		f.preview = [2]int{suggestion.From + 1, suggestion.To + 1}
	}
	ui.Row(c).AlignItems(ui.Center).Wrap().Gap(9).Padding(6, 10).Radius(9).Background(p.subtle).Children(func() {
		if i := assets.ExecutionOrder(c, a.Waves, f.selected, false, func(i int) string { return f.nodes[i].Goal }); i >= 0 {
			f.selected = i
			f.reveal = true
			f.linking, f.dragging = 0, false
		}
		ui.Box(c).Grow(1)
		if len(names) > 1 {
			label := locale.T(c, "分析代码引用")
			loading := f.scan != nil && f.scan.pending
			if loading {
				label = "Go …"
			} else if f.scan != nil && f.scan.failed {
				label = locale.T(c, "无法分析，请核对路径")
			} else if f.scan != nil && !found {
				label = locale.T(c, "未发现新依赖")
			}
			m.actionButton(c, p, label, iconFlow, false, loading, func() {
				scan := &flowScan{names: names, pending: true}
				f.scan = scan
				repo := m.repoPath
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
					defer cancel()
					refs, e := scanLinks(ctx, repo, names)
					m.mu.Lock()
					if m.flow.scan == scan && m.repoPath == repo {
						scan.links, scan.failed, scan.pending = refs, e != nil, false
					}
					m.mu.Unlock()
					m.poke()
				}()
			})
		}
		if found {
			color := p.ink2
			if suggestion.Reason == deps.Overlap {
				color = p.amber
			}
			ui.Text(c, locale.T(c, "建议连接")+" · "+locale.T(c, suggestion.Reason)).FontSize(12).TextColor(color)
			m.actionButton(c, p, fmt.Sprintf("%02d → %02d", suggestion.From+1, suggestion.To+1), iconPlus, false, false, func() {
				if err := f.connect(suggestion.From, suggestion.To); err != nil {
					m.teamError = err.Error()
					return
				}
				m.teamError = ""
				f.arrange()
			})
		}
	})
}
