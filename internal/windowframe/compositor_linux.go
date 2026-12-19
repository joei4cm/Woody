//go:build linux && !android && (amd64 || arm64)

package windowframe

import "github.com/ebitengine/purego"

// mygo loads GTK 3 globally. Without a compositor (e.g. bare X11),
// transparent corners would be black. Fall back to the system frame.
func compositedLinux() bool {
	get, err := purego.Dlsym(purego.RTLD_DEFAULT, "gdk_screen_get_default")
	if err != nil {
		return false
	}
	check, err := purego.Dlsym(purego.RTLD_DEFAULT, "gdk_screen_is_composited")
	if err != nil {
		return false
	}
	var screen func() uintptr
	var composited func(uintptr) int32
	purego.RegisterFunc(&screen, get)
	purego.RegisterFunc(&composited, check)
	s := screen()
	return s != 0 && composited(s) != 0
}
