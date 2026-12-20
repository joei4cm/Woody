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
