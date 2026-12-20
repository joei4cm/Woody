package companion

import (
	"image"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
)

func TestPhoneAndTablet(t *testing.T) {
	var lock sync.Mutex
	var ops int
	srv, err := link.Listen(&lock, func() link.Snapshot {
		return link.Snapshot{Project: "app", Goal: "test", Version: "first", CanConfirm: true, State: "planned"}
	}, func(cmd link.Command) bool { ops++; return true }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { lock.Lock(); defer lock.Unlock(); srv.Close() }()
	lock.Lock()
	srv.Invite(true)
	code := srv.Code
	lock.Unlock()
	m := New()
	m.endpoint, m.code = srv.Address, code
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(label, err)
		}
		tt.Frame()
	}
	click("手动输入")
	click("核对权限")
	waitPreview(t, m)
	tt.Frame()
	click("配对并连接")
	wait := func() {
		t.Helper()
		for i := 0; i < 200; i++ {
			tt.Frame()
			m.mu.Lock()
			ok := m.selected != nil && !m.selected.busy && m.selected.view.State != ""
			m.mu.Unlock()
			if ok {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("connection timed out")
	}
	wait()
	click("确认计划")
	lock.Lock()
	n := ops
	lock.Unlock()
	if n != 0 {
		t.Fatal("skipped execution confirmation")
	}
	click("开始执行")
	wait()
	lock.Lock()
	n = ops
	lock.Unlock()
	if n != 1 {
		t.Fatal("missing control")
	}
	click("返回")
	if !tt.HasText("app") {
		t.Fatal("missing phone list")
	}
	var otherLock sync.Mutex
	other, err := link.Listen(&otherLock, func() link.Snapshot {
		return link.Snapshot{Project: "alternate", State: "planned", CanConfirm: true}
	}, func(link.Command) bool { t.Error("reader sent control to second host"); return false }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { otherLock.Lock(); defer otherLock.Unlock(); other.Close() }()
	otherLock.Lock()
	other.Invite(false)
	code = other.Code
	otherLock.Unlock()

	tt = ui.NewTester(m.View, 1024, 768)
	tt.Frame()
	wait()
	click("确认计划")
	m.mu.Lock()
	first := m.selected
	first.draft = "unsent"
	armed := first.armed
	m.mu.Unlock()
	if armed != link.Confirm {
		t.Fatal("expected pending confirmation")
	}
	click("＋ 主机")
	m.mu.Lock()
	m.endpoint, m.code = other.Address, code
	m.mu.Unlock()
	tt.Frame()
	click("手动输入")
	click("核对权限")
	waitPreview(t, m)
	tt.Frame()
	click("配对并连接")
	wait()
	tt.Frame()
	m.mu.Lock()
	switched := m.selected != first && m.selected.draft == "" && m.selected.armed == "" && first.armed == ""
	m.mu.Unlock()
	if !switched || !tt.HasText("只读") || !tt.HasText("alternate") {
		t.Fatal("failed to isolate the two hosts")
	}
	if _, ok := tt.Find("确认计划"); ok {
		t.Fatal("controls on read-only device")
	}
	click(srv.Address)
	wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.selected != first || first.draft != "unsent" || first.armed != "" {
		t.Fatal("lost draft or restored stale confirmation")
	}
}

func TestNativeWorkbench(t *testing.T) {
	for _, width := range []int{360, 390, 768, 1024} {
		w := &link.Workbench{Ready: true, Revision: "a", Member: "dev", CanChat: true, CanWrite: true, Group: "g", Members: []link.Member{{Name: "应用开发", ID: "dev", Writer: true, Reader: true, Managed: true, Source: "local"}}, Groups: []link.Group{{ID: "g", Name: "产品组", Members: []string{"dev"}}}, Messages: []link.Message{{Name: "应用开发", Text: "验证方案", Member: "dev"}}}
		h := &host{client: link.Client{Endpoint: "https://demo.ts.net"}, view: link.Snapshot{Project: "demo", Branch: "main", Agent: "应用开发", State: "repo-open", Work: w, Control: true}, next: time.Now().Add(time.Hour)}
		m := &Model{hosts: []*host{h}, selected: h}
		tt := ui.NewTester(m.View, width, 844)
		tt.Frame()
		click := func(s string) {
			t.Helper()
			if e := tt.Click(s); e != nil {
				t.Fatalf("width %d: %s: %v %v", width, s, e, tt.Texts())
			}
			tt.Frame()
		}
		if width < 760 {
			click("切换会话")
			click("返回会话")
		} else if !tt.HasText("产品组") {
			t.Fatal("missing sidebar")
		}
		click("回复")
		if h.formFor().quote == "" {
			t.Fatal("reply context")
		}
		click("移除引用")
		click("执行")
		h.formFor().text = "phone draft"
		click("旁问")
		if h.formFor().text != "" {
			t.Fatal("aside inherited draft")
		}
		click("退出独立模式")
		if h.formFor().text != "phone draft" {
			t.Fatal("lost private draft")
		}
		h.parts = []link.Part{{Kind: "实现", Member: "dev"}, {Kind: "复核", Member: "dev", After: []int{0}}}
		click("协作")
		click("模块 2")
		if h.node != 1 {
			t.Fatal("module selection")
		}
		click("设置")
		click("主题")
		click("大海")
		click("完成")
		if m.landscape != 1 {
			t.Fatal("theme")
		}
		click("对话")
		if h.formFor().text != "phone draft" {
			t.Fatal("lost draft")
		}
		h.view.State = "reviewing"
		h.view.Tests = "passed"
		h.view.Goal = "check"
		w.Review = &link.Review{Round: 1, Files: []string{"a.go"}, Diff: "+ new"}
		click("任务")
		click("回退变更")
		if h.pending == nil || h.pending.Revision != "a" || !h.pending.Confirmed || h.busy {
			t.Fatal("missing review guard")
		}
		click("取消")
		click("保留变更")
		updated := *w
		updated.Revision = "b"
		s := h.view
		s.Work = &updated
		h.syncDesk(s)
		if h.pending != nil {
			t.Fatal("stale confirmation")
		}
		tt.Frame()
		click("协作板")
		click("交付物")
		click("当前任务")
	}
}

func TestBullseyeHeader(t *testing.T) {
	for _, tc := range []struct {
		width int
		bar   ui.TitleBar
	}{
		{320, ui.TitleBar{}}, {390, ui.TitleBar{}}, {820, ui.TitleBar{}},
		{980, ui.TitleBar{Left: 120, Height: 48}}, {980, ui.TitleBar{Right: 120, Height: 48}},
	} {
		m := New()
		tt := ui.NewTester(m.View, tc.width, 760)
		tt.SetTitleBar(tc.bar)
		tt.Frame()
		if tt.HasText("Companion") {
			t.Error("legacy label in client header")
		}
		for _, name := range []string{"Bullseye", "主题"} {
			b, ok := tt.Find(name)
			if !ok || b.X < tc.bar.Left || b.X+b.W > float32(tc.width)-tc.bar.Right || b.W < 32 {
				t.Errorf("%s overlaps system controls at %+v: %+v", name, tc, b)
			}
		}
	}
}

func TestFirstPairingLayout(t *testing.T) {
	for _, width := range []int{320, 390, 820, 1024} {
		m := New()
		tt := ui.NewTester(m.View, width, 768)
		tt.Frame()
		if tt.HasText("我的主机   0") {
			t.Errorf("empty rail on first launch at %d", width)
		}
		b, ok := tt.AccessByRole(ui.RoleButton, "附近的主机")
		if !ok || b.Bounds.H < 48 || b.Bounds.W > 661 || b.Bounds.X < 15 ||
			b.Bounds.X*2+b.Bounds.W < float32(width)-1 || b.Bounds.X*2+b.Bounds.W > float32(width)+1 {
			t.Errorf("first pairing action at %d: %+v", width, b.Bounds)
		}
	}
}

func waitPreview(t *testing.T, m *Model) {
	t.Helper()
	for range 200 {
		m.mu.Lock()
		ok, problem := m.join.preview != nil, m.problem
		m.mu.Unlock()
		if problem != "" {
			t.Fatal(problem)
		}
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("preview timed out")
}

// Test the painted mark, not just its enclosing host button. The button
// expands on tablets, but its content should not drift with title length.
func TestBullseyeMarkAnchored(t *testing.T) {
	for _, tc := range []struct {
		width int
		bar   ui.TitleBar
	}{
		{320, ui.TitleBar{}}, {390, ui.TitleBar{}}, {960, ui.TitleBar{}}, {1280, ui.TitleBar{}},
		{1080, ui.TitleBar{Left: 100, Height: 48}}, {1080, ui.TitleBar{Right: 100, Height: 48}},
	} {
		m, h, _ := pairedTask()
		h.view.Project = "a-very-long-project-title-for-a-small-device"
		tt := ui.NewTester(m.View, tc.width, 744)
		tt.SetTitleBar(tc.bar)
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
		tt.SetLocale("en")
		check := func(screen string) {
			t.Helper()
			tt.Frame()
			tt.Frame()
			im := tt.Image()
			left := int(tc.bar.Left)
			// The logo is the only foreground element in this part of the header.
			bg := im.RGBAAt(left+8, 5)
			var bounds image.Rectangle
			for y := 2; y < 46; y++ {
				for x := 6; x < 53; x++ {
					if im.RGBAAt(left+x, y) != bg {
						bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			if bounds.Dx() < 24 || bounds.Dx() > 28 || bounds.Dy() < 24 || bounds.Dy() > 28 || (bounds.Min.X+bounds.Max.X)/2 != 30 || (bounds.Min.Y+bounds.Max.Y)/2 != 24 {
				t.Errorf("%+v %s: mark moved or clipped %v", tc, screen, bounds)
			}
		}
		for _, tab := range []int{chat, task, collab, settings} {
			h.goTo(tab)
			check(tabs[tab])
		}
		m.selectHost(nil)
		check("hosts")
		m.hosts = nil
		m.pairing = true
		check("pairing")
	}
}
