package mux

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstalled(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	data, e := os.ReadFile("../../../examples/multiplexers/tmux.json")
	if e != nil {
		t.Fatal(e)
	}
	p, e := Install(string(data))
	if e != nil || p.pane([]byte("%32\n")) != "%32" || p.pane([]byte("bad")) != "" {
		t.Fatal(e)
	}
	if _, e = Install(string(data)); e == nil {
		t.Fatal("overwritten")
	}
	if _, e = Install(string(builtin)); e == nil {
		t.Fatal("shadowed built-in")
	}
	all, bad := Installed()
	if len(all) != 2 || len(bad) != 0 || all[0].Key != "herdr" {
		t.Fatal(all, bad)
	}
	if _, e = Resolve(p.Key); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(Directory(), "tmux.json"), append(data, ' '), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = Resolve(p.Key); e == nil {
		t.Fatal("changed plugin ran")
	}
	if _, e = Resolve("../tmux"); e == nil {
		t.Fatal("unsafe id")
	}
	for _, bad := range []string{strings.Replace(string(data), "{pane}", "target", 1), strings.Replace(string(data), `"tmux"`, `"../tmux"`, 1), strings.Replace(string(data), "v1", "v2", 1)} {
		if _, e := parse([]byte(bad), "tmux"); e == nil {
			t.Fatal("accepted bad manifest")
		}
	}
}
