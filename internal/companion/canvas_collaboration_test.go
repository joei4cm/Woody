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

func mobileCollaboration() (*Model, *host, *link.StudioView, *canvasLive) {
	m, h, v, l := mobileBoards()
	l.current.Enhanced, l.current.Meta = true, "discussion"
	v.Live.Enhanced, v.Live.Meta = true, l.current.Meta
	l.current.Label, l.current.Pinned = "松林 · 第二版", true
	l.current.Origin = "初稿"
	n := l.editor.graph.Nodes[2].ID
	l.editor.graph.Selected = n
	l.last.Selected = n
	at := time.Date(2026, 6, 20, 14, 23, 18, 0, time.Local)
	l.current.Comments = []link.CanvasComment{
		{ID: "c1", Author: "Woody", Node: n, Text: "增加两个镜头之间的留白。", Created: at, Resolved: true},
		{ID: "c2", Author: "Studio iPad", Node: n, Text: "把镜头向左推一点，保留溪流的倒影。", Created: at.Add(3 * time.Minute)},
		{ID: "c3", Author: "Woody", Node: l.editor.graph.Nodes[3].ID, Text: "保留水面的高光。", Created: at.Add(5 * time.Minute)},
	}
	return m, h, v, l
}

func collaborationHistory(l *canvasLive) boardBrowser {
	b := mobileHistory(l)
	b.meta = l.current.Meta
	b.history[0].Label = "清晨 · 第一版"
	b.history[0].Pinned = true
	return b
}

func TestCanvasCollaborationUI(t *testing.T) {
	m, h, v, l := mobileCollaboration()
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
	testui.Capture(t, tt, "studio-mobile-canvas")
	tap("节点评论")
	b := &h.studio.browser
	if b.node != l.editor.graph.Selected || b.page != "comments" || !slices.Contains(tt.Texts(), l.current.Comments[1].Text) || slices.Contains(tt.Texts(), l.current.Comments[2].Text) {
		t.Fatal("thread not scoped", tt.Texts())
	}
	*l.draftComment(b.node) = "镜头放慢，留下两秒水声。"
	frame()
	testui.Capture(t, tt, "studio-mobile-thread")
	tap("全部")
	if !slices.Contains(tt.Texts(), l.current.Comments[2].Text) {
		t.Fatal("missing other discussions")
	}
	tap("全部")
	tap("返回")
	tap("运行到此节点")
	if l.review == nil || l.reviewNode != l.editor.graph.Selected || len(l.review.Graph.Nodes) != 2 || h.busy {
		t.Fatal("preview must not submit", tt.Texts())
	}
	testui.Capture(t, tt, "studio-mobile-partial")
	tap("取消")
	tap("预览")
	if l.review == nil || l.reviewNode != 0 || len(l.review.Graph.Nodes) != len(l.editor.graph.Nodes) {
		t.Fatal("partial run leaked to full preview")
	}
	tap("取消")
	*b = collaborationHistory(l)
	frame()
	tap("新建分支")
	b.name = "夏夜 · 水岸"
	frame()
	testui.Capture(t, tt, "studio-mobile-branch")
	if op, ok := b.revisionOp(v, l); !ok || op.CanvasVersion != "old" || op.Meta != l.current.Meta {
		t.Fatal("branch preview did not choose source", op)
	}
	tap("返回")
	tap("命名版本")
	tap("取消固定")
	if b.pin {
		t.Fatal("pin was not toggled")
	}
	tap("返回")
	tt.SetSize(1180, 820)
	frame()
	testui.Capture(t, tt, "studio-mobile-tablet")
	tt.SetSize(390, 820)
	frame()
	tap("返回")
	testui.Capture(t, tt, "studio-mobile-history")
	tap("命名版本")
	b.name = "晨光 · 定稿"
	frame()
	testui.Capture(t, tt, "studio-mobile-label")
	if op, ok := b.revisionOp(v, l); !ok || op.CanvasVersion != l.current.Version || !op.Pinned || op.Text != b.name {
		t.Fatal("current version not chosen", op)
	}
}

