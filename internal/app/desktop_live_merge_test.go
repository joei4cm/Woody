package app

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func branchDesktop(t *testing.T) (*Model, *ui.Tester, link.Client, link.LiveCanvas) {
	t.Helper()
	m, tt, tablet := studioDesktop(t)
	parent := pullLive(t, tablet, link.CanvasSync{ID: m.liveRoom().ID})
	func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		r := m.liveRoom()
		id, err := m.editLiveBoard(link.Operation{Mode: "canvas-live-branch", Peer: r.ID, Target: r.Version, Meta: r.Meta, CanvasVersion: r.Version, Text: "夜航 · 月光版"})
		if err != nil {
			t.Fatal(err)
		}
		if err = m.switchBoard(id, ""); err != nil {
			t.Fatal(err)
		}
		d := &m.director
		d.proposal.Steps[0].Text = "月光穿过云层，缓慢照亮远处的灯塔。"
		d.proposal.Steps[1].Text = "沿着银色浪花推近海鸟的剪影。"
		m.syncDesktopLive(time.Now(), true)
	}()
	g := parent.Slot.Graph.Clone()
	g.Nodes[0].Text = "清晨的雾气漫过海岸，灯塔逐渐显现。"
	g.Nodes[0].Sampling.Steps = 32
	g.Nodes[2].Sampling.Motion = 170
	parent = pullLive(t, tablet, link.CanvasSync{ID: parent.ID, Graph: &g, Version: parent.Version})
	tt.Frame()
	tt.Frame()
	return m, tt, tablet, parent
}

func TestDesktopLiveMerge(t *testing.T) {
	m, tt, _, origin := branchDesktop(t)
	branch := m.liveRoom()
	d := &m.director
	testui.Capture(t, tt, "incremental-desktop-board")
	clickSave(t, tt, "与源画布比较")
	x := d.transfer.comparison
	if x == nil || x.ready || len(x.pair.Conflicts) != 1 || !x.pair.HasBase || x.pair.Blocked {
		t.Fatalf("expected unresolved conflict, got %#v", x)
	}
	clickSave(t, tt, "保留源画布 · 01")
	if !x.ready || x.result.Nodes[0].Text != origin.Slot.Graph.Nodes[0].Text {
		t.Fatal("keep origin choice failed")
	}
	clickSave(t, tt, "采用分支 · 01")
	tt.Frame()
	testui.Capture(t, tt, "incremental-desktop-choices")
	if x.result.Nodes[0].Text != branch.Graph.Nodes[0].Text || x.result.Nodes[0].Sampling.Steps != 32 {
		t.Fatal("field-level merge lost independent change")
	}
	clickSave(t, tt, "合并预览")
	tt.Frame()
	testui.Capture(t, tt, "incremental-desktop-preview")
	if m.commitBranch(x) == nil {
		t.Fatal("committed without confirmation")
	}
	clickSave(t, tt, "合并到源画布")
	if !x.armed || m.liveByID(origin.ID).Version != origin.Version {
		t.Fatal("confirmation must not mutate origin")
	}
	testui.Capture(t, tt, "incremental-desktop-confirm")
	clickSave(t, tt, "确认合并")
	tt.Frame()
	next := m.liveByID(origin.ID)
	if !x.merged || next.Version == origin.Version || !workflow.EqualContent(next.Graph, x.result) || m.liveRoom().ID != branch.ID || next.Graph.Nodes[2].Sampling.Motion != 170 || len(d.Tasks) > 0 {
		t.Fatal("merge failed, started a job or changed the active board")
	}
	// The source still differs from the branch, but every branch edit
	// was integrated. The second preview must reject a no-op.
	m.backFromBranch()
	tt.Frame()
	clickSave(t, tt, "与源画布比较", "合并预览")
	noop := d.transfer.comparison
	if !tt.HasText("没有差异") || !noop.ready {
		t.Fatal("repeat merge was not empty")
	}
	noop.armed = true
	if m.commitBranch(noop) == nil || m.liveByID(origin.ID).Version != next.Version {
		t.Fatal("repeat merge wrote a version")
	}
	tt.Frame()
	clickSave(t, tt, "打开源画布")
	if d.live.room != origin.ID || d.transfer.comparison != nil || d.proposal.Steps[1].Text != branch.Graph.Nodes[1].Text {
		t.Fatal("did not navigate to merged source")
	}
}

