package assets

import (
	"embed"
	"strings"

	"github.com/egoist/mygo/ui"
)

//go:embed providers/*.svg
var providerFiles embed.FS

var providerMarks = func() map[string]*ui.SVG {
	result := map[string]*ui.SVG{}
	files, err := providerFiles.ReadDir("providers")
	if err != nil {
		panic(err)
	}
	for _, f := range files {
		data, err := providerFiles.ReadFile("providers/" + f.Name())
		if err != nil {
			panic(err)
		}
		result[strings.TrimSuffix(f.Name(), ".svg")] = ui.MustParseSVG(data)
	}
	return result
}()

var providerNames = map[string]string{
	"google": "gemini", "google-vertex": "google", "google-vertex-anthropic": "google",
	"amazon-bedrock": "bedrock", "azure-cognitive-services": "azure", "github-copilot": "copilot",
	"github-models": "github", "zhipuai": "zhipu", "zai": "zhipu", "zai-coding-plan": "zhipu",
	"alibaba-cn": "alibaba", "moonshotai": "moonshot", "moonshotai-cn": "moonshot",
	"minimax-cn": "minimax", "siliconflow": "siliconcloud", "siliconflow-cn": "siliconcloud",
	"cloudflare-ai-gateway": "cloudflare", "cloudflare-workers-ai": "cloudflare",
	"fireworks-ai": "fireworks", "togetherai": "together", "opencode-go": "opencode",
	"mcode": "minimax", "code-acp": "minimax", "agy": "antigravity", "codex-acp": "codex", "claude-agent-acp": "claude",
}
var providerTints = map[string]string{
	"anthropic": "#ab4b27", "claude": "#c0542c", "deepseek": "#3563df", "gemini": "#466ae3",
	"lmstudio": "#6855cb", "openrouter": "#586787", "codex": "#2861d3", "antigravity": "#2969bf",
	"qwen": "#6544ce", "mistral": "#b55210", "azure": "#1477b3", "nvidia": "#487b11",
	"google": "#2363ce", "cohere": "#276e62", "groq": "#bf4b22", "perplexity": "#167479",
}

var terminalMark = Icon("agent-local")
var endpointMark = Icon("source")

func providerID(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	if name := providerNames[id]; name != "" {
		return name
	}
	return id
}

// ProviderMark keeps catalog, picker, connection summary and Companion in
// sync. Only exact IDs are matched. A model name never implies a host.
func ProviderMark(c *ui.Context, id string, cli bool, size float32) {
	t := c.Theme()
	name := providerID(id)
	icon := providerMarks[name]
	color := t.Text
	if v, ok := providerTints[name]; ok {
		color = ui.Hex(v)
		if t.Dark {
			color = color.Mix(t.Text, .46)
		}
	}
	if icon == nil {
		if cli {
			icon = terminalMark
		} else {
			icon = endpointMark
		}
		color = t.Accent
	}
	if c.Preferences().HighContrast {
		color = t.Text
	}
	badge := ui.Box(c).Size(size, size).Shrink(0).Radius(size * .27).Center().Background(color.Alpha(.085))
	badge.Children(func() { symbol(c, icon, size*.67).TextColor(color) })
}

type SourceOption struct {
	ID, Label, Provider string
	CLI                 bool
}

var dropdown = Icon("down")
var selectedMark = Icon("status-ready")

// SourceSelect preserves stable IDs even when two hosts display the same name.
// SelectBase supplies focus, listbox semantics and keyboard selection.
func SourceSelect(c *ui.Context, id *string, options []SourceOption, placeholder string, height float32) ui.Element {
	t := c.Theme()
	sel := ui.SelectBase(c, id)
	current := SourceOption{Label: placeholder, Provider: *id}
	for _, o := range options {
		if o.ID == *id {
			current = o
			break
		}
	}
	trigger := Feedback(c, sel.Trigger).Height(height).Label(current.Label).Tooltip(current.Label).Gap(8).Padding(0, 9).AlignItems(ui.Center).Border(1, t.Border).Radius(7).Background(t.Surface)
	if trigger.Hovered() {
		trigger.Border(1, t.Accent)
	}
	content := func(o SourceOption) {
		ProviderMark(c, o.Provider, o.CLI, 22)
		ui.Text(c, o.Label).FontSize(13).Basis(0).Grow(1).SingleLine()
	}
	trigger.Children(func() {
		content(current)
		Inline(c, dropdown).TextColor(t.TextMuted)
	})
	sel.Popup(func(panel ui.Element) {
		Enter(c, panel).Padding(4).Background(t.Surface).Radius(10).Border(1, t.Border).Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, .13))
		ui.Scroll(c).MaxHeight(336).Children(func() {
			for _, o := range options {
				item := sel.Item(o.ID).Label(o.Label).Height(max(35, height)).Shrink(0).Gap(8).Padding(0, 8).Radius(6).AlignItems(ui.Center)
				if item.Highlighted() {
					item.Background(t.Surface.Mix(t.Accent, .13))
				}
				item.Children(func() {
					content(o)
					if o.ID == *id {
						Inline(c, selectedMark).TextColor(t.Accent)
					}
				})
			}
		})
	})
	return trigger
}
