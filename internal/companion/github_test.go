package companion

import (
	"github.com/egoist/mygo/ui"
	"sync"
	"testing"
	"time"
	"woody/internal/link"
	"woody/internal/locale"
)

func gitExample(issue bool) (*Model, *host) {
	w := &link.Workbench{GitHub: true, Revision: "v1", Ready: true, Scene: "forest"}
	h := &host{client: link.Client{Endpoint: "https://studio.ts.net"}, view: link.Snapshot{Project: "payments-api", Branch: "main", State: "repo-open", Work: w, Control: true}, next: time.Now().Add(time.Hour)}
	m := &Model{hosts: []*host{h}, selected: h}
	h.tab = task
	h.enterGitHub(0)
	g := h.hub
	g.detail = true
	g.next = h.next
	v := link.GitHubView{Repo: "woody/payments-api", Revision: "r1", Login: "mika", Base: "main", Branch: "main", Page: 1, Issues: issue, Target: "main", State: "open", Head: "woody/issue-7", Rows: []link.Ticket{{Number: 7, Title: "支付回调增加幂等校验", Author: "Lin"}, {Number: 6, Title: "保留失败交易的重试记录", Author: "Kai"}, {Number: 5, Title: "优化订单状态查询", Author: "Yuki"}}}
	v.Item = v.Rows[0]
	people := []link.Preset{{ID: "dev", Name: "Lin / Claude Code"}, {ID: "qa", Name: "Kai / Codex"}}
	if issue {
		v.Issue = 7
		v.Phase = "planned"
		v.Test = "go test ./internal/payments/..."
		v.Writers = people
		v.Body = "重复回调只写入一次，并覆盖并发重试场景。"
		v.Jobs = []link.Assignment{{Member: "dev", Scope: "internal/payments/callback.go", Goal: "按流水号去重，保留已有响应结构"}, {Member: "qa", Scope: "internal/payments/callback_test.go", Goal: "验证同一笔交易只入账一次", After: true}}
	} else {
		v.Pull = 32
		v.Item.Number = 32
		v.Rows[0] = v.Item
		v.Commit = "127ce412af693ec361d1384b7a66cfcec124ddac"
		v.Count = 2
		v.Readers = people
		v.Issue = 7
		v.Repair = true
		v.CanApprove = true
		v.CanAuto = true
		v.CI = true
		v.Gate = "需要当前版本的独立审查"
		v.Checks = []link.Check{{Name: "Go / Unit tests", State: "success"}, {Name: "Integration / Payments", State: "in_progress"}, {Name: "Lint", State: "success"}}
		g.tab = "ci"
	}
	g.view = v
	return m, h
}
func TestGitHubLayout(t *testing.T) {
	for _, issue := range []bool{true, false} {
		m, h := gitExample(issue)
		for _, width := range []int{320, 390, 820, 1024} {
			tt := ui.NewTester(m.View, width, 780)
			for _, tag := range locale.Tags() {
				tt.SetLocale(tag)
				if tag == "ar" {
					tt.SetDirection(ui.RightToLeft)
				}
				tt.Frame()
				labels := []string{"返回"}
				if issue {
					labels = append(labels, "核对分工")
				} else {
					labels = append(labels, "生成审查草稿", "CI 通过后批准此版本")
				}
				for _, k := range labels {
					r, ok := tt.Find(locale.Text(tag, k))
					if !ok || r.X < 0 || r.X+r.W > float32(width+1) || r.H < 38 {
						t.Fatalf("%s %s %d: %+v", tag, k, width, r)
					}
				}
				if h.history != "GitHub" || h.hub.sending {
					t.Fatal("unexpected navigation")
				}
			}
		}
	}
}

