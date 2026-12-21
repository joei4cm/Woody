package discover

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Desktop applications are launchers, never agent runners. Inspection is
// passive and limited to known installation locations, not project trees.
type Desktop struct {
	Name string
	Path string
}

func Desktops() []Desktop {
	home, _ := os.UserHomeDir()
	var found []Desktop
	for _, item := range []struct{ name, binary, windows string }{
		{"Visual Studio Code", "code", "Microsoft VS Code/Code.exe"},
		{"Cursor", "cursor", "cursor/Cursor.exe"},
		{"Antigravity", "antigravity", "Antigravity/Antigravity.exe"},
		{"Windsurf", "windsurf", "Windsurf/Windsurf.exe"},
		{"Zed", "zed", "Zed/Zed.exe"},
		{"Codex", "codex", "Codex/Codex.exe"},
		{"Claude", "claude", "Claude/Claude.exe"},
	} {
		var paths []string
		add := func(dir, file string) {
			if filepath.IsAbs(dir) {
				paths = append(paths, filepath.Join(dir, filepath.FromSlash(file)))
			}
		}
		switch runtime.GOOS {
		case "darwin":
			add("/Applications", item.name+".app")
			add(home, "Applications/"+item.name+".app")
		case "windows":
			add(os.Getenv("LOCALAPPDATA"), "Programs/"+item.windows)
			add(os.Getenv("ProgramFiles"), item.windows)
		case "linux":
			// Desktop launchers must not accidentally invoke text clients.
			if item.binary == "codex" || item.binary == "claude" {
				continue
			}
			for _, dir := range []string{"/usr/bin", "/usr/local/bin", "/snap/bin", "/opt/" + item.binary} {
				add(dir, item.binary)
			}
			add(home, ".local/bin/"+item.binary)
		}
		for _, path := range paths {
			info, err := os.Stat(path)
			if err != nil {
				continue
			}
			if runtime.GOOS == "darwin" && info.IsDir() || info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0111 != 0) {
				found = append(found, Desktop{Name: item.name, Path: path})
				break
			}
		}
	}
	return found
}

func (d Desktop) Launch() error {
	for _, app := range Desktops() {
		if app != d {
			continue
		}
		cmd := exec.Command(d.Path)
		if runtime.GOOS == "darwin" {
			cmd = exec.Command("/usr/bin/open", d.Path)
		}
		dir, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		cmd.Dir = dir
		cmd.Env = desktopEnv()
		if err := cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait()
		return nil
	}
	return errors.New("application not found")
}

func desktopEnv() []string {
	var env []string
	for _, name := range strings.Fields("HOME USER USERPROFILE LOCALAPPDATA APPDATA SYSTEMROOT WINDIR TEMP TMP PATH LANG LC_ALL DISPLAY WAYLAND_DISPLAY XAUTHORITY XDG_RUNTIME_DIR DBUS_SESSION_BUS_ADDRESS") {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	return env
}
