package discover

import (
	"strings"
	"testing"
)

func TestLauncherIsolation(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "secret")
	t.Setenv("GH_TOKEN", "secret")
	for _, v := range desktopEnv() {
		if strings.HasPrefix(v, "OPENAI_API_KEY=") || strings.HasPrefix(v, "GH_TOKEN=") {
			t.Fatal("credential passed to desktop app")
		}
	}
	if (Desktop{Name: "Cursor", Path: "./cursor"}).Launch() == nil {
		t.Fatal("accepted project-local binary")
	}
}