func TestDesktopLiveMergeRefresh(t *testing.T) {
	m, tt, tablet, parent := branchDesktop(t)
	clickSave(t, tt, "与源画布比较", "采用分支 · 01", "合并预览", "合并到源画布")
	x := m.director.transfer.comparison
	g := parent.Slot.Graph.Clone()
	g.Nodes[0].Text = "海浪卷过礁石。"
	fresh := pullLive(t, tablet, link.CanvasSync{ID: parent.ID, Graph: &g, Version: parent.Version})
	if m.commitBranch(x) == nil || m.liveByID(parent.ID).Version != fresh.Version {
		t.Fatal("stale proposal was committed")
	}
	tt.Frame()
	if !x.stale || x.armed {
		t.Fatal("review did not disarm on peer update")
	}
	clickSave(t, tt, "刷新")
	updated := m.director.transfer.comparison
	if updated == x || updated.ready || updated.armed || len(updated.choices) != 0 || updated.pair.OriginVersion != fresh.Version {
		t.Fatal("refresh reused old choices")
	}
	tt.SetSize(655, 850)
	tt.SetLocale("de")
	tt.SetPreferences(ui.Preferences{HighContrast: true, ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "incremental-desktop-narrow")
}

func TestDesktopLiveMergeLegacy(t *testing.T) {
	m, tt, _, parent := branchDesktop(t)
	m.mu.Lock()
	m.liveRoom().ForkBase = ""
	m.mu.Unlock()
	clickSave(t, tt, "与源画布比较")
	x := m.director.transfer.comparison
	if x.pair.HasBase || x.ready || !tt.HasText("缺少共同版本，仅可比较。") {
		t.Fatal("legacy branch should be read only")
	}
	x.armed, x.preview = true, true
	if m.commitBranch(x) == nil || m.liveByID(parent.ID).Version != parent.Version {
		t.Fatal("legacy branch was merged without a common base")
	}
}

func TestDesktopLiveIncremental(t *testing.T) {
	m := workspaceModel(t)
	trustedPair(t, m, true)
	g := workflow.Canvas{}
	for _, s := range []string{"# 夜航\n\n海边灯塔，月光从云间升起。", "## 场记\n\n镜头切入银色海面。"} {
		id := g.Add("md")
		g.Node(id).Text = s
	}
	id := liveFixture(t, m, g, 1).ID
	func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.openCreative("")
		m.creative.mode = directorMode
		m.creative.scanned = true
		if err := m.switchBoard(id, ""); err != nil {
			t.Fatal(err)
		}
		m.director.selectNode(0)
	}()
	tt := ui.NewTester(m.View, 1180, 1350)
	tt.SetLocale("zh-Hans")
	tt.SetWindowActive(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	clickSave(t, tt, "运行到此节点", "预览", "确认执行")
	first := finishedPlan(t, m)
	if first.CacheHits() != 0 || len(first.Steps) != 1 {
		t.Fatal("unexpected cache for a new board")
	}
	tt.Frame()
	clickSave(t, tt, "全部")
	tt.Frame()
	if !tt.HasText("预计复用") || m.director.forecast == nil || !m.director.forecast.hit[0] || m.director.forecast.hit[1] {
		t.Fatal("canvas forecast did not reflect partial reuse")
	}
	clickSave(t, tt, "预览")
	estimate := m.director.transfer.estimate
	if len(estimate) != 2 || !estimate[0] || estimate[1] {
		t.Fatalf("bad forecast %v", estimate)
	}
	tt.SetSize(1180, 770)
	tt.Frame()
	testui.Capture(t, tt, "incremental-desktop-estimate")
	clickSave(t, tt, "确认执行")
	second := finishedPlan(t, m)
	if second.ID == first.ID || second.CacheHits() != 1 || !second.Steps[0].Cached || second.Steps[1].Cached {
		t.Fatal("expected reuse of the partial run only")
	}
	tt.SetSize(1180, 1350)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("已复用") {
		t.Fatal("cache hit not shown on task")
	}
	testui.Capture(t, tt, "incremental-desktop-reuse")
}

func TestDesktopLiveAutomaticSeed(t *testing.T) {
	m, tt, _ := studioDesktop(t)
	d := &m.director
	r := m.liveRoom()
	full, err := m.compileRoutine(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	first := full.Steps[3].Sampling.Seed
	clickSave(t, tt, "运行到此节点", "采样参数", "复制 API JSON")
	if first == 0 || !strings.Contains(tt.Clipboard(), strconv.FormatInt(first, 10)) || d.sample[d.selected].seed != "" || r.Version != m.liveRoom().Version {
		t.Fatal("inspecting the auto seed changed the live draft")
	}
	partial, err := m.compileRoutine(time.Now())
	if err != nil || partial.Steps[1].Sampling.Seed != first {
		t.Fatal("seed changed with scope")
	}
	clickSave(t, tt, "随机")
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	reroll, err := m.compileRoutine(time.Now())
	if err != nil || reroll.Steps[1].Sampling.Seed == first || d.sample[d.selected].seed == "" {
		t.Fatal("reroll did not change the target")
	}
}
