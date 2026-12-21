package companion

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"strconv"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/modelopts"
	"woody/internal/testui"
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

func TestCompactChatControls(t *testing.T) {
	w := &link.Workbench{Ready: true, CanChat: true, CanWrite: true, Member: "dev", Members: []link.Member{{Name: "开发", ID: "dev", Model: "demo-model", Managed: true, Prompt: "保留系统提示词"}}}
	h := &host{view: link.Snapshot{Work: w, Project: "demo", State: "repo-open"}, next: time.Now().Add(time.Hour)}
	m := &Model{selected: h, hosts: []*host{h}}
	tt := ui.NewTester(m.View, 320, 658)
	for _, width := range []int{320, 360, 390, 760, 1024} {
		tt.SetSize(width, 658)
		tt.Frame()
		var previous float32
		for _, label := range []string{"执行", "询问", "规划", "引用文件", "查找消息", "发送"} {
			role := ui.RoleButton
			if label == "执行" || label == "询问" || label == "规划" {
				role = ui.RoleRadio
			}
			btn, ok := tt.AccessByRole(role, label)
			b := btn.Bounds
			if !ok || b.W < 48 || b.H < 48 || b.X < previous || b.X+b.W > float32(width) || b.Y+b.H > 658 {
				t.Fatalf("width %d: %s, misplaced touch target %+v", width, label, b)
			}
			previous = b.X + b.W
		}
		if width < 760 {
			b, ok := tt.AccessByRole(ui.RoleButton, "切换会话")
			if !ok || b.Bounds.Y+b.Bounds.H > 48 {
				t.Fatalf("expected one header row: %v", b.Bounds)
			}
		}
	}
	tt.SetSize(390, 844)
	tt.Frame()
	for _, key := range []string{"设置", "开发", "角色与提示词", "角色与提示词"} {
		if err := tt.Click(key); err != nil {
			t.Fatal(key, err)
		}
		tt.Frame()
	}
	if h.details || h.editor == nil || h.editor.Prompt != "保留系统提示词" {
		t.Fatal("collapsing advanced settings changed the prompt")
	}
}

func TestCompanionPanels(t *testing.T) {
	dir := t.TempDir()
	m := New()
	m.LoadAppearance(dir)
	w := &link.Workbench{Ready: true, CanChat: true, Member: "dev", Members: []link.Member{{ID: "dev", Name: "开发"}}}
	h := &host{view: link.Snapshot{Project: "one", State: "repo-open", Work: w}, next: time.Now().Add(time.Hour)}
	m.hosts = []*host{h}
	m.selected = h
	m.pairing = false
	h.formFor().text = "private"
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("主题")
	if !tt.HasText("工作台布局") {
		t.Fatalf("missing controls %v", tt.Texts())
	}
	click("完成")
	m.panels.Nav.Hidden = true
	m.panels.Side.Hidden = true
	m.panels.Input.Hidden = true
	m.savePanels()
	m.LoadAppearance(dir)
	tt.Frame()
	if !m.panels.Nav.Hidden || !m.panels.Input.Hidden || !m.panels.Side.Hidden {
		t.Fatal("hidden state lost")
	}
	click("展开输入区")
	click("展开导航栏")
	tt.SetSize(800, 730)
	tt.Frame()
	click("切换会话")
	if h.panel != "roster" {
		t.Fatal("hidden sidebar made members inaccessible")
	}
	h.panel = ""
	m.panels.Side = assets.Pane{Size: 390}
	tt.Frame()
	if m.sideWidth(800) > 292 || m.sideWidth(1200) != 390 || h.formFor().text != "private" {
		t.Fatal("rotation lost draft or desktop width")
	}
}

func TestClientUpdatesBeforePairing(t *testing.T) {
	m := New()
	tt := ui.NewTester(m.View, 320, 640)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	for _, label := range []string{"设置", "关于与更新"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
	}
	b, ok := tt.AccessByRole(ui.RoleButton, "检查更新")
	if !ok || b.Bounds.H < 48 || b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > 320 {
		t.Fatal("client update target unavailable", b.Bounds, tt.Texts())
	}
	testui.Capture(t, tt, "bullseye-updates")
}

func TestCompanionTypography(t *testing.T) {
	dir := t.TempDir()
	m := New()
	m.LoadAppearance(dir)
	tt := ui.NewTester(m.View, 320, 640)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	for _, name := range []string{"设置", "字体与间距", "IBM Plex Mono", "JetBrains Mono", "标准", "宽松", "完成"} {
		if err := tt.Click(name); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		tt.Frame()
	}
	restored := New()
	restored.LoadAppearance(dir)
	if m.open || restored.typePicker.Active != (assets.Typefaces{Code: "JetBrains Mono", Tracking: 2}) {
		t.Fatalf("phone preferences: %+v", restored.typePicker.Active)
	}
}

