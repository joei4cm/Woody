package locale

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
)

func TestCatalogs(t *testing.T) {
	format := regexp.MustCompile(`%[-+.\d]*[vfgsqdt]`)
	en := catalog("en")
	if len(Tags()) != 18 || len(en) < 1000 {
		t.Fatal("Missing catalogs")
	}
	for _, tag := range Tags() {
		if Tag(tag) != tag {
			t.Errorf("Unstable tag %s", tag)
		}
		if tag == "zh-Hans" {
			continue
		}
		d := catalog(tag)
		if len(d) != len(en) {
			t.Errorf("%s: %d entries, want %d", tag, len(d), len(en))
		}
		for k := range en {
			v := d[k]
			if strings.TrimSpace(v) == "" || strings.ContainsRune(v, utf8.RuneError) || !slices.Equal(format.FindAllString(k, -1), format.FindAllString(v, -1)) {
				t.Errorf("%s: %q -> %q", tag, k, v)
			}
		}
		for _, label := range link.Actions {
			if d[label] == "" {
				t.Errorf("%s: no action %s", tag, label)
			}
		}
		for _, pair := range [][2]string{{"保留变更", "回退变更"}, {"保留所选", "撤销所选"}, {"取消", "确认"}, {"待验收", "待审查"}, {"回到上一轮", "回退变更"}} {
			if d[pair[0]] == d[pair[1]] {
				t.Errorf("%s: ambiguous actions %q", tag, pair)
			}
		}
	}
}

func TestLocaleFallback(t *testing.T) {
	for input, want := range map[string]string{"zh_HK": "zh-Hant", "zh-Hant-TW": "zh-Hant", "zh-Hans-SG": "zh-Hans", "EN-gb": "en", "es-419": "es", "pt-BR": "pt", "ar-EG": "ar", "": "zh-Hans", "no": "zh-Hans"} {
		if got := Tag(input); got != want {
			t.Errorf("%q -> %s, want %s", input, got, want)
		}
	}
	if Text("de", "my/file: 保留变更") != "my/file: 保留变更" {
		t.Error("Unknown text changed")
	}
}

func TestLanguagePicker(t *testing.T) {
	chosen := ""
	icon := ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="8"/></svg>`))
	tt := ui.NewTester(func(c *ui.Context) {
		selectLanguage(c, icon, chosen, func(tag string) { chosen = tag })
	}, 320, 640)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(label, err)
		}
		tt.Frame()
	}
	click("界面语言")
	click("English")
	if chosen != "en" {
		t.Fatalf("wrong locale %q", chosen)
	}
	tt.SetLocale(chosen)
	tt.Frame()
	click("Interface language")
	click("System")
	if chosen != "" {
		t.Fatalf("did not clear locale %q", chosen)
	}
}

// Catch untranslated new UI literals in both clients. Dynamic labels and
// messages supplied by a provider are never extracted from user data.
func TestSourceMessages(t *testing.T) {
	for _, pattern := range []string{"../app/*.go", "../app/assets/*.go", "../companion/*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatal(pattern)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			fs := token.NewFileSet()
			f, err := parser.ParseFile(fs, file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) != 2 {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "T" && sel.Sel.Name != "Confirm" {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok || pkg.Name != "locale" {
					return true
				}
				if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					key, _ := strconv.Unquote(lit.Value)
					if catalog("en")[key] == "" {
						t.Errorf("%v: missing %q", fs.Position(lit.Pos()), key)
					}
				}
				return true
			})
		}
	}
}
