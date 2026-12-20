package companion

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

func TestTouchNavigation(t *testing.T) {
	for _, y := range []float32{760, 762, 784, 806} {
		m, _, h := pairedTask()
		m.selected = h
		h.tab = task
		tt := ui.NewTester(m.View, 390, 844)
		tt.SetInsets(47, 0, 34, 0)
		tt.Frame()
		tt.ClickAt(53, y)
		tt.Frame()
		tt.Frame()
		tab, ok := tt.AccessByRole(ui.RoleTab, "对话")
		mode, found := tt.AccessByRole(ui.RoleRadio, "询问")
		if h.tab != chat || !ok || !tab.Selected || !found || !mode.Checked {
			t.Fatalf("y=%v: tab or selected mode missing: %v %v %v %v %v", y, h.tab, ok, tab.Selected, found, mode.Checked)
		}
	}
}

func TestTaskTabs(t *testing.T) {
	for _, tag := range locale.Tags() {
		t.Run(tag, func(t *testing.T) {
			m, h := reviewFixture()
			h.view.Work.GitHub = true
			tt := ui.NewTester(m.View, 320, 680)
			tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.6, ReduceMotion: true})
			tt.SetLocale(tag)
			tt.Frame()
			tt.Frame()
			var right float32
			for i, key := range []string{"当前任务", "协作板", "交付物"} {
				tab, ok := tt.AccessByRole(ui.RoleTab, locale.Text(tag, key))
				b := tab.Bounds
				if !ok || tab.Selected != (i == 0) || b.H < 48 || b.W < 48 || b.X < right-.1 || b.X+b.W > 320-48 || tab.Offscreen {
					t.Fatalf("%s: unexpected tab state or bounds %+v", key, tab)
				}
				right = b.X + b.W
			}
			for _, key := range []string{"协作板", "交付物", "当前任务"} {
				name := locale.Text(tag, key)
				tab, _ := tt.AccessByRole(ui.RoleTab, name)
				tt.ClickAt(tab.Bounds.X+3, tab.Bounds.Y+3)
				tt.Frame()
				tt.Frame()
				tab, ok := tt.AccessByRole(ui.RoleTab, name)
				if !ok || !tab.Selected || h.history != key {
					t.Fatalf("expected %q selected, got %q", key, h.history)
				}
			}
		})
	}
}

func TestSafeApproval(t *testing.T) {
	for _, tc := range []struct {
		w, h        int
		top, bottom float32
		lang        string
	}{{360, 740, 30, 335, "de"}, {844, 390, 0, 200, "en"}, {320, 660, 28, 300, "zh-Hans"}} {
		m, h, _ := pairedTask()
		h.view.State = "running"
		h.view.CanConfirm = false
		h.view.Work.Permission = &link.ToolRequest{ID: "edit", Title: "Update", Kind: "edit", Input: strings.Repeat("long input ", 200)}
		h.permissionUntil = time.Now().Add(time.Minute)
		h.confirm(link.Operation{Kind: "allowOnce", Target: "edit"})
		tt := ui.NewTester(m.View, tc.w, tc.h)
		tt.SetLocale(tc.lang)
		tt.SetInsets(tc.top, 0, tc.bottom, 0)
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.6})
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		n := 0
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleButton && !a.Offscreen {
				r := a.Bounds
				if r.Y < tc.top || r.Y+r.H > float32(tc.h)-tc.bottom+.5 || r.H < 48 || r.X < 0 || r.X+r.W > float32(tc.w)+.5 {
					t.Errorf("%s %s outside safe bounds: %+v", tc.lang, a.Name, r)
				}
				n++
			}
		}
		if n != 2 {
			t.Errorf("%s: %d decisions", tc.lang, n)
		}
		tt.Key(0, ui.KeyBack)
		tt.Frame()
		if h.pending != nil || h.busy || m.selected != h || h.tab != task {
			t.Error("Back should only cancel confirmation")
		}
	}
}

func TestTabletResizing(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	h.formFor().text = "keep this"
	tt := ui.NewTester(m.View, 759, 650)
	for _, tc := range []struct {
		w, h  int
		split bool
	}{{759, 650, false}, {760, 650, true}, {759, 650, true}, {844, 390, false}} {
		tt.SetSize(tc.w, tc.h)
		tt.Frame()
		tab, ok := tt.AccessByRole(ui.RoleTab, "设置")
		if !ok || tab.Bounds.Y > 50 || m.split != tc.split || h.formFor().text != "keep this" {
			t.Errorf("%dx%d: split=%v tab=%v", tc.w, tc.h, m.split, tab.Bounds)
		}
	}
}

func TestMobileReading(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	h.view.Work.Messages = []link.Message{{Name: "Kai", Text: "Body"}, {Name: "Kai", Text: "```go\nvar x int\n```"}}
	tt := ui.NewTester(m.View, 390, 844)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1})
	tt.Frame()
	tt.SetLocale("zh-Hans")
	tt.Frame()
	a, ok := tt.Find("Body")
	copy, found := tt.AccessByRole(ui.RoleButton, "复制代码")
	if !ok || !found || copy.Bounds.W < 48 || copy.Bounds.H < 48 {
		t.Fatal("code copy target", copy.Bounds)
	}
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.6})
	tt.Frame()
	b, ok := tt.Find("Body")
	if !ok || b.H < a.H*1.4 {
		t.Fatal("body did not scale", a, b)
	}
}

