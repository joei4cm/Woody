// Package locale translates workbench UI messages. Keys are the source
// messages. Operation IDs, model output, paths and user data stay unchanged.
package locale

import (
	"embed"
	"encoding/json"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed catalog/*.json
var files embed.FS

var languages = []struct{ tag, name string }{
	{"zh-Hans", "简体中文"}, {"zh-Hant", "繁體中文"}, {"en", "English"}, {"ja", "日本語"}, {"ko", "한국어"},
	{"es", "Español"}, {"it", "Italiano"}, {"de", "Deutsch"}, {"nl", "Nederlands"}, {"fr", "Français"},
	{"pt", "Português"}, {"pl", "Polski"}, {"ru", "Русский"}, {"uk", "Українська"}, {"tr", "Türkçe"},
	{"id", "Bahasa Indonesia"}, {"vi", "Tiếng Việt"}, {"ar", "العربية"},
}

var configured bool

// Tags lists all available language choices in picker order.
func Tags() []string {
	tags := make([]string, len(languages))
	for i, l := range languages {
		tags[i] = l.tag
	}
	return tags
}

// Configure lets MyGo match OS preferences and remember overrides in the
// app's user data directory. Companion never inherits the host's language.
func Configure() {
	configured = true
	mygo.App.SetLanguages(Tags()...)
}

func Tag(s string) string {
	lang, rest, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(s, "_", "-")), "-")
	if lang == "zh" {
		script, _, _ := strings.Cut(rest, "-")
		switch script {
		case "hant", "tw", "hk", "mo":
			return "zh-Hant"
		}
		return "zh-Hans"
	}
	for _, l := range languages[2:] {
		if l.tag == lang {
			return l.tag
		}
	}
	return "zh-Hans"
}

var catalogs sync.Map

func catalog(tag string) map[string]string {
	if v, ok := catalogs.Load(tag); ok {
		return v.(map[string]string)
	}
	data, err := files.ReadFile("catalog/" + tag + ".json")
	var messages map[string]string
	if err != nil || json.Unmarshal(data, &messages) != nil {
		return nil
	}
	catalogs.Store(tag, messages)
	return messages
}

func Text(tag, source string) string {
	if source == "" || tag == "" || tag == "zh-Hans" {
		return source
	}
	id := Tag(tag)
	if id == "zh-Hans" {
		return source
	}
	if msg := catalog(id)[source]; msg != "" {
		return msg
	}
	if id != "en" && id != "zh-Hant" {
		if msg := catalog("en")[source]; msg != "" {
			return msg
		}
	}
	return source
}

func T(c *ui.Context, source string) string {
	text := Text(c.Locale(), source)
	if strings.Contains(source, "Ctrl ") {
		return Shortcut(text)
	}
	return text
}

// Shortcut formats application hints only. User text is never rewritten.
func Shortcut(hint string) string {
	if ui.Cmd == ui.Super {
		return strings.ReplaceAll(hint, "Ctrl ", "⌘ ")
	}
	return hint
}

// Confirm builds the display label only. Callers keep the original action ID.
func Confirm(c *ui.Context, action string) string {
	if action == "" {
		return T(c, "确认")
	}
	if strings.HasPrefix(Tag(c.Locale()), "zh-") {
		return T(c, "确认") + T(c, action)
	}
	return T(c, "确认") + " · " + T(c, action)
}

func Picker(c *ui.Context, icon *ui.SVG) {
	chosen := ""
	if configured {
		chosen = mygo.App.ChosenLocale()
	}
	selectLanguage(c, icon, chosen, func(tag string) {
		if configured {
			mygo.App.SetLocale(tag)
		}
	})
}

func selectLanguage(c *ui.Context, icon *ui.SVG, chosen string, apply func(string)) {
	tag := Tag(chosen)
	current := T(c, "跟随系统")
	names := make([]string, len(languages)+1)
	names[0] = T(c, "跟随系统")
	for i, l := range languages {
		names[i+1] = l.name
		if chosen != "" && l.tag == tag {
			current = l.name
		}
	}
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Icon(c, icon).Size(16, 16).Shrink(0).FontSize(16).TextColor(c.Theme().TextMuted)
		ui.Text(c, T(c, "语言")).FontSize(13).SingleLine().Shrink(1)
		ui.Spacer(c)
		if ui.Select(c, &current, names).Label(T(c, "界面语言")).Height(42).Width(170).Changed() {
			next := ""
			for _, l := range languages {
				if l.name == current {
					next = l.tag
					break
				}
			}
			apply(next)
		}
	})
}
