// Package modelopts describes settings that the selected transport can actually apply.
package modelopts

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type Controls struct {
	Standard, Extended int    `json:",omitempty"`
	LocalMax           int    `json:",omitempty"`
	Efforts            string `json:",omitempty"`
	NoTools            bool   `json:",omitempty"`
	NoTemperature      bool   `json:",omitempty"`
}

func (p Controls) Allows(n int) bool {
	if n == 0 {
		return true
	}
	if p.LocalMax > 0 {
		return n >= MinLocal && n <= p.LocalMax
	}
	return p.Standard > 0 && p.Extended > p.Standard && (n == p.Standard || n == p.Extended)
}

const MinLocal = 1024

func (p Controls) Levels() []string {
	if p.Efforts == "-" {
		return nil
	}
	if p.Efforts == "" {
		return []string{"low", "medium", "high"}
	}
	return strings.Fields(p.Efforts)
}

func (p Controls) Supports(effort string) bool {
	return effort == "" || slices.Contains(p.Levels(), effort)
}

func OpenAI(id string) Controls {
	if strings.HasPrefix(id, "gpt-4.") || strings.HasPrefix(id, "gpt-4o") {
		return Controls{Efforts: "-"}
	}
	if strings.HasPrefix(id, "gpt-5.") {
		return Controls{Efforts: "low medium high xhigh"}
	}
	if strings.HasPrefix(id, "gpt-6") {
		return Controls{Efforts: "low medium high xhigh max", NoTemperature: true}
	}
	return Controls{}
}

type Catalog map[string]Controls

// Visible presets from openai/codex codex-rs/models-manager/models.json.
// CLI limits are independent of the public Responses API model limits.
func bundled() Catalog {
	return Catalog{
		"gpt-6.3-astra": {Standard: 272000, Extended: 872000, Efforts: "low medium high xhigh max ultra persistent"},
		"gpt-6.2-sol":   {Standard: 500000, Extended: 872000, Efforts: "low medium high xhigh max ultra"},
		"gpt-6.2-astra": {Standard: 272000, Extended: 872000, Efforts: "low medium high xhigh max ultra"},
		"gpt-6-astra":   {Standard: 272000, Extended: 872000, Efforts: "low medium high xhigh max ultra"},
		"gpt-6.1-sol":   {Standard: 500000, Extended: 872000, Efforts: "low medium high xhigh max ultra"},
		"gpt-6.1-terra": {Standard: 500000, Extended: 872000, Efforts: "low medium high xhigh max ultra"},
		"gpt-6-sol":     {Standard: 272000, Extended: 872000, Efforts: "low medium high xhigh max ultra"},
		"gpt-6-luna":    {Standard: 272000, Extended: 872000, Efforts: "low medium high xhigh max"},
		"gpt-5.6-sol":   {Standard: 272000, Extended: 872000, Efforts: "low medium high xhigh max ultra"},
		"gpt-5.6-terra": {Standard: 272000, Extended: 872000, Efforts: "low medium high xhigh max ultra"},
		"gpt-5.6-luna":  {Standard: 272000, Extended: 872000, Efforts: "low medium high xhigh max"},
		"gpt-5.5":       {Standard: 272000, Extended: 272000, Efforts: "low medium high xhigh"},
	}
}

var slug = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._/-]{0,126}$`)

// Prefer the CLI's account-specific list. Only import visible model names,
// numeric limits and recognized effort identifiers, never prompts or auth.
func Codex() Catalog {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		dir, err := os.UserHomeDir()
		if err != nil {
			return bundled()
		}
		home = filepath.Join(dir, ".codex")
	}
	path := filepath.Join(home, "models_cache.json")
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return bundled()
	}
	file, err := os.Open(path)
	if err != nil {
		return bundled()
	}
	defer file.Close()
	var cache struct {
		Models []struct {
			Slug, Visibility string
			Standard         int                       `json:"context_window"`
			Extended         int                       `json:"max_context_window"`
			Levels           []struct{ Effort string } `json:"supported_reasoning_levels"`
		}
	}
	if json.NewDecoder(io.LimitReader(file, 16<<20)).Decode(&cache) != nil {
		return bundled()
	}
	out := Catalog{}
	for _, m := range cache.Models {
		if len(out) >= 64 {
			break
		}
		if m.Visibility != "" && m.Visibility != "list" || !slug.MatchString(m.Slug) || m.Standard < 0 || m.Standard > 4000000 || m.Extended > 4000000 || m.Extended < 0 {
			continue
		}
		var levels []string
		for _, l := range m.Levels {
			switch l.Effort {
			case "none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra", "persistent":
				if !slices.Contains(levels, l.Effort) {
					levels = append(levels, l.Effort)
				}
			}
		}
		if m.Standard == 0 || m.Extended > 0 && m.Extended < m.Standard {
			m.Standard = m.Extended
		}
		out[m.Slug] = Controls{Standard: m.Standard, Extended: m.Extended, Efforts: strings.Join(levels, " ")}
	}
	if len(out) == 0 {
		return bundled()
	}
	return out
}

func CLI(id string) Controls {
	switch id {
	case "pi":
		return Controls{NoTemperature: true, Efforts: "off minimal low medium high xhigh"}
	case "claude":
		return Controls{Efforts: "low medium high max"}
	case "agy":
		return Controls{Efforts: "-"}
	}
	return Controls{}
}

// Efforts accepts protocol identifiers only, in ordinal order.
func Efforts(values []string) string {
	var out []string
	for _, id := range strings.Fields("off none minimal low medium high xhigh max ultra persistent") {
		if slices.Contains(values, id) {
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return "-"
	}
	return strings.Join(out, " ")
}
