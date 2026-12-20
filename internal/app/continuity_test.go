package app

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/agent"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/runner"
)

func TestNotebookArchive(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "providers.json")
	m := NewModel(path)
	m.page = pageResearch
	m.newNotebook()
	n := m.research.current
	n.turns = []exchange{{name: "Mika", question: "计划周末", answer: "周六出发", member: "PRIVATE_AGENT_ID", sources: "PRIVATE_LABEL"}}
	n.draft = "确认时间 sk-abcdef123456789"
	n.refs = []excerpt{{body: "PRIVATE_BODY", path: "PRIVATE_PATH"}}
	tt := ui.NewTester(m.View, 1080, 720)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(root, "notebooks")); !os.IsNotExist(err) {
		t.Fatal("unexpected persistence")
	}
	clickSave(t, tt, "本机会话", "保存到本机")
	if !m.research.library.saved || len(m.research.library.entries) != 1 {
		t.Fatalf("save failed %+v", m.research.library)
	}
	id := m.research.library.entries[0].id
	file := filepath.Join(root, "notebooks", id)
	data, err := os.ReadFile(file)
	if err != nil || strings.Contains(string(data), "PRIVATE") || strings.Contains(string(data), "sk-abcdef") {
		t.Fatal("archive not isolated", err)
	}
	if strings.Contains(n.draft, "[REDACTED]") {
		t.Fatal("draft mutated")
	}
	m = NewModel(path)
	tt = ui.NewTester(m.View, 1090, 760)
	tt.Frame()
	prev := m.research.current
	prev.draft = "keep"
	clickSave(t, tt, "本机会话", "计划周末")
	n = m.research.current
	if !n.isolated || n == prev || prev.draft != "keep" || !strings.Contains(n.draft, "确认时间") || len(n.refs) > 0 || len(n.turns) != 1 {
		t.Fatal("restore damaged scope")
	}
	clickSave(t, tt, "发送范围", "带上历史和引用")
	if n.isolated {
		t.Fatal("unable to include history")
	}
	clickSave(t, tt, "本机会话", "删除存档", "删除存档")
	if _, err := os.Stat(file); !os.IsNotExist(err) || len(n.turns) != 1 {
		t.Fatal("wrong delete target")
	}
}

