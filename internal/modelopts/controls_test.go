package modelopts

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCodexCatalog(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	bundled := Codex()["gpt-6.3-astra"]
	if !bundled.Allows(272000) || !bundled.Allows(872000) || bundled.Allows(1000000) || !bundled.Supports("xhigh") {
		t.Fatal(bundled)
	}
	raw := `{"models":[
 {"slug":"gpt-6.3-astra","visibility":"list","context_window":400000,"max_context_window":1000000,
  "supported_reasoning_levels":[{"effort":"low"},{"effort":"max"},{"effort":"--invalid"}]},
 {"slug":"hidden","visibility":"hide","context_window":250000},
 {"slug":"fixed","context_window":100000,"max_context_window":100000}]}`
	if err := os.WriteFile(filepath.Join(dir, "models_cache.json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	c := Codex()
	p := c["gpt-6.3-astra"]
	if len(c) != 2 || !p.Allows(0) || !p.Allows(400000) || !p.Allows(1000000) || p.Allows(500000) || p.Allows(-1) || p.Supports("--invalid") || p.Supports("high") || !p.Supports("max") || c["fixed"].Allows(100000) {
		t.Fatal(c)
	}
	if OpenAI("gpt-6.3-astra").Supports("ultra") || OpenAI("gpt-6.3-astra").Allows(400000) {
		t.Fatal("leaked CLI setting")
	}
}
