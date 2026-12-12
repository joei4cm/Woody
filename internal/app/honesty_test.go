package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Normal mode never shows the scripted fake in the member list, and the
// workgroup section is the honest empty state when the project has none.
func TestNormalModeHidesFakeAndShowsEmptyWorkgroupState(t *testing.T) {
	repo := fixture(t)
	m := NewModel(t.TempDir() + "/providers.json")
	m.OpenRepo(repo)
	waitFor(t, func() bool {
		st, _ := m.session.State()
		return st == "repo-open"
	})
	tt := ui.NewTester(m.View, 1280, 800)
	tt.Frame()
	if tt.HasText("scripted fake") {
		t.Fatalf("fake agent visible in normal mode: %v", tt.Texts())
	}
	if !tt.HasText("成员 Agent（真实状态）") {
		t.Fatalf("member group header missing: %v", tt.Texts())
	}
	if !tt.HasText("当前项目还没有工作组") {
		t.Fatalf("honest empty workgroup state missing: %v", tt.Texts())
	}
	if !tt.HasText("+ 新建工作组") {
		t.Fatalf("empty-state create action missing: %v", tt.Texts())
	}
}

// Fixture mode labels the scripted agent explicitly; the label never leaks
// into normal mode.
func TestFixtureModeLabelsFakeAgent(t *testing.T) {
	repo := fixture(t)
	m := NewModel(t.TempDir() + "/providers.json")
	m.SetFixture(true)
	m.OpenRepo(repo)
	waitFor(t, func() bool {
		st, _ := m.session.State()
		return st == "repo-open"
	})
	tt := ui.NewTester(m.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("[测试夹具] scripted fake") {
		t.Fatalf("fixture agent row is not labeled: %v", tt.Texts())
	}
}
