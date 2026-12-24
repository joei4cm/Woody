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

func studioDesktop(t *testing.T) (*Model, *ui.Tester, link.Client) {
	t.Helper()
	m := workspaceModel(t)
	tablet := trustedPair(t, m, true)
	g := workflow.Canvas{Image: "sdxl.safetensors"}
	for _, txt := range []string{"日出前的海岸，灯塔划过薄雾。", "跟随海鸟越过礁石，镜头推向远方。"} {
		shot := g.Add("shot")
		g.Node(shot).Text = txt
		clip := g.Add("video")
		g.Node(clip).Model = "svd_xt.safetensors"
	}
	g.Add("join")
	id := liveFixture(t, m, g, 1).ID
	func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.sharing.host.Devices()[0].Name = "Studio iPad"
		m.openCreative("")
		d := &m.director
		m.creative.mode = directorMode
		m.creative.model[0] = g.Image
		m.creative.models = []string{g.Image, "svd_xt.safetensors"}
		m.creative.scanned = true
		if err := m.renameLive(id, m.liveRoom().Version, "潮汐 · 灯塔"); err != nil {
			t.Fatal(err)
		}
		if err := m.switchBoard(id, ""); err != nil {
			t.Fatal(err)
		}
		d.selectNode(firstClip + 1)
	}()
	tt := ui.NewTester(m.View, 1320, 905)
	tt.SetLocale("zh-Hans")
	tt.SetWindowActive(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	return m, tt, tablet
}

func TestDesktopLiveStudioComments(t *testing.T) {
	m, tt, tablet := studioDesktop(t)
	d := &m.director
	r := m.liveRoom()
	node := d.canvasIDs[d.selected]
	clickSave(t, tt, "节点评论", "评论")
	tt.Type("保留海鸟的剪影，最后半秒再加速。")
	clickSave(t, tt, "添加评论")
	updated := m.liveRoom()
	if len(updated.Comments) != 1 || updated.Comments[0].Node != node || updated.Version != r.Version || updated.Meta == r.Meta {
		t.Fatal("comment missed its stable node or invalidated an approval")
	}
	pullLive(t, tablet, link.CanvasSync{ID: r.ID, Track: true, Node: node})
	tt.Frame()
	testui.Capture(t, tt, "studio-desktop-comments")
	clickSave(t, tt, "标为已解决")
	if !m.liveRoom().Comments[0].Resolved {
		t.Fatal("not resolved")
	}
	clickSave(t, tt, "重新打开", "节点评论", "上一步", "节点评论 · 04")
	if m.liveRoom().Comments[0].Resolved || !d.live.discussion.open || d.canvasIDs[d.selected] != node {
		t.Fatal("marker did not open the right discussion")
	}
	clickSave(t, tt, "评论")
	tt.Type("新的评论")
	clickSave(t, tt, "上一步")
	if tt.HasText("新的评论") {
		t.Fatal("draft moved with selection")
	}
	clickSave(t, tt, "下一步")
	changed := r.Graph.Clone()
	changed.Nodes[1].Text = "沿岸向灯塔推进"
	pullLive(t, tablet, link.CanvasSync{ID: r.ID, Graph: &changed, Version: r.Version})
	tt.Frame()
	tt.Frame()
	if len(m.liveRoom().Comments) != 1 || d.live.discussion.drafts[node].text != "新的评论" {
		t.Fatal("draft was lost or sent after peer edit")
	}
	clickSave(t, tt, "确认", "添加评论")
	if len(m.liveRoom().Comments) != 2 {
		t.Fatal("rechecked comment failed")
	}
}

func TestDesktopLiveStudioHistory(t *testing.T) {
	m, tt, tablet := studioDesktop(t)
	r := m.liveRoom()
	clickSave(t, tt, "版本历史", "命名版本 · 当前版本")
	tt.Type("镜头初剪")
	clickSave(t, tt, "确认", "固定版本 · 当前版本")
	if m.liveRoom().Label != "镜头初剪" || !m.liveRoom().Pinned {
		t.Fatal("current label or pin missing")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	current := r.Graph.Clone()
	current.Nodes[1].Text = "海鸟掠过水面，镜头抬升至白色灯塔。"
	pullLive(t, tablet, link.CanvasSync{ID: r.ID, Graph: &current, Version: r.Version})
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "版本历史", "取消固定 · 预览", "命名版本 · 预览")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("原始分镜")
	clickSave(t, tt, "确认", "固定版本 · 预览")
	if rows := m.liveHistory(r.ID); len(rows) != 1 || !rows[0].Pinned || rows[0].Label != "原始分镜" {
		t.Fatalf("history edit: %#v", rows)
	}
	clickSave(t, tt, "新建分支 · 预览")
	tt.Type("潮汐 · 夜场")
	tt.Frame()
	testui.Capture(t, tt, "studio-desktop-fork")
	clickSave(t, tt, "确认")
	fork := m.liveRoom()
	if fork.ID == r.ID || fork.Name != "潮汐 · 夜场" || !workflow.EqualContent(fork.Graph, r.Graph) || len(fork.Grants) != 0 || len(fork.Older) != 0 || fork.Pinned || fork.Label != "" {
		t.Fatal("fork copied permissions or metadata")
	}
	clickSave(t, tt, "切换画布", "潮汐 · 灯塔", "版本历史", "新建分支 · 当前版本", "确认")
	if b := m.liveRoom(); b.ID == r.ID || b.ID == fork.ID || !workflow.EqualContent(b.Graph, current) || len(b.Grants) != 0 {
		t.Fatal("wrong current fork")
	}
}

