package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/workspace"
)

func TestCommandSearch(t *testing.T) {
	m := collaborationModel(t)
	m.draft = "keep my work"
	m.taskRecords = []workspace.TaskRecord{
		{ID: "a", Status: "planned", Description: "Refund gateway", Issue: 42},
		{ID: "b", Status: "reviewing", Description: "Refund ledger", Issue: 42, Pull: 114},
		{ID: "c", Status: "kept", Description: "Other work", Issue: 114, Pull: 1140},
	}
	tt := ui.NewTester(m.View, 800, 600)
	tt.Frame()
	open := func() {
		tt.Key(ui.Cmd, ui.KeyK)
		tt.Frame()
		if !m.commandOpen {
			t.Fatal("palette closed")
		}
	}
	open()
	tt.Type("refund #42")
	tt.Frame()
	if !tt.HasText("Refund gateway") || tt.HasText("Other work") {
		t.Fatalf("search mismatch %q %v", m.finder.query, tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if m.finder.index != 1 {
		t.Fatal("Down did not select next result")
	}
	tt.KeyRepeat(0, ui.KeyEnter)
	tt.Frame()
	if !m.commandOpen {
		t.Fatal("repeat invoked a command")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if m.commandOpen || m.page != pageBoard || m.boardDetail != "b" || m.draft != "keep my work" {
		t.Fatalf("open=%v page=%v detail=%s draft=%s", m.commandOpen, m.page, m.boardDetail, m.draft)
	}
	open()
	tt.Type("pr #114")
	tt.Frame()
	_, ledger := tt.AccessByRole(ui.RoleButton, "Refund ledger")
	_, other := tt.AccessByRole(ui.RoleButton, "Refund gateway")
	if !ledger || other {
		t.Fatalf("PR search %q %v %v", m.finder.query, ledger, other)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if m.commandOpen || m.boardDetail != "b" {
		t.Fatal("Escape also left the underlying record")
	}
	open()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if m.commandOpen {
		t.Fatal("shortcut should dismiss palette")
	}
}

func TestCommandSearchGuards(t *testing.T) {
	m := collaborationModel(t)
	m.projects = append(m.projects, workspace.Project{ID: "other", Name: "Never switch"})
	m.opening = true
	tt := ui.NewTester(m.View, 640, 490)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Compose("项目", 2)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !m.commandOpen {
		t.Fatal("composing text opened a result")
	}
	tt.Compose("", 0)
	tt.Type("Never switch")
	tt.Frame()
	row, ok := tt.AccessByRole(ui.RoleButton, "Never switch")
	if !ok || !row.Disabled {
		t.Fatalf("project switch not blocked: %v %q", ok, m.finder.query)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !m.commandOpen || m.currentProjectID == "other" {
		t.Fatal("busy switch")
	}
}

func TestCommandSearchPull(t *testing.T) {
	m := githubFixture(t)
	m.taskRecords = []workspace.TaskRecord{{ID: "task", Status: "reviewing", Description: "Review callback", Pull: 32}}
	tt := ui.NewTester(m.View, 1140, 760)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("#32")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	clickSave(t, tt, "PR #32")
	waitPull(t, m, tt)
	if m.github.detail.Number != 32 || m.github.preview || m.github.writing {
		t.Fatal("expected read-only navigation to PR 32")
	}
}
