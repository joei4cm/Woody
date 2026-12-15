package assets

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPatchLineNumbers(t *testing.T) {
	lines := []string{"--- a/a.go", "+++ b/a.go", "@@ -9,2 +20,3 @@ func f()", " unchanged", "--- value", "+++ value", "+\t中文", `\ No newline at end of file`, "@@ -25 +36,0 @@", "-deleted", "@@ -0,0 +1 @@", "+added"}
	got := PatchLines(lines)
	want := []PatchLine{
		{Kind: 'f'}, {Kind: 'f'}, {Kind: '@'}, {Kind: ' ', Old: 9, New: 20},
		{Kind: '-', Old: 10}, {Kind: '+', New: 21}, {Kind: '+', New: 22}, {},
		{Kind: '@'}, {Kind: '-', Old: 25}, {Kind: '@'}, {Kind: '+', New: 1},
	}
	for i, row := range want {
		row.Text = lines[i]
		if row != got[i] {
			t.Errorf("row %d got %+v want %+v", i, got[i], row)
		}
	}
	if !isPatch(strings.Join(lines, "\n")) || isPatch("---\n+ item\n- item") {
		t.Fatal("confused patch and markdown list")
	}
}

func TestEmbeddedTypefaces(t *testing.T) {
	registered := map[string]bool{}
	for _, family := range ui.FontFamilies() {
		if family.Registered {
			registered[family.Name] = true
		}
	}
	for _, face := range []string{"Lato", "Inter", "IBM Plex Mono", "JetBrains Mono", "Woody Noto SC", "Woody Sans KR", "Woody Sans Arabic"} {
		if !registered[face] {
			t.Errorf("missing app font %s", face)
		}
	}
	tt := ui.NewTester(func(c *ui.Context) {
		width := func(font, text string) float32 {
			w, _ := c.MeasureText(400, ui.Span{Font: font, Size: 16, Text: text})
			return w
		}
		if width(FontMono, "iiii") != width(FontMono, "WWWW") || width(FontUI, "iiii") >= width(FontUI, "WWWW") {
			t.Fatal("expected monospace code and proportional prose")
		}
	}, 400, 100)
	tt.Frame()
}

func TestMessageCodeCopy(t *testing.T) {
	for _, test := range []struct {
		lang, src string
		mine      bool
	}{
		{"diff", "@@ -9 +10 @@\n-\tbefore()\n+\tafter() // 修改", false},
		{"go", "func main() {\n\tprintln(\"中文\")\n}", true},
		{"patch", strings.Repeat("-old\n+new\n", 160) + "+tail", false},
	} {
		t.Run(test.lang, func(t *testing.T) {
			text := "```" + test.lang + "\n" + test.src + "\n```"
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(Theme(Scenes[1].Tokens(false), false, c.Preferences(), 4))
				ui.Column(c).Fill().Children(func() {
					if test.mine {
						Typefaces{}.Prompt(c, text, "", 84)
					} else {
						Typefaces{}.Answer(c, text, false)
					}
				})
			}, 360, 560)
			tt.SetLocale("en")
			tt.Frame()
			if err := tt.Click("Copy code"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if got := strings.TrimSuffix(tt.Clipboard(), "\n"); got != test.src {
				t.Errorf("code copy differs from source: %q", got[:min(len(got), 100)])
			}
		})
	}
}

func TestLocalizedCodeCopy(t *testing.T) {
	for tag, label := range map[string]string{"zh-Hans": "复制代码", "zh-Hant": "複製程式碼", "ja": "コードをコピー", "de": "Code kopieren", "ar": "نسخ الكود"} {
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(Theme(Scenes[1].Tokens(false), false, c.Preferences(), 4))
			Typefaces{}.Answer(c, "```go\nvar key = \"中文\"\n```", false)
		}, 320, 260)
		tt.SetLocale(tag)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		}
		tt.Frame()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v %v", tag, err, tt.Texts())
		}
		tt.Frame()
		if strings.TrimSpace(tt.Clipboard()) != `var key = "中文"` {
			t.Fatalf("%s: %q", tag, tt.Clipboard())
		}
	}
}