func TestCanvasCollaborationCAS(t *testing.T) {
	_, h, v, l := mobileCollaboration()
	b := &h.studio.browser
	*b = collaborationHistory(l)
	for _, current := range []bool{false, true} {
		source := l.current.Version
		if !current {
			source = b.preview.Version
		}
		b.editRevision(l, "fork", current)
		b.name = v.Live.Name
		if _, ok := b.revisionOp(v, l); ok {
			t.Fatal("branch must have distinct name")
		}
		b.name = "Sky"
		op, ok := b.revisionOp(v, l)
		if !ok || op.CanvasVersion != source || op.Mode != "canvas-live-branch" || op.Target != b.version || op.Canvas != nil || op.Revision != "" {
			t.Fatal("wrong branch", op)
		}
		b.meta = "stale"
		if _, ok = b.revisionOp(v, l); ok {
			t.Fatal("accepted stale fork")
		}
		b.meta = l.current.Meta
		b.back()
		b.editRevision(l, "mark", current)
		b.name = ""
		b.pin = false
		op, ok = b.revisionOp(v, l)
		if !ok || op.CanvasVersion != source || op.Text != "" || op.Pinned || op.Mode != "canvas-live-label" {
			t.Fatal("clear label and pin", op)
		}
		b.name = "unsafe\u202etest"
		if _, ok = b.revisionOp(v, l); ok {
			t.Fatal("unsafe label")
		}
		b.back()
	}
	b.preview = nil
	l.current.Pinned = false
	b.editRevision(l, "mark", true)
	b.pin = true
	for i := range 8 {
		b.history = append(b.history, link.CanvasRevision{Version: string(rune('A' + i)), Pinned: true})
	}
	if _, ok := b.revisionOp(v, l); ok {
		t.Fatal("pin overflow")
	}
	b.back()
	b.editRevision(l, "fork", true)
	op, _ := b.revisionOp(v, l)
	v.Boards = append(v.Boards, link.LiveCanvas{ID: "fork", Version: "copy", Name: "03"})
	h.studio.didEditBoard(v, op)
	if h.studio.activeLive().current.ID != "fork" || h.studio.activeLive().initialized || len(h.studio.activeLive().current.Comments) > 0 || len(h.studio.activeLive().drafts) > 0 {
		t.Fatal("branch inherited content state")
	}
}

func TestCanvasCollaborationThread(t *testing.T) {
	_, h, v, l := mobileCollaboration()
	s := &h.studio
	s.discuss(l)
	b := &s.browser
	d := l.draftComment(b.node)
	for _, invalid := range []string{"", "\u202espam", strings.Repeat("文", 501)} {
		*d = invalid
		if _, ok := b.commentOp(l, nil); ok {
			t.Fatal("invalid comment")
		}
	}
	*d = "line one\nline two"
	op, ok := b.commentOp(l, nil)
	if !ok || op.Text != *d || op.CanvasNode != b.node || op.Mode != "canvas-live-comment" || op.Target != "one" || op.Meta != l.current.Meta {
		t.Fatal("bad add", op)
	}
	*d = "second"
	s.didEditBoard(v, op)
	if *l.draftComment(b.node) != "second" {
		t.Fatal("delayed receipt deleted newer input")
	}
	op, _ = b.commentOp(l, nil)
	s.didEditBoard(v, op)
	if *l.draftComment(b.node) != "" {
		t.Fatal("receipt didn't clear posted draft")
	}
	for i, mode := range []string{"canvas-live-reopen", "canvas-live-resolve"} {
		x := l.current.Comments[i]
		op, ok = b.commentOp(l, &x)
		if !ok || op.CanvasNode != x.Node || op.Mode != mode || op.Text != x.ID {
			t.Fatal("wrong action", op)
		}
		x.Resolved = !x.Resolved
		if _, ok = b.commentOp(l, &x); ok {
			t.Fatal("stale resolution accepted")
		}
	}
	l.dirty = true
	if _, ok = b.commentOp(l, &l.current.Comments[0]); ok {
		t.Fatal("local edits must settle")
	}
}

func TestCanvasCollaborationPartial(t *testing.T) {
	_, _, v, l := mobileCollaboration()
	id := l.editor.graph.Selected
	l.current.Submitted, l.current.Slot.Submitted = true, true
	l.reviewPart(id, v, "rev")
	op, ok := l.reviewedPart(v)
	if !ok || op.Mode != "canvas-live-partial" || op.CanvasNode != id || op.Target != "one" || op.Revision != "rev" || op.Canvas != nil {
		t.Fatal("wrong partial", op)
	}
	if _, ok = l.reviewedPart(&link.StudioView{}); ok {
		t.Fatal("stale model list")
	}
	l.review.Graph.Nodes[0].Text = "something changed"
	if _, ok = l.reviewedPart(v); ok {
		t.Fatal("unreviewed partial run")
	}
	l.reviewPart(id, v, "rev")
	update := link.LiveCanvas{ID: "room", Version: "one", Meta: l.current.Meta, Enhanced: true, Submitted: true, CommentsUnchanged: true}
	l.accept(liveReply{data: update})
	if l.review == nil || len(l.current.Comments) != 3 {
		t.Fatal("other run affected preview or thread")
	}
	update.Runs = []int{id}
	l.accept(liveReply{data: update})
	if l.review != nil || len(l.current.Comments) != 3 {
		t.Fatal("partial receipt should cancel matching preview, retain thread")
	}
	if _, ok = l.partial(id, v); ok {
		t.Fatal("duplicate partial")
	}
	other := l.editor.graph.Nodes[3].ID
	if _, ok = l.partial(other, v); !ok {
		t.Fatal("independent branch blocked")
	}
	update.Meta = "threads"
	update.CommentsUnchanged = false
	update.Comments = []link.CanvasComment{{ID: "new", Node: id, Text: "new comment"}}
	l.accept(liveReply{data: update})
	if len(l.current.Comments) != 1 || l.current.Comments[0].ID != "new" {
		t.Fatal("thread delta dropped")
	}
	pending := update
	mergeBoardMeta(&pending, link.LiveCanvas{Meta: "old", CommentsUnchanged: true})
	if pending.Meta != "threads" || len(pending.Comments) != 1 {
		t.Fatal("mixed unrelated revisions")
	}
	update.Slot = &link.CanvasSlot{Version: "new", Graph: l.current.Slot.Graph.Clone()}
	update.Version = "new"
	update.CommentsUnchanged = true
	update.Comments = nil
	l.accept(liveReply{data: update})
	if len(l.current.Comments) != 1 || !workflow.EqualContent(l.editor.graph, update.Slot.Graph) {
		t.Fatal("graph refresh lost comments")
	}
}

