package companion

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestPhoneSweep(t *testing.T) {
	m, h, v, _ := resultFixture()
	e := &h.studio.canvas.editor
	e.inspect(v.Canvas.Graph.Nodes[0].ID)
	tt := ui.NewTester(m.View, 390, 844)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	tap := func(k string) {
		t.Helper()
		if err := tt.Click(k); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
	}
	tap("批量试验")
	tap("CFG")
	testui.Capture(t, tt, "sweep-phone")
	tap("应用到画布")
	if len(e.graph.Nodes) != 8 || e.graph.Nodes[4].Sampling.CFG != 7.5 {
		t.Fatal(e.graph.Nodes)
	}
}
func TestPhoneStoryboard(t *testing.T) {
	m, h, v, _ := resultFixture()
	e := &h.studio.canvas.editor
	v.Canvas = &link.CanvasSlot{}
	*e = canvasEditor{storyID: "one"}
	v.PlannerName, v.Planner = "Mika", "writer"
	h.studio.draft = "做一段海边灯塔从黄昏到点亮的短片"
	g, err := workflow.Storyboard(`{"steps":[{"tool":"shot","text":"黄昏，白色灯塔伫立在海边。"},{"tool":"shot","text":"霓蓝暮色下，暖光从塔顶透出。"}],"clips":[{"frame":1,"motion":"海面起伏，向前推进。"},{"frame":2,"motion":"灯光扫过海面。"}],"order":[1,2]}`, []string{workflow.Soul, workflow.SeedanceFrame})
	if err != nil {
		t.Fatal(err)
	}
	v.Story = &link.CanvasSlot{Graph: g, Version: "one"}
	tt := ui.NewTester(m.View, 390, 844)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "story-phone")
	if err := tt.Click("应用到画布"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	tt.Frame()
	if len(e.graph.Nodes) != 5 || v.Canvas.Graph.Nodes != nil {
		t.Fatal("bad application", e.graph)
	}
}

func TestNarrowSweepLanguages(t *testing.T) {
	m, h, v, _ := resultFixture()
	e := &h.studio.canvas.editor
	e.inspect(v.Canvas.Graph.Nodes[0].ID)
	e.page, e.sweep = "sweep", workflow.NewSweep("CFG", workflow.Sampling{Seed: 13})
	tt := ui.NewTester(m.View, 320, 740)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true, TextScale: 1.3})
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		tt.Frame()
		tt.Frame()
		tt.Frame()
		for _, key := range []string{"CFG", "应用到画布"} {
			b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(tag, key))
			r := b.Bounds
			if !ok || r.H < 43.99 || r.W < 43.99 || r.X < 0 || r.X+r.W > 321 {
				t.Errorf("%s %s %+v", tag, key, r)
			}
		}
	}
}
