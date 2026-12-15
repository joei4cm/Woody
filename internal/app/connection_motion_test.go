package app

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestProviderCheckMotion(t *testing.T) {
	m := &Model{editProvider: "ollama", editModel: "qwen3-coder"}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			m.connectionPanel(c, paints(c, m.currentDensity(), m.appearance.landscape().Tokens(false)))
		})
	}, 520, 100)
	tt.SetLocale("zh-Hans")
	for _, reduce := range []bool{false, true} {
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
		m.checkResult = "test status"
		m.checkedSource = m.connectionKey()
		m.checkOK = true
		m.checking = true
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		if slices.Contains(tt.Texts(), m.checkResult) || !slices.Contains(tt.Texts(), "检查中…") {
			t.Fatal("wrong progress", tt.Texts())
		}
		before := bytes.Clone(tt.Image().Pix)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		if bytes.Equal(before, tt.Image().Pix) != reduce {
			t.Fatalf("wrong activity reduce=%v", reduce)
		}
		m.checking = false
		tt.Frame()
		if !slices.Contains(tt.Texts(), m.checkResult) {
			t.Fatal("missing result")
		}
		m.editModel += "-other"
		tt.Frame()
		if slices.Contains(tt.Texts(), m.checkResult) {
			t.Fatal("stale result")
		}
	}
}
