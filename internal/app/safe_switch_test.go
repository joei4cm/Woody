package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/workspace"
)

func TestSafeProjectChange(t *testing.T) {
	m := workspaceModel(t)
	client := trustedPair(t, m, true)
	id, old := m.currentProjectID, m.repoPath
	p, err := m.ws.CreateProject("second", workspace.KindGitRepo, fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	m.reloadWorkspace()
	m.draft = "pending"
	m.page = pageOverview
	m.SelectProject(p.ID)
	if m.opening || m.currentProjectID != id {
		m.mu.Unlock()
		t.Fatal("switched before confirmation")
	}
	m.mu.Unlock()
	tt := ui.NewTester(m.View, 960, 680)
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "取消")
	if m.repoPath != old || m.SharedProject() != old {
		t.Fatal("cancel changed scope")
	}
	tt.Frame()
	clickSave(t, tt, "打开 second", "暂停共享并切换")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.opening })
	if m.repoPath != p.RootPath || m.SharedProject() != "" || m.sharing.host != nil {
		t.Fatal("incorrect active project or paused share")
	}
	if _, err := client.Fetch(t.Context()); err == nil {
		t.Fatal("old grant reached another project")
	}
	m.SelectProject(id)
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.opening })
	if m.currentProjectID != id || m.draft != "pending" || m.SharedProject() != old {
		t.Fatal("original settings not restored")
	}
	fetchWork(t, client)
}
func TestUnavailableProject(t *testing.T) {
	m := workspaceModel(t)
	old, id := m.repoPath, m.currentProjectID
	root := fixture(t)
	p, e := m.ws.CreateProject("moved", workspace.KindGitRepo, root)
	if e != nil {
		t.Fatal(e)
	}
	m.reloadWorkspace()
	if e = os.Rename(root, root+"-moved"); e != nil {
		t.Fatal(e)
	}
	defer os.Rename(root+"-moved", root)
	m.draft = "original"
	m.SelectProject(p.ID)
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.opening })
	if m.currentProjectID != id || m.repoPath != old || m.draft != "original" || m.repoError != "" || !m.canSwitchRepo() {
		t.Fatal("failed open displaced previous project")
	}
}
func TestTransferIsolated(t *testing.T) {
	m := workspaceModel(t)
	m.thread().mode = askMode
	m.draft = "question"
	m.thread().reply = "from my chat"
	m.research.task = projectTransfer{id: m.currentProjectID, text: "test"}
	m.transferDraft()
	if m.draft != "test" || m.thread().mode != executeMode {
		t.Fatal("mixed with old draft")
	}
	if m.thread().reply != "" {
		t.Fatal("inherited reply")
	}
	m.rotateDraft()
	if m.draft != "question" || m.thread().mode != askMode || m.thread().reply != "from my chat" {
		t.Fatal("lost question or reply")
	}
	m.rotateDraft()
	if m.draft != "test" || m.thread().mode != executeMode || m.thread().reply != "" {
		t.Fatal("lost new task")
	}
}

func TestVerifiedEndpointBoundToConfiguration(t *testing.T) {
	m := &Model{}
	m.editExecKind, m.editProvider, m.editModel = "provider", "abc", "v1"
	m.checkedSource, m.checkOK, m.checkResult = m.connectionKey(), true, "ok"
	if !m.verifiedEndpoint() {
		t.Fatal("successful probe lost")
	}
	m.editModel = "v2"
	if m.verifiedEndpoint() {
		t.Fatal("reused probe across models")
	}
	m.editExecKind = "cli"
	key := m.connectionKey()
	m.cliArgs = "--dry-run"
	if m.connectionKey() == key || m.verifiedEndpoint() {
		t.Fatal("CLI availability is not API verification")
	}
}

// The destination previously had a different member selected. Loading its
// trusted checkpoint must not retarget a draft to that member.
func TestTransferRecipientAfterRestore(t *testing.T) {
	m := collaborationModel(t)
	old := m.currentProjectID
	m.SelectAgent("provider:qa")
	m.draft = "my test idea"
	trustedPair(t, m, true)
	other, e := m.ws.CreateProject("other", workspace.KindGitRepo, fixture(t))
	if e != nil {
		t.Fatal(e)
	}
	m.reloadWorkspace()
	m.SelectProject(other.ID)
	if !m.switching.open {
		t.Fatal("missing switch decision")
	}
	target := m.switching
	m.switching = projectSwitch{}
	wait := func() { waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.opening }) }
	m.openTarget(target)
	wait()
	if m.currentProjectID != other.ID {
		t.Fatal("not switched")
	}
	m.SelectAgent("provider:dev")
	m.research.task = projectTransfer{id: old, text: "fix the race"}
	m.transferDraft()
	wait()
	if m.selectedID != "provider:dev" || m.draft != "fix the race" || m.currentProjectID != old {
		t.Fatal("draft retargeted", m.selectedID, m.draft)
	}
	m.SelectAgent("provider:qa")
	if m.draft != "my test idea" {
		t.Fatal("overwrote another agent")
	}
}
