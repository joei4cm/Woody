package companion

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

func TestStudioMobile(t *testing.T) {
	m, h, _ := pairedTask()
	h.view.Receipt = &link.Receipt{}
	h.view.Work.Studio = &link.StudioView{}
	h.history = "交付物"
	tt := ui.NewTester(m.View, 390, 822)
	tt.Frame()
	if err := tt.Click("工作流"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if h.panel != "studio" {
		t.Fatal(h.panel)
	}
	h.openStudio("- [ ] 整理素材")
	for _, key := range []string{"预览", "整理素材", "编辑", "日历"} {
		tt.Frame()
		if e := tt.Click(key); e != nil {
			t.Fatal(key, e)
		}
	}
	tt.Frame()
	if h.studio.draft != "- [x] 整理素材" || !tt.HasText("请检查第 1 行的日期和时间") {
		t.Fatal(tt.Texts(), h.studio)
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "保存到主机"); !ok || !b.Disabled {
		t.Fatal("invalid event accepted")
	}
	h.openStudio("keep separate")
	if h.studio.incoming != "keep separate" || strings.Contains(h.studio.draft, "keep") {
		t.Fatal("lost draft")
	}
	h.openApproval(false)
	m.returnFromApproval(h)
	if h.panel != "studio" || h.history != "交付物" {
		t.Fatal("lost origin")
	}
	ctx, cancel := context.WithCancel(t.Context())
	h.studio.transfer = &outputTransfer{cancel: cancel}
	m.Suspend()
	if ctx.Err() == nil || h.studio.transfer != nil {
		t.Fatal("transfer survived lock")
	}
}

func TestStudioSmallLayout(t *testing.T) {
	for _, w := range []int{320, 1100} {
		m, h, _ := pairedTask()
		h.view.Receipt = &link.Receipt{}
		h.view.Work.Studio = &link.StudioView{Items: []link.Output{{ID: strings.Repeat("A", 26), Format: "png", Created: time.Now(), Size: 1207, Digest: strings.Repeat("a", 64)}}}
		h.view.Work.Studio.Plans = []link.Launch{{ID: strings.Repeat("B", 26), Created: time.Now(), Steps: 5, State: "waiting", Video: true}}
		h.openStudio("hello")
		tt := ui.NewTester(m.View, w, 820)
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.3, ReduceMotion: true})
		for _, tag := range locale.Tags() {
			tt.SetLocale(tag)
			if tag == "ar" {
				tt.SetDirection(ui.RightToLeft)
			} else {
				tt.SetDirection(ui.LeftToRight)
			}
			tt.Frame()
			for _, key := range []string{"保存到主机", "下载", "预览", "立即执行"} {
				b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(tag, key))
				r := b.Bounds
				if !ok || r.H < 47.99 || r.W < 47.99 || r.X < 0 || r.X+r.W > float32(w)+1 {
					t.Errorf("%d %s %s %+v", w, tag, key, r)
				}
			}
		}
	}
}
