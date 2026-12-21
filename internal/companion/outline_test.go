package companion

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
)

func TestMobileReadingUX(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	h.tab = chat
	w := h.view.Work
	w.Messages = []link.Message{
		{Mine: true, Text: "发布流程怎么安排？", Anchor: "a"},
		{Name: "Kai", Text: "先在两台设备上核对工作位置，再跑网络切换回归。", Anchor: "b"},
		{Mine: true, Text: "先测哪些设备？", Anchor: "c"},
		{Name: "Kai", Text: "手机跑竖屏，平板检查分屏。两端都要覆盖断线重连。", Anchor: "d"},
		{Mine: true, Text: "如果断线怎么办？", Anchor: "e"},
		{Name: "Kai", Text: "恢复后先检查回执和最新状态。确认没有重复执行后再继续。", Anchor: "f"},
		{Mine: true, Text: "帮我整理验收标准", Anchor: "g"},
		{Name: "Kai", Text: "对话位置、未发送的草稿和任务状态都要保持一致。", Anchor: "h"},
	}
	f := h.formFor()
	f.text = "记下验收结果"
	tt := ui.NewTester(m.View, 360, 780)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "bullseye-reading")

	if err := tt.Click("对话速览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	testui.Capture(t, tt, "bullseye-outline")
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if f.outline.Open || m.selected != h || f.text != "记下验收结果" {
		t.Fatal("back should restore the draft without leaving chat")
	}
	if err := tt.Click("对话速览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("02 · 先测哪些设备？"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if f.text != "记下验收结果" || f.outline.Open || h.chatPoint.Jump != 0 {
		t.Fatal("selection must return to chat without changing the draft")
	}
}

func TestOutlineTruncatedChat(t *testing.T) {
	w := &link.Workbench{Messages: []link.Message{{Name: "Mika", Text: "earlier"}, {Mine: true, Text: "one"}, {Name: "Kai", Text: "two", Media: "frame"}, {Mine: true, Text: "pending"}}}
	rows := chatOutline(w)
	if len(rows) != 3 || rows[0].Answer != "earlier" || rows[1].End != 3 || !rows[1].Media || rows[2].Start != 4 {
		t.Fatal(rows)
	}
	w.InRoom = true
	if len(chatOutline(w)) != 4 {
		t.Fatal("group replies cannot be paired by adjacency")
	}
}

func TestOutlineRotateToEarlierMessage(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	h.tab = chat
	w := h.view.Work
	w.Messages = nil
	for range 24 {
		w.Messages = append(w.Messages, link.Message{Mine: true, Text: "归档"}, link.Message{Name: "Mika", Text: "已完成"})
	}
	tt := ui.NewTester(m.View, 390, 760)
	tt.Frame()
	tt.Frame()
	f := h.formFor()
	f.outline.Toggle()
	tt.Frame()
	h.chatPoint.Jump = 3
	f.jumpToTail = true
	tt.SetSize(760, 390)
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if f.outline.Open || h.chatPoint.Jump != 0 || f.scroll.MaxY < 400 || f.scroll.Y > 300 || h.chatPoint.Visible < 1 || h.chatPoint.Visible > 4 {
		t.Fatalf("jump lost after rotation: visible=%d scroll=%+v", h.chatPoint.Visible, f.scroll)
	}
}
