package app

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func nodeResultsReady(t *testing.T, m *Model, tt *ui.Tester) *nodeResults {
	t.Helper()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		x := m.director.transfer.results
		return x != nil && x.preview != nil && x.preview.cancel == nil
	})
	tt.Frame()
	tt.Frame()
	return m.director.transfer.results
}

func TestNodeResultsInspector(t *testing.T) {
	m := workspaceModel(t)
	trustedPair(t, m, true)
	g := workflow.Canvas{}
	const text = "# 夜航 · 第一幕\n\n蓝调时刻，远处的灯塔扫过雾面。\n\n- 00:03  海面泛起银色波纹\n- 00:06  甲板上传来一声清脆的船铃\n- 00:09  船影消失在夜色中"
	for _, s := range []string{text, "## 场记\n\n镜头切入银色海面。"} {
		id := g.Add("md")
		g.Node(id).Text = s
	}
	room := liveFixture(t, m, g, 1).ID
	func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.openCreative("")
		m.creative.mode = directorMode
		m.creative.scanned = true
		if err := m.switchBoard(room, ""); err != nil {
			t.Fatal(err)
		}
		m.director.selectNode(0)
	}()
	tt := ui.NewTester(m.View, 1320, 920)
	tt.SetLocale("zh-Hans")
	tt.SetWindowActive(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	clickSave(t, tt, "运行到此节点", "预览", "确认执行")
	first := finishedPlan(t, m)
	tt.Frame()
	clickSave(t, tt, "节点结果")
	x := nodeResultsReady(t, m, tt)
	if !x.entry.Hit || x.preview.problem != "" || x.preview.text == "" || x.entry.Bytes == 0 {
		t.Fatalf("unexpected node result %#v %#v", x.entry, x.preview)
	}
	testui.Capture(t, tt, "library-desktop-results")
	clickSave(t, tt, "查看结果")
	x = nodeResultsReady(t, m, tt)
	if !x.expanded || x.preview.text == "" {
		t.Fatal("no expanded result")
	}
	testui.Capture(t, tt, "library-desktop-output")
	clickSave(t, tt, "关闭", "下一步")
	if x.preview != nil || x.entry.Hit || x.node == g.Nodes[0].ID {
		t.Fatal("node navigation kept stale state")
	}
	clickSave(t, tt, "上一步")
	nodeResultsReady(t, m, tt)
	m.mu.Lock()
	m.director.proposal.Steps[0].Text = text + "。"
	m.mu.Unlock()
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if x.entry.Hit || x.entry.Reason != "提示词已变化" || x.preview == nil {
		t.Fatalf("unexpected edited result %#v", x.entry)
	}
	tt.SetSize(680, 980)
	tt.SetLocale("de")
	tt.SetPreferences(ui.Preferences{HighContrast: true, ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "library-desktop-narrow")
	tt.SetLocale("zh-Hans")
	tt.SetSize(1320, 920)
	tt.Frame()
	if f := m.director.forecast; f != nil && f.hit[0] {
		t.Fatal("stale reuse mark while inspecting results")
	}
	clickSave(t, tt, "预览", "确认执行")
	second := finishedPlan(t, m)
	if second.ID == first.ID {
		t.Fatal("edited draft did not run")
	}
	tt.Frame()
	clickSave(t, tt, "节点结果")
	x = nodeResultsReady(t, m, tt)
	if !x.entry.Hit || x.entry.LastReason != "提示词已变化" || len(x.entry.Results) != 2 {
		t.Fatalf("no history %+v", x.entry)
	}
	clickSave(t, tt, "历史结果 · 02")
	x = nodeResultsReady(t, m, tt)
	if x.selected != 1 || x.preview.text != text {
		t.Fatal("failed to inspect prior, unmodified artifact")
	}
	testui.Capture(t, tt, "library-desktop-history")
	dir, err := m.outputRoot(false)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	f, err := dir.OpenFile(first.Steps[0].Output, os.O_RDWR|os.O_TRUNC, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString("untrusted data"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	clickSave(t, tt, "刷新")
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return x.notice != ""
	})
	tt.Frame()
	x = nodeResultsReady(t, m, tt)
	if len(x.entry.Results) != 1 || x.preview.text == "untrusted data" || !x.entry.Hit || x.expanded || !tt.HasText("结果已过期，请刷新。") {
		t.Fatalf("unverified result survived %+v", x)
	}
	if err := dir.Remove(second.Steps[0].Output); err != nil {
		t.Fatal(err)
	}
	clickSave(t, tt, "刷新")
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return x.notice != ""
	})
	tt.Frame()
	tt.Frame()
	if x.entry.Reason != "产物已移除" || x.entry.Bytes != 0 || x.entry.Hit || x.preview != nil {
		t.Fatalf("missing result not invalidated %+v", x.entry)
	}
}

