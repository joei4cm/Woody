package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestDesktopLiveBoards(t *testing.T) {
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
	tt.SetWindowActive(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	clickSave(t, tt, "跨设备接续", "开始协作")
	frame()
	clickSave(t, tt, "邀请", "邀请")
	frame()
	oldID := d.live.room
	clickSave(t, tt, "跨设备接续", "切换画布", "重命名 · "+m.liveRoom().Name)
	d.transfer.boards.name = "山海之间 · 分镜"
	frame()
	clickSave(t, tt, "确认")
	frame()
	if m.liveRoom().Name != "山海之间 · 分镜" {
		t.Fatal("rename failed")
	}
	a := pullLive(t, phone, link.CanvasSync{ID: oldID})
	g := a.Slot.Graph.Clone()
	g.Nodes[1].Text = "山风掠过芦苇，海鸟飞向地平线。"
	b := pullLive(t, phone, link.CanvasSync{ID: oldID, Version: a.Version, Graph: &g, Track: true, Node: g.Nodes[1].ID})
	pullLive(t, tablet, link.CanvasSync{ID: oldID, Track: true, Node: g.Nodes[0].ID})
	frame()
	if len(d.live.activity.peers) != 2 {
		t.Fatal("presence did not load")
	}
	testui.Capture(t, tt, "boards-desktop-presence")
	tt.SetPreferences(ui.Preferences{})
	peer := d.live.activity.peers[0]
	clickSave(t, tt, "定位节点 · "+peer.Name)
	frame()
	if d.canvasIDs[d.selected] != peer.Node || d.live.activity.located != peer.Node {
		t.Fatal("wrong focus")
	}
	tt.Advance(170 * time.Millisecond)
	frame()
	testui.Capture(t, tt, "boards-desktop-locate")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, HighContrast: true})
	clickSave(t, tt, "编辑")
	frame()
	response := pullLive(t, phone, link.CanvasSync{ID: oldID, Version: b.Version})
	if !slices.ContainsFunc(response.Editors, func(e link.CanvasEditor) bool { return e.Name == "Woody" && e.Node == peer.Node }) {
		t.Fatalf("desktop editor failed to announce the selected node: %+v", response.Editors)
	}
	tt.SetWindowActive(false)
	frame()
	response = pullLive(t, phone, link.CanvasSync{ID: oldID, Version: b.Version})
	if slices.ContainsFunc(response.Editors, func(e link.CanvasEditor) bool { return e.Name == "Woody" }) {
		t.Fatal("inactive window kept publishing the selection")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.SetWindowActive(true)
	clickSave(t, tt, "切换画布", "新建画布")
	frame()
	d.transfer.boards.name = "试验场 · 竖版"
	frame()
	clickSave(t, tt, "确认")
	frame()
	if d.nodeCount() != 0 || d.live.room == oldID || m.liveMember(devices[0]) || m.liveMember(devices[1]) {
		t.Fatal("new board should be empty without grants")
	}
	clickSave(t, tt, "跨设备接续", "切换画布")
	frame()
	testui.Capture(t, tt, "boards-desktop-switch")
	// Renew both cursors like a real connected editor. UI rendering can
	// easily exceed the presence timeout under the race detector.
	pullLive(t, phone, link.CanvasSync{ID: oldID, Version: b.Version, Track: true, Node: g.Nodes[1].ID})
	pullLive(t, tablet, link.CanvasSync{ID: oldID, Version: b.Version, Track: true, Node: g.Nodes[0].ID})
	clickSave(t, tt, "山海之间 · 分镜")
	frame()
	if d.live.room != oldID || len(d.live.activity.peers) != 2 || d.canvasIDs[d.selected] != peer.Node {
		t.Fatal("selection or presence lost on board change")
	}
	clickSave(t, tt, "版本历史")
	frame()
	testui.Capture(t, tt, "boards-desktop-history")
	clickSave(t, tt, "恢复此版本")
	frame()
	if !d.transfer.history.armed || m.liveRoom().Version != b.Version {
		t.Fatal("must confirm before restore")
	}
	clickSave(t, tt, "确认恢复")
	frame()
	if !workflow.EqualContent(m.liveRoom().Graph, a.Slot.Graph) || d.live.version == a.Version || d.live.version == b.Version || m.liveHistory(oldID)[0].Version != b.Version {
		t.Fatal("restore must append, not truncate")
	}
	clickSave(t, tt, "版本历史", "恢复此版本")
	frame()
	h := d.transfer.history
	g.Nodes[0].Text = "海风"
	next := pullLive(t, phone, link.CanvasSync{ID: oldID, Version: m.liveRoom().Version, Graph: &g})
	if err := m.restoreBoard(h, time.Now()); err == nil {
		t.Fatal("stale confirmation restored a changed board")
	}
	frame()
	if h.armed || d.live.version != next.Version {
		t.Fatal("did not disarm stale restore")
	}
}

