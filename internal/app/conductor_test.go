package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/conductor"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/testui"
)

func TestConductorFromGoalToAcceptedMemory(t *testing.T) {
	m := collaborationModel(t)
	m.draft = "@implementation.go 实现支付状态查询接口 → @coverage_test.go 补充状态迁移的边界测试"
	tt := ui.NewTester(m.View, 1180, 790)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	clickSave(t, tt, "发送任务", "智能分工", "只读复核", "在画布中编辑")
	if !m.flow.editing || len(m.flow.nodes) != 2 || m.session.Task() != nil && m.sessionState() == core.StatePlanned {
		t.Fatal("should be a draft", m.flow)
	}
	if m.flow.nodes[1].Member != "provider:qa" || len(m.flow.nodes[1].After) != 1 {
		t.Fatal(m.flow.nodes)
	}
	clickSave(t, tt, "核对分工")
	wait := func(st core.State) {
		waitFor(t, func() bool {
			m.mu.Lock()
			defer m.mu.Unlock()
			return m.sessionState() == st || m.sessionState() == core.StateFailed
		})
		tt.Frame()
		if m.sessionState() != st {
			t.Fatal(m.sessionState(), m.session.Failure())
		}
	}
	wait(core.StatePlanned)
	clickSave(t, tt, "确认并执行")
	wait(core.StateReviewing)
	if m.projectCrew()[1].Kept[conductor.Test] != 0 {
		t.Fatal("counted before acceptance")
	}
	m.Keep()
	fresh := restartModel(t, m)
	fresh.own = m.own
	fresh.agents = m.agents
	fresh.currentWorkgroupID = m.currentWorkgroupID
	crew := fresh.projectCrew()
	if len(crew) != 2 || crew[1].Kept[conductor.Test] != 1 || crew[0].Kept[conductor.Code] != 1 {
		t.Fatal("lost evidence", crew, fresh.taskRecords)
	}
	w := fresh.workView(link.Snapshot{Version: "fresh"})
	wire, _ := json.Marshal(w.Crew)
	if len(w.Crew) != 2 || strings.Contains(string(wire), "coverage_test") || strings.Contains(string(wire), "支付状态") || strings.Contains(string(wire), "PRIVATE_CHAT") || strings.Contains(string(wire), fresh.taskRecords[0].Parts[1].PracticeKey) {
		t.Fatal(string(wire))
	}
	fresh.own[1].CLIModel = "other"
	if fresh.projectCrew()[1].Kept[conductor.Test] != 0 {
		t.Fatal("different model inherited score")
	}
	fresh.taskRecords[0].WorkgroupID = "different"
	if fresh.projectCrew()[0].Kept[conductor.Code] != 0 {
		t.Fatal("other group")
	}
	fresh.taskRecords[0].WorkgroupID = fresh.currentWorkgroupID
	fresh.taskRecords[0].Status = "reverted"
	if fresh.projectCrew()[0].Kept[conductor.Code] != 0 {
		t.Fatal("reverted work")
	}
}

func TestConductorPreview(t *testing.T) {
	m := collaborationModel(t)
	m.thread().turns = nil
	m.draft = "@api/status.go 实现任务状态查询\n@ui/status.go 设计状态视图 → @api/status_test.go 覆盖断网重试"
	tt := ui.NewTester(m.View, 1160, 790)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	clickSave(t, tt, "发送任务", "智能分工")
	tt.Frame()
	testui.Capture(t, tt, "proposal-desktop")
	if !tt.HasText("可并行") {
		t.Fatal("missing parallel stage")
	}
	clickSave(t, tt, "串行执行")
	if tt.HasText("可并行") {
		t.Fatal("did not replan")
	}
	clickSave(t, tt, "返回")
	if len(m.jobs) != 2 || m.flow.editing || m.proposal.Open {
		t.Fatal("changed manual draft")
	}
}

func TestConductorPairedProposal(t *testing.T) {
	m := collaborationModel(t)
	full := grantWork(t, m, true)
	reader := grantWork(t, m, false)
	if v, e := reader.Fetch(t.Context()); e != nil || v.Work != nil {
		t.Fatal("crew exposed to read-only device", e)
	}
	w := fetchWork(t, full).Work
	if len(w.Crew) != 2 {
		t.Fatal("missing crew", w.Group, w.Crew)
	}
	goal := "@implementation.go 实现接口；@other.go 测试边界"
	p := conductor.Propose(goal, w.Crew, conductor.Options{SkipReview: true})
	if len(p.Waves) != 1 || len(p.Steps) != 2 {
		t.Fatal("lost parallel assignment", p)
	}
	op := link.Operation{Kind: "team", Text: goal, Revision: w.Revision}
	for _, s := range p.Steps {
		op.Parts = append(op.Parts, link.Part{Member: s.Agent.ID, Kind: "实现", Goal: s.Goal, Scope: s.Scope, After: s.After})
	}
	if err := reader.Send(t.Context(), link.Command{Op: &op}); err == nil {
		t.Fatal("read-only device planned work")
	}
	stale := op
	stale.Revision += "old"
	if err := full.Send(t.Context(), link.Command{Op: &stale}); err == nil {
		t.Fatal("accepted stale assignment")
	}
	operate(t, full, op)
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.sessionState() == core.StatePlanned })
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.parts) != 2 || m.parts[0].Scope != "implementation.go" || len(m.parts[1].After) != 0 || m.parts[0].Member == m.parts[1].Member {
		t.Fatal("host changed graph", m.parts)
	}
}

func TestConductorDesktopLanguages(t *testing.T) {
	m := collaborationModel(t)
	m.openTeam()
	tt := ui.NewTester(m.View, 1024, 690)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		tt.Frame()
		clickSave(t, tt, locale.Text(tag, "智能分工"))
		tt.Frame()
		for _, key := range []string{"智能分工", "项目记忆", "串行执行", "只读复核", "在画布中编辑"} {
			a, ok := tt.Access(locale.Text(tag, key))
			b := a.Bounds
			if !ok || a.Offscreen || b.X < 0 || b.X+b.W > 1025 || b.Y+b.H > 691 {
				t.Errorf("%s %s %+v", tag, key, b)
			}
		}
		clickSave(t, tt, locale.Text(tag, "返回"))
	}
}
