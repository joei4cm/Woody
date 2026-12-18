package app

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"woody/internal/link"
)

func TestDistributedIssue(t *testing.T) {
	for _, take := range []bool{false, true} {
		t.Run(map[bool]string{true: "takeover", false: "receive"}[take], func(t *testing.T) {
			a := issueProviderFixture(t)
			b := workspaceModel(t)
			b.own = a.own
			for _, args := range [][]string{{"remote", "add", "origin", "https://github.com/woody/payments-api.git"}, {"fetch", a.repoPath, "HEAD"}} {
				if out, e := exec.Command("git", append([]string{"-C", b.repoPath}, args...)...).CombinedOutput(); e != nil {
					t.Fatal(e, string(out))
				}
			}
			sender := connectHub(t, a)
			peer, other, reader := grantWork(t, b, true), grantWork(t, b, true), grantWork(t, b, false)
			snap := fetchWork(t, peer).Work
			sender.act("issue", 7)
			const member = "provider:dev"
			sender.send(link.GitHubRequest{Action: "run", Test: "go test .", Jobs: []link.Assignment{{Member: member, Node: snap.Node, Peer: member, Goal: "支付回调", Criteria: "回归证据\n并发", Scope: "add.go"}}})
			if sender.Jobs[0].Peer != member {
				t.Fatal("missing peer")
			}
			send := func(client link.Client, q link.GitHubRequest) link.GitHubView {
				t.Helper()
				v, e := client.GitHub(t.Context(), q)
				if e != nil || v.Error != "" {
					t.Fatal(q.Action, e, v.Error)
				}
				return v
			}
			send(sender.c, link.GitHubRequest{Action: "confirm", Revision: sender.Revision})
			var v link.GitHubView
			waitFor(t, func() bool {
				v = send(sender.c, link.GitHubRequest{})
				return len(v.Jobs) > 0 && v.Jobs[0].Dispatch != nil
			})
			d := v.Jobs[0].Dispatch
			if d.Base != os.Getenv("TEST_GH_HEAD") || !strings.Contains(d.Goal, "并发") {
				t.Fatal("bad handoff", d)
			}
			start := link.GitHubRequest{Action: "peer-start", Dispatch: d, Revision: snap.Revision}
			if _, e := reader.GitHub(t.Context(), start); !errors.Is(e, link.ErrAccess) {
				t.Fatal(e)
			}
			if send(peer, start).Result.State != "running" {
				t.Fatal("worker did not start")
			}
			read := link.GitHubRequest{Action: "peer-read", Dispatch: &link.Dispatch{ID: d.ID}}
			if _, e := other.GitHub(t.Context(), read); e == nil {
				t.Fatal("cross-grant leak")
			}
			var r *link.PeerResult
			waitFor(t, func() bool { r = send(peer, read).Result; return r.State != "running" })
			if r.State != "ready" || !strings.Contains(string(r.Patch), "b + a") {
				t.Fatal(r.State, r.Problem)
			}
			if again := send(peer, start).Result; again.State != "ready" || string(again.Patch) != string(r.Patch) {
				t.Fatal("replayed")
			}
			q := link.GitHubRequest{Action: "receive", Revision: v.Revision, Number: 1, Result: r}
			altered := *r
			altered.Patch = append([]byte("bad"), r.Patch...)
			forged := q
			forged.Result = &altered
			if _, e := sender.c.GitHub(t.Context(), forged); e == nil {
				t.Fatal("accepted forged receipt")
			}
			if take {
				send(sender.c, link.GitHubRequest{Action: "takeover", Revision: v.Revision, Number: 1, Result: &link.PeerResult{ID: d.ID}})
			} else {
				send(sender.c, q)
			}
			if _, e := sender.c.GitHub(t.Context(), q); e == nil {
				t.Fatal("stale writer")
			}
			sender.act("", 0)
			if sender.Phase != "reviewing" || len(sender.Evidence) != 2 || sender.Evidence[0].Files[0] != "add.go" || (sender.Evidence[0].Host == "") != take {
				t.Fatalf("evidence %+v", sender.Evidence)
			}
			for _, m := range []*Model{a, b} {
				if out, e := exec.Command("git", "-C", m.repoPath, "status", "--porcelain").Output(); e != nil || strings.TrimSpace(string(out)) != "?? LOCAL_NOTES.txt" {
					t.Fatal(string(out), e)
				}
			}
			if _, e := sender.c.GitHub(t.Context(), link.GitHubRequest{Revision: sender.Revision, Action: "push", Checked: []bool{true}}); e == nil {
				t.Fatal("partial approval")
			}
			sender.send(link.GitHubRequest{Action: "push", Checked: []bool{true, true}})
			if sender.Preview != "push" {
				t.Fatal("missing review gate")
			}
		})
	}
}
