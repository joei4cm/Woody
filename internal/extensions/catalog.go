// Package extensions adapts project-local, declarative resources to a
// common read-only catalog. Discovery never launches an extension.
package extensions

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"woody/internal/redact"
)

type Entry struct {
	Kind, Name, Path, Bundle, Body string
	Server                         *Server
}

type Catalog struct {
	Entries  []Entry
	Warnings []string
}
type scanner struct {
	Catalog
	root   *os.Root
	seen   map[string]bool
	checks int
}

func Discover(repo string) (Catalog, error) {
	root, err := os.OpenRoot(repo)
	if err != nil {
		return Catalog{}, err
	}
	defer root.Close()
	s := scanner{root: root, seen: make(map[string]bool)}
	for _, dir := range []string{".agents", ".claude", ".codex", ".github", ".cursor", ".woody"} {
		s.skills(dir+"/skills", "")
	}
	s.commands(".github/prompts", "")
	s.commands(".claude/commands", "")
	for _, p := range []string{".mcp.json", ".vscode/mcp.json", ".cursor/mcp.json", ".woody/mcp.json"} {
		s.config(p, "")
	}
	s.plugin(".")
	for _, path := range []string{"plugins", ".woody/plugins", ".claude/plugins", ".codex/plugins"} {
		for _, item := range s.list(path) {
			if item.IsDir() {
				s.plugin(filepath.Join(path, item.Name()))
			}
		}
	}
	return s.Catalog, nil
}

func (s *scanner) check(path string, dir bool) bool {
	s.checks++
	if s.checks > 4096 || len(s.Entries) >= 256 {
		if s.checks == 4097 || len(s.Entries) == 256 && len(s.Warnings) == 0 {
			s.warn("已达扫描上限")
		}
		return false
	}
	if !filepath.IsLocal(path) {
		return false
	}
	current := "."
	for _, part := range strings.Split(filepath.Clean(path), string(os.PathSeparator)) {
		if strings.EqualFold(part, ".git") || strings.HasPrefix(strings.ToLower(part), ".env") {
			return false
		}
		current = filepath.Join(current, part)
		info, err := s.root.Lstat(current)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
		if current == filepath.Clean(path) {
			if dir {
				return info.IsDir()
			}
			return info.Mode().IsRegular() && info.Size() <= 128<<10
		}
	}
	return false
}
func (s *scanner) list(path string) []os.DirEntry {
	if !s.check(path, true) {
		return nil
	}
	f, e := s.root.Open(path)
	if e != nil {
		return nil
	}
	defer f.Close()
	rows, _ := f.ReadDir(128)
	slices.SortFunc(rows, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return rows
}
func (s *scanner) read(path string) []byte {
	if s.seen[path] || len(s.Entries) >= 256 || !s.check(path, false) {
		return nil
	}
	s.seen[path] = true
	f, e := s.root.Open(path)
	if e != nil {
		return nil
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 128<<10+1))
	if e != nil || len(b) > 128<<10 || !utf8.Valid(b) || slices.Contains(b, byte(0)) {
		return nil
	}
	return b
}
func (s *scanner) text(path, name, kind, bundle string) {
	b := s.read(path)
	if len(b) == 0 {
		return
	}
	body := strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))
	if strings.HasPrefix(body, "---\n") {
		if meta, rest, ok := strings.Cut(body[4:], "\n---\n"); ok {
			for _, line := range strings.Split(meta, "\n") {
				if v, found := strings.CutPrefix(line, "name:"); found && strings.TrimSpace(v) != "" {
					name = strings.Trim(strings.TrimSpace(v), "\"'")
				}
			}
			body = strings.TrimSpace(rest)
		}
	}
	if body == "" || len(body) > 32000 {
		s.warn(path)
		return
	}
	s.Entries = append(s.Entries, Entry{Kind: kind, Name: name, Path: path, Body: redact.Environment().String(body), Bundle: bundle})
}
func (s *scanner) skills(dir, bundle string) {
	s.text(filepath.Join(dir, "SKILL.md"), filepath.Base(dir), "Skill", bundle)
	for _, d := range s.list(dir) {
		if d.IsDir() {
			s.text(filepath.Join(dir, d.Name(), "SKILL.md"), d.Name(), "Skill", bundle)
		}
	}
}
func (s *scanner) commands(dir, bundle string) {
	if strings.HasSuffix(dir, ".md") {
		s.text(dir, filepath.Base(dir), "Prompt", bundle)
		return
	}
	for _, d := range s.list(dir) {
		if strings.HasSuffix(d.Name(), ".md") {
			s.text(filepath.Join(dir, d.Name()), strings.TrimSuffix(strings.TrimSuffix(d.Name(), ".md"), ".prompt"), "Prompt", bundle)
		}
	}
}
func (s *scanner) warn(path string) {
	if len(s.Warnings) < 32 {
		s.Warnings = append(s.Warnings, path)
	}
}
func (s *scanner) plugin(dir string) {
	for _, file := range []string{".claude-plugin/plugin.json", ".codex-plugin/plugin.json", "plugin.json"} {
		path := filepath.Join(dir, file)
		b := s.read(path)
		if b == nil {
			continue
		}
		var m struct {
			Name                         string
			Skills, Commands, MCPServers json.RawMessage
		}
		if json.Unmarshal(b, &m) != nil || m.Name == "" {
			s.warn(path)
			return
		}
		for _, field := range []struct {
			raw      json.RawMessage
			fallback string
			load     func(string, string)
		}{{m.Skills, "skills", s.skills}, {m.Commands, "commands", s.commands}, {m.MCPServers, ".mcp.json", s.config}} {
			paths := []string{field.fallback}
			if len(field.raw) > 0 {
				var value string
				if json.Unmarshal(field.raw, &value) == nil {
					paths = []string{value}
				} else if json.Unmarshal(field.raw, &paths) != nil {
					if field.fallback == ".mcp.json" {
						s.servers(field.raw, path, m.Name)
					} else {
						s.warn(path)
					}
					continue
				}
			}
			if len(paths) > 64 {
				s.warn(path)
				continue
			}
			for _, rel := range paths {
				if !filepath.IsLocal(rel) || rel == "" {
					s.warn(path)
					continue
				}
				field.load(filepath.Join(dir, rel), m.Name)
			}
		}
		return
	}
}
func (s *scanner) config(path, bundle string) {
	if b := s.read(path); len(b) > 0 {
		s.servers(b, path, bundle)
	}
}
func (s *scanner) servers(data []byte, path, bundle string) {
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil {
		s.warn(path)
		return
	}
	for _, key := range []string{"mcpServers", "servers"} {
		if wrapped, ok := raw[key]; ok {
			raw = nil
			if json.Unmarshal(wrapped, &raw) != nil {
				s.warn(path)
				return
			}
			break
		}
	}
	var names []string
	for name := range raw {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if len(s.Entries) >= 256 {
			return
		}
		var server Server
		if strings.TrimSpace(name) == "" || json.Unmarshal(raw[name], &server) != nil || server.validate() != nil {
			s.warn(fmt.Sprintf("%s · %s", path, name))
			continue
		}
		s.Entries = append(s.Entries, Entry{Kind: "MCP", Name: name, Bundle: bundle, Path: path, Server: &server})
	}
}
