package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
	"woody/internal/workspace"
)

func TestFlowEditor(t *testing.T) {
	m := collaborationModel(t)
	m.draft = "接口实现\n覆盖测试"
	tt := ui.NewTester(m.View, 1024, 720)
	tt.Frame()
	clickSave(t, tt, "自动接力", "手动分工", "协作画布")
	f := &m.flow
	if !f.editing || len(f.nodes) != 2 {
		t.Fatal("did not load editor")
	}
	drag := func(name string, x, y float32) {
		t.Helper()
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("missing %s", name)
		}
		sx, sy := r.X+r.W/2, r.Y+r.H/2
		tt.Press(sx, sy)
		tt.Move((sx+x)/2, (sy+y)/2)
		tt.Frame()
		tt.Move(x, y)
		tt.Release(x, y)
		tt.Frame()
	}
	r, _ := tt.Find("模块 1")
	y := f.nodes[0].position.Y
	drag("模块 1", r.X+110, r.Y+112)
	if f.nodes[0].position.Y <= y {
		t.Errorf("module did not move %+v", f.nodes[0].position)
	}
	dest, _ := tt.Find("模块 2")
	drag("连接模块 1", dest.X+30, dest.Y+42)
	if !slices.Equal(f.nodes[1].After, []int{0}) {
		t.Fatalf("drag link failed %+v %+v %s", f.nodes[1], f, m.teamError)
	}
	clickSave(t, tt, "连接模块 2", "模块 1")
	if len(f.nodes[0].After) > 0 || !strings.Contains(m.teamError, "循环") {
		t.Fatalf("cycle accepted or missing warning %s", m.teamError)
	}
	clickSave(t, tt, "模块 2", "断开上游 1")
	if len(f.nodes[1].After) != 0 {
		t.Fatal("edge not removed")
	}
	clickSave(t, tt, "连接模块 1", "模块 2", "添加模块")
	if len(f.nodes) != 3 || !slices.Equal(f.nodes[1].After, []int{0}) {
		t.Fatal("add or click link failed")
	}
	clickSave(t, tt, "删除模块", "自动布局", "核对分工")
	if m.teamError != "" {
		t.Fatal(m.teamError)
	}
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.taskRecords) > 0 && m.taskRecords[0].Status == string(core.StatePlanned)
	})
	if len(m.batch.Jobs) != 2 || !slices.Equal(m.batch.Jobs[1].After, []int{0}) {
		t.Fatal("unwired plan")
	}
	m.ConfirmPlan()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		s := m.taskRecords[0].Status
		return s == string(core.StateReviewing) || s == string(core.StateFailed)
	})
	if rev := m.session.Review(); rev == nil || len(rev.Files) != 2 || rev.TestStatus != core.TestPassed {
		t.Fatalf("execution failed %+v %+v", rev, m.session.Failure())
	}
	parts := m.taskRecords[0].Parts
	if len(parts) != 2 || parts[0].Layout == nil || parts[1].Status != "assembled" || !slices.Equal(parts[1].After, []int{0}) {
		t.Fatalf("lost positions or state %+v", parts)
	}
}

func TestFlowReorderAndRemove(t *testing.T) {
	m := collaborationModel(t)
	m.draft = "finish\nplan\ndevelop\ntest"
	m.openTeam()
	m.openFlow()
	f := &m.flow
	for _, edge := range [][2]int{{1, 2}, {1, 3}, {2, 0}, {3, 0}} {
		if e := f.connect(edge[0], edge[1]); e != nil {
			t.Fatal(e)
		}
	}
	if f.connect(0, 1) == nil || f.connect(0, 0) == nil || f.connect(2, 0) == nil {
		t.Fatal("invalid connection accepted")
	}
	jobs, leader, e := m.compileFlow(f.nodes)
	if e != nil || leader != f.nodes[1].Member || jobs[3].Goal != "finish" || !slices.Equal(jobs[3].After, []int{1, 2}) || !slices.Equal(jobs[2].After, []int{0}) || !slices.Equal(jobs[1].After, []int{0}) {
		t.Fatalf("bad schedule %+v %v", jobs, e)
	}
	f.remove(2)
	if !slices.Equal(f.nodes[0].After, []int{2}) || !slices.Equal(f.nodes[2].After, []int{1}) {
		t.Fatal("dangling dependencies")
	}
}

func TestFlowFromRelay(t *testing.T) {
	m := collaborationModel(t)
	m.roomTask("write")
	m.openFlow()
	jobs, leader, e := m.compileFlow(m.flow.nodes)
	if e != nil || len(jobs) != 3 || leader != m.steps[0].Member || !slices.Equal(jobs[2].After, []int{1}) {
		t.Fatalf("%v %+v", e, jobs)
	}
	if _, ok := jobs[0].Worker.(*readStage); !ok {
		t.Fatal("planner lost read-only role")
	}
	if r, ok := jobs[2].Worker.(*readStage); !ok || !r.review {
		t.Fatal("reviewer lost read-only role")
	}
}
func TestFlowLivePreview(t *testing.T) {
	m := collaborationModel(t)
	m.taskRecords = []workspace.TaskRecord{{ID: "flow", Status: "running", Parts: []workspace.Part{{Member: "provider:dev", Goal: "build", Status: "assembled"}, {Member: "provider:qa", Goal: "review", After: []int{0}, Status: "running"}}}}
	m.flowPreview = "flow"
	tt := ui.NewTester(m.View, 840, 650)
	tt.Frame()
	tt.Advance(time.Second / 2)
	if _, ok := tt.Find("已交接"); !ok {
		t.Fatal("missing live state")
	}
	clickSave(t, tt, "关闭画布")
	if m.flowPreview != "" {
		t.Fatal("still open")
	}
}
