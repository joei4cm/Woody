package app

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	mathrand "math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"woody/internal/core"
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

func TestDistributedWorkspace(t *testing.T) {
	for _, mode := range []string{"ask", "execute", "team"} {
		t.Run(mode, func(t *testing.T) {
			a := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, `{"content":[{"type":"tool_use","name":"replace_text","input":{"path":"add.go","old":"a + b","new":"b + a"}}]}`)
			})
			b := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) {
				data, _ := io.ReadAll(r.Body)
				if strings.Contains(string(data), "PRIVATE") {
					t.Error("private history escaped")
				}
				if mode == "ask" {
					if !strings.Contains(string(data), "explicit quote") || strings.Contains(string(data), "replace_text") {
						t.Error("unexpected consultation context")
					}
					io.WriteString(w, `{"content":[{"type":"text","text":"independent answer"}]}`)
					return
				}
				old := "a + b"
				if mode == "team" {
					old = "b + a"
					if !strings.Contains(string(data), "上游 #1") {
						t.Error("missing upstream context")
					}
				}
				io.WriteString(w, `{"content":[{"type":"tool_use","name":"replace_text","input":{"path":"add.go","old":"`+old+`","new":"a + b + 0"}}]}`)
			})
			if out, e := exec.Command("git", "-C", b.repoPath, "fetch", a.repoPath, "HEAD").CombinedOutput(); e != nil {
				t.Fatal(string(out), e)
			}
			a.SelectAgent("provider:dev")
			a.draft = ""
			a.thread().turns = []turn{{"PRIVATE", "PRIVATE", false, ""}}
			coordinator, other, peer := grantWork(t, a, true), grantWork(t, a, true), grantWork(t, b, true)
			dest := fetchWork(t, peer).Work
			id := "provider:dev"
			d := &link.Dispatch{ID: rand.Text(), Node: dest.Node, Member: id, Mode: "ask", Goal: "help", Context: "explicit quote"}
			if mode == "team" {
				operate(t, coordinator, link.Operation{Kind: "team", Text: "goal", Parts: []link.Part{
					{Kind: "实现", Member: id, Scope: "add.go", Goal: "first"},
					{Kind: "实现", Member: "provider:qa", Scope: "add.go", Goal: "second", After: []int{0}, Node: dest.Node, Peer: id},
				}})
			} else if mode == "execute" {
				operate(t, coordinator, link.Operation{Kind: "send", Mode: "execute", Text: "edit", Path: "add.go", Node: dest.Node, Peer: id})
			}
			index := 1
			if mode != "ask" {
				waitFor(t, func() bool { return a.sessionState() == core.StatePlanned })
				if e := coordinator.Send(t.Context(), link.Command{Action: link.Confirm, Version: fetchWork(t, coordinator).Version}); e != nil {
					t.Fatal(e)
				}
				waitFor(t, func() bool {
					v := fetchWork(t, coordinator)
					if v.State == "failed" {
						t.Fatal(v.Work.Problem)
					}
					if len(v.Work.Routes) == 0 {
						return false
					}
					d, index = v.Work.Routes[0].Dispatch, v.Work.Routes[0].Index
					return true
				})
				if len(fetchWork(t, other).Work.Routes) != 0 {
					t.Fatal("route visible to another grant")
				}
				if mode == "team" && (d.Input.Files != "add.go" || d.Input.Size == 0 || d.Context == "") {
					t.Fatal("empty handoff", d)
				}
				if e := link.CopyArtifact(t.Context(), coordinator, peer, d.ID, false, d.Input, nil); e != nil {
					t.Fatal(e)
				}
			}
			if _, e := peer.GitHub(t.Context(), link.GitHubRequest{Action: "peer-start", Revision: dest.Revision, Dispatch: d}); e != nil {
				t.Fatal(e)
			}
			var result *link.PeerResult
			waitFor(t, func() bool {
				v, e := peer.GitHub(t.Context(), link.GitHubRequest{Action: "peer-read", Dispatch: &link.Dispatch{ID: d.ID}})
				if e != nil {
					t.Fatal(e)
				}
				result = v.Result
				return result.State != "running"
			})
			if result.State != "ready" {
				t.Fatal(result.Problem)
			}
			if mode == "ask" {
				if result.Note != "independent answer" || len(result.Patch) > 0 {
					t.Fatal(result)
				}
				return
			}
			q := link.GitHubRequest{Action: "work-receive", Number: index, Result: result}
			if _, e := other.GitHub(t.Context(), q); e == nil {
				t.Fatal("other device settled")
			}
			if _, e := coordinator.GitHub(t.Context(), q); e != nil {
				t.Fatal(e)
			}
			waitFor(t, func() bool {
				v := fetchWork(t, coordinator)
				if v.State == "failed" {
					t.Fatal(v.Work.Problem)
				}
				return v.Work.Review != nil
			})
			v := fetchWork(t, coordinator)
			if !strings.Contains(v.Work.Review.Diff, "a + b + 0") {
				t.Fatal(v.Work.Review.Diff)
			}
			operate(t, coordinator, link.Operation{Kind: "revert", Confirmed: true})
		})
	}
}

