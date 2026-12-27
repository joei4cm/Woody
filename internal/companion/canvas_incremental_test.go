package companion

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func incrementalMobile() (*Model, *host, *link.StudioView, *canvasLive, *link.CanvasComparison) {
	m, h, v, l := mobileCollaboration()
	v.Incremental = true
	source := &v.Boards[1]
	source.Name, source.Meta = "山谷 · 主线", "master"
	v.Live.Name, v.Live.Origin, v.Live.OriginID = "晨雾 · 分支", source.Name, source.ID
	l.current.Name, l.current.Origin, l.current.OriginID = v.Live.Name, source.Name, source.ID
	child := l.current.Slot.Graph.Clone()
	v.Cached = []int{child.Nodes[2].ID}
	v.AutoSeeds = map[int]int64{child.Nodes[2].ID: 111}
	l.current.AutoSeeds = map[int]int64{child.Nodes[2].ID: 706239844825390}
	l.current.Cached = []int{child.Nodes[0].ID, child.Nodes[1].ID, child.Nodes[3].ID}
	origin := child.Clone()
	origin.Nodes[0].Text = "河谷薄雾散去，露出远山。"
	origin.Nodes[1].Text = "镜头顺流而下。"
	d := &link.CanvasComparison{OriginID: source.ID, OriginName: source.Name, OriginVersion: source.Version, OriginMeta: source.Meta,
		BranchID: l.current.ID, BranchVersion: l.current.Version, BranchMeta: l.current.Meta,
		Origin: origin, Branch: child, Keep: origin.Clone(), Take: child.Clone(), Conflicts: []int{child.Nodes[0].ID}, HasBase: true}
	d.Keep.Nodes[1] = child.Nodes[1]
	return m, h, v, l, d
}

func showBranchReview(h *host, d *link.CanvasComparison) *branchReview {
	s := &branchReview{data: d, origin: d.OriginID, from: "boards", choices: map[int]bool{}}
	h.studio.browser = boardBrowser{page: "merge", room: d.BranchID, merge: s}
	return s
}

func TestCanvasIncrementalUI(t *testing.T) {
	m, h, v, l, d := incrementalMobile()
	tt := ui.NewTester(m.View, 390, 820)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	tap := func(key string) {
		t.Helper()
		if err := tt.Click(key); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
	}
	frame()
	tap("切换画布")
	if !slices.Contains(tt.Texts(), "与源画布比较") {
		t.Fatal("missing compare action")
	}
	testui.Capture(t, tt, "incremental-mobile-menu")
	s := showBranchReview(h, d)
	frame()
	testui.Capture(t, tt, "incremental-mobile-diff")
	tap("采用分支")
	if !s.choices[d.Conflicts[0]] || !l.readyForBoard() {
		t.Fatal("choice did not apply")
	}
	tt.SetSize(1180, 820)
	frame()
	testui.Capture(t, tt, "incremental-mobile-tablet")
	tt.SetSize(390, 820)
	frame()
	tap("合并预览")
	tap("合并到源画布")
	if !h.studio.browser.armed || h.busy {
		t.Fatal("missing second tap")
	}
	testui.Capture(t, tt, "incremental-mobile-confirm")
	tap("取消")
	tap("差异")
	tap("保留源画布")
	if pick, ok := s.choices[d.Conflicts[0]]; !ok || pick {
		t.Fatal("explicit keep lost")
	}
	tap("返回")
	tap("返回")
	tap("运行到此节点")
	if !slices.Contains(tt.Texts(), "预计复用 · 1") || !slices.Contains(tt.Texts(), "重新计算 · 1") {
		t.Fatal("partial cache projection", tt.Texts())
	}
	testui.Capture(t, tt, "incremental-mobile-partial")
	tap("取消")
	tap("预览")
	if !slices.Contains(tt.Texts(), "预计复用 · 3") {
		t.Fatal("wrong full count", tt.Texts())
	}
	testui.Capture(t, tt, "incremental-mobile-cache")
	tap("取消")
	l.editor.editing, l.editor.page = true, "sample"
	frame()
	testui.Capture(t, tt, "incremental-mobile-seed")
	tap("随机")
	first := l.editor.graph.Node(l.editor.graph.Selected).Sampling.Seed
	tap("随机")
	if first <= 0 || l.editor.graph.Node(l.editor.graph.Selected).Sampling.Seed == first {
		t.Fatal("manual resampling did not pin a fresh seed")
	}
	v.Plans = nil
	v.RecentRuns = []link.Launch{
		{ID: strings.Repeat("D", 26), Title: "晨雾 · 分支", State: workflow.Finished, Steps: 5, Done: 5, CacheHits: 5, Created: time.Date(2026, 6, 22, 13, 10, 0, 0, time.Local)},
		{ID: strings.Repeat("E", 26), Title: "山谷 · 主线", State: workflow.Finished, Steps: 2, Done: 2, CacheHits: 1, Created: time.Date(2026, 6, 22, 13, 6, 0, 0, time.Local)},
	}
	h.completed(link.Operation{Kind: "workflow", Mode: "canvas-live-partial"}, nil)
	frame()
	if !h.studio.files || !slices.Contains(tt.Texts(), "已复用 · 5 / 5") {
		t.Fatal("finished output feedback missing", tt.Texts())
	}
	testui.Capture(t, tt, "incremental-mobile-receipts")
}