// Exercise actual paired HTTP requests and native controls. A tap on a
// preview must not write, and the second tap uses the host-issued revision.
func TestGitHubTouchFlow(t *testing.T) {
	var mu sync.Mutex
	srv, e := link.Listen(&mu, func() link.Snapshot { return link.Snapshot{Version: "1", Project: "test", State: "repo-open"} }, func(link.Command) bool { return false }, func() {})
	if e != nil {
		t.Fatal(e)
	}
	defer func() { mu.Lock(); defer mu.Unlock(); srv.Close() }()
	_, example := gitExample(false)
	full := example.hub.view
	v := link.GitHubView{Revision: "first", Repo: full.Repo, Login: full.Login, Page: 1, Rows: full.Rows}
	sent := 0
	mu.Lock()
	srv.WorkView = func(link.Snapshot) *link.Workbench { return &link.Workbench{GitHub: true, Ready: true, Revision: "1"} }
	srv.GitHub = func(_ *link.Device, q link.GitHubRequest) (link.GitHubView, error) {
		if q.Action != "" && q.Revision != v.Revision {
			return v, link.ErrConflict
		}
		switch q.Action {
		case "pull":
			if q.Number != 32 {
				return v, link.ErrConflict
			}
			v = full
			v.Revision = "selected"
		case "comment":
			if q.Body != "Mobile draft" {
				return v, link.ErrConflict
			}
			v.Preview, v.PreviewText, v.Revision = "comment", q.Body, "preview"
		case "confirm":
			if v.Preview != "comment" {
				return v, link.ErrConflict
			}
			v.Preview, v.Notice, v.Revision = "", "PR #32", "sent"
			sent++
		case "":
		default:
			return v, link.ErrConflict
		}
		return v, nil
	}
	srv.InviteFull()
	code := srv.Code
	mu.Unlock()
	client, e := link.Pair(t.Context(), srv.Address, code, "phone")
	if e != nil {
		t.Fatal(e)
	}
	view, e := client.Fetch(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	h := &host{client: client, view: view, next: time.Now().Add(time.Hour)}
	m := &Model{hosts: []*host{h}, selected: h}
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	click := func(name string) {
		t.Helper()
		if e := tt.Click(name); e != nil {
			t.Fatal(name, e, tt.Texts())
		}
		for range 120 {
			tt.Frame()
			m.mu.Lock()
			idle := h.hub == nil || !h.hub.sending
			m.mu.Unlock()
			if idle {
				tt.Frame()
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("stalled", name)
	}
	click("任务")
	click("GitHub")
	click("PR #32")
	if !h.hub.detail || h.hub.view.Pull != 32 {
		t.Fatal("wrong selection")
	}
	// The history shortcut must use the same authenticated read path.
	h.goTo(task)
	h.history = "协作板"
	h.focusedTask = "ticket"
	h.view.Work.Tasks = []link.Task{{ID: "ticket", Issue: 7, Pull: 32, Goal: "Check response", State: "reviewing"}}
	h.hub = nil
	tt.Frame()
	click("PR #32")
	for range 120 {
		tt.Frame()
		m.mu.Lock()
		loaded := h.hub != nil && !h.hub.sending && h.hub.view.Pull == 32
		m.mu.Unlock()
		if loaded {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	m.mu.Lock()
	if h.hub == nil || h.hub.sending || h.hub.view.Pull != 32 {
		m.mu.Unlock()
		t.Fatal("history did not load PR 32")
	}
	m.mu.Unlock()
	h.hub.form().body = "Mobile draft"
	tt.Frame()
	click("预览")
	if h.hub.view.Preview != "comment" || !tt.HasText("Mobile draft") {
		t.Fatal("no preview", tt.Texts())
	}
	mu.Lock()
	count := sent
	mu.Unlock()
	if count != 0 {
		t.Fatal("early write")
	}
	click("评论")
	mu.Lock()
	count = sent
	mu.Unlock()
	if count != 1 || h.hub.view.Notice != "PR #32" {
		t.Fatal("missing receipt", count, h.hub.problem)
	}
}

func TestDistributedReviewLayout(t *testing.T) {
	for _, width := range []int{320, 820} {
		m, h := gitExample(true)
		g := h.hub
		v := &g.view
		v.Phase, v.Tree, v.RunID = "reviewing", "abcd1234", "first"
		v.Evidence = []link.Evidence{{Criterion: "重复请求只写入一次", Scope: "src", Files: []string{"src/test.go"}, Required: true}}
		tt := ui.NewTester(m.View, width, 720)
		for _, tag := range locale.Tags() {
			tt.SetLocale(tag)
			if tag == "ar" {
				tt.SetDirection(ui.RightToLeft)
			} else {
				tt.SetDirection(ui.LeftToRight)
			}
			tt.Frame()
			for _, key := range []string{"撤销改动", "提交并推送"} {
				r, ok := tt.Find(locale.Text(tag, key))
				if !ok || r.X < 0 || r.X+r.W > float32(width+1) || r.H < 38 {
					t.Fatalf("%s %s %d: %+v", tag, key, width, r)
				}
			}
		}
		f := g.form()
		f.checked[0] = true
		if !reviewReady(*v, f.checked) {
			t.Fatal("confirmation lost")
		}
		v.RunID = "retry"
		if reviewReady(*v, g.form().checked) {
			t.Fatal("reused sign-off after retry")
		}
	}
}