func TestDesktopLivePrivateBoardSwitch(t *testing.T) {
	m := workspaceModel(t)
	trustedPair(t, m, true)
	var shared workflow.Canvas
	shared.Add("md")
	shared.Nodes[0].Text = "shared"
	previous := liveFixture(t, m, shared, 1).ID
	m.mu.Lock()
	defer m.mu.Unlock()
	m.openCreative("notes")
	d := &m.director
	d.addNode("md", "private")
	d.title, d.trigger, d.recipient = "schedule", "once", "private"
	if err := m.switchBoard(previous, ""); err != nil {
		t.Fatal(err)
	}
	d.proposal.Steps[0].Text = "local"
	if err := m.switchBoard("", "other"); err == nil || d.live.room != previous || len(m.liveBoards()) != 1 {
		t.Fatal("pending local changes leaked into a new board")
	}
	m.syncDesktopLive(time.Now(), true)
	m.desktopFocus(previous, d.canvasIDs[d.selected])
	if err := m.switchBoard("", "other"); err != nil {
		t.Fatal(err)
	}
	if d.nodeCount() != 0 || d.title != "" || m.canvasSeedText() != "" || len(m.sharing.live.cursors) != 0 {
		t.Fatal("new board exposed content or cursor")
	}
	if err := m.switchBoard("", "OTHER"); err == nil || d.nodeCount() != 0 || m.liveRoom().Name != "other" {
		t.Fatal("invalid name displaced current board")
	}
	if err := m.switchBoard(previous, ""); err != nil || d.proposal.Steps[0].Text != "local" {
		t.Fatal("wrong shared draft")
	}
	m.detachDesktopLive()
	if d.title != "schedule" || d.trigger != "once" || d.recipient != "private" || d.proposal.Steps[0].Text != "private" || m.canvasSeedText() != "notes" {
		t.Fatal("lost private draft or scheduling state")
	}
}

func TestDesktopLiveNarrow(t *testing.T) {
	m := workspaceModel(t)
	trustedPair(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	g.Nodes[0].Text = "Unedited"
	previous := liveFixture(t, m, g, 1).ID
	title := "Pilot chapter · Production workflow"
	d := &m.director
	func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.openCreative("")
		m.creative.mode = directorMode
		m.creative.scanned = true
		if err := m.switchBoard(previous, ""); err != nil {
			t.Fatal(err)
		}
		if err := m.renameLive(previous, d.live.version, title); err != nil {
			t.Fatal(err)
		}
		m.syncDesktopLive(time.Now(), true)
		d.proposal.Steps[0].Text = "Revised opening"
		m.syncDesktopLive(time.Now(), true)
	}()
	tt := ui.NewTester(m.View, 640, 835)
	tt.SetLocale("zh-Hans")
	tt.SetWindowActive(true)
	frame := func() { tt.Frame(); tt.Advance(350 * time.Millisecond); tt.Frame() }
	frame()
	clickSave(t, tt, "切换画布", "新建画布")
	frame()
	tt.Type(title)
	frame()
	if !tt.HasText("画布名称无效或已存在") || len(m.liveBoards()) != 1 {
		t.Fatal("duplicate name should not be accepted")
	}
	tt.Key(0, ui.KeyEnter)
	frame()
	if len(m.liveBoards()) != 1 {
		t.Fatal("Enter accepted invalid name")
	}
	clickSave(t, tt, "取消")
	tt.Move(300, 18)
	frame()
	tt.Key(0, ui.KeyEscape)
	frame()
	if d.transfer.boards != nil || !m.creative.open {
		t.Fatalf("Escape did not dismiss the picker, open %t, menu %#v", m.creative.open, d.transfer.boards)
	}
	clickSave(t, tt, "版本历史", "恢复此版本")
	frame()
	tt.SetLocale("de")
	tt.Move(300, 18)
	frame()
	testui.Capture(t, tt, "boards-desktop-narrow")
	tt.Move(300, 18)
	frame()
	tt.Key(0, ui.KeyEscape)
	frame()
	if d.transfer.history == nil || d.transfer.history.armed {
		t.Fatal("Escape must disarm restore first")
	}
	tt.Move(300, 18)
	frame()
	tt.Key(0, ui.KeyEscape)
	frame()
	if d.transfer.history != nil || !m.creative.open {
		t.Fatal("Escape did not return to canvas")
	}
	testui.Capture(t, tt, "boards-desktop-narrow-edit")
}
