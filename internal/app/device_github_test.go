package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
	"woody/internal/runner"

	"woody/internal/forge"
	"woody/internal/link"
)

type mobileHub struct {
	t *testing.T
	c link.Client
	link.GitHubView
}

func connectHub(t *testing.T, m *Model) *mobileHub {
	h := &mobileHub{t: t, c: grantWork(t, m, true)}
	if !fetchWork(t, h.c).Work.GitHub {
		t.Fatal("feature missing")
	}
	h.send(link.GitHubRequest{})
	return h
}
func (h *mobileHub) send(q link.GitHubRequest) {
	h.t.Helper()
	q.Revision = h.Revision
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); {
		v, e := h.c.GitHub(h.t.Context(), q)
		if e != nil || v.Error != "" {
			h.t.Fatalf("%s failed: %v %s", q.Action, e, v.Error)
		}
		if !v.Busy {
			h.GitHubView = v
			return
		}
		time.Sleep(12 * time.Millisecond)
		q = link.GitHubRequest{}
	}
	h.t.Fatal("timed out")
}
func (h *mobileHub) act(s string, n int) {
	h.t.Helper()
	h.send(link.GitHubRequest{Action: s, Number: n})
}

func TestDeviceGitHubPermissions(t *testing.T) {
	m := githubFixture(t)
	m.thread().turns = []turn{{"PRIVATE_QUESTION", "PRIVATE_ANSWER", false, ""}}
	ro := grantWork(t, m, false)
	if _, e := ro.GitHub(t.Context(), link.GitHubRequest{}); !errors.Is(e, link.ErrAccess) {
		t.Fatal(e)
	}
	m.mu.Lock()
	server := m.sharing.host
	server.Invite(true)
	code := server.Code
	m.mu.Unlock()
	old, e := link.Pair(t.Context(), server.Address, code, "old")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = old.GitHub(t.Context(), link.GitHubRequest{}); !errors.Is(e, link.ErrAccess) {
		t.Fatal(e)
	}
	phone, pad := connectHub(t, m), connectHub(t, m)
	if len(phone.Rows) != 3 || phone.Repo != "woody/payments-api" {
		t.Fatal(phone.Rows)
	}
	phone.act("pull", 32)
	phone.act("file", 1)
	m.mu.Lock()
	var phonePanel *pullPanel
	for _, panel := range m.sharing.pulls {
		if panel.detail.Number == 32 {
			phonePanel = panel
			break
		}
	}
	phonePanel.detail.Files[0].Patch += "\n+ghp_abcdefghijklmnopqrstuvwxyz1234567890"
	m.mu.Unlock()
	phone.act("file", 1)
	if strings.Contains(phone.Patch, "ghp_") {
		t.Fatal("credential was visible")
	}
	if !strings.Contains(phone.Patch, "db.InsertOnce") {
		t.Fatal("missing patch")
	}
	phone.send(link.GitHubRequest{Action: "comment", Body: "phone-only"})
	if phone.Preview != "comment" {
		t.Fatal("missing preview")
	}
	pad.act("", 0)
	data, _ := json.Marshal(pad.GitHubView)
	if strings.Contains(string(data), "phone-only") || strings.Contains(string(data), m.repoPath) || strings.Contains(string(data), "PRIVATE") || pad.Item.Number != 0 {
		t.Fatal("shared panel")
	}
	req := link.GitHubRequest{Action: "confirm", Revision: phone.Revision, Body: "replacement"}
	if _, e = pad.c.GitHub(t.Context(), req); e == nil {
		t.Fatal("cross-device confirmation")
	}
	if _, e = os.Stat(os.Getenv("TEST_GH_POST")); !os.IsNotExist(e) {
		t.Fatal("early post")
	}
	phone.send(req)
	if _, e = phone.c.GitHub(t.Context(), req); e == nil {
		t.Fatal("replay")
	}
	posted, _ := os.ReadFile(os.Getenv("TEST_GH_POST"))
	if strings.Count(string(posted), "phone-only") != 1 || strings.Contains(string(posted), "replacement") {
		t.Fatal("mutable submission", string(posted))
	}
	pad.send(link.GitHubRequest{Action: "create", Title: "New issue", Body: "Expected behavior"})
	m.mu.Lock()
	m.sharing.serial++
	m.mu.Unlock()
	if _, e = pad.c.GitHub(t.Context(), link.GitHubRequest{Action: "confirm", Revision: pad.Revision}); e == nil {
		t.Fatal("stale grant")
	}
	if v, e := pad.c.GitHub(t.Context(), link.GitHubRequest{}); e != nil || v.Preview != "" || v.Error != changed.Error() {
		t.Fatal("grant survived", e)
	}
}