func TestLocalizedSend(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	h.view.Work.CanWrite = true
	tt := ui.NewTester(m.View, 320, 658)
	for _, lang := range locale.Tags() {
		tt.SetLocale(lang)
		if lang == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		tt.Frame()
		b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(lang, "发送"))
		if !ok || b.Bounds.W < 48 || b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > 320 {
			t.Errorf("%s send %+v", lang, b.Bounds)
		}
	}
}

func TestMobileEffort(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	h.view.Work.Model = "gpt-5"
	tt := ui.NewTester(m.View, 390, 844)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse})
	tt.Frame()
	h.formFor().options = "model"
	tt.Frame()
	tt.Advance(280 * time.Millisecond)
	for _, level := range []string{"自动", "低", "中", "高"} {
		name := "推理强度 · " + level
		b, ok := tt.AccessByRole(ui.RoleRadio, name)
		if !ok || b.Bounds.H < 48 || b.Bounds.W < 48 {
			t.Fatalf("%s %+v", name, b.Bounds)
		}
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
		b, _ = tt.AccessByRole(ui.RoleRadio, name)
		if !b.Checked {
			t.Fatal("level not selected", name)
		}
	}
}

func TestGroupDraft(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	h.tab = collab
	h.view.Goal = "Publish release notes"
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	if err := tt.Click("拆分任务"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if h.panel != "group" || h.goal != "" || h.busy {
		t.Fatal("split must only prefill the group form")
	}
	h.view.Work.Group = "new"
	h.completed(link.Operation{Kind: "group"}, nil)
	if h.goal != h.view.Goal || h.tab != collab || h.busy {
		t.Fatal("expected a draft after creating group")
	}
}

func TestAlertIdentity(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	h.tab = settings
	h.panel = "alerts"
	stamp := time.Now()
	for _, id := range []string{"86aaec", "ba797d"} {
		h.view.Work.Alerts = append(h.view.Work.Alerts, link.Alert{ID: id, Issue: 32, State: "failed", When: stamp})
	}
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	labels := map[string]bool{}
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && strings.Contains(a.Name, "#32") {
			labels[a.Name] = true
		}
	}
	if len(labels) != 2 {
		t.Fatal("indistinguishable alerts", labels)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if h.panel != "" || h.tab != settings || m.selected != h {
		t.Fatal("back skipped settings")
	}
}

func TestKeyboardLandscapeEditor(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	h.view.Work.CanWrite = true
	h.formFor().mode = "execute"
	h.formFor().text = "check status"
	h.view.Branch = "main"
	tt := ui.NewTester(m.View, 844, 390)
	tt.SetInsets(0, 44, 200, 44)
	tt.Frame()
	send, ok := tt.AccessByRole(ui.RoleButton, "发送")
	if !ok || send.Bounds.Y+send.Bounds.H > 190 || !tt.HasText("home.ts.net · Orbit · main") {
		t.Fatal("keyboard obscures execution context", send.Bounds)
	}
}

func TestStaleConfirmation(t *testing.T) {
	m, h, _ := pairedTask()
	h.confirm(link.Operation{Kind: "revert"})
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	if h.pending == nil {
		t.Fatal("current confirmation was unexpectedly dismissed")
	}
	h.view.Work.Revision = "another"
	tt.Frame()
	if h.pending != nil || h.busy {
		t.Fatal("stale decision should be dismissed without sending")
	}
}

func TestDeviceDraftLanguages(t *testing.T) {
	t.Run("to desktop", func(t *testing.T) { checkDraftSheet(t, false) })
	t.Run("from desktop", func(t *testing.T) { checkDraftSheet(t, true) })
}
func checkDraftSheet(t *testing.T, incoming bool) {
	for _, tag := range locale.Tags() {
		m, _, h := pairedTask()
		m.selected = h
		h.view.Work.DraftInbox = "ready"
		f := h.formFor()
		f.text = strings.Repeat("a long note ", 150)
		if incoming {
			h.view.Work.Offer = &link.DraftOffer{ID: "incoming", Member: h.view.Work.Member, Text: strings.Repeat("long prompt ", 360)}
			h.confirm(link.Operation{Kind: "takeDraft", Target: "incoming"})
		} else {
			h.confirm(link.Operation{Kind: "handoff", Target: h.view.Work.Member, Text: f.text})
		}
		tt := ui.NewTester(m.View, 320, 672)
		tt.SetLocale(tag)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		}
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.5})
		for _, size := range [][3]int{{320, 672, 300}, {750, 350, 155}} {
			tt.SetSize(size[0], size[1])
			tt.SetInsets(12, 0, float32(size[2]), 0)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			n := 0
			for _, a := range tt.AccessAll() {
				if a.Role != ui.RoleButton || a.Offscreen {
					continue
				}
				r := a.Bounds
				if r.H < 48 || r.Y < 12 || r.Y+r.H > float32(size[1]-size[2])+.5 || r.X < 0 || r.X+r.W > float32(size[0])+.5 || a.Disabled {
					t.Errorf("%s %s %v outside viewport %v", tag, a.Name, r, size)
				}
				n++
			}
			if n != 2 {
				t.Errorf("%s expected two decisions in %v, got %d", tag, size, n)
			}
		}
	}
}
