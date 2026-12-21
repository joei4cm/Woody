package app

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/provider"
	"woody/internal/workflow"
)

func directorApproval(t *testing.T, m *Model) {
	t.Helper()
	r, err := m.compileRoutine(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	m.director.approved, m.director.reviewing = r, true
}

func finishedPlan(t *testing.T, m *Model) workflow.Routine {
	t.Helper()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.director.Tasks) > 0 && m.director.Tasks[0].State == workflow.Finished
	})
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.director.Tasks[0]
}

func TestDirectorCanvas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "providers.json")
	m := NewModel(path)
	t.Cleanup(m.CloseSharing)
	m.openCreative("director memo")
	tt := ui.NewTester(m.View, 1100, 850)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	clickSave(t, tt, "创作画布", "本机记忆", "记住草稿", "本机记忆", "+ Markdown", "预览")
	if !m.director.reviewing || len(m.director.Tasks) != 0 {
		t.Fatal("not reviewed")
	}
	clickSave(t, tt, "确认执行")
	r := finishedPlan(t, m)
	m.CloseSharing()
	next := NewModel(path)
	t.Cleanup(next.CloseSharing)
	next.openCreative("")
	if len(next.director.Tasks) != 1 || len(next.director.Memory) != 1 || next.director.Memory[0] != "director memo" || next.creative.text != "" {
		t.Fatal(next.director.Journal)
	}
	dir, err := next.outputRoot(false)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	b, err := workflow.Read(dir, r.Steps[0].Output)
	if err != nil || string(b) != "director memo" {
		t.Fatal(err, string(b))
	}
}

func TestDirectorDevice(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	m.openCreative("private draft")
	d := &m.director
	recipient := planRecipient(m.sharing.host.Devices()[0])
	d.recipient = recipient
	other := trustedPair(t, m, true)
	temp := grantWork(t, m, true)
	d.trigger = "device"
	d.title = "Deliver scene"
	d.proposal.Steps = []workflow.Idea{{Tool: "md", Text: "first private note"}, {Tool: "ics", Text: "2027-05-01 10:00-10:45 test"}}
	directorApproval(t, m)
	m.admitRoutine()
	v := fetchWork(t, phone).Work.Studio
	if len(v.Plans) != 1 || len(v.Items) != 0 || v.Plans[0].Steps != 2 || v.Plans[0].Title != "Deliver scene" {
		t.Fatal(v, d.problem)
	}
	data, _ := json.Marshal(v)
	if bytes.Contains(data, []byte("private")) || bytes.Contains(data, []byte(recipient)) {
		t.Fatal("private data in plan")
	}
	op := link.Operation{Mode: "launch", Target: v.Plans[0].ID}
	for _, c := range []link.Client{other, temp} {
		if len(fetchWork(t, c).Work.Studio.Plans) > 0 {
			t.Fatal("cross grant")
		}
		if err := c.Send(t.Context(), studioCommand(t, c, op)); err == nil {
			t.Fatal("wrong recipient")
		}
	}
	if err := phone.Send(t.Context(), studioCommand(t, phone, op)); err != nil {
		t.Fatal(err)
	}
	r := finishedPlan(t, m)
	v = fetchWork(t, phone).Work.Studio
	if len(v.Plans) != 0 || len(v.Items) != 2 || r.Runs != 1 {
		t.Fatal(v, r)
	}
	if err := phone.Send(t.Context(), studioCommand(t, phone, op)); err == nil {
		t.Fatal("duplicate launch")
	}
	var b bytes.Buffer
	if err := phone.FetchOutput(t.Context(), v.Items[1], &b, nil); err != nil || b.String() != "first private note" {
		t.Fatal(b.String(), err)
	}
	if err := other.FetchOutput(t.Context(), v.Items[1], &b, nil); !errors.Is(err, link.ErrConflict) {
		t.Fatal(err)
	}
}

func TestDirectorApprovalAndRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "providers.json")
	m := NewModel(path)
	t.Cleanup(m.CloseSharing)
	m.openCreative("")
	d := &m.director
	d.trigger = "once"
	d.proposal.Steps = []workflow.Idea{{Tool: "md", Text: "initial"}}
	directorApproval(t, m)
	d.proposal.Steps[0].Text = "changed"
	m.admitRoutine()
	if len(d.Tasks) > 0 {
		t.Fatal("stale approval")
	}
	directorApproval(t, m)
	m.admitRoutine()
	if len(d.Tasks) != 1 || d.Tasks[0].State != workflow.Waiting {
		t.Fatal(d)
	}
	d.Tasks[0].Due = time.Now().Add(-time.Minute)
	uncertain := cloneRoutine(d.Tasks[0])
	uncertain.ID, uncertain.State = rand.Text(), workflow.Running
	d.Tasks = append(d.Tasks, uncertain)
	if !m.saveDirector() {
		t.Fatal(d.problem)
	}
	m.CloseSharing()
	next := NewModel(path)
	t.Cleanup(next.CloseSharing)
	next.mu.Lock()
	next.loadDirector()
	next.mu.Unlock()
	finishedPlan(t, next)
	if next.director.Tasks[1].State != workflow.Uncertain {
		t.Fatal("unsafe replay")
	}
}

func TestDirectorAgent(t *testing.T) {
	requests := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		requests <- string(b)
		io.WriteString(w, `{"content":[{"text":"{\"steps\":[{\"tool\":\"md\",\"text\":\"checklist\"}]}"}]}`)
	}))
	defer server.Close()
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "example")
	m := workspaceModel(t)
	t.Cleanup(m.CloseSharing)
	m.own = []provider.ConfiguredAgent{{ID: "writer", ModelID: "abc"}}
	m.SelectAgent("provider:writer")
	m.openCreative("help plan my day")
	d := &m.director
	d.Memory = []string{"private memory"}
	m.mu.Lock()
	m.planWorkflow()
	m.mu.Unlock()
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !d.planning })
	if len(d.Tasks) != 0 || len(d.proposal.Steps) != 1 || d.proposal.Steps[0].Text != "checklist" {
		t.Fatal("plan", d.problem, d.member)
	}
	select {
	case text := <-requests:
		if !strings.Contains(text, "help plan my day") || strings.Contains(text, "private memory") {
			t.Fatal("scope")
		}
	default:
		t.Fatal("no request")
	}
}

func TestDirectorReview(t *testing.T) {
	m := workspaceModel(t)
	t.Cleanup(m.CloseSharing)
	m.loadDirector()
	d := &m.director
	d.trigger = "review"
	d.proposal.Steps = []workflow.Idea{{Tool: "md", Text: "handoff"}}
	directorApproval(t, m)
	m.admitRoutine()
	other := cloneRoutine(d.Tasks[0])
	other.Project += "-other"
	other.ID = rand.Text()
	d.Tasks = append(d.Tasks, other)
	tt := ui.NewTester(m.View, 1024, 720)
	tt.Frame()
	clickSave(t, tt, "补充测试", "发送任务")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.sessionState() == core.StatePlanned })
	tt.Frame()
	clickSave(t, tt, "确认并执行")
	r := finishedPlan(t, m)
	if !strings.Contains(r.Steps[0].Text, "add.go") || strings.Contains(r.Steps[0].Text, "func Sub") || !d.Tasks[1].Due.IsZero() {
		t.Fatal(d.Tasks)
	}
}