func TestDeviceGitHubIssueWorkflow(t *testing.T) {
	m := issueProviderFixture(t)
	phone, pad := connectHub(t, m), connectHub(t, m)
	phone.send(link.GitHubRequest{Action: "create", Title: "New issue", Body: "Expected behavior"})
	phone.act("confirm", 0)
	if phone.Issue != 7 || !phone.Issues {
		t.Fatal(phone.Item)
	}
	pad.act("issues", 1)
	pad.act("issue", 7)
	q := link.GitHubRequest{Action: "run", Revision: phone.Revision, Test: "sh -c", Jobs: []link.Assignment{{Member: "provider:dev", Scope: "add.go", Goal: "改进实现"}}}
	if _, e := phone.c.GitHub(t.Context(), q); e == nil {
		t.Fatal("arbitrary executable")
	}
	q.Test = "go test ."
	phone.send(q)
	if phone.Preview != "run" || phone.Tree != "" {
		t.Fatal("bad preview")
	}
	phone.act("confirm", 0)
	if phone.Phase != forge.Review || !strings.Contains(phone.Patch, "b + a") {
		t.Fatal(phone.Phase, phone.Summary)
	}
	pad.send(q)
	if _, e := pad.c.GitHub(t.Context(), link.GitHubRequest{Action: "confirm", Revision: pad.Revision}); e != nil {
		t.Fatal(e)
	}
	waitFor(t, func() bool {
		v, e := pad.c.GitHub(t.Context(), link.GitHubRequest{})
		pad.GitHubView = v
		return e == nil && !v.Busy && v.Error == forge.ErrStale.Error()
	})
	pad.act("issue", 7)
	if pad.Tree != phone.Tree || pad.Patch != phone.Patch {
		t.Fatal("stale device overwrote worktree")
	}
	phone.act("push", 0)
	phone.act("dismiss", 0)
	phone.act("pull", 32)
	phone.act("checks", 0)
	if len(phone.Checks) != 2 || !phone.CanAuto || phone.CanMerge {
		t.Fatal(phone.Checks)
	}
	phone.send(link.GitHubRequest{Action: "review", Reader: "provider:dev"})
	if !strings.Contains(phone.PreviewText, "InsertOnce") {
		t.Fatal("missing review input")
	}
	phone.act("confirm", 0)
	if phone.Draft != "Review findings" {
		t.Fatal(phone.Draft)
	}
	phone.act("auto", 0)
	if _, e := phone.c.GitHub(t.Context(), link.GitHubRequest{Action: "confirm", Revision: phone.Revision}); e != nil {
		t.Fatal(e)
	}
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.gitWriter != nil && m.gitWriter.watching
	})
	if e := phone.c.Disconnect(t.Context()); e != nil {
		t.Fatal(e)
	}
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.gitWriter == nil })
	if _, e := phone.c.GitHub(t.Context(), link.GitHubRequest{}); !errors.Is(e, link.ErrAccess) {
		t.Fatal("revoked", e)
	}
	pad.act("shelve", 0)
	pad.act("confirm", 0)
	if pad.Phase != forge.Reverted {
		t.Fatal(pad.Phase)
	}
}