func TestNotebookSafeguards(t *testing.T) {
	root := t.TempDir()
	m := NewModel(filepath.Join(root, "providers.json"))
	n := &notebook{draft: "hello"}
	m.repoPath = root
	if m.archiveNote(n) == nil {
		t.Fatal("wrote into project")
	}
	m.repoPath = ""
	n.cancel = func() {}
	if m.archiveNote(n) == nil {
		t.Fatal("accepted incomplete response")
	}
	n.cancel = nil
	if err := m.archiveNote(n); err != nil {
		t.Fatal(err)
	}
	m.openNotes()
	id := m.research.library.entries[0].id
	if err := os.WriteFile(filepath.Join(root, "notebooks", id), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if m.useNote(id, false) == nil || m.useNote("../providers.json", true) == nil {
		t.Fatal("unsafe restore or delete")
	}
}

func TestNotebookScopeChange(t *testing.T) {
	n := &notebook{member: "one", refs: []excerpt{{name: "app", path: "1.txt", body: "PRIVATE_FILE"}}, turns: []exchange{{question: "PRIVATE_QUESTION", answer: "PRIVATE_ANSWER"}}}
	n.selectSpeaker("two")
	text, refs, err := n.prompt("public")
	if err != nil || !n.inspect || !n.isolated || strings.Contains(text, "PRIVATE") || refs != "" {
		t.Fatal("overshared history")
	}
	n.isolated = false
	text, refs, err = n.prompt("public")
	if err != nil || refs == "" || !strings.Contains(text, "PRIVATE_FILE") || !strings.Contains(text, "PRIVATE_ANSWER") {
		t.Fatal("lost source")
	}
}

type consentAgent struct {
	quietAgent
	model  *Model
	result chan bool
}

func (a consentAgent) Run(ctx context.Context, req agent.Request, step func(agent.Step)) (agent.Result, error) {
	a.result <- a.model.askPermission(ctx, runner.Permission{Repo: req.Repo, Task: req.TaskID, Kind: "edit", Title: "Update " + req.Repo, Input: req.Repo + "/example.go sk-abc123456789"})
	return agent.Result{}, nil
}
func TestRemoteToolDecision(t *testing.T) {
	m := workspaceModel(t)
	phone, pad, reader := grantWork(t, m, true), grantWork(t, m, true), grantWork(t, m, false)
	agent := consentAgent{model: m, result: make(chan bool, 1)}
	m.session.SetAgent(agent, core.AgentRef{ID: "ask", Name: "Test", Kind: core.AgentLocalInstalled})
	if err := m.session.DraftTask("verify scope"); err != nil {
		t.Fatal(err)
	}
	if err := m.session.Plan(t.Context()); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- m.session.Confirm(t.Context()) }()
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.activeTool() != nil })
	a, b := fetchWork(t, phone).Work, fetchWork(t, pad).Work
	if a.Permission == nil || b.Permission == nil || a.PermissionMillis <= 0 || strings.Contains(a.Permission.Input+a.Permission.Title, m.repoPath) || strings.Contains(a.Permission.Input, "sk-abc") {
		t.Fatal("missing or unsafe preview")
	}
	if v, e := reader.Fetch(t.Context()); e != nil || v.Work != nil {
		t.Fatal("read-only grant saw private details")
	}
	m.mu.Lock()
	dev := m.sharing.host.Devices()[0]
	m.sendPosition(dev)
	m.mu.Unlock()
	mark := fetchWork(t, phone).Work
	if mark.Position == nil || mark.Position.Kind != "tool" || mark.Position.Target != a.Permission.ID || fetchWork(t, pad).Work.Position != nil || returnPosition(phone, t, mark, *mark.Position) != nil || fetchWork(t, phone).Work.Permission == nil {
		t.Fatal("approval handoff resolved or lost the request")
	}
	cmd := link.Command{Op: &link.Operation{Kind: "allowOnce", Target: a.Permission.ID, Revision: a.Revision}}
	if phone.Send(t.Context(), cmd) == nil {
		t.Fatal("unconfirmed approval")
	}
	cmd.Op.Confirmed = true
	cmd.Op.Target = "previous"
	if phone.Send(t.Context(), cmd) == nil {
		t.Fatal("stale approval")
	}
	cmd.Op.Target = a.Permission.ID
	if reader.Send(t.Context(), cmd) == nil {
		t.Fatal("read-only approval")
	}
	m.mu.Lock()
	prompt := m.activeTool()
	m.mu.Unlock()
	results := make(chan int, 2)
	clients := []link.Client{phone, pad}
	decisions := []string{"allowOnce", "denyOnce"}
	start := make(chan struct{})
	for i, client := range clients {
		op := *cmd.Op
		op.Kind = decisions[i]
		c := link.Command{Op: &op, Ticket: &link.WriteTicket{Sequence: 1, ID: rand.Text()}}
		go func() {
			<-start
			if client.Send(t.Context(), c) == nil {
				results <- i
			} else {
				results <- -1
			}
		}()
	}
	close(start)
	x, y := <-results, <-results
	if (x < 0) == (y < 0) {
		t.Fatal("expected exactly one accepted decision")
	}
	winner := max(x, y)
	if result := <-agent.result; result != (winner == 0) {
		t.Fatal("worker did not receive the winning decision")
	}
	m.mu.Lock()
	duplicate := m.decidePermission(prompt, winner != 0)
	m.mu.Unlock()
	if duplicate {
		t.Fatal("desktop overrode a consumed request")
	}
	for i, c := range clients {
		s := fetchWork(t, c)
		if s.Receipt == nil || (s.Receipt.State == link.Admitted) != (winner == i) || i != winner && s.Receipt.State != link.NotAccepted {
			t.Fatalf("wrong receipt for %d: %+v", i, s.Receipt)
		}
		found := false
		for _, a := range s.Work.Alerts {
			if a.ID == prompt.event.ID {
				found = a.Decision == decisions[winner] && a.Request == "" && a.Task == ""
			}
		}
		if !found {
			t.Fatal("missing or unsafe shared decision")
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if end := fetchWork(t, phone).Work; end.Permission != nil || end.Position != nil || returnPosition(phone, t, end, *mark.Position) == nil {
		t.Fatal("request still visible")
	}
}
func TestToolGate(t *testing.T) {
	p := &permissionPrompt{ctx: t.Context(), until: time.Now().Add(-time.Second), answer: make(chan bool, 1)}
	if p.decide(true) {
		t.Fatal("expired")
	}
	p.until = time.Now().Add(time.Minute)
	if !p.decide(false) || <-p.answer || p.decide(true) {
		t.Fatal("reused a drained response")
	}
}
