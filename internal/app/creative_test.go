package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
	"woody/internal/locale"
	"woody/internal/workflow"
)

func TestCreativeFromAnswer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "providers.json")
	m := NewModel(path)
	m.page = pageResearch
	m.newNotebook()
	n := m.research.current
	n.draft = "private draft"
	n.turns = []exchange{{name: "Woody", question: "private question", answer: "# Plan\n\n- [ ] prepare agenda"}}
	n.refs = []excerpt{{project: "hidden", body: "never export"}}
	tt := ui.NewTester(m.View, 1100, 760)
	tt.Frame()
	clickSave(t, tt, "转到工作流")
	d := &m.creative
	if !d.open || d.text != n.turns[0].answer || len(d.files) != 0 || d.cancel != nil {
		t.Fatal("scope", d.text)
	}
	clickSave(t, tt, "prepare agenda", "保存到本机")
	if len(d.files) != 1 || !strings.Contains(d.text, "[x]") {
		t.Fatal("checkbox", d.text, d.files, d.problem)
	}
	root, err := m.outputRoot(false)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	data, err := workflow.Read(root, d.files[0])
	if err != nil || string(data) != "# Plan\n\n- [x] prepare agenda" {
		t.Fatal(err, string(data))
	}
	clickSave(t, tt, "返回")
	if d.open || m.page != pageResearch || n.draft != "private draft" || strings.Contains(n.turns[0].answer, "[x]") {
		t.Fatal("mutated source")
	}
	m.openCreative("unrelated")
	if d.incoming != "unrelated" || d.text != string(data) {
		t.Fatal("overwrite")
	}
	next := NewModel(path)
	next.openCreative("")
	if len(next.creative.files) != 1 || next.creative.text != "" {
		t.Fatal("restore")
	}
}

func TestCreativeCalendar(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.openCreative("2028-10-14 09:30-10:00  Walk")
	tt := ui.NewTester(m.View, 910, 600)
	tt.Frame()
	clickSave(t, tt, "日历", "保存到本机")
	d := &m.creative
	if len(d.files) != 1 || !strings.HasSuffix(d.files[0], ".ics") {
		t.Fatal("calendar", d.files, d.problem)
	}
	d.text += "\ninvalid"
	d.status = ""
	m.saveOutput()
	if len(d.files) != 1 || d.status != "" {
		t.Fatal("saved partial calendar")
	}
	tt.Frame()
	if !tt.HasText("请检查第 2 行的日期和时间") {
		t.Fatal(tt.Texts())
	}
}

func TestCreativeStorage(t *testing.T) {
	root := t.TempDir()
	m := NewModel(filepath.Join(root, "providers.json"))
	m.repoPath = root
	if dir, err := m.outputRoot(true); err == nil {
		dir.Close()
		t.Fatal("write inside project")
	}
	m.repoPath = ""
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "outputs")); err == nil {
		if dir, err := m.outputRoot(true); err == nil {
			dir.Close()
			t.Fatal("followed symlink")
		}
	}
}

func TestCreativeReview(t *testing.T) {
	m := workspaceModel(t)
	r := &core.Review{Files: []string{"ledger.go"}, Diff: "secret patch", OutputTail: "secret log", TestStatus: core.TestFailed}
	var text string
	tt := ui.NewTester(func(c *ui.Context) { text = m.reviewBrief(c, r) }, 680, 520)
	tt.Frame()
	if !strings.Contains(text, "失败") || !strings.Contains(text, "ledger.go") || !strings.Contains(text, "未验证") || strings.Contains(text, "secret") {
		t.Fatal(text)
	}
}

func TestCreativeLayout(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.openCreative("Hello")
	tt := ui.NewTester(m.View, 720, 604)
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		tt.Frame()
		for _, item := range creativeModes {
			a, ok := tt.AccessByRole(ui.RoleTab, locale.Text(tag, item.title))
			if !ok || a.Bounds.W < 36 || a.Bounds.X < 0 || a.Bounds.X+a.Bounds.W > 721 {
				t.Errorf("%s: %s %+v", tag, item.title, a.Bounds)
			}
		}
	}
}