func TestCompactChatRouting(t *testing.T) {
	w := &link.Workbench{Ready: true, CanChat: true, Member: "dev", Members: []link.Member{{ID: "dev", Name: "开发", Model: "qwen", Source: "ollama"}, {ID: "qa", Name: "测试", Source: "grok", CLI: true, Reader: true}}, Presets: []link.Preset{{ID: "openai", Name: "OpenAI"}}}
	h := &host{view: link.Snapshot{Work: w, Project: "demo", State: "repo-open"}, next: time.Now().Add(time.Hour)}
	m := &Model{selected: h, hosts: []*host{h}}
	f := h.formFor()
	f.options = "model"
	f.text = "keep draft"
	w.Window = link.ContextUsage{Size: 100000, Used: 25000, Reported: true}
	f.chat = link.ChatOptions{Output: "2048", Temperature: "0.8"}
	tt := ui.NewTester(m.View, 320, 700)
	tt.Frame()
	if _, ok := tt.Find("剩余 75,000"); !ok {
		t.Fatal("missing context measurement")
	}
	for _, label := range []string{"跟随成员 · ollama", "测试 · grok"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(label, err)
		}
		tt.Frame()
	}
	if f.chat != (link.ChatOptions{Source: "qa"}) || f.text != "keep draft" {
		t.Fatalf("wrong draft after switch: %+v", f.chat)
	}
	if _, ok := tt.Find("输入消息"); !ok {
		t.Fatal("model options replaced the conversation")
	}
	if _, ok := tt.Find("剩余 75,000"); ok {
		t.Fatal("stale context measurement")
	}
	if _, ok := tt.Find("更多参数"); ok {
		t.Fatal("unexpected API-only section")
	}
	if _, ok := tt.Find("关闭流式回复"); ok {
		t.Fatal("API-only field on CLI")
	}
	if err := tt.Click("输入消息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if f.options != "" || f.text != "keep draft" {
		t.Fatal("did not resume draft")
	}
}

