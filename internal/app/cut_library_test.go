package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestShelfDesktop(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("")
	m.creative.mode = directorMode
	d := &m.director
	m.cloud.client = m.cloud.client.WithHiggsfield("test-only")
	d.addNode("shot", "夜色中的海岸，远处的灯塔尚未点亮。")
	m.setCanvasModel(workflow.Soul)
	d.addNode("video", "")
	d.setClipModel(0, workflow.SeedanceFrame)
	d.Clips[0].Prompt = "向灯塔推进，保持地平线稳定。"
	d.Clips[0].Source = 0
	d.selectNode(firstClip)
	tt := ui.NewTester(m.View, 1280, 840)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	tap := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
	}
	frame()
	tap("组件库")
	tap("组件名称")
	tt.Type("夜航 · 灯塔推进")
	frame()
	tap("保存子工作流")
	got, err := m.loadComponents()
	if err != nil || len(got) != 1 {
		t.Fatal(err, got, tt.Texts())
	}
	testui.Capture(t, tt, "studio-library-desktop")
	tap("插入子工作流 · 夜航 · 灯塔推进")
	if d.shelf.Open || d.nodeCount() != 4 || d.Clips[1].Source != 1 {
		t.Fatal(d.problem, d.nodeCount())
	}
	r, err := m.compileRoutine(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	d.approved, d.reviewing = r, true
	frame()
	tap("云端调用上限 3")
	if d.cloudLimit == nil || *d.cloudLimit != 3 {
		t.Fatal("limit not bound")
	}
	testui.Capture(t, tt, "studio-budget")
}
