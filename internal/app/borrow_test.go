package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/team"
	"woody/internal/testui"
)

func TestBorrowMember(t *testing.T) {
	for _, mode := range []string{"approve", "restart", "revoke", "deny"} {
		t.Run(mode, func(t *testing.T) { exerciseBorrow(t, mode) })
	}
}
func exerciseBorrow(t *testing.T, mode string) {
	a, b := collaborationModel(t), collaborationModel(t)
	a.draft = ""
	// The lending checkout has no project code and no common history.
	b.repoPath = t.TempDir()
	if out, e := exec.Command("git", "init", b.repoPath).CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	path := t.TempDir()
	script := `#!/bin/sh
set -eu
test ! -f add.go
cat > '` + path + `/prompt'
echo call >> '` + path + `/calls'
if grep -q 'return a + b' '` + path + `/prompt'; then
 if ! grep -q 'preserve API' '` + path + `/prompt'; then
 touch '` + path + `/wait'
 while ! test -e '` + path + `/ok';do sleep 0.03;done
 fi
 echo '{"type":"result","result":"{\\"tool\\":\\"apply_patch\\",\\"edits\\":[{\\"path\\":\\"add.go\\",\\"old\\":\\"return a + b\\",\\"new\\":\\"return b + a\\"}],\\"note\\":\\"swap\\"}"}'
else
 echo '{"type":"result","result":"{\\"tool\\":\\"read_file\\",\\"path\\":\\"add.go\\",\\"line\\":1}"}'
fi
`
	if e := os.WriteFile(b.agents[0].BinaryPath, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	phone, worker := grantWork(t, a, true), grantWork(t, b, true)
	joinPool(t, phone, worker)
	n := fetchWork(t, phone).Work.Cluster.Nodes[0]
	if n.Loan != nil {
		t.Fatal("implicit grant")
	}
	operate(t, worker, link.Operation{Kind: "lend", Confirmed: true, Peer: "provider:dev", Node: fetchWork(t, phone).Work.Node})
	a.mu.Lock()
	p := a.sharing.pool
	tr := p.Links[n.Node]
	a.mu.Unlock()
	a.probe(p, tr)
	n = fetchWork(t, phone).Work.Cluster.Nodes[0]
	if n.Loan == nil {
		t.Fatal("no grant")
	}
	if mode == "approve" {
		a.mu.Lock()
		a.own[0].Disabled = true
		a.dispatchWorkgroup = false
		a.thread().turns = []turn{{Question: "这里需要改调用方吗？", Answer: "保留 Add 的签名就能兼容现有调用方。"}}
		a.thread().mode = executeMode
		a.thread().borrowed = link.Borrow + n.Node + "/" + n.Loan.ID
		a.thread().borrowPath = "add.go"
		a.draft = "交换加法的两个操作数，保留函数签名"
		a.mu.Unlock()
		tt := ui.NewTester(a.View, 1180, 780)
		tt.SetLocale("zh-Hans")
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Frame()
		testui.Capture(t, tt, "woody-remote-route")
		if err := tt.Click("发送任务"); err != nil {
			t.Fatalf("%v %s", err, tt.Texts())
		}
		tt.Frame()
	} else {
		operate(t, phone, link.Operation{Kind: "send", Mode: "execute", Text: "交换加法的两个操作数，保留函数签名", Path: "add.go", Node: link.Pool, Peer: link.Borrow + n.Node + "/" + n.Loan.ID})
	}
	waitFor(t, func() bool { return a.sessionState() == core.StatePlanned })
	if e := phone.Send(t.Context(), link.Command{Action: link.Confirm, Version: fetchWork(t, phone).Version}); e != nil {
		t.Fatal(e)
	}
	waitFor(t, func() bool {
		if a.sessionState() == core.StateFailed {
			t.Fatalf("failed: %+v", fetchWork(t, phone).Work.Cluster)
		}
		_, e := os.Stat(path + "/wait")
		return e == nil
	})
	act := fetchWork(t, phone).Work.Cluster.Tasks[0]
	if act.Round != 2 || act.Steering == "" {
		t.Fatal(act)
	}
	op := link.Operation{Kind: "steer", Target: act.Steering, Confirmed: true, Text: "preserve API"}
	operate(t, phone, op)
	op.Revision = fetchWork(t, phone).Work.Revision
	if e := phone.Send(t.Context(), link.Command{Op: &op}); e == nil {
		t.Fatal("replayed note")
	}
	if mode == "restart" {
		a = reopenPool(t, a)
		phone = grantWork(t, a, true)
	}
	if e := os.WriteFile(path+"/ok", nil, 0600); e != nil {
		t.Fatal(e)
	}
	var preview *link.ToolRequest
	untilPool(t, a, func() bool { preview = fetchWork(t, phone).Work.Permission; return preview != nil })
	prompt, _ := os.ReadFile(path + "/prompt")
	for _, secret := range []string{"PRIVATE_CHAT", "保留 Add 的签名", "add_test.go", a.repoPath, b.repoPath} {
		if strings.Contains(string(prompt), secret) {
			t.Fatalf("leaked %s", secret)
		}
	}
	if !strings.Contains(preview.Input, "return b + a") {
		t.Fatal(preview)
	}
	calls, _ := os.ReadFile(path + "/calls")
	if strings.Count(string(calls), "call") != 3 {
		t.Fatal(string(calls))
	}
	check := func(expect string) {
		data, _ := os.ReadFile(filepath.Join(a.repoPath, "add.go"))
		if !strings.Contains(string(data), expect) {
			t.Fatal(string(data))
		}
	}
	check("return a + b")
	if mode == "approve" {
		tt := ui.NewTester(a.View, 1180, 780)
		tt.SetLocale("zh-Hans")
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Frame()
		testui.Capture(t, tt, "woody-remote-review")
	}
	if mode == "revoke" {
		operate(t, worker, link.Operation{Kind: "lend", Confirmed: true, Node: fetchWork(t, phone).Work.Node, Target: "provider:dev"})
	}
	decision := "allowOnce"
	if mode == "deny" {
		decision = "denyOnce"
	}
	operate(t, phone, link.Operation{Kind: decision, Confirmed: true, Target: preview.ID})
	if mode == "deny" || mode == "revoke" {
		waitFor(t, func() bool { return a.sessionState() == core.StateFailed })
		check("return a + b")
		return
	}
	waitFor(t, func() bool { return a.sessionState() == core.StateReviewing })
	check("return b + a")
	if mode == "approve" {
		o := link.Operation{Kind: "revise", Text: "do it again", Confirmed: true, Revision: fetchWork(t, phone).Work.Revision}
		if err := phone.Send(t.Context(), link.Command{Op: &o}); err == nil || a.sessionState() != core.StateReviewing {
			t.Fatal("reused grant")
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.sharing.pool.inbox) != 3 {
		t.Fatal("calls")
	}
	for _, r := range b.sharing.pool.inbox {
		if r.Job.Context != "" || r.Job.Goal != "" || r.Job.Mode != "loan" {
			t.Fatal("unnecessary data stored")
		}
	}
}

func TestBorrowBoundary(t *testing.T) {
	for _, input := range []string{`{"tool":"run","command":"exit"}`, `{"tool":"read_file","path":"file","line":1,"shell":true}`, `{"tool":"read_file","path":"x","line":1}{}`, `{"tool":"search_code"}`, `{"tool":"apply_patch","edits":[]}`} {
		if _, e := parseProposal(input); e == nil {
			t.Fatal(input)
		}
	}
	m := collaborationModel(t)
	m.sharing.pool = &pool{}
	for _, name := range []string{"../project", "/tmp", ".git", "keys/secrets.json", "x/.env", "."} {
		if e := m.borrowJob(&team.Job{Scope: name}, "", ""); e != outsideCode {
			t.Fatal(name, e)
		}
	}
	m.sharing.pool = nil
	m.own[0].ExecCLI = "codex"
	if _, ok := m.loanSpeaker("provider:dev"); ok {
		t.Fatal("tool-bearing CLI allowed")
	}
	m.own[0].ExecCLI = "claude"
	m.own[0].CLIArgs = "--tools file"
	if _, ok := m.loanSpeaker("provider:dev"); ok {
		t.Fatal("arguments allowed")
	}
}
