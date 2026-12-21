package app

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestBubbleLayoutAndActions(t *testing.T) {
	m := collaborationModel(t)
	m.draft = ""
	thread := m.thread()
	thread.mode = askMode
	thread.turns = []turn{{"如何去重？", "一笔订单\n只入账一次", false, ""}}
	tt := ui.NewTester(m.View, 840, 650)
	tt.Frame()
	q, ok := tt.Find(thread.turns[0].Question)
	if !ok {
		t.Fatal("missing outgoing message")
	}
	a, ok := tt.Find(thread.turns[0].Answer)
	if !ok || a.X+a.W >= q.X || a.Y <= q.Y || a.H <= q.H {
		t.Fatalf("alignment or plain text line breaks lost %v %v", q, a)
	}
	btn, ok := tt.Find("复制回答")
	if !ok || btn.Y < a.Y+a.H {
		t.Fatal("reply actions are not below the text")
	}
	tt.Move(q.X+3, q.Y+3)
	tt.Frame()
	clickSave(t, tt, "重新编辑")
	if m.draft != thread.turns[0].Question {
		t.Fatal("edit lost question")
	}
	m.draft = ""
	m.appearance = appearance{Scene: "stars", Mode: "dark"}
	source := "**方案**\n\n- 只写一次\n\n```go\ncount := 1\n```"
	thread.turns = []turn{{"生成方案", source, true, ""}}
	thread.showLatest = true
	tt.Frame()
	clickSave(t, tt, "复制回答")
	if tt.Clipboard() != source {
		t.Fatalf("lost source markup %q", tt.Clipboard())
	}
	clickSave(t, tt, "转为执行")
	if thread.proposal != source || m.draft != "生成方案" {
		t.Fatal("proposal changed")
	}
}

func TestPendingBubbleAndFollowUp(t *testing.T) {
	for _, stop := range []bool{true, false} {
		release := make(chan struct{})
		m := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"**reply**\"}}\n\n")
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				return
			case <-release:
			case <-time.After(5 * time.Second):
			}
			io.WriteString(w, "data: {\"type\":\"message_stop\"}\n\n")
		})
		th := m.thread()
		th.mode = askMode
		th.turns = nil
		m.draft = "test question"
		tt := ui.NewTester(m.View, 840, 650)
		tt.Frame()
		clickSave(t, tt, "发送任务")
		waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return th.stream != "" || m.waiting == nil })
		tt.Frame()
		if !tt.HasText("test question") || m.draft != "" || th.pending == "" {
			t.Fatalf("pending message not visible %q %s", th.pending, m.toolError)
		}
		if stop {
			clickSave(t, tt, "停止请求")
		} else {
			m.mu.Lock()
			m.draft = "follow up"
			m.mu.Unlock()
			close(release)
		}
		waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
		if th.pending != "" || th.stream != "" {
			t.Error("pending state survived")
		}
		if stop {
			if len(th.turns) != 0 || m.draft != "test question" {
				t.Fatal("cancel lost draft")
			}
		} else if len(th.turns) != 1 || m.draft != "follow up" || !strings.Contains(th.turns[0].Answer, "reply") {
			t.Fatalf("completion lost follow-up %q %s", m.draft, m.toolError)
		}
	}
}

func TestDraftHeightAndReadingWidth(t *testing.T) {
	m := collaborationModel(t)
	th := m.thread()
	th.mode = askMode
	th.turns = []turn{{"问题", "答复", false, ""}}
	m.draft = "简短的一行"
	tt := ui.NewTester(m.View, 1440, 800)
	input := func() ui.Rect {
		t.Helper()
		tt.Frame()
		info, ok := tt.Access("任务描述")
		if !ok || info.Bounds.W > 728 || info.Bounds.W < 640 {
			t.Fatalf("unexpected text width %+v", info.Bounds)
		}
		return info.Bounds
	}
	short := input()
	m.draft = strings.Repeat("这是写给成员的多行要求。\n", 40)
	long := input()
	if long.H <= short.H || long.H > 130 || long.Y >= short.Y {
		t.Fatalf("draft should grow upwards within budget: %v %v", short, long)
	}
	m.draft = ""
	if r := input(); r.H != short.H {
		t.Fatalf("editor did not collapse: %+v", r)
	}
}
