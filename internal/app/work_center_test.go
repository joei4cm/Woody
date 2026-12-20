package app

import (
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/runner"
	"woody/internal/workspace"
)

func TestWorkCenterRouting(t *testing.T) {
	m := workspaceModel(t)
	m.page = pageOverview
	m.newNotebook()
	m.research.current.draft = "Check weekend itinerary"
	project, err := m.ws.CreateProject("Travel", workspace.KindAssetFolder, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := m.ws.RecordTask(workspace.TaskRecord{ID: "old", ProjectID: project.ID, Description: "Export itinerary", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	m.reloadWorkspace()
	if err := m.session.DraftTask("Review changes"); err != nil {
		t.Fatal(err)
	}
	if err := m.session.Plan(t.Context()); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(m.View, 1056, 720)
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "工作中心")
	if !m.center.open || !tt.HasText("Export itinerary") || !tt.HasText("历史记录") {
		t.Fatalf("missing history: %v", tt.Texts())
	}
	clickSave(t, tt, "待处理")
	if tt.HasText("Export itinerary") || tt.HasText("Check weekend itinerary") {
		t.Fatal("history presented as live work")
	}
	clickSave(t, tt, "Review changes · 待确认")
	if m.center.open || m.page != pageDM || m.sessionState() != "planned" {
		t.Fatal("navigation executed or lost the plan")
	}
	clickSave(t, tt, "工作中心", "最近", "Check weekend itinerary · 草稿")
	if m.center.open || m.page != pageResearch || m.research.current.draft != "Check weekend itinerary" {
		t.Fatal("lost notebook")
	}
}

func TestWorkCenterProtectedSwitch(t *testing.T) {
	m := workspaceModel(t)
	pr, err := m.ws.CreateProject("Work", workspace.KindGitRepo, fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.ws.RecordTask(workspace.TaskRecord{ID: "other", ProjectID: pr.ID, Description: "Check reports", Status: "kept"}); err != nil {
		t.Fatal(err)
	}
	m.reloadWorkspace()
	phone := grantWork(t, m, true)
	m.openWorkCenter()
	for _, entry := range m.workEntries("en") {
		if entry.title == "Check reports" {
			entry.visit()
		}
	}
	if !m.switching.open || m.currentProjectID == pr.ID || m.switching.record != "other" {
		t.Fatal("bypassed sharing confirmation")
	}
	fetchWork(t, phone)
	m.openTarget(m.switching)
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.opening })
	if m.currentProjectID != pr.ID || m.boardDetail != "other" || m.page != pageBoard {
		t.Fatal("did not reach selected record", m.repoError)
	}
}

func TestApprovalHistoryAndExpiry(t *testing.T) {
	m := workspaceModel(t)
	m.loadAlerts()
	if m.resident.ledger == nil {
		t.Fatal("missing alert ledger")
	}
	p := &permissionPrompt{id: rand.Text(), until: time.Now().Add(time.Minute), ctx: t.Context(), answer: make(chan bool, 1)}
	m.publishAlert(link.Alert{State: "approval", Request: p.id, Task: "private"}, p)
	if !m.decidePermission(p, false) || m.decidePermission(p, true) {
		t.Fatal("decision not single use")
	}
	m.publishAlert(link.Alert{State: "approval", Request: "stale"}, nil)
	m.loadAlerts()
	a := m.resident.alerts
	if len(a) != 2 || a[0].Label() != "审批已失效" || a[1].Label() != "已拒绝" {
		t.Fatalf("unexpected history: %+v", a)
	}
	w := &link.Workbench{}
	m.deviceRoutes(&link.Device{}, w)
	if got := w.Alerts[1]; got.Request != "" || got.Task != "" || got.Decision != "closed" || a[1].Decision != "denyOnce" {
		t.Fatal("private outcome escaped or was mutated")
	}
}

func TestApprovalSecondaryRoutes(t *testing.T) {
	m := workspaceModel(t)
	owner := &link.Device{Name: "one", Full: true, Control: true, Expires: time.Now().Add(time.Hour)}
	job := link.Dispatch{ID: rand.Text()}
	r := &peerRun{device: owner, job: job, result: link.PeerResult{ID: job.ID, State: "running"}, lease: time.NewTimer(time.Minute)}
	defer r.lease.Stop()
	m.sharing.peers = map[string]*peerRun{job.ID: r}
	p := &permissionPrompt{Permission: runner.Permission{Task: job.ID, Input: "edit"}, id: rand.Text(), until: time.Now().Add(time.Minute), ctx: t.Context(), answer: make(chan bool, 1)}
	q := link.GitHubRequest{Action: "peer-allow", Dispatch: &job, Body: p.id}
	if _, err := m.peerCommand(owner, q); err == nil {
		t.Fatal("missing prompt accepted")
	}
	m.permissions = []*permissionPrompt{p}
	if _, err := m.peerCommand(&link.Device{}, q); err == nil {
		t.Fatal("other grant accepted")
	}
	r.result.State = "closed"
	if _, err := m.peerCommand(owner, q); err == nil {
		t.Fatal("already finished job accepted")
	}
	r.result.State = "running"
	if _, err := m.peerCommand(owner, q); err != nil || !<-p.answer {
		t.Fatal("valid approval lost")
	}
	if _, err := m.peerCommand(owner, q); err == nil {
		t.Fatal("replay accepted")
	}

	d := &pullPanel{working: true, cancel: func() {}, remote: &devicePanel{device: owner}}
	d.track.Task = rand.Text()
	p = &permissionPrompt{Permission: runner.Permission{Task: "0001" + d.track.Task, Input: strings.Repeat("x", 32769)}, id: rand.Text(), until: time.Now().Add(time.Minute), ctx: t.Context(), answer: make(chan bool, 1)}
	m.permissions = []*permissionPrompt{p}
	q = link.GitHubRequest{Action: "allow", Body: p.id}
	if m.deviceView(d).Tool != nil || m.deviceCommand(d, q) == nil {
		t.Fatal("oversized preview accepted")
	}
	p.Input = "edit"
	if m.deviceCommand(d, q) != nil || m.deviceCommand(d, q) == nil {
		t.Fatal("issue approval not single use")
	}
}

func TestWorkCenterKeyboard(t *testing.T) {
	m := workspaceModel(t)
	for _, rec := range []workspace.TaskRecord{
		{ID: "one", ProjectID: m.currentProjectID, Description: "Check storage", Pull: 107, Status: "kept"},
		{ID: "two", ProjectID: m.currentProjectID, Description: "Check shipping", Issue: 107, Pull: 1070, Status: "kept"},
	} {
		if err := m.ws.RecordTask(rec); err != nil {
			t.Fatal(err)
		}
	}
	m.reloadWorkspace()
	tt := ui.NewTester(m.View, 960, 700)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyI)
	tt.Frame()
	if !m.center.open {
		t.Fatal("shortcut did not open center")
	}
	tt.Type("PR #107")
	tt.Frame()
	if !tt.HasText("Check storage · 已保留") || tt.HasText("Check shipping · 已保留") {
		t.Fatalf("filtered %q: %v", m.center.find.query, tt.Texts())
	}
	tt.KeyRepeat(0, ui.KeyEnter)
	tt.Frame()
	if !m.center.open {
		t.Fatal("repeated key navigated")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if m.center.open || m.boardDetail != "one" || m.page != pageBoard {
		t.Fatalf("did not open record %q", m.boardDetail)
	}
}

func TestWorkCenterTracksSelection(t *testing.T) {
	c := workCenter{}
	a, b := workEntry{key: "a"}, workEntry{key: "b"}
	c.track([]workEntry{a, b}, true)
	c.track([]workEntry{b, a}, false)
	if c.selected != "a" || c.find.index != 1 {
		t.Fatal("selection lost during refresh")
	}
	c.track([]workEntry{b}, false)
	c.track([]workEntry{b}, false)
	if c.selected != "" || c.find.index != -1 {
		t.Fatal("selected a different item without user input")
	}
}

func TestDraftIdeas(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageDM
	m.fixture = false
	m.thread().turns = nil
	m.draft = ""
	m.thread().mode = askMode
	tt := ui.NewTester(m.View, 1920, 1080)
	tt.Frame()
	b, ok := tt.AccessByRole(ui.RoleButton, "还缺哪些测试？")
	if !ok || b.Bounds.H > 28 || b.Bounds.Y < 480 || b.Bounds.Y > 680 {
		t.Fatal("oversized or misplaced starter", b.Bounds)
	}
	tt.SetSize(1120, 760)
	tt.Frame()
	if tt.HasText("修复问题") {
		t.Fatal("read-only suggestions promised edits")
	}
	clickSave(t, tt, "还缺哪些测试？")
	if m.draft != "还缺哪些测试？" || len(m.thread().turns) != 0 {
		t.Fatal("unexpected send or lost draft", m.draft)
	}
	m.thread().mode = planMode
	tt.Frame()
	if !tt.HasText("梳理约束与验收条件") || tt.HasText("哪里可能出错？") {
		t.Fatal("planning suggestions", tt.Texts())
	}
}
