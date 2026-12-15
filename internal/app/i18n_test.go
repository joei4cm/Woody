package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/locale"
)

func TestProjectLanguages(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageOverview
	b := m.brief()
	b.Goal = "项目"
	b.Acceptance = "验收标准"
	tt := ui.NewTester(m.View, 900, 680)
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		}
		tt.Frame()
		for _, k := range []string{"需求定义", "团队协作", "开发与验收", "封装与发布", "保存到本机"} {
			key := locale.Text(tag, k)
			r, ok := tt.Find(key)
			if !ok || r.X < 0 || r.X+r.W > 901 || r.W < 28 || r.H < 24 {
				t.Errorf("%s %s unreachable: %+v", tag, key, r)
			}
		}
		clickSave(t, tt, locale.Text(tag, "封装与发布"))
		if b.tab != 3 {
			t.Fatalf("cannot reach release in %s", tag)
		}
		clickSave(t, tt, locale.Text(tag, "需求定义"))
		if b.Goal != "项目" || b.Acceptance != "验收标准" {
			t.Fatal("user content changed")
		}
	}
}

func TestBriefHandoff(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageOverview
	b := m.brief()
	b.Goal, b.Acceptance = "Build\nCheck", "Verify API"
	r := m.groupRoom()
	r.draft = "Existing"
	tt := ui.NewTester(m.View, 1080, 740)
	tt.SetLocale("en")
	tt.Frame()
	clickSave(t, tt, "Team", "Brainstorm")
	if r.draft != "Existing" || r.pendingBrief == "" {
		t.Fatal("draft replaced or brief discarded")
	}
	clickSave(t, tt, "Add project brief")
	if !strings.Contains(r.draft, "Existing\n\nBuild\nCheck\nAcceptance criteria\nVerify API") {
		t.Fatal(r.draft)
	}
	r.startIdeas(r.draft)
	if r.pendingBrief != "" {
		t.Fatal("duplicate proposal")
	}
	m.draft = "PRIVATE_CHAT"
	m.openBriefFlow(b.Goal, r.draft)
	if len(m.flow.nodes) != 2 || !m.roomTeam || m.goal != r.draft || m.flow.nodes[1].Goal != "Check" || m.draft != "PRIVATE_CHAT" {
		t.Fatal("mixed scopes")
	}
	m.openBriefFlow(strings.Repeat("item\n", 7), "all")
	if m.teamError == "" || len(m.flow.nodes) != 2 {
		t.Fatal("missing size warning")
	}
	m.roomTask("Task · @实现成员 · Fix · none\nTask · @验证成员 · Check · 1")
	if len(m.flow.nodes) != 2 || len(m.flow.nodes[1].After) != 1 || m.flow.nodes[1].After[0] != 0 {
		t.Fatal("missing dependency")
	}
	m.roomTask("Task · @实现成员 · Fix · 3")
	if m.teamError == "" || m.jobs[0].Member != "" {
		t.Fatal("invalid suggestion accepted")
	}
}
