package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"woody/internal/core"
	"woody/internal/link"
)

func joinPool(t *testing.T, a, b link.Client) {
	t.Helper()
	x, y := fetchWork(t, a).Work.Node, fetchWork(t, b).Work.Node
	if _, e := b.GitHub(t.Context(), link.GitHubRequest{Action: "pool-allow", Base: x, Revision: y, Title: "office"}); e != nil {
		t.Fatal(e)
	}
	if _, e := a.GitHub(t.Context(), link.GitHubRequest{Action: "pool-join", Base: y, Revision: x, Title: "home", Body: b.Endpoint}); e != nil {
		t.Fatal(e)
	}
	waitFor(t, func() bool {
		v := fetchWork(t, a).Work.Cluster
		return v != nil && slices.ContainsFunc(v.Nodes, func(n link.Machine) bool { return n.Node == y && n.Online })
	})
}
func cloneBase(t *testing.T, a, b *Model) {
	t.Helper()
	if out, e := exec.Command("git", "-C", b.repoPath, "fetch", a.repoPath, "HEAD").CombinedOutput(); e != nil {
		t.Fatal(string(out), e)
	}
}
func reopenPool(t *testing.T, m *Model) *Model {
	t.Helper()
	m.CloseSharing()
	m.mu.Lock()
	next := NewModel(filepath.Join(filepath.Dir(m.appearancePath), "providers.json"))
	next.own = m.own
	next.agents = m.agents
	next.SetFixture(true)
	next.SelectAgent("provider:dev")
	if next.SharedProject() != m.repoPath {
		t.Fatalf("lost startup project")
	}
	next.OpenRepo(m.repoPath)
	m.mu.Unlock()
	t.Cleanup(next.CloseSharing)
	waitFor(t, func() bool { next.mu.Lock(); defer next.mu.Unlock(); return !next.opening && next.sharing.pool != nil })
	return next
}
func TestPoolRecovery(t *testing.T)          { recoverGraph(t, false) }
func TestPoolInterruptedWorker(t *testing.T) { recoverGraph(t, true) }
func recoverGraph(t *testing.T, restartWorker bool) {
	a, b := collaborationModel(t), collaborationModel(t)
	cloneBase(t, a, b)
	a.draft = ""
	phone, worker := grantWork(t, a, true), grantWork(t, b, true)
	joinPool(t, phone, worker)
	dir := t.TempDir()
	script := `#!/bin/sh
set -eu
if test -e implementation.go; then
 echo second >> '` + dir + `/count'
 while ! test -f '` + dir + `/resume'; do sleep 0.05; done
 printf 'package tiny\n' > coverage_test.go
else
 echo first >> '` + dir + `/count'
 printf 'package tiny\n' > implementation.go
fi
printf '%s\n' '{"type":"assistant"}' '{"type":"result","result":"api v1"}'
`
	if e := os.WriteFile(b.agents[0].BinaryPath, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	operate(t, phone, link.Operation{Kind: "team", Text: "public", Parts: []link.Part{
		{Member: "provider:dev", Kind: "实现", Scope: "implementation.go", Goal: "implement", Node: link.Pool, Peer: link.Auto},
		{Member: "provider:qa", Kind: "实现", Scope: "coverage_test.go", Goal: "test", After: []int{0}, Node: link.Pool, Peer: link.Auto},
	}})
	waitFor(t, func() bool { return a.sessionState() == core.StatePlanned })
	if e := phone.Send(t.Context(), link.Command{Action: link.Confirm, Version: fetchWork(t, phone).Version}); e != nil {
		t.Fatal(e)
	}
	if e := phone.Disconnect(t.Context()); e != nil {
		t.Fatal(e)
	}
	if e := worker.Disconnect(t.Context()); e != nil {
		t.Fatal(e)
	}
	untilPool(t, a, func() bool {
		data, _ := os.ReadFile(filepath.Join(dir, "count"))
		return strings.Contains(string(data), "second")
	})
	next := a
	expected := "first\nsecond\n"
	if restartWorker {
		recovering := reopenPool(t, b)
		client := grantWork(t, recovering, true)
		view := fetchWork(t, client).Work
		activities := view.Cluster.Tasks
		if len(activities) != 1 || !activities[0].Retry {
			t.Fatal("no interruption", activities)
		}
		grant := link.GitHubRequest{Action: "pool-retry", Revision: view.Node, Body: activities[0].ID}
		if _, e := client.GitHub(t.Context(), grant); e != nil {
			t.Fatal(e)
		}
		if _, e := client.GitHub(t.Context(), grant); e == nil {
			t.Fatal("double approval")
		}
		expected += "second\n"
	} else {
		next = reopenPool(t, a)
	}
	if e := os.WriteFile(filepath.Join(dir, "resume"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	untilPool(t, next, func() bool { return next.sessionState() == core.StateReviewing })
	waitFor(t, func() bool {
		next.mu.Lock()
		defer next.mu.Unlock()
		return len(next.resident.alerts) == 2 && next.resident.alerts[0].State == "reviewing" && next.resident.alerts[1].State == "planned"
	})
	if data, _ := os.ReadFile(filepath.Join(dir, "count")); string(data) != expected {
		t.Fatal("replayed a job", string(data))
	}
	for _, name := range []string{"implementation.go", "coverage_test.go"} {
		if _, e := os.Stat(filepath.Join(next.repoPath, name)); e != nil {
			t.Fatal(e)
		}
	}
}
func untilPool(t *testing.T, m *Model, done func() bool) {
	t.Helper()
	for end := time.Now().Add(25 * time.Second); time.Now().Before(end); {
		if done() {
			return
		}
		if m.sessionState() == core.StateFailed {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	t.Fatalf("state %s %#v %s %+v", m.sessionState(), m.session.Failure(), m.conflictNote, m.sharing.pool.view())
}

func TestPoolBalancesAndRevokes(t *testing.T) {
	a, b, c := collaborationModel(t), collaborationModel(t), collaborationModel(t)
	a.draft = ""
	cloneBase(t, a, b)
	cloneBase(t, a, c)
	phone := grantWork(t, a, true)
	one, two := grantWork(t, b, true), grantWork(t, c, true)
	joinPool(t, phone, one)
	joinPool(t, phone, two)
	for _, m := range []*Model{b, c} {
		script := `#!/bin/sh
set -eu
case "$2" in
 *"first-piece"*) printf 'package tiny\n' > first.go;;
 *"other-piece"*) printf 'package tiny\n' > second.go;;
 *) exit 3;;
esac
printf '%s\n' '{"type":"assistant"}' '{"type":"result","result":"complete"}'
`
		if e := os.WriteFile(m.agents[0].BinaryPath, []byte(script), 0700); e != nil {
			t.Fatal(e)
		}
	}
	operate(t, phone, link.Operation{Kind: "team", Text: "check", Parts: []link.Part{
		{Member: "provider:dev", Kind: "实现", Scope: "first.go", Goal: "first-piece", Node: link.Pool, Peer: link.Auto},
		{Member: "provider:qa", Kind: "实现", Scope: "second.go", Goal: "other-piece", Node: link.Pool, Peer: link.Auto},
	}})
	waitFor(t, func() bool { return a.sessionState() == core.StatePlanned })
	if e := phone.Send(t.Context(), link.Command{Action: link.Confirm, Version: fetchWork(t, phone).Version}); e != nil {
		t.Fatal(e)
	}
	untilPool(t, a, func() bool { return a.sessionState() == core.StateReviewing })
	tasks := fetchWork(t, phone).Work.Cluster.Tasks
	if len(tasks) != 2 || tasks[0].ID == tasks[1].ID {
		t.Fatal(tasks)
	}
	b.mu.Lock()
	left := len(b.sharing.pool.inbox)
	b.mu.Unlock()
	c.mu.Lock()
	right := len(c.sharing.pool.inbox)
	c.mu.Unlock()
	if left != 1 || right != 1 {
		t.Fatal(left, right)
	}
	worker := fetchWork(t, one).Work.Node
	owner := fetchWork(t, phone).Work.Node
	readonly := grantWork(t, b, false)
	remove := link.GitHubRequest{Action: "pool-remove", Base: owner, Revision: worker}
	if _, e := readonly.GitHub(t.Context(), remove); e == nil {
		t.Fatal("read-only changed trust")
	}
	b = reopenPool(t, b)
	if b.sharing.node != worker {
		t.Fatal("changed worker identity")
	}
	a.mu.Lock()
	key := a.sharing.signer
	a.mu.Unlock()
	v, e := link.Direct(t.Context(), one.Endpoint, worker, key, link.Query{Op: "probe"})
	if e != nil || v.Info == nil {
		t.Fatal("worker not restored", e)
	}
	if _, e := grantWork(t, b, true).GitHub(t.Context(), remove); e != nil {
		t.Fatal(e)
	}
	if _, e := link.Direct(t.Context(), one.Endpoint, worker, key, link.Query{Op: "probe"}); e == nil {
		t.Fatal("revoked access")
	}
}
func TestPoolIssueWhileDisconnected(t *testing.T) { issuePool(t, false) }
func TestPoolIssueRestart(t *testing.T)           { issuePool(t, true) }
func issuePool(t *testing.T, restart bool) {
	a := issueProviderFixture(t)
	b := collaborationModel(t)
	a.own, a.agents = b.own, b.agents
	cloneBase(t, a, b)
	if out, e := exec.Command("git", "-C", b.repoPath, "remote", "add", "origin", "https://github.com/woody/payments-api.git").CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	s := connectHub(t, a)
	worker := grantWork(t, b, true)
	joinPool(t, s.c, worker)
	if restart {
		b.CloseSharing()
	}
	s.act("issue", 7)
	s.send(link.GitHubRequest{Action: "run", Test: "go test .", Jobs: []link.Assignment{
		{Member: "provider:dev", Goal: "implement", Scope: "implementation.go", Node: link.Pool, Peer: link.Auto},
		{Member: "provider:qa", Goal: "test", Scope: "coverage_test.go", Node: link.Pool, Peer: link.Auto, After: true},
	}})
	if _, e := s.c.GitHub(t.Context(), link.GitHubRequest{Action: "confirm", Revision: s.Revision}); e != nil {
		t.Fatal(e)
	}
	if e := s.c.Disconnect(t.Context()); e != nil {
		t.Fatal(e)
	}
	if restart {
		untilPool(t, a, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.sharing.pool.queue != nil && a.sharing.pool.queue.Jobs[0].Dispatch.ID != ""
		})
		a.CloseSharing()
		untilPool(t, a, func() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.gitWriter == nil })
		a = reopenPool(t, a)
		reopenPool(t, b)
		untilPool(t, a, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.sharing.pool.queue != nil && a.sharing.pool.queue.State != "running"
		})
	}
	untilPool(t, a, func() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.gitWriter == nil })
	a.mu.Lock()
	if len(a.resident.alerts) == 0 || a.resident.alerts[0].Issue != 7 || a.resident.alerts[0].State != "reviewing" {
		t.Error("missing issue alert", a.resident.alerts)
	}
	a.mu.Unlock()
	current := connectHub(t, a)
	current.act("issue", 7)
	if current.Phase != "reviewing" || !strings.Contains(current.Patch, "coverage_test.go") {
		t.Fatal(current.Phase, current.Patch)
	}
	current.act("shelve", 0)
	current.act("confirm", 0)
}

func TestPoolOffline(t *testing.T) {
	a, b := collaborationModel(t), collaborationModel(t)
	cloneBase(t, a, b)
	a.draft = ""
	phone, worker := grantWork(t, a, true), grantWork(t, b, true)
	joinPool(t, phone, worker)
	b.CloseSharing()
	operate(t, phone, link.Operation{Kind: "send", Mode: "execute", Text: "implement", Path: "implementation.go", Node: link.Pool, Peer: link.Auto})
	waitFor(t, func() bool { return a.sessionState() == core.StatePlanned })
	if e := phone.Send(t.Context(), link.Command{Action: link.Confirm, Version: fetchWork(t, phone).Version}); e != nil {
		t.Fatal(e)
	}
	untilPool(t, a, func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		p := a.sharing.pool
		return p.queue != nil && p.queue.Jobs[0].Dispatch.ID != "" && time.Until(p.queue.Until) > 36*time.Hour
	})
	if e := phone.Disconnect(t.Context()); e != nil {
		t.Fatal(e)
	}
	next := reopenPool(t, b)
	untilPool(t, a, func() bool { return a.sessionState() == core.StateReviewing })
	next.mu.Lock()
	defer next.mu.Unlock()
	if len(next.sharing.pool.inbox) != 1 {
		t.Fatal("worker did not receive job exactly once")
	}
}
