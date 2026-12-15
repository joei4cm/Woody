package locale

import (
	"embed"
	"io/fs"

	"github.com/egoist/mygo/i18n"
	_ "github.com/egoist/mygo/locales/ja"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	_ "github.com/egoist/mygo/locales/zh-Hant"
)

// MyGo renders its own Markdown copy button and text editing menus.
// Supply the common commands for languages without an upstream package.
//
//go:embed native/*.json
var native embed.FS

func init() {
	root, err := fs.Sub(native, "native")
	if err != nil {
		panic(err)
	}
	messages, err := i18n.NewCatalog(root, "en")
	if err != nil {
		panic(err)
	}
	i18n.Register(messages)
}
