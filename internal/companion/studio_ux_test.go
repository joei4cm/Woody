package companion

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/testui"
)

func uxHost() (*Model, *host) {
	m, _, h := pairedTask()
	m.selected = h
	h.view.Receipt = &link.Receipt{}
	h.tab = settings
	w := h.view.Work
	w.Members = []link.Member{{ID: "owner", Name: "Mika", Source: "openai", Model: "gpt-5.4", Role: "视觉设计师", Specialty: "光影与构图", Personality: "清晰、直接", Prompt: "保留人物轮廓和构图，先给两种不同的光线方案。", Managed: true, Reader: true, Edit: true}}
	h.view.Agent = "Mika"
	w.Presets = []link.Preset{{ID: "anthropic", Name: "Anthropic"}, {ID: "openai", Name: "OpenAI"}}
	return m, h
}

func uxScreens(t *testing.T, m *Model, label string) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(m.View, 320, 760)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	for _, width := range []int{320, 390, 1100} {
		tt.SetSize(width, 760)
		tt.Frame()
		tt.Frame()
		testui.Capture(t, tt, "bullseye-"+label+"-"+strconv.Itoa(width))
	}
	return tt
}

func uxStudio() (*Model, *host) {
	m, h := uxHost()
	now := time.Date(2026, 6, 10, 16, 20, 0, 0, time.Local)
	item := link.Output{ID: strings.Repeat("A", 26), Created: now, Format: "png", Size: 773211, Digest: strings.Repeat("a", 64)}
	h.view.Work.Studio = &link.StudioView{Items: []link.Output{item, {ID: strings.Repeat("B", 26), Created: now, Format: "mp4", Size: 9246023, Digest: strings.Repeat("b", 64)}}, Plans: []link.Launch{{ID: strings.Repeat("C", 26), Title: "山谷日落 · 开场分镜", Created: now, Steps: 5, Done: 2, State: "waiting", Video: true}}, Models: []string{"sdxl.safetensors", "svd_xt_1_1.safetensors"}}
	h.openStudio("")
	h.studio.mode = 3
	h.studio.frame, h.studio.image = item.ID, assets.Scenes[0].Art
	h.studio.models[1] = "svd_xt_1_1.safetensors"
	return m, h
}

func TestMobileStudioUX(t *testing.T) {
	m, _ := uxStudio()
	uxScreens(t, m, "studio")
}

func TestMobileAgentUX(t *testing.T) {
	m, h := uxHost()
	member := h.view.Work.Members[0]
	h.panel, h.editor, h.source, h.editVersion = "edit", &member, member.ID, h.view.Work.Revision
	uxScreens(t, m, "agent")
	h.details = true
	uxScreens(t, m, "agent-role")
}

func TestStudioReturnAndPlanRevision(t *testing.T) {
	m, h := uxStudio()
	s := &h.studio
	s.draft = "keep my text"
	tt := ui.NewTester(m.View, 390, 760)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if err := tt.Click("交付物"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !s.files {
		t.Fatal("did not open outputs")
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if s.files || h.panel != "studio" || s.draft != "keep my text" {
		t.Fatal("back should return to editor")
	}
	tt.SetSize(1100, 760)
	tt.Frame()
	if err := tt.Click("立即执行"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.launch.ID == "" || h.outstanding != nil {
		t.Fatal("expected local confirmation only")
	}
	h.view.Work.Studio.Plans[0].Done++
	tt.Frame()
	if s.launch.ID != "" || h.outstanding != nil {
		t.Fatal("stale plan was still actionable")
	}
}
func TestMobileMemberKeepsOneDraft(t *testing.T) {
	m, h := uxHost()
	member := h.view.Work.Members[0]
	h.panel, h.editor, h.source, h.editVersion = "edit", &member, member.ID, h.view.Work.Revision
	tt := ui.NewTester(m.View, 320, 760)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if err := tt.Click("角色与提示词"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !h.details {
		t.Fatal("role sheet did not open")
	}
	h.editor.Prompt = strings.Repeat("山", 4001)
	tt.Frame()
	if err := tt.Click("接入"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("系统提示词 · 4001 / 4000") {
		t.Fatal("hidden invalid field must be identified")
	}
	h.editor.Prompt = "review the draft"
	tt.SetSize(1100, 760)
	tt.Frame()
	if err := tt.Click("保存成员"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if h.pending == nil || h.pending.Profile == nil || h.pending.Profile.Prompt != h.editor.Prompt || h.outstanding != nil {
		t.Fatal("expected single draft at confirmation")
	}
}

func TestLargeMemberLayout(t *testing.T) {
	m, h := uxHost()
	member := h.view.Work.Members[0]
	h.panel, h.editor, h.source, h.editVersion = "edit", &member, member.ID, h.view.Work.Revision
	tt := ui.NewTester(m.View, 320, 760)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true, TextScale: 1.3})
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		tt.Frame()
		tt.Frame()
		if tag == "de" || tag == "ar" || tag == "en" {
			testui.Capture(t, tt, "member-"+tag)
		}
		name := locale.Text(tag, "保存成员")
		b, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > 321 || b.Bounds.H < 47.9 {
			t.Errorf("%s save inaccessible %+v", tag, b.Bounds)
		}
	}
}
