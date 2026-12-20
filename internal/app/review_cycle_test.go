package app

import (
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

	"woody/internal/agent"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/provider"
)

// Exercise the real provider edit tool, project tests, host protocol and
// independent reviewer. Only the two external model responses are scripted.
func TestReviewerLoop(t *testing.T) {
	for _, mode := range []string{"zero", "retry-pair", "pair", "recheck", "recheck-clean", "recheck-stop", "clean", "reuse", "repeat", "limit", "failed", "stop", "stale", "invalid", "writer-error", "stop-edit"} {
		t.Run(mode, func(t *testing.T) {
			m := workspaceModel(t)
			var reads, writes, secondReads atomic.Int32
			pair := mode == "pair" || mode == "retry-pair"
			wait := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				b := string(body)
				if strings.Contains(b, "replace_text") {
					n := writes.Add(1)
					old, next := "a + b", "b + a"
					if mode == "zero" {
						next = "b - a"
					}
					if n > 1 {
						if !strings.Contains(b, "限次返修") || !strings.Contains(b, "evidence") || !strings.Contains(b, "func Add") {
							t.Error("missing repair evidence")
						}
						old, next = "b + a", "a + b + 0"
						if mode == "failed" {
							next = "b - a"
						}
						if mode == "writer-error" {
							io.WriteString(w, `{"content":[]}`)
							return
						}
						if mode == "stop-edit" {
							<-wait
						}
						if n == 3 {
							old, next = "a + b + 0", "(b + a)"
						}
					}
					fmt.Fprintf(w, `{"content":[{"type":"tool_use","name":"replace_text","input":{"path":"add.go","old":%q,"new":%q}}]}`, old, next)
					return
				}
				n := reads.Add(1)
				if !strings.Contains(b, "独立的只读代码审查员") || strings.Contains(b, "PRIVATE") || strings.Contains(b, `"tools"`) {
					t.Error("review scope")
				}
				if !pair && n > 1 && (!strings.Contains(b, "Previous hypotheses") || !strings.Contains(b, "verification=passed")) {
					t.Error("missing fresh validation")
				}
				if mode == "stop" || mode == "stale" || mode == "recheck-stop" && n == 3 {
					<-wait
				}
				reply := `{"findings":[]}`
				if pair || n == 1 && mode != "zero" || mode == "repeat" || mode == "limit" {
					idx := int32(1)
					if mode == "limit" {
						idx = n
					}
					reply = fmt.Sprintf(`{"findings":[{"ref":2,"severity":"high","reason":"evidence %d","fix":"Check operands"}]}`, idx)
				}
				if mode == "recheck" && n == 3 {
					reply = `{"findings":[{"ref":2,"severity":"medium","reason":"new risk","fix":"Check bounds"}]}`
				}
				if mode == "retry-pair" && strings.Contains(b, "another") && secondReads.Add(1) <= 2 || mode == "invalid" || strings.HasPrefix(mode, "recheck") && n == 2 {
					reply = `{"findings":[{"ref":999,"severity":"high","reason":"bad","fix":"bad"}]}`
				}
				raw, _ := json.Marshal(reply)
				fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}]}`, raw)
			}))
			defer server.Close()
			defer func() {
				select {
				case <-wait:
				default:
					close(wait)
				}
			}()
			m.own = []provider.ConfiguredAgent{
				{ID: "dev", DisplayName: "Lin", ModelID: "writer", Route: provider.Route{Base: server.URL, Edit: true}},
				{ID: "qa", DisplayName: "Mira", ProviderID: "openai", ModelID: "reviewer", Route: provider.Route{Base: server.URL, Protocol: provider.Chat, NoStream: true}},
			}
			if pair {
				second := m.own[1]
				second.ID, second.DisplayName, second.ModelID = "check", "Bo", "another"
				m.own = append(m.own, second)
			}
			m.SelectAgent("provider:dev")
			s := m.session
			const goal = "检查加法边界 PRIVATE"
			for _, err := range []error{s.DraftTask(goal), s.ConfigureDraft(agent.Verification{}, "", []core.ContextRef{{Kind: "path", ID: "add.go"}}), s.Plan(t.Context()), s.Confirm(t.Context())} {
				if err != nil {
					t.Fatal(err)
				}
			}
			if s.Review() == nil || mode != "zero" && s.Review().TestStatus != core.TestPassed {
				t.Fatal("fixture", s.Failure())
			}
			first := s.Review().Diff
			c := grantWork(t, m, true)
			start := link.Operation{Kind: "reviewLoop", Target: "provider:qa", Confirmed: true, Revision: fetchWork(t, c).Work.Revision}
			if pair {
				for _, ids := range [][]string{{start.Target}, {"provider:dev"}, {"bogus"}, {"provider:check", "provider:dev"}} {
					start.Members = ids
					if c.Send(t.Context(), link.Command{Op: &start}) == nil {
						t.Fatal("invalid reviewer accepted", ids)
					}
				}
				start.Members = []string{"provider:check"}
			}
			if mode == "reuse" {
				operate(t, c, link.Operation{Kind: "inspectReview", Target: start.Target, Confirmed: true})
				waitFor(t, func() bool { v := fetchWork(t, c).Work.Review.Inspection; return v != nil && !v.Running })
				tt := ui.NewTester(m.View, 1280, 800)
				tt.Frame()
				for _, label := range []string{"独立复核", "自动返修", "确认自动返修"} {
					if err := tt.Click(label); err != nil {
						t.Fatal(err)
					}
					tt.Frame()
					tt.Advance(time.Second)
					tt.Frame()
				}
			} else {
				for _, bad := range []link.Operation{{Kind: start.Kind, Target: start.Target}, {Kind: start.Kind, Target: "provider:dev", Confirmed: true}, {Kind: start.Kind, Target: start.Target, Confirmed: true, Text: "untrusted"}} {
					bad.Revision = start.Revision
					if c.Send(t.Context(), link.Command{Op: &bad}) == nil {
						t.Fatal("accepted unsafe operation")
					}
				}
				if err := c.Send(t.Context(), link.Command{Op: &start}); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "stop" || mode == "stale" || mode == "stop-edit" {
				waitFor(t, func() bool { return reads.Load() > 0 && (mode != "stop-edit" || writes.Load() == 2) })
				if c.Send(t.Context(), link.Command{Op: &start}) == nil {
					t.Fatal("accepted replay")
				}
				v := fetchWork(t, c).Work
				if v.Loop == nil || !v.Loop.Active {
					t.Fatal("invisible loop")
				}
				if err := c.Send(t.Context(), link.Command{Op: &link.Operation{Kind: "keep", Revision: v.Revision, Confirmed: true}}); err == nil {
					t.Fatal("accepted during loop")
				}
				if mode == "stale" {
					if err := os.WriteFile(filepath.Join(m.repoPath, "add.go"), []byte("external"), 0644); err != nil {
						t.Fatal(err)
					}
				} else {
					operate(t, c, link.Operation{Kind: "stopLoop", Confirmed: true})
				}
				close(wait)
			}
			waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.cycle != nil && !m.cycleActive() })
			v := fetchWork(t, c)
			l := v.Work.Loop
			if v.State != "reviewing" || s.Task().Description != goal || v.Work.Review == nil {
				t.Fatal("lost review or changed goal", v.State)
			}
			if mode == "stale" {
				if !v.Work.Review.Stale || string(mustReadEvidence(t, m.repoPath, "add.go")) != "external" || writes.Load() != 1 {
					t.Fatal("clobbered external edit")
				}
				return
			}
			if l == nil {
				t.Fatal("missing result")
			}
			if mode == "zero" {
				if v.Tests != "failed" || !l.CanRecheck || !l.Pending || l.Remaining != 0 || writes.Load() != 1 {
					t.Fatal("lost recovery without findings", l)
				}
				return
			}
			if mode == "retry-pair" {
				r := v.Work.Review.Inspection
				if !l.Pending || r == nil || !r.Partial || r.RetryID == "" || len(r.Progress) != 2 || r.Progress[0].Done != 1 || r.Progress[1].Failed != 1 || len(r.Findings) != 1 || r.Covered != 0 || writes.Load() != 1 {
					t.Fatalf("incomplete result %+v", r)
				}
				id := r.RetryID
				for _, op := range []link.Operation{
					{Target: id}, {Confirmed: true, Target: "stale"}, {Confirmed: true, Target: id, Members: []string{"provider:qa"}}, {Confirmed: true, Target: id, Mode: "edit"},
				} {
					op.Kind, op.Revision = "retryInspection", v.Work.Revision
					if c.Send(t.Context(), link.Command{Op: &op}) == nil {
						t.Fatal("accepted unsafe retry")
					}
				}
				m.mu.Lock()
				m.own[2].ModelID = "changed"
				changedBinding := m.retryInspection(id)
				m.own[2].ModelID = "another"
				m.mu.Unlock()
				if changedBinding == nil {
					t.Fatal("reused a different model")
				}
				operate(t, c, link.Operation{Kind: "retryInspection", Target: id, Confirmed: true})
				waitFor(t, func() bool { return !fetchWork(t, c).Work.Loop.Active })
				retry := fetchWork(t, c).Work
				r = retry.Review.Inspection
				if r.RetryID == "" || r.RetryID == id || r.Progress[0].Done != 1 || reads.Load() != 3 || writes.Load() != 1 {
					t.Fatalf("invalid repeated failure %+v", r)
				}
				replay := link.Operation{Kind: "retryInspection", Target: id, Confirmed: true, Revision: retry.Revision}
				if c.Send(t.Context(), link.Command{Op: &replay}) == nil {
					t.Fatal("accepted obsolete retry")
				}
				tt := ui.NewTester(m.View, 1280, 800)
				tt.Frame()
				tt.Frame()
				if err := tt.Click("重试失败批次"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				waitFor(t, func() bool { return !fetchWork(t, c).Work.Loop.Active })
				done := fetchWork(t, c).Work
				r = done.Review.Inspection
				if r == nil || r.Partial || r.Error != "" || r.RetryID != "" || r.Covered != r.Total || len(r.Findings) != 1 || r.Findings[0].By != "Mira · Bo" || !done.Loop.InspectOnly() || done.Loop.Pending || !done.Review.NeedsRiskAck || reads.Load() != 4 || secondReads.Load() != 3 || writes.Load() != 1 || s.Review().Diff != first {
					t.Fatalf("retry lost findings or granted edits %+v %+v", r, done.Loop)
				}
				return
			}
			if mode == "pair" {
				r := v.Work.Review.Inspection
				if reads.Load() != 4 || writes.Load() != 2 || r == nil || r.Readers != 2 || r.Partial || r.Covered != r.Total || len(r.Findings) != 1 || r.Findings[0].By != "Mira · Bo" {
					t.Fatalf("invalid joint report %+v", r)
				}
				if !v.Work.Review.NeedsRiskAck || l.AlertState() != "review-findings" {
					t.Fatal("hidden risk")
				}
				bad := link.Operation{Kind: "keep", Confirmed: true, Revision: v.Work.Revision}
				if c.Send(t.Context(), link.Command{Op: &bad}) == nil {
					t.Fatal("accepted without explicit risk acknowledgement")
				}
				m.mu.Lock()
				m.AskKeep()
				blocked := m.confirmKeep
				m.confirmKeep = false
				m.mu.Unlock()
				if !blocked || m.sessionState() != core.StateReviewing {
					t.Fatal("desktop skipped risk prompt")
				}
				operate(t, c, link.Operation{Kind: "keep", Confirmed: true, AcceptRisk: true})
				if m.sessionState() != core.StateKept {
					t.Fatal("valid acknowledgement rejected")
				}
				return
			}
			if strings.HasPrefix(mode, "recheck") {
				if !l.Pending || !l.CanRecheck || len(l.Issues) != 1 || !l.Issues[0].Open {
					t.Fatalf("lost pending review %+v", l)
				}
				for _, op := range []link.Operation{
					{Revision: v.Work.Revision},
					{Confirmed: true, Revision: start.Revision},
					{Confirmed: true, Revision: v.Work.Revision, Target: "provider:dev"},
				} {
					op.Kind = "recheckLoop"
					if c.Send(t.Context(), link.Command{Op: &op}) == nil {
						t.Fatal("accepted invalid verification request")
					}
				}
				operate(t, c, link.Operation{Kind: "recheckLoop", Confirmed: true})
				if mode == "recheck-stop" {
					waitFor(t, func() bool { return reads.Load() == 3 })
					operate(t, c, link.Operation{Kind: "stopLoop", Confirmed: true})
					close(wait)
				}
				waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.cycleActive() })
				after := fetchWork(t, c).Work
				a := after.Loop
				if a == nil || !a.CheckOnly || reads.Load() != 3 || writes.Load() != 2 || after.Review == nil {
					t.Fatalf("bad verification %+v, reads %d writes %d", a, reads.Load(), writes.Load())
				}
				failed := false
				for _, it := range after.Timeline {
					if it.Name == "独立复核" && it.Status == "failed" {
						failed = true
					}
				}
				if !failed {
					t.Fatal("lost prior failure")
				}
				switch mode {
				case "recheck-stop":
					if !a.Pending || !a.CanRecheck || a.Reason != "已取消" || !a.Issues[0].Open {
						t.Fatal("stop lost unresolved review", a)
					}
				case "recheck-clean":
					if a.Pending || a.CanRecheck || a.Reason != "等待人工验收" || a.Issues[0].Open {
						t.Fatal("clean check did not await acceptance", a)
					}
				default:
					if a.Pending || a.CanRecheck || a.Reason != "仍有问题待处理" || len(a.Issues) != 2 || a.Issues[0].Open || !a.Issues[1].Open {
						t.Fatal("incorrect issue status", a)
					}
					if r := after.Review.Inspection; r == nil || len(r.Findings) != 1 || r.Findings[0].IssueID != 2 {
						t.Fatal("missing new issue id")
					}
				}
				return
			}
			expected := map[string]string{"clean": "等待人工验收", "reuse": "等待人工验收", "repeat": "问题重复或没有新改动", "limit": "已达返修上限", "failed": "验证未通过，已暂停返修", "invalid": "审查结果无法定位，请重试", "writer-error": "返修失败，请检查执行记录", "stop": "已取消", "stop-edit": "已取消"}
			if l.Reason != expected[mode] {
				t.Fatalf("%+v reads %d writes %d", l, reads.Load(), writes.Load())
			}
			switch mode {
			case "clean", "reuse", "repeat":
				if reads.Load() != 2 || writes.Load() != 2 || v.Tests != "passed" || s.Review().Round != 2 || first == s.Review().Diff {
					t.Fatal("wrong verification or counts", l)
				}
				var reviews int
				for _, it := range v.Work.Timeline {
					if it.Name == "独立复核" {
						reviews++
					}
				}
				if reviews != 2 {
					t.Fatal("missing review history", reviews)
				}
				if err := s.PreviousReview(); err != nil || s.Review().Diff != first {
					t.Fatal("rollback", err)
				}
			case "failed":
				if v.Tests != "failed" || reads.Load() != 1 || writes.Load() != 2 {
					t.Fatal("kept retrying after failed test")
				}
				if !l.CanRecheck || !l.Pending {
					t.Fatalf("cannot retry: %+v", l)
				}
				tt := ui.NewTester(m.View, 1280, 800)
				tt.Frame()
				for _, label := range []string{"复测并复核", "确认复测并复核"} {
					if err := tt.Click(label); err != nil {
						t.Fatal(err)
					}
					tt.Frame()
					tt.Advance(time.Second)
					tt.Frame()
				}
				waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.cycleActive() })
				after := fetchWork(t, c).Work.Loop
				if after == nil || !after.CheckOnly || !after.CanRecheck || reads.Load() != 1 || writes.Load() != 2 {
					t.Fatalf("failed check escalated %+v", after)
				}
			case "limit":
				if reads.Load() != 3 || writes.Load() != 3 {
					t.Fatal("incorrect budget")
				}
				before := s.Review().Diff
				operate(t, c, link.Operation{Kind: "retest", Confirmed: true})
				waitFor(t, func() bool { return s.Review().TestStatus != core.TestRunning })
				after := fetchWork(t, c).Work
				if s.Review().Diff != before || after.Loop == nil || !after.Loop.Pending || !after.Loop.CanRecheck || len(after.Loop.Issues) != 3 || after.Review.Inspection != nil || after.Review.History == nil || !after.Review.History.Historical {
					t.Fatal("retest lost or trusted old evidence")
				}
			default:
				if s.Review().Diff != first || reads.Load() != 1 || s.Review().Round != 1 {
					t.Fatal("lost starting patch")
				}
			}
		})
	}
}
