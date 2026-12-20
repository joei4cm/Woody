package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/provider"
)

func TestInspectionScope(t *testing.T) {
	input := prepareInspection(&core.Review{Files: []string{"index.go", ".env", "secrets.py"}, Diff: "--- a/index.go\n+++ b/index.go\n@@ -1 +1 @@\n-old\n+new\n--- a/.env\n+++ b/.env\n@@ -1 +1 @@\n-K\n+PRIVATE\n--- a/secrets.py\n+++ b/secrets.py\n@@ -1 +1 @@\n-K\n+PRIVATE\n", OutputTail: "PRIVATE", Answer: "PRIVATE"}, "/tmp")
	if len(input.refs) != 2 || !input.partial || strings.Contains(input.text, "PRIVATE") || input.refs[0].Line != -1 || input.refs[1].Line != 1 {
		t.Fatal(input)
	}
	for _, bad := range []string{"{}", "text", `{"findings":null}`, `{"findings":[{"ref":99,"severity":"low","reason":"err","fix":"fix"}]}`} {
		if _, err := input.parse(bad, ""); err == nil {
			t.Fatal("accepted invented location")
		}
	}
}
func TestInspectionAcrossDevices(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "独立的只读代码审查员") || !strings.Contains(string(body), "func Sub") || strings.Contains(string(body), "PRIVATE") || strings.Contains(string(body), `"tools"`) {
			t.Error("wrong inspection scope")
		}
		data, _ := json.Marshal(`{"findings":[{"ref":1,"severity":"medium","reason":"Check sign","fix":"Test negative values"}]}`)
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}]}`, data)
	}))
	defer server.Close()
	m.own = []provider.ConfiguredAgent{{ID: "qa", DisplayName: "Second reader", ProviderID: "openai", ModelID: "qa-test", Route: provider.Route{Base: server.URL, Protocol: provider.Chat, NoStream: true}}}
	c := grantWork(t, m, true)
	operate(t, c, link.Operation{Kind: "send", Mode: "execute", Text: "implement Sub PRIVATE"})
	waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
	if err := c.Send(t.Context(), link.Command{Action: link.Confirm, Version: fetchWork(t, c).Version}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return m.sessionState() == core.StateReviewing })
	w := fetchWork(t, c).Work
	if len(w.Timeline) < 4 || w.Review == nil || !w.Review.CanInspect || len(w.Review.Reviewers) < 1 {
		t.Fatalf("missing events or reviewers %d %+v", len(w.Timeline), w.Review)
	}
	for _, op := range []link.Operation{{Kind: "inspectReview", Target: "provider:qa"}, {Kind: "inspectReview", Target: "fake", Confirmed: true}} {
		op.Revision = w.Revision
		if c.Send(t.Context(), link.Command{Op: &op}) == nil {
			t.Fatal("accepted unconfirmed/self review")
		}
	}
	operate(t, c, link.Operation{Kind: "inspectReview", Target: "provider:qa", Confirmed: true, Mode: "en"})
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		v := m.currentInspection()
		return v != nil && !v.Running
	})
	w = fetchWork(t, c).Work
	v := w.Review.Inspection
	if calls.Load() != 1 || v == nil || len(v.Findings) != 1 || v.Findings[0].File != "add.go" || v.Findings[0].Page != 1 || v.Findings[0].PageRow <= 0 {
		t.Fatalf("%+v", v)
	}
	tt := ui.NewTester(m.View, 1280, 800)
	tt.Frame()
	for _, s := range []string{"并排差异", "独立复核", "加入修改意见"} {
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	if !m.feedbackOpen || !strings.Contains(m.feedback, "Test negative values") || m.includeLog || m.sessionState() != core.StateReviewing || calls.Load() != 1 {
		t.Fatal("draft went missing or ran automatically")
	}
	m.mu.Lock()
	m.feedbackOpen = false
	m.mu.Unlock()
	operate(t, c, link.Operation{Kind: "retest", Confirmed: true})
	waitFor(t, func() bool { return m.session.Review().TestStatus != core.TestRunning })
	if fetchWork(t, c).Work.Review.Inspection != nil {
		t.Fatal("stale report survived new verification")
	}
}
