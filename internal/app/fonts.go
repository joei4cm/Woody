package app

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

// The interface font falls back to a serif CJK face whose punctuation sits
// off the line, with a gap before a full stop. A subset of Noto Sans CJK SC,
// holding the characters the window actually draws, is registered under the
// same family so the fallback is the sans face and the marks follow the word
// before them. The subset is the SC face of Noto Sans CJK, kept to the
// codepoints the views use; the full face is about nineteen megabytes.
//
//go:embed assets/fonts/noto-sans-sc.otf
var notoSansSC []byte

func init() {
	if err := ui.RegisterFont(notoSansSC, ""); err != nil {
		panic("cjk font: " + err.Error())
	}
}
