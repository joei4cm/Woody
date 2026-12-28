package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestContinuityDesktop(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("")
	m.creative.mode = directorMode
	m.creative.models = []string{"sdxl.safetensors"}
	d := &m.director
	d.trigger = "now"
	for _, text := range []string{"沿着旧码头慢慢走，风掠过衣角。", "回望雾里的灯塔，手搭在木栏杆上。", "抬头望向远处的海鸟。"} {
		d.addNode("shot", text)
		d.proposal.Steps[d.selected].Text = text
	}
	m.setCanvasModel("sdxl.safetensors")
	d.selectNode(0)
	tt := ui.NewTester(m.View, 1320, 940)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	tap := func(k string) {
		t.Helper()
		if err := tt.Click(k); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
	}
	frame()
	tap("角色卡")
	tap("显示名称")
	tt.Type("阿岚")
	frame()
	tap("描述")
	tt.Type("栗色短发，苔绿防风衣，斜挎米白帆布包")
	frame()
	tap("应用节点 02")
	tap("应用节点 03")
	testui.Capture(t, tt, "continuity-desktop")
	tap("应用到画布")
	r, err := m.compileRoutine(time.Now())
	if err != nil || len(r.Steps) != 3 || r.Steps[2].Sampling.Continuity.Character.Name != "阿岚" || d.cue != nil {
		t.Fatal(err, r, d.cue)
	}
	tap("角色卡")
	tap("移除卡片")
	for i := range 3 {
		if d.sample[i].Continuity != (workflow.Continuity{}) {
			t.Fatal("remaining card", i)
		}
	}
}

func TestContinuitySecrets(t *testing.T) {
	t.Setenv("WOODY_CARD_SECRET", "private-credential-value")
	g := workflow.Canvas{Image: "sdxl.safetensors"}
	id := g.Add("shot")
	n := g.Node(id)
	n.Text = "cliffs"
	n.Sampling.Continuity.Character = workflow.Cue{Name: "Ari", Description: "copper braid"}
	studio := &deviceStudio{}
	if !studio.acceptsCanvas(g) {
		t.Fatal("safe card blocked")
	}
	n.Sampling.Continuity.Character.Description = "private-credential-value"
	if studio.acceptsCanvas(g) {
		t.Fatal("secret accepted into device canvas")
	}
	if _, ok := (nodeSettings{Sampling: n.Sampling}).values(g.Image, ""); ok {
		t.Fatal("secret accepted for generation")
	}
}