func TestDeviceGitHubApprovalAndMerge(t *testing.T) {
	m := githubFixture(t)
	t.Setenv("TEST_GH_GREEN", "yes")
	phone := connectHub(t, m)
	phone.act("pull", 32)
	phone.act("checks", 0)
	if !phone.CanAuto || phone.CanMerge {
		t.Fatal("wrong gate")
	}
	if _, e := phone.c.GitHub(t.Context(), link.GitHubRequest{Action: "merge", Revision: phone.Revision}); e == nil {
		t.Fatal("missing approval accepted")
	}
	phone.act("auto", 0)
	if phone.Preview != "auto" || !strings.Contains(phone.PreviewText, phone.Commit) {
		t.Fatal("unbound authorization")
	}
	phone.act("confirm", 0)
	posted, _ := os.ReadFile(os.Getenv("TEST_GH_POST"))
	if !strings.Contains(string(posted), `"event":"APPROVE"`) || !strings.Contains(string(posted), phone.Commit) || strings.Contains(string(posted), "merge_method") {
		t.Fatal("wrong approval", string(posted))
	}
	phone.act("checks", 0)
	if !phone.CanMerge {
		t.Fatal("missing independent approval")
	}
	phone.act("merge", 0)
	phone.act("confirm", 0)
	posted, _ = os.ReadFile(os.Getenv("TEST_GH_POST"))
	if strings.Count(string(posted), `"merge_method":"squash"`) != 1 || strings.Count(string(posted), phone.Commit) != 2 {
		t.Fatal("merge receipt", string(posted))
	}
}

func TestDeviceGitHubToolIsolation(t *testing.T) {
	m := githubFixture(t)
	phone, pad := connectHub(t, m), connectHub(t, m)
	phone.act("issue", 7)
	m.mu.Lock()
	d := m.sharing.pulls[m.sharing.host.Devices()[0]]
	d.track.Task = "task-id"
	d.working = true
	m.timedPull(d, true, time.Minute, func(ctx context.Context) (func(), error) {
		ok := m.askPermission(ctx, runner.Permission{Task: "0100task-id", Repo: m.repoPath, Title: "Read", Input: m.repoPath + "/add.go"})
		return func() {
			if ok {
				d.notice = "allowed"
			}
		}, nil
	})
	m.mu.Unlock()
	waitFor(t, func() bool {
		v, e := phone.c.GitHub(t.Context(), link.GitHubRequest{})
		phone.GitHubView = v
		return e == nil && v.Tool != nil
	})
	if strings.Contains(phone.Tool.Input, m.repoPath) {
		t.Fatal("private path")
	}
	pad.act("", 0)
	if pad.Tool != nil {
		t.Fatal("unrelated device received prompt")
	}
	if _, e := phone.c.GitHub(t.Context(), link.GitHubRequest{Action: "allow", Revision: phone.Revision, Body: "previous"}); e == nil {
		t.Fatal("stale tool prompt")
	}
	phone.send(link.GitHubRequest{Action: "allow", Body: phone.Tool.ID})
	if phone.Notice != "allowed" || phone.Tool != nil {
		t.Fatal("missing tool response")
	}
}

func TestDeviceGitHubRevokedRun(t *testing.T) {
	m := issueProviderFixture(t)
	started := make(chan struct{}, 1)
	stop := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-stop:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(stop)
	m.own[0].Route.Base = server.URL
	phone := connectHub(t, m)
	phone.act("issue", 7)
	phone.send(link.GitHubRequest{Action: "run", Jobs: []link.Assignment{{Member: "provider:dev", Scope: "add.go", Goal: "edit"}}})
	if _, err := phone.c.GitHub(t.Context(), link.GitHubRequest{Revision: phone.Revision, Action: "confirm"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("provider did not start")
	}
	if err := phone.c.Disconnect(t.Context()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.gitWriter == nil })
	records := m.ws.Tasks(m.currentProjectID)
	for _, r := range records {
		if r.Issue == 7 && r.Status == "cancelled" && len(r.Parts) > 0 && r.Parts[0].Status == "cancelled" {
			return
		}
	}
	t.Fatal("dangling task", records)
}