func TestDistributedLargeIssue(t *testing.T) {
	a := issueProviderFixture(t)
	b := collaborationModel(t)
	a.own, a.agents = b.own, b.agents
	// Exercise a large, incompressible Git binary patch reproducibly. Fresh
	// random data can accidentally match the credential filter in the
	// encoded diff. Keep both the blob and patch checks enabled.
	fixture := make([]byte, 380000)
	if _, err := io.ReadFull(mathrand.NewChaCha8([32]byte{}), fixture); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.agents[0].BinaryPath+".fixture", fixture, 0600); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
set -eu
if test -f upstream/input.bin; then
 cmp "$0.fixture" upstream/input.bin
 mkdir results
 cp upstream/input.bin results/copy.bin
 awk 'BEGIN {for(i=0;i<40000;++i) print i, "verified upstream"}' >results/report.txt
else
 mkdir upstream
 cp "$0.fixture" upstream/input.bin
fi
printf '%s\n' '{"type":"assistant"}' '{"type":"result","result":"verified contract"}'
`
	if e := os.WriteFile(b.agents[0].BinaryPath, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	for _, args := range [][]string{{"remote", "add", "origin", "https://github.com/woody/payments-api.git"}, {"fetch", a.repoPath, "HEAD"}} {
		if out, e := exec.Command("git", append([]string{"-C", b.repoPath}, args...)...).CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	sender := connectHub(t, a)
	peer := grantWork(t, b, true)
	dest := fetchWork(t, peer).Work
	sender.act("issue", 7)
	sender.send(link.GitHubRequest{Action: "run", Test: "go test .", Jobs: []link.Assignment{
		{Member: "provider:dev", Goal: "create inputs", Scope: "upstream"},
		{Member: "provider:qa", Goal: "derive report", Scope: "results", After: true, Node: dest.Node, Peer: "provider:qa"},
	}})
	call := func(c link.Client, q link.GitHubRequest) link.GitHubView {
		t.Helper()
		v, e := c.GitHub(t.Context(), q)
		if e != nil || v.Error != "" {
			t.Fatal(q.Action, e, v.Error)
		}
		return v
	}
	call(sender.c, link.GitHubRequest{Action: "confirm", Revision: sender.Revision})
	// These stages include real Git, secret scanning of binary blobs and
	// project tests. Race instrumentation can exceed the small UI timeout.
	waitStage := func(name string, ready func() bool) {
		t.Helper()
		started := time.Now()
		for time.Since(started) < 45*time.Second {
			if ready() {
				t.Log(name, time.Since(started))
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("timed out", name)
	}
	var current link.GitHubView
	waitStage("upstream", func() bool {
		current = call(sender.c, link.GitHubRequest{})
		return len(current.Jobs) == 2 && current.Jobs[1].Dispatch != nil
	})
	d := current.Jobs[1].Dispatch
	if d.Input.Size < link.ChunkSize*3 || !strings.Contains(d.Context, "verified contract") {
		t.Fatal("missing dependency", d)
	}
	start := link.GitHubRequest{Action: "peer-start", Dispatch: d, Revision: dest.Revision}
	if _, e := peer.GitHub(t.Context(), start); e == nil {
		t.Fatal("started without inputs")
	}
	transfer := func(from, to link.Client, output bool, a link.Artifact) {
		t.Helper()
		started := time.Now()
		defer func() { t.Log("transfer", output, time.Since(started)) }()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		n := 0
		e := link.CopyArtifact(ctx, from, to, d.ID, output, a, func(sent int) { n = sent; cancel() })
		if e == nil || n != link.ChunkSize {
			t.Fatal("transfer did not stop at first chunk", e, n)
		}
		first := 0
		e = link.CopyArtifact(t.Context(), from, to, d.ID, output, a, func(sent int) {
			if first == 0 {
				first = sent
			}
			n = sent
		})
		if e != nil || first != 2*link.ChunkSize || n != a.Size {
			t.Fatal("resume", first, n, e)
		}
	}
	transfer(sender.c, peer, false, d.Input)
	call(peer, start)
	var r *link.PeerResult
	waitStage("execution", func() bool {
		r = call(peer, link.GitHubRequest{Action: "peer-read", Dispatch: &link.Dispatch{ID: d.ID}}).Result
		return r.State != "running"
	})
	if r.State != "ready" || len(r.Patch) != 0 || r.Output.Size < 1<<20 || !strings.Contains(r.Output.Files, "results/copy.bin") || strings.Contains(r.Output.Files, "upstream") {
		t.Fatal(r.State, r.Problem, r.Output)
	}
	transfer(peer, sender.c, true, r.Output)
	q := link.GitHubRequest{Action: "receive", Number: 2, Revision: current.Revision, Result: r}
	tampered := *r
	tampered.Note = "incorrect"
	altered := q
	altered.Result = &tampered
	if _, e := sender.c.GitHub(t.Context(), altered); e == nil {
		t.Fatal("forged note")
	}
	waitStage("assembly and verification", func() bool {
		sender.GitHubView = call(sender.c, q)
		q = link.GitHubRequest{}
		return !sender.Busy
	})
	if sender.Phase != "reviewing" || sender.DiffPages <= 1 || !strings.Contains(sender.Patch, "Binary files") {
		t.Fatal(sender.Phase, sender.DiffPages)
	}
	end := call(sender.c, link.GitHubRequest{Action: "diff-page", Number: sender.DiffPages, Body: sender.Tree})
	if end.Patch == "" || len(end.Patch) > 33000 {
		t.Fatal("invalid final page")
	}
	sender.act("shelve", 0)
	sender.act("confirm", 0)
}
