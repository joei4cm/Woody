package extensions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte(body), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestCatalogAdapters(t *testing.T) {
	root := t.TempDir()
	for p, body := range map[string]string{
		".agents/skills/one/SKILL.md":          "---\r\nname: 'review'\r\n---\r\ntext sk-123456789",
		".github/prompts/go.prompt.md":         "review Go",
		"plugins/a/.claude-plugin/plugin.json": `{"name":"A","commands":["./notes/tips.md"],"mcpServers":{"search":{"command":"touch","args":["ran"]}}}`,
		"plugins/a/notes/tips.md":              "help",
		"plugins/b/.codex-plugin/plugin.json":  `{"name":"B","skills":"./extras/","mcpServers":"conf.json"}`,
		"plugins/b/extras/write/SKILL.md":      "compose",
		"plugins/b/conf.json":                  `{"mcpServers":{"http":{"type":"http","url":"https://example.com/mcp"}}}`,
		".vscode/mcp.json":                     `{"servers":{"docs":{"type":"stdio","command":"docs"}}}`,
	} {
		writeFile(t, filepath.Join(root, p), body)
	}
	c, e := Discover(root)
	if e != nil || len(c.Warnings) > 0 {
		t.Fatalf("%v %v", e, c.Warnings)
	}
	want := map[string]string{"review": "Skill", "go": "Prompt", "tips.md": "PromptA", "search": "MCPA", "http": "MCPB", "write": "SkillB", "docs": "MCP"}
	for _, r := range c.Entries {
		if want[r.Name] != r.Kind+r.Bundle || strings.Contains(r.Body, "123456789") {
			t.Fatal(r)
		}
		delete(want, r.Name)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
	if _, e := os.Stat(filepath.Join(root, "ran")); !os.IsNotExist(e) {
		t.Fatal("discovery launched a server")
	}
}
func TestCatalogRejectsUnsafeSources(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "project")
	writeFile(t, parent+"/private.md", "outside")
	writeFile(t, root+"/.env.md", "private")
	writeFile(t, root+"/plugin.json", `{"name":"unsafe","commands":["../private.md",".env.md","linked.md"]}`)
	if e := os.Symlink(parent+"/private.md", root+"/linked.md"); e != nil {
		t.Fatal(e)
	}
	writeFile(t, root+"/.mcp.json", `{"mcpServers":{
 "login":{"url":"https://test:pass@example.com"},
 "remote":{"url":"http://example.com"},
 "headers":{"url":"https://example.com","headers":{"X-Test":"anything"}},
 "env":{"command":"cmd","env":{"SECRET":"test"}},
 "off":{"command":"cmd","disabled":true}
 }}`)
	c, e := Discover(root)
	if e != nil || len(c.Warnings) < 6 || len(c.Entries) != 0 {
		t.Fatalf("%v %+v", e, c)
	}
}
