package app

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
	"woody/internal/learning"
	"woody/internal/link"
	"woody/internal/provider"
	"woody/internal/testui"
)

func learningFixture(t *testing.T, handler http.HandlerFunc) (*Model, link.Client) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	m := workspaceModel(t)
	m.SelectAgent("fake")
	m.own = []provider.ConfiguredAgent{
		{ID: "qa", DisplayName: "Kai", SystemPrompt: "SECRET_AGENT_PROMPT", ProviderID: "openai", ModelID: "qa-review", Route: provider.Route{Base: srv.URL, Protocol: provider.Chat, NoStream: true}},
		{ID: "local", ExecKind: "cli", ExecCLI: "codex", ModelID: "cli"},
	}
	c := grantWork(t, m, true)
	operate(t, c, link.Operation{Kind: "send", Mode: "execute", Text: "implement Sub PRIVATE_GOAL"})
	waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
	if e := c.Send(t.Context(), link.Command{Action: link.Confirm, Version: fetchWork(t, c).Version}); e != nil {
		t.Fatal(e)
	}
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.sessionState() == core.StateReviewing && m.practice != nil && len(m.practice.ledger.Records) > 0
	})
	return m, c
}
func TestLearningAcrossDevices(t *testing.T) {
	var n, probes atomic.Int32
	m, c := learningFixture(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body := string(b)
		n.Add(1)
		if !strings.Contains(body, "func Sub") || strings.Contains(body, "PRIVATE_GOAL") || strings.Contains(body, "\"tools\"") {
			t.Error("unexpected scope")
		}
		data := `{"findings":[]}`
		if strings.Contains(body, "检查空值、上下限") {
			probes.Add(1)
			data = `{"findings":[{"ref":1,"severity":"medium","reason":"检查输入为空时的返回值","fix":"PRIVATE_FIX"}]}`
		}
		if n.Load() <= 2 && strings.Contains(body, "SECRET_AGENT_PROMPT") {
			t.Error("custom prompt leaked into trial")
		}
		payload, _ := json.Marshal(data)
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}]}`, payload)
	})
	ro := grantWork(t, m, false)
	if snap, err := ro.Fetch(t.Context()); err != nil || snap.Work != nil {
		t.Fatal("read-only projection")
	}
	w := fetchWork(t, c).Work
	v := w.Learning
	if v == nil || len(v.Readers) != 1 || v.Readers[0].ID != "provider:qa" || v.Ledger.Records[0].Kind != "task" {
		t.Fatalf("unexpected view %+v", v)
	}
	a := learning.Action{Token: v.Token, Kind: "run", Reader: v.Readers[0].ID, Skill: "boundary", Mode: "pair"}
	cmd := link.Command{Op: &link.Operation{Revision: w.Revision, Kind: "learning", Confirmed: true, Learning: &a}}
	if c.Send(t.Context(), cmd) == nil {
		t.Fatal("missing receipt accepted")
	}
	cmd.Ticket = &link.WriteTicket{Sequence: 1, ID: rand.Text()}
	if ro.Send(t.Context(), cmd) == nil {
		t.Fatal("reader ran experiment")
	}
	if e := c.Send(t.Context(), cmd); e != nil {
		t.Fatal(e)
	}
	waitFor(t, func() bool { v = fetchWork(t, c).Work.Learning; return v.Trial != nil && v.Trial.State != "running" })
	if !v.Trial.CanAdopt() || v.Used != 2 || n.Load() != 2 || v.Ledger.Active() != "" {
		t.Fatalf("unexpected result %+v %+v", v.Trial, v)
	}
	_ = c.Send(t.Context(), cmd)
	tt := ui.NewTester(m.View, 1180, 780)
	tt.SetLocale("zh-Hans")
	m.mu.Lock()
	m.openPreferences(settingsLearning)
	m.mu.Unlock()
	tt.Frame()
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	testui.Capture(t, tt, "woody-learning")
	func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, bad := range []learning.Action{a, {Kind: "adopt", Token: v.Token, Skill: "contract"}, {Kind: "run", Token: v.Token, Skill: "boundary", Mode: "pair", Reader: "fake"}, {Kind: "run", Token: v.Token, Skill: "boundary", Mode: "infinite", Reader: "provider:qa"}} {
			if m.learningAction(bad, "en") == nil {
				t.Fatal("accepted", bad)
			}
		}
		if err := m.learningAction(learning.Action{Kind: "adopt", Token: v.Token, Skill: "boundary"}, "en"); err != nil {
			t.Fatal(err)
		}
		if m.activeMethod() != "boundary" || m.practice.trial != nil {
			t.Fatal("method not applied")
		}
		m.openLearning()
		if m.activeMethod() != "boundary" || m.learningView().Used != 2 {
			t.Fatal("restart lost state")
		}
		if err := m.inspectReview("provider:qa", "en"); err != nil {
			t.Fatal(err)
		}
	}()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.inspection != nil && m.inspection.cancel == nil
	})
	m.mu.Lock()
	defer m.mu.Unlock()
	if n.Load() != 3 || probes.Load() != 2 || m.practice.ledger.Records[0].Kind != "review" || m.practice.ledger.Records[0].Skill != "boundary" {
		t.Fatal("not applied to a real review")
	}
	path := filepath.Join(filepath.Dir(m.appearancePath), "learning")
	files, _ := filepath.Glob(filepath.Join(path, "*.ledger"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	b, _ := os.ReadFile(files[0])
	for _, secret := range []string{"PRIVATE", "SECRET_AGENT", "add.go", "检查输入", "http://", m.repoPath} {
		if strings.Contains(string(b), secret) {
			t.Fatal("sensitive content persisted", secret)
		}
	}
	for _, k := range []string{"disable", "rollback", "clear"} {
		if e := m.learningAction(learning.Action{Token: m.learningView().Token, Kind: k, Version: 1}, "en"); e != nil {
			t.Fatal(k, e)
		}
		if (k == "rollback") != (m.activeMethod() == "boundary") {
			t.Fatal(k)
		}
	}
	if v := m.learningView(); v.Used != 2 || len(v.Ledger.Records)+len(v.Ledger.Versions) != 0 {
		t.Fatal("clear lost budget or retained log")
	}
}

func TestLearningRejectChangedReview(t *testing.T) {
	m, c := learningFixture(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected request") })
	v := fetchWork(t, c).Work.Learning
	a := learning.Action{Kind: "run", Token: v.Token, Skill: "contract", Reader: "provider:qa", Mode: "repeat"}
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := os.WriteFile(filepath.Join(m.repoPath, "add.go"), []byte("external change"), 0600); e != nil {
		t.Fatal(e)
	}
	if m.learningAction(a, "en") == nil || m.learningView().Used != 0 {
		t.Fatal("sent stale diff")
	}
}

func TestLearningDisconnect(t *testing.T) {
	entered := make(chan struct{}, 4)
	exit := make(chan struct{})
	m, c := learningFixture(t, func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-exit:
		}
	})
	defer close(exit)
	w := fetchWork(t, c).Work
	a := learning.Action{Kind: "run", Token: w.Learning.Token, Skill: "recovery", Reader: "provider:qa", Mode: "repeat"}
	cmd := link.Command{Op: &link.Operation{Revision: w.Revision, Kind: "learning", Confirmed: true, Learning: &a}, Ticket: &link.WriteTicket{Sequence: 1, ID: rand.Text()}}
	if err := c.Send(t.Context(), cmd); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(entered) > 0 })
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.inspectReview("provider:qa", "en") == nil {
		t.Fatal("overlapping reader")
	}
	host := m.sharing.host
	if err := host.Revoke(host.Devices()[0]); err != nil {
		t.Fatal(err)
	}
	if v := m.learningView(); v.Used != 4 || v.Trial != nil || v.Ledger.Records[0].State != "cancelled" {
		t.Fatalf("grant survived revocation %+v", v)
	}
}

func TestLearningPreflight(t *testing.T) {
	m, c := learningFixture(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected request") })
	v := fetchWork(t, c).Work.Learning
	a := learning.Action{Kind: "run", Token: v.Token, Skill: "contract", Reader: "provider:qa", Mode: "repeat"}
	m.mu.Lock()
	defer m.mu.Unlock()
	// An old confirmation may not silently target a different reader.
	m.own[0].ModelID = "different"
	if m.learningAction(a, "en") == nil {
		t.Fatal("reader change unnoticed")
	}
	m.own[0].Route.MaxOutput = 490
	m.modelLimits = map[string]map[string]int{modelSource(m.own[0], ""): {"different": 512}}
	a.Token = m.learningView().Token
	if err := m.learningAction(a, "en"); err == nil || err.Error() != "超过上下文限制，请缩短消息或引用" || m.learningView().Used != 0 {
		t.Fatal("preflight did not block a small window before reserving", err)
	}
	if got := reviewInstructions("untrusted", "tool-calls"); strings.Contains(got, "tool-calls") || strings.Contains(got, "untrusted") {
		t.Fatal("untrusted text included in instructions")
	}
}