func TestCanvasIncrementalGuards(t *testing.T) {
	_, h, v, l, d := incrementalMobile()
	s := showBranchReview(h, d)
	ms := &h.studio
	reject := func(reason string) {
		t.Helper()
		if _, ok := ms.mergeOperation(v); ok {
			t.Fatal(reason)
		}
	}
	reject("silent conflict resolution")
	s.choices[d.Conflicts[0]] = false
	op, ok := ms.mergeOperation(v)
	if !ok || op.OriginID != d.OriginID || op.Peer != d.BranchID || op.Mode != "canvas-live-merge" || op.Target != d.BranchVersion || op.Meta != d.BranchMeta || op.OriginVersion != d.OriginVersion || op.OriginMeta != d.OriginMeta || op.Canvas != nil || len(op.MergeChoices) != 1 {
		t.Fatal("operation lost either side or choices", op)
	}
	s.choices[d.Conflicts[0]] = true
	ms.browser.armed = true
	s.approved = op.MergeChoices
	reject("changed decision after confirmation")
	ms.browser.armed = false
	if op.MergeChoices[d.Conflicts[0]] {
		t.Fatal("choice mutated submitted operation")
	}
	d.HasBase = false
	reject("legacy branch merged")
	d.HasBase, d.Blocked = true, true
	reject("blocked structural merge")
	d.Blocked = false
	keep := d.Keep
	d.Take, d.Keep = d.Origin.Clone(), d.Origin.Clone()
	reject("no-op merge")
	d.Keep = keep
	d.Take = d.Branch.Clone()
	l.dirty = true
	reject("unpublished branch")
	l.dirty = false
	parked := &canvasLive{}
	parked.dirty = true
	ms.parked = map[string]*canvasLive{d.OriginID: parked}
	reject("source draft overwritten")
	delete(ms.parked, d.OriginID)
	for _, field := range []*string{&v.Live.Meta, &v.Live.Version, &v.Boards[1].Version, &v.Boards[1].Meta, &l.current.Meta, &l.current.Version} {
		old := *field
		*field = "updated"
		ms.browser.armed = true
		ms.authorizeBoards(v)
		reject("accepted stale merge")
		if ms.browser.armed {
			t.Fatal("stale confirmation survived")
		}
		*field = old
	}
	v.Boards = v.Boards[:1]
	ms.authorizeBoards(v)
	if ms.browser.merge != nil || ms.activeLive() != l {
		t.Fatal("withdrawn source visible or branch discarded")
	}
}

func TestCanvasIncrementalCompare(t *testing.T) {
	m, h, v, l, d := incrementalMobile()
	var lock sync.Mutex
	srv, err := link.Listen(&lock, func() link.Snapshot { return link.Snapshot{Version: "v", State: "repo-open"} }, func(link.Command) bool { return false }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { lock.Lock(); defer lock.Unlock(); srv.Close() }()
	srv.CanvasSync = func(_ *link.Device, q link.CanvasSync) (link.LiveCanvas, error) {
		if q.ID != d.BranchID || q.Version != d.BranchVersion || q.Graph != nil || !q.Compare || q.History || q.Track || q.Wait {
			return link.LiveCanvas{}, link.ErrConflict
		}
		return link.LiveCanvas{ID: q.ID, Version: q.Version, Meta: d.BranchMeta, OriginID: d.OriginID, Comparison: d}, nil
	}
	srv.InviteFull()
	h.client, err = link.Pair(t.Context(), srv.Address, srv.Code, "phone")
	if err != nil {
		t.Fatal(err)
	}
	ms := &h.studio
	request := func() {
		t.Helper()
		m.mu.Lock()
		m.compareBranch(h, l)
		m.mu.Unlock()
		for i := 0; i < 500; i++ {
			m.mu.Lock()
			done := ms.browser.request == nil
			m.mu.Unlock()
			if done {
				s := ms.browser.merge
				if ms.browser.failed || s == nil || !s.current(v, l) || len(s.choices) > 0 || ms.browser.armed {
					t.Fatal("stale or invalid refresh")
				}
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("comparison timeout")
	}
	ms.browseBoards()
	request()
	ms.browser.merge.choices[d.Conflicts[0]] = true
	ms.browser.armed = true
	request()
	ms.browser.merge.choices[d.Conflicts[0]] = true
	op, ok := ms.mergeOperation(v)
	if !ok {
		t.Fatal("not mergeable")
	}
	v.Boards[1].Version = "merged"
	ms.didEditBoard(v, op)
	if ms.activeLive() == nil || ms.live.current.ID != d.OriginID || !ms.live.readFirst || ms.browser.merge != nil || ms.parked[d.BranchID] != l {
		t.Fatal("did not reopen authorized source after receipt")
	}
}

func TestCanvasIncrementalLargeType(t *testing.T) {
	m, h, _, _, d := incrementalMobile()
	s := showBranchReview(h, d)
	tt := ui.NewTester(m.View, 320, 710)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true, TextScale: 1.3})
	for _, lang := range locale.Tags() {
		tt.SetLocale(lang)
		if lang == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		check := func(keys ...string) {
			tt.Frame()
			tt.Frame()
			for _, key := range keys {
				b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(lang, key))
				r := b.Bounds
				if !ok || r.W < 47.99 || r.H < 47.99 || r.X < 0 || r.X+r.W > 321 || r.Y+r.H > 711 {
					t.Errorf("%s %s %+v", lang, key, r)
				}
			}
		}
		s.choices[d.Conflicts[0]] = true
		s.preview = false
		check("打开源画布", "合并预览")
		s.preview = true
		check("差异", "合并到源画布")
		s.approved = map[int]bool{d.Conflicts[0]: true}
		h.studio.browser.armed = true
		check("取消", "确认合并")
		h.studio.browser.armed = false
	}
}

