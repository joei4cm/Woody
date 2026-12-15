package companion

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
)

func TestCompanionAppearance(t *testing.T) {
	dir := t.TempDir()
	m := New()
	m.LoadAppearance(dir)
	w := &link.Workbench{Ready: true, Scene: "ocean", Member: "dev", CanChat: true, Members: []link.Member{{ID: "dev", Name: "开发", Model: "test-model"}}, Messages: []link.Message{{Name: "开发", Member: "dev", Text: "第一条"}, {Name: "开发", Member: "dev", Text: "第二条"}}}
	h := &host{view: link.Snapshot{Project: "demo", State: "repo-open", Work: w}}
	m.hosts = []*host{h}
	m.selectHost(h)
	h.next = time.Now().Add(time.Hour)
	h.formFor().text = "private-draft"
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatalf("%s: %v %v", name, err, tt.Texts())
		}
		tt.Frame()
	}
	if assets.Scenes[m.landscape].ID != "ocean" {
		t.Fatal("did not use host palette")
	}
	system := m.dark
	click("主题")
	for _, s := range assets.Scenes {
		click(s.Name)
		click("深色")
		if !m.dark || m.theme.Accent != ui.Hex(s.Tokens(true).Action.BrandBg) {
			t.Fatal("wrong palette", s.Name)
		}
	}
	click("星夜")
	click("完成")
	w.Scene = "dunes"
	tt.Frame()
	restored := New()
	restored.LoadAppearance(dir)
	if m.open || restored.preference != (appearance{Scene: "stars", Mode: "dark"}) || m.preference != restored.preference || assets.Scenes[m.landscape].ID != "stars" {
		t.Fatal("lost local preference")
	}
	data, err := os.ReadFile(m.path)
	if err != nil || strings.Contains(string(data), "private-draft") {
		t.Fatal("appearance file", err)
	}
	click("主题")
	click("跟随主机")
	click("跟随系统")
	click("完成")
	if assets.Scenes[m.landscape].ID != "dunes" || m.dark != system {
		t.Fatal("could not resume following host and system")
	}
	click("消息操作")
	if h.formFor().expanded != 1 {
		t.Fatal("previous turn actions hidden")
	}
	click("消息操作")
	for _, item := range []struct{ button, section string }{{"当前模型", "model"}, {"引用文件", "files"}, {"查找消息", "search"}} {
		click(item.button)
		if h.formFor().options != item.section {
			t.Fatal("wrong shortcut", item.button)
		}
		click("完成")
	}
	click("切换会话")
	for _, size := range [][2]int{{1024, 768}, {768, 640}, {690, 350}, {320, 658}, {390, 844}} {
		tt.SetSize(size[0], size[1])
		tt.Frame()
		_, switcher := tt.Find("切换会话")
		_, actions := tt.Find("旁问")
		if actions != (size[1] >= 490) {
			t.Fatal("wrong action bar for viewport", size)
		}
		if size[1] < 490 {
			click("任务")
			click("对话")
		}
		if switcher != (size[0] < 760) || !tt.HasText("第二条") || h.formFor().text != "private-draft" {
			t.Fatal("lost conversation on resize", size)
		}
	}
}

func TestAppearanceFallback(t *testing.T) {
	m := New()
	m.LoadAppearance(t.TempDir())
	if err := os.WriteFile(m.path, []byte(`{"Scene":"unknown","Mode":"unknown"}`), 0600); err != nil {
		t.Fatal(err)
	}
	m.LoadAppearance(filepath.Dir(m.path))
	if m.preference != (appearance{}) {
		t.Fatal("invalid preference overrode defaults")
	}
	m.path = t.TempDir()
	m.setAppearance(appearance{Scene: "ocean"})
	if m.saveError == "" || m.preference.Scene != "ocean" {
		t.Fatal("expected in-memory fallback")
	}
}