func TestNodeResultsImage(t *testing.T) {
	m := workspaceModel(t)
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 128, 128))); err != nil {
		t.Fatal(err)
	}
	ref, err := workflow.ImportReference(dir, raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	data, err := ref.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := link.Output{ID: liveFrameID("node/test", ref), Format: "png", Size: len(data), Digest: ref.Digest}
	step := workflow.Step{Output: ref.Name, Digest: ref.Digest}
	if text, img, err := readNodeResult(t.Context(), dir, step, out); err != nil || img == nil || text != "" {
		t.Fatal("image preview", err)
	}
	if nodeResultInvalidation(dir, step) != "" {
		t.Fatal("valid output invalidated")
	}
	step.Digest = strings.Repeat("0", 64)
	out.Digest = step.Digest
	if _, img, err := readNodeResult(t.Context(), dir, step, out); err == nil || img != nil {
		t.Fatal("accepted mismatched digest")
	}
}

func TestNodeResultsRetainedOnFork(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	trustedPair(t, m, true)
	var g workflow.Canvas
	id := g.Add("md")
	g.Node(id).Text = "# 灯塔 · 开场\n\n远处，光束穿透薄雾。"
	q := liveFixture(t, m, g, 1)
	if err := boardAction(t, phone, pullLive(t, phone, q), "run", ""); err != nil {
		t.Fatal(err)
	}
	first := finishedPlan(t, m)
	m.mu.Lock()
	m.changeRoutine(first.ID, "remove")
	m.mu.Unlock()
	next := reopenPool(t, m)
	fork := makeFork(t, phone, pullLive(t, phone, q))
	func() {
		next.mu.Lock()
		defer next.mu.Unlock()
		next.openCreative("")
		next.creative.mode = directorMode
		next.creative.scanned = true
		if err := next.switchBoard(fork.ID, ""); err != nil {
			t.Fatal(err)
		}
		next.director.selectNode(0)
	}()
	tt := ui.NewTester(next.View, 1170, 840)
	tt.SetLocale("zh-Hans")
	tt.SetWindowActive(true)
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "节点结果")
	x := nodeResultsReady(t, next, tt)
	if !x.entry.Shared || x.preview.text != g.Node(id).Text || next.director.forecast == nil || !next.director.forecast.hit[0] {
		t.Fatalf("missing branch reuse %+v", x.entry)
	}
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	testui.Capture(t, tt, "library-desktop-fork")
	clickSave(t, tt, "查看结果")
	nodeResultsReady(t, next, tt)
	next.mu.Lock()
	err := next.setLiveMember(next.sharing.host.Devices()[1], true)
	next.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if y := next.director.transfer.results; y != nil && (y.preview != nil || y.expanded || y.entry.Hit) {
		t.Fatal("shared artifact remained open after grant change")
	}
	if f := next.director.forecast; f != nil && f.hit[0] {
		t.Fatal("cache estimate survived access change")
	}
}