func TestCanvasIncrementalCacheIsolation(t *testing.T) {
	_, _, v, l, _ := incrementalMobile()
	private := slices.Clone(v.Cached)
	shared := l.projection(v)
	if shared.AutoSeeds[l.editor.graph.Selected] != 706239844825390 || v.AutoSeeds[l.editor.graph.Selected] != 111 || !slices.Equal(shared.Cached, l.current.Cached) || !slices.Equal(v.Cached, private) {
		t.Fatal("mixed cache scope")
	}
	g, err := l.editor.graph.Subgraph(l.editor.graph.Selected)
	if err != nil || cachedSteps(g, append(slices.Clone(shared.Cached), shared.Cached[0], 998877)) != 1 {
		t.Fatal("counted a duplicate or sibling")
	}
	l.accept(liveReply{data: link.LiveCanvas{ID: l.current.ID, OriginID: l.current.OriginID, Version: l.current.Version, Meta: l.current.Meta, Enhanced: true, CommentsUnchanged: true, Cached: private}})
	if !slices.Equal(l.current.Cached, private) {
		t.Fatal("metadata-only update missed new cache")
	}
}

func TestCanvasIncrementalCopyJSON(t *testing.T) {
	m, _, _, l, _ := incrementalMobile()
	e := &l.editor
	n := &e.graph.Nodes[0]
	before := e.graph.Clone()
	v := &link.StudioView{Incremental: true}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Gap(8).Children(func() { e.sampling(c, m, n, v) })
	}, 460, 1250)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if !slices.Contains(tt.Texts(), "复制 JSON 使用临时种子，不会修改画布。") {
		t.Fatal("missing temporary seed disclosure")
	}
	if err := tt.Click("复制 API JSON"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if tt.Clipboard() == "" || !workflow.EqualContent(before, e.graph) {
		t.Fatal("copying changed the draft or missed clipboard")
	}
	v.AutoSeeds = map[int]int64{n.ID: 3922344556}
	tt.Frame()
	if err := tt.Click("复制 API JSON"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(tt.Clipboard(), "3922344556") || !workflow.EqualContent(before, e.graph) {
		t.Fatal("did not export host-derived seed without mutating the graph")
	}
}

func TestCanvasIncrementalReadOnly(t *testing.T) {
	m, h, v, l, d := incrementalMobile()
	d.HasBase = false
	d.Conflicts = nil
	showBranchReview(h, d)
	tt := ui.NewTester(m.View, 390, 820)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	if !slices.Contains(tt.Texts(), "缺少共同版本，仅可比较。") || slices.Contains(tt.Texts(), "合并到源画布") || slices.Contains(tt.Texts(), "合并预览") {
		t.Fatal("legacy board not limited to comparison", tt.Texts())
	}
	if err := tt.Click("打开源画布"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if h.studio.activeLive() == l || h.studio.live.current.ID != v.Boards[1].ID || !h.studio.live.readFirst {
		t.Fatal("failed to open source")
	}
	g := d.Branch.Clone()
	other := g.Clone()
	other.Nodes = slices.Clone(g.Nodes[1:])
	if !slices.Equal(branchChanges(g, other, nil), []int{g.Nodes[0].ID}) {
		t.Fatal("a deletion marked every later node as changed")
	}
}
