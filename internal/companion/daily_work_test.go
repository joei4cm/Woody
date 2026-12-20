package companion

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
)

func TestDailyMobileEdit(t *testing.T) {
	m, _, h := pairedTask()
	m.selectHost(h)
	h.next = time.Now().Add(time.Hour)
	w := h.view.Work
	w.CanRegenerate = true
	w.ReplySummary = "Public summary"
	w.Messages = []link.Message{{Mine: true, Text: "Ask me"}, {Anchor: "a", Name: "Kai", Text: "Sure", Proposal: true}}
	tt := ui.NewTester(m.View, 320, 658)
	tt.Frame()
	for _, label := range []string{"重新编辑", "重新生成", "推理摘要"} {
		b, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok || b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > 321 || b.Bounds.H < 48 {
			t.Error(label, b.Bounds)
		}
	}
	if err := tt.Click("重新编辑"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	f := h.formFor()
	if f.text != "Ask me" || f.mode != "plan" || h.busy {
		t.Fatal("editing must not send", f)
	}
}

func TestDailyReading(t *testing.T) {
	_, _, h := pairedTask()
	f := h.formFor()
	f.jumpToTail = false
	f.readingAnchor = "wanted"
	w := h.view.Work
	w.Messages = []link.Message{{Anchor: "old"}, {Anchor: "wanted"}}
	f.scroll.MaxY = 700
	f.scroll.Y = 90
	f.keepReading(h, 768, 400)
	if h.chatPoint.Jump != 2 {
		t.Fatal("keyboard lost position")
	}
	h.chatPoint.Jump = 0
	f.updateViewport(768, 400)
	w.Messages = w.Messages[1:]
	w.MessageBase++
	f.keepReading(h, 768, 400)
	if h.chatPoint.Jump != 1 {
		t.Fatal("shifted window lost anchor")
	}
	h.chatPoint.Jump = 0
	f.scroll.Y = 690
	f.keepReading(h, 390, 844)
	if h.chatPoint.Jump != 0 {
		t.Fatal("stole tail position")
	}
}

func TestDailyPolling(t *testing.T) {
	_, a, b := pairedTask()
	idle := link.Snapshot{State: "repo-open"}
	if refreshInterval(nil, b, idle) != 12*time.Second || refreshInterval(a, b, idle) != 20*time.Second || refreshInterval(a, a, idle) != 4*time.Second {
		t.Fatal("idle cadence")
	}
	if refreshInterval(nil, a, a.view) > 4*time.Second {
		t.Fatal("pending task delayed")
	}
	a.view.CanCancel = true
	if refreshInterval(a, a, a.view) != time.Second {
		t.Fatal("active work delayed")
	}
	b.client.Endpoint = "https://engineering-workstation-london-02.ts.net"
	if !strings.HasSuffix(b.shortHost(), "02") || len([]rune(b.shortHost())) > 16 {
		t.Fatal(b.shortHost())
	}
}