func TestCompactChatCodexWindow(t *testing.T) {
	w := &link.Workbench{Ready: true, CanChat: true, Member: "dev", Members: []link.Member{{ID: "dev", Name: "Dev", Model: "gpt-6.3-astra", Source: "codex", CLI: true}}, Window: link.ContextUsage{Size: 400000, Used: 100000, Reported: true}, Controls: modelopts.Controls{Standard: 400000, Extended: 1000000, Efforts: "low high max"}}
	h := &host{view: link.Snapshot{Work: w, Project: "demo", State: "repo-open"}, next: time.Now().Add(time.Hour)}
	m := &Model{selected: h, hosts: []*host{h}}
	f := h.formFor()
	f.options = "model"
	f.text = "draft"
	tt := ui.NewTester(m.View, 320, 700)
	tt.Frame()
	if err := tt.Click("1M"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if f.chat.Window != 1000000 || f.text != "draft" {
		t.Fatal(f.chat)
	}
	if _, ok := tt.Find("剩余 300,000"); ok {
		t.Fatal("stale usage")
	}
	if err := tt.Click("400K"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if f.chat.Window != 400000 {
		t.Fatal(f.chat)
	}
}

func TestTabletInbox(t *testing.T) {
	m, _, _ := pairedTask()
	m.selected = nil
	tt := ui.NewTester(m.View, 1024, 744)
	tt.Frame()
	if !tt.HasText("工作中心") || tt.HasText("连接一台主机") {
		t.Fatal(tt.Texts())
	}
	for _, width := range []int{1024, 768} {
		tt.SetSize(width, 744)
		tt.Frame()
		item, ok := tt.AccessByRole(ui.RoleButton, "Atlas · 待确认")
		if !ok || item.Bounds.X < 269+15 || item.Bounds.X+item.Bounds.W > float32(width)-15 || item.Bounds.H < 48 {
			t.Fatalf("tablet action at %d: %+v", width, item.Bounds)
		}
	}
	if err := tt.Click("＋ 主机"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !m.pairing || !tt.HasText("连接一台主机") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if m.pairing || m.selected != nil || !tt.HasText("工作中心") {
		t.Fatal("did not return to the inbox", tt.Texts())
	}
}

func TestMessageActions(t *testing.T) {
	m, _, h := pairedTask()
	m.selectHost(h)
	h.next = time.Now().Add(time.Hour)
	w := h.view.Work
	w.Messages = []link.Message{{Anchor: "a", Name: "Kai", Text: "old"}, {Anchor: "b", Name: "Kai", Text: "new"}}
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	if err := tt.Click("消息操作"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if h.formFor().expanded != 1 {
		t.Fatal("missing old actions")
	}
	if err := tt.Click("引用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if h.formFor().text != "「old」\n" {
		t.Fatal("wrong quote", h.formFor().text)
	}
	w.Messages[0] = link.Message{Anchor: "c", Name: "Kai", Text: "replacement"}
	tt.Frame()
	if h.formFor().expanded != 0 {
		t.Fatal("actions migrated to replacement message")
	}
}

func TestMobileChatMedia(t *testing.T) {
	item := link.Output{ID: strings.Repeat("A", 26), Digest: strings.Repeat("a", 64), Size: 61952, Format: "png"}
	w := &link.Workbench{MediaInputs: true, Ready: true, CanChat: true, Member: "dev", Members: []link.Member{{ID: "dev", Name: "Mika", ACP: true, Reader: true}}, Studio: &link.StudioView{Items: []link.Output{item}}}
	w.Messages = []link.Message{{Anchor: "1", Text: "画一片傍晚的山林", Mine: true}, {Anchor: "2", Name: "Mika", Text: "傍晚的山林", Media: item.ID}}
	h := &host{view: link.Snapshot{Work: w, Project: "林间", State: "repo-open", Control: true}, next: time.Now().Add(time.Hour)}
	m := &Model{selected: h, hosts: []*host{h}}
	m.softKeyboard = true
	tt := ui.NewTester(m.View, 320, 780)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("预览"); !ok || h.studio.transfer != nil {
		t.Fatal("expected opt-in preview", tt.Texts())
	}
	h.studio.inline, h.studio.picture = item, assets.Scenes[0].Art
	for _, width := range []int{320, 768} {
		tt.SetSize(width, 780)
		tt.Frame()
		tt.Frame()
		testui.Capture(t, tt, "bullseye-chat-media-"+strconv.Itoa(width))
		if !tt.HasText("PNG · 60.5 KB") {
			t.Fatal("missing image size", tt.Texts())
		}
		copyRect, ok := tt.Find("复制")
		asideRect, found := tt.Find("旁问")
		if !ok || !found || copyRect.Y != asideRect.Y {
			t.Fatal("wrapped message actions", copyRect, asideRect)
		}
		for _, label := range []string{"图生视频", "下载", "收起", "引用素材", "转到工作流"} {
			b, ok := tt.Find(label)
			if !ok || b.X < 0 || b.X+b.W > float32(width) || b.H < 44 {
				t.Fatal(width, label, b, tt.Texts())
			}
		}
	}
	w.Messages[1].Text = "ACP · PNG"
	tt.Frame()
	if tt.HasText("ACP · PNG") {
		t.Fatal("projected a technical placeholder instead of the image")
	}
	if err := tt.Click("引用素材"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	f := h.formFor()
	if !f.canSendMedia(h) || f.media.item != item || f.mode != "ask" {
		t.Fatal("missing one-turn reference")
	}
	f.model = "different"
	if f.canSendMedia(h) {
		t.Fatal("attachment followed a changed model")
	}
	f.model = ""
	h.view.Control = false
	if f.canSendMedia(h) {
		t.Fatal("revoked grant still able to send an image")
	}
	tt.Frame()
	if _, ok := tt.Find("图生视频"); ok {
		t.Fatal("preview survived loss of grant")
	}
}

func TestNextMobileDraft(t *testing.T) {
	w := &link.Workbench{Ready: true, CanChat: true, Member: "dev", Members: []link.Member{{ID: "dev", Name: "Woody"}}, Messages: []link.Message{{Anchor: "1", Text: "请帮我做一个视频开场。", Mine: true}, {Anchor: "2", Name: "Woody", Text: "第一镜从林间的松针缓慢拉远，第二镜用海面反光接住晨光。"}}}
	h := &host{view: link.Snapshot{Work: w, Project: "山海", State: "repo-open"}, next: time.Now().Add(time.Hour)}
	m := &Model{selected: h, hosts: []*host{h}}
	f := h.formFor()
	f.mode = "ask"
	tt := ui.NewTester(m.View, 360, 780)
	tt.SetLocale("zh-Hans")
	m.softKeyboard = true
	const label = "按镜头列出画面、运镜和时长。"
	for _, width := range []int{320, 768, 390} {
		tt.SetSize(width, 790)
		tt.Frame()
		tt.Frame()
		testui.Capture(t, tt, "bullseye-"+strconv.Itoa(width))
		b, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok || b.Bounds.H < 48 || b.Bounds.X < 0 || b.Bounds.Y+b.Bounds.H > 790 || b.Bounds.X+b.Bounds.W > float32(width) {
			t.Fatal(width, b.Bounds, tt.Texts())
		}
	}
	tt.SetSize(390, 450)
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "bullseye-keyboard")
	if !tt.HasText("空格") {
		t.Fatal("space shortcut lost after keyboard resize", tt.Texts())
	}
	if err := tt.Click("输入消息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type(" ")
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "bullseye-draft")
	if h.formFor().text != label || h.busy {
		t.Fatal("expected draft only")
	}
	prev := f.text
	tt.Type("!")
	tt.Frame()
	tt.Frame()
	if f.text != prev+"!" {
		t.Fatal("lost composer focus or caret", f.text)
	}

}
