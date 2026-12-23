package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestDesktopLiveCanvas(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	tablet := trustedPair(t, m, true)
	m.mu.Lock()
	devices := m.sharing.host.Devices()
	devices[0].Name = "iPhone"
	devices[1].Name = "Studio iPad"
	m.openCreative("这条私人笔记不可共享")
	d := &m.director
	m.creative.mode = directorMode
	m.creative.model[0] = "sdxl.safetensors"
	m.creative.models = []string{"sdxl.safetensors", "svd_xt.safetensors"}
	m.creative.scanned = true
	for i, text := range []string{"晨雾中的松林，低空掠过松枝。", "镜头沿山谷推进，远处海岸渐渐显现。"} {
		d.addNode("shot", "")
		d.proposal.Steps[i].Text = text
		d.addNode("video", "")
		d.Clips[i].Model = "svd_xt.safetensors"
	}
	d.addNode("join", "")
	d.selectNode(1)
	m.mu.Unlock()
	tt := ui.NewTester(m.View, 1320, 910)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	clickSave(t, tt, "跨设备接续", "开始协作")
	frame()
	if d.live == nil || m.liveMember(devices[0]) || m.liveMember(devices[1]) {
		t.Fatal("sharing requires a separate invite")
	}
	clickSave(t, tt, "邀请", "邀请")
	frame()
	q := link.CanvasSync{ID: d.live.room}
	a := pullLive(t, phone, q)
	b := pullLive(t, tablet, q)
	if a.Version != b.Version || m.canvasSeedText() != "" {
		t.Fatal("invitation or isolation")
	}
	// The device edits one node. Before it arrives the desktop edits another.
	d.proposal.Steps[1].Text = "山谷尽头，光线穿过云层。"
	d.manualView, d.pan, d.zoom = true, ui.Point{X: 16, Y: 21}, .9
	a.Slot.Graph.Nodes[0].Text = "朝阳从松林后升起，雾气散开。"
	a = pullLive(t, phone, link.CanvasSync{ID: q.ID, Version: a.Version, Graph: &a.Slot.Graph})
	frame()
	if d.proposal.Steps[0].Text != a.Slot.Graph.Nodes[0].Text || d.selected != 1 || d.pan.X != 16 || d.zoom != .9 || !d.manualView {
		t.Fatal("peer edit moved local camera or selection")
	}
	testui.Capture(t, tt, "desktop-live")
	tt.Advance(350 * time.Millisecond)
	frame()
	b = pullLive(t, tablet, q)
	if b.Slot.Graph.Nodes[1].Text != "山谷尽头，光线穿过云层。" || b.Slot.Graph.Nodes[0].Text != a.Slot.Graph.Nodes[0].Text || b.Slot.Graph.Selected != 0 {
		t.Fatal("automatic desktop sync failed")
	}
	clickSave(t, tt, "跨设备接续")
	d.proposal.Steps[1].Text = "山谷尽头，镜头停在悬崖边。"
	b.Slot.Graph.Nodes[1].Text = "海面泛起金色波纹，镜头慢慢拉远。"
	b.Slot.Graph.Nodes[0].Sampling.Steps = 24
	b = pullLive(t, tablet, link.CanvasSync{ID: q.ID, Version: b.Version, Graph: &b.Slot.Graph})
	frame()
	if d.live.conflict == nil || m.liveApprovalReady() {
		t.Fatal("overlapping edits did not block publish and run")
	}
	testui.Capture(t, tt, "desktop-live-conflict")
	old := d.live.conflict
	b.Slot.Graph.Nodes[0].Sampling.Seed = 923
	b = pullLive(t, tablet, link.CanvasSync{ID: q.ID, Version: b.Version, Graph: &b.Slot.Graph})
	m.resolveDesktopLive(old, true, time.Now())
	if d.live.conflict != old {
		t.Fatal("stale resolution applied")
	}
	frame()
	clickSave(t, tt, "保留我的版本")
	tt.Advance(420 * time.Millisecond)
	frame()
	a = pullLive(t, phone, q)
	if a.Slot.Graph.Nodes[0].Sampling.Seed != 923 || a.Slot.Graph.Nodes[1].Text != "山谷尽头，镜头停在悬崖边。" || d.live.conflict != nil {
		t.Fatal("resolution lost independent changes")
	}
	clickSave(t, tt, "预览")
	if !d.reviewing {
		t.Fatal("preview not open")
	}
	a.Slot.Graph.Nodes[1].Text = "新镜头"
	pullLive(t, phone, link.CanvasSync{ID: q.ID, Version: a.Version, Graph: &a.Slot.Graph})
	frame()
	if d.reviewing || len(d.Tasks) > 0 {
		t.Fatal("approval stale")
	}
	clickSave(t, tt, "跨设备接续", "撤销", "结束协作", "确认停止")
	frame()
	if d.live != nil || m.liveRoom() != nil || d.proposal.Steps[1].Text != "新镜头" {
		t.Fatal("ending the room lost the board")
	}
}

func TestDesktopLivePrivate(t *testing.T) {
	m := workspaceModel(t)
	trustedPair(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	g.Nodes[0].Text = "shared"
	liveFixture(t, m, g, 1)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.openCreative("")
	d := &m.director
	d.addNode("md", "private")
	if err := m.enterDesktopLive(false); err != nil {
		t.Fatal(err)
	}
	if d.proposal.Steps[0].Text != "shared" {
		t.Fatal("did not join")
	}
	d.selectNode(0)
	previous := m.liveRoom().Version
	m.syncDesktopLive(time.Now(), true)
	if previous != m.liveRoom().Version || !m.liveApprovalReady() {
		t.Fatal("selection published")
	}
	d.proposal.Steps[0].Text = "edit"
	m.syncDesktopLive(time.Now(), true)
	if m.liveRoom().Graph.Nodes[0].Text != "edit" {
		t.Fatal("missing edit")
	}
	m.detachDesktopLive()
	if d.proposal.Steps[0].Text != "private" {
		t.Fatal("lost personal board")
	}
}