func TestDesktopLiveStudioRun(t *testing.T) {
	m, tt, _ := studioDesktop(t)
	d := &m.director
	d.trigger = "once"
	d.when = time.Now().Add(2 * time.Hour).Format("2006-01-02 15:04")
	tt.Frame()
	tt.Frame()
	r := m.liveRoom()
	node := d.canvasIDs[d.selected]
	clickSave(t, tt, "运行到此节点")
	tt.Frame()
	testui.Capture(t, tt, "studio-desktop-scope")
	clickSave(t, tt, "预览")
	if !d.reviewing || len(d.approved.Steps) != 2 || d.approved.Steps[0].Text != r.Graph.Nodes[1].Text || !slices.Equal(d.approved.Steps[1].Inputs, []int{0}) || d.reviewScope.node != node || d.reviewScope.slots[0] != 1 || len(d.Tasks) != 0 {
		t.Fatalf("invalid scoped preview node %d slots %v, expected %d with 2 steps, received %d", d.reviewScope.node, d.reviewScope.slots, node, len(d.approved.Steps))
	}
	testui.Capture(t, tt, "studio-desktop-approve")
	clickSave(t, tt, "确认执行")
	if len(d.Tasks) != 1 || !m.partialSubmitted(r.ID, r.Version, node) || m.partialSubmitted(r.ID, r.Version, 0) || !workflow.EqualContent(r.Graph, m.liveRoom().Graph) || d.nodeCount() != 5 || !tt.HasText("已提交") {
		t.Fatalf("approval failed: %s", d.problem)
	}
	clickSave(t, tt, "全部", "预览")
	if !d.reviewing || len(d.approved.Steps) != 5 || d.reviewScope.node != 0 {
		t.Fatal("whole board should still be available")
	}
}

func TestDesktopLiveStudioRunGuards(t *testing.T) {
	m, tt, _ := studioDesktop(t)
	d := &m.director
	r := m.liveRoom()
	target := d.canvasIDs[d.selected]
	clickSave(t, tt, "运行到此节点", "预览")
	if d.reviewScope.node != target {
		t.Fatal("wrong node in review")
	}
	d.partial = false
	m.admitRoutine()
	if d.reviewing || len(d.Tasks) != 0 || m.liveRoom().Submitted || len(m.liveRoom().Runs) != 0 {
		t.Fatal("partial confirmation escalated to the whole board")
	}
	d.partial = true
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "预览")
	if !d.reviewing {
		t.Fatal("cannot reopen preview")
	}
	if err := m.markPartialSubmitted(r.ID, r.Version, target, true); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.reviewing || len(d.Tasks) != 0 {
		t.Fatal("peer-submitted approval remained actionable")
	}
}

func TestDesktopLiveStudioPrivateScope(t *testing.T) {
	m := workspaceModel(t)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.openCreative("")
	d := &m.director
	d.addNode("md", "")
	d.addNode("md", "")
	d.proposal.Steps[1].Text = "ready"
	d.partial = true
	d.trigger = "once"
	d.when = time.Now().Add(2 * time.Hour).Format("2006-01-02 15:04")
	var scope runScope
	preview, err := m.compileScoped(time.Now(), &scope)
	if err != nil || len(preview.Steps) != 1 || preview.Steps[0].Text != "ready" || scope.node == 0 {
		t.Fatal("unrelated incomplete node blocked the valid target", err)
	}
	d.approved, d.reviewScope, d.reviewing = preview, scope, true
	m.admitRoutine()
	if d.reviewing || len(d.Tasks) != 1 || len(d.Tasks[0].Steps) != 1 || d.nodeCount() != 2 || d.proposal.Steps[1].Text != "ready" {
		t.Fatal("private partial run cleared the complete draft")
	}
}

func TestDesktopLiveStudioCompact(t *testing.T) {
	m, tt, _ := studioDesktop(t)
	tt.SetSize(680, 850)
	tt.SetLocale("de")
	tt.SetPreferences(ui.Preferences{HighContrast: true})
	d := &m.director
	d.partial = true
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	testui.Capture(t, tt, "studio-desktop-compact")
}
