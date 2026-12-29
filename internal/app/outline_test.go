package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/testui"
)

func TestConversationOutlineUX(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.SetFixture(true)
	m.page = pageResearch
	m.newNotebook()
	n := m.research.current
	n.turns = []exchange{
		{name: "Mika", question: "这周的发布先做什么？", answer: "先解决弱网重试，再验证断线恢复。把日志导出留到下一版。"},
		{name: "Mika", question: "列出交付前的检查项", answer: "**连接与权限**\n- 关闭无线网络，切换到蜂窝网络\n- 重启后核对工作位置\n- 撤销设备并验证访问已停止\n\n**发布准备**\n- 打包桌面与移动端\n- 核对版本号和校验值\n- 归档验收记录"},
		{name: "Mika", question: "给我一个验证命令", answer: "用下列命令覆盖两端的交互逻辑。\n\n~~~sh\ngo test ./internal/app ./internal/companion\n~~~"},
		{name: "Mika", question: "谁负责回归？", answer: "Kai 跟进桌面回归，Mika 验证移动端的网络切换。"},
		{name: "Mika", question: "整理成发版清单", answer: "将打包、验证、发布说明分组，保留验收负责人。"},
		{name: "Mika", question: "给我一段更新说明", answer: "断线重连后，可以回到正在阅读的消息。"},
	}
	n.draft = "继续核对移动端"
	tt := ui.NewTester(m.View, 1120, 780)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "woody-reading")

	if err := tt.Click("对话速览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	testui.Capture(t, tt, "woody-outline")
	tt.Type("go test")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("1 / 6") {
		t.Fatal("wrong results", tt.Texts())
	}
	testui.Capture(t, tt, "search-desktop")
	if err := tt.Click("03 · 给我一个验证命令"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if n.draft != "继续核对移动端" || n.outline.Open || n.reading.Jump != 0 {
		t.Fatal("selection must return to chat without changing the draft")
	}
}

func TestOutlineEarlierProjectTurns(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageDM
	tr := m.thread()
	tr.turns = []turn{{Question: "发布验收", Answer: "needle early"}}
	for range 25 {
		tr.turns = append(tr.turns, turn{Question: "继续", Answer: "后续进度"})
	}
	m.draft = "留在这里"
	tt := ui.NewTester(m.View, 1120, 760)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	clickSave(t, tt, "对话速览")
	tt.Type("needle")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("1 / 26") {
		t.Fatal("expected one result from the older history")
	}
	clickSave(t, tt, "01 · 发布验收")
	tt.Frame()
	if tr.older < 20 || !tt.HasText("needle early") || tr.scroll.Y > 160 || m.draft != "留在这里" || tr.outline.Open {
		t.Fatal("failed to reveal answer in earlier history", tr.scroll, tr.older, m.draft)
	}
	clickSave(t, tt, "对话速览")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tr.outline.Open || m.draft != "留在这里" {
		t.Fatal("escape must dismiss the outline only")
	}
}

func TestGroupOutlineSpeakers(t *testing.T) {
	m := collaborationModel(t)
	m.inRoom = true
	m.page = pageDM
	r := m.groupRoom()
	r.draft = "private notes"
	r.posts = []post{{Name: "我", Text: "review"}, {ID: "provider:qa", Name: "Iris", Text: "tests"}, {ID: "provider:dev", Name: "Mika", Text: "implementation"}, {Name: "我", Text: "next"}}
	tt := ui.NewTester(m.View, 1100, 720)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	clickSave(t, tt, "对话速览")
	tt.Type("Iris tests")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("1 / 4") {
		t.Fatal("group results must stay per speaker")
	}
	clickSave(t, tt, "02 · Iris")
	tt.Frame()
	if r.outline.Open || r.draft != "private notes" || !tt.HasText("implementation") {
		t.Fatal("return to unfiltered group transcript")
	}
}