func TestCanvasCollaborationLargeType(t *testing.T) {
	m, h, _, l := mobileCollaboration()
	tt := ui.NewTester(m.View, 320, 710)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true, TextScale: 1.3})
	for _, lang := range locale.Tags() {
		tt.SetLocale(lang)
		if lang == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		check := func(labels ...string) {
			tt.Frame()
			tt.Frame()
			for _, label := range labels {
				b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(lang, label))
				r := b.Bounds
				if !ok || r.W < 47.99 || r.H < 47.99 || r.X < 0 || r.X+r.W > 321 || r.Y+r.H > 711 {
					t.Errorf("%s %s %+v", lang, label, r)
				}
			}
		}
		check("节点评论", "运行到此节点", "预览")
		h.studio.discuss(l)
		check("定位节点", "发送")
		h.studio.browser = collaborationHistory(l)
		check("新建分支", "命名版本", "恢复此版本")
		h.studio.browser.close()
	}
}

// Drive the authenticated scheduler, including a poll that omits an unchanged
// discussion and a history read that uses the same metadata token.
func TestCanvasCollaborationSync(t *testing.T) {
	m, h, _, l := mobileCollaboration()
	var lock sync.Mutex
	srv, err := link.Listen(&lock, func() link.Snapshot { return link.Snapshot{Version: "v", State: "repo-open"} }, func(link.Command) bool { return false }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { lock.Lock(); defer lock.Unlock(); srv.Close() }()
	node := l.editor.graph.Selected
	srv.CanvasSync = func(_ *link.Device, q link.CanvasSync) (link.LiveCanvas, error) {
		if q.ID != "room" || q.Version != "one" || q.Graph != nil {
			return link.LiveCanvas{}, link.ErrConflict
		}
		data := link.LiveCanvas{ID: q.ID, Version: q.Version, Enhanced: true, Meta: "new", Presence: "a"}
		switch {
		case q.Meta == "new" && q.History:
			data.CommentsUnchanged = true
			data.History = []link.CanvasRevision{{Version: "old", Label: "kept", Pinned: true}}
		case q.Meta == "discussion" && q.Wait:
			data.Comments = []link.CanvasComment{{ID: "new", Node: node, Text: "updated"}}
		case q.Meta == "new" && q.Wait && q.Presence == "a":
			data.CommentsUnchanged = true
			data.Presence = "b"
		default:
			return link.LiveCanvas{}, link.ErrConflict
		}
		return data, nil
	}
	srv.InviteFull()
	h.client, err = link.Pair(t.Context(), srv.Address, srv.Code, "phone")
	if err != nil {
		t.Fatal(err)
	}
	once := true // NewTester renders immediately. Start polling only in the explicit frame.
	tt := ui.NewTester(func(c *ui.Context) {
		if !once {
			once = true
			m.mu.Lock()
			defer m.mu.Unlock()
			l.next = time.Time{}
			l.schedule(c, h, m)
		}
	}, 390, 820)
	for _, phase := range []string{"a", "b", "history"} {
		if phase == "history" {
			m.mu.Lock()
			m.queryHistory(h, l, "")
			m.mu.Unlock()
		} else {
			once = false
			tt.Frame()
		}
		for i := 0; i < 500; i++ {
			m.mu.Lock()
			done := l.request == nil && h.studio.browser.request == nil
			m.mu.Unlock()
			if done {
				break
			}
			if i == 499 {
				t.Fatal("request timeout", phase)
			}
			time.Sleep(5 * time.Millisecond)
		}
		if phase == "history" {
			b := &h.studio.browser
			if len(b.history) != 1 || !b.history[0].Pinned || b.meta != "new" {
				t.Fatal("stale history response")
			}
			continue
		}
		if l.pending == nil || l.pending.data.Presence != phase {
			t.Fatal("missing metadata response", phase)
		}
		l.accept(*l.pending)
		l.pending = nil
		if len(l.current.Comments) != 1 || l.current.Comments[0].Text != "updated" || l.current.Meta != "new" {
			t.Fatal("lost authorized thread", phase)
		}
	}
	h.studio.pauseCanvas()
	if l.current.Meta != "" || len(l.current.Comments) > 0 || h.studio.browser.page != "" {
		t.Fatal("kept old device-visible discussion after closing")
	}
}
