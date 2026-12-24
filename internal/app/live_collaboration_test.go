package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"woody/internal/link"
	"woody/internal/workflow"
)

func collabAction(t *testing.T, c link.Client, v link.LiveCanvas, mode, version string, node int, text string, pin bool) error {
	t.Helper()
	o := link.Operation{Mode: "canvas-live-" + mode, Peer: v.ID, Target: v.Version, Meta: v.Meta, CanvasVersion: version, CanvasNode: node, Text: text, Pinned: pin}
	return c.Send(t.Context(), studioCommand(t, c, o))
}

func TestLiveStudioBranch(t *testing.T) {
	m := workspaceModel(t)
	a, b := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	n := g.Add("md")
	g.Nodes[0].Text = "v1"
	q := liveFixture(t, m, g, 2)
	v := pullLive(t, a, q)
	if !v.Enhanced || v.Meta == "" {
		t.Fatal("missing capability")
	}
	if err := collabAction(t, a, v, "comment", "", n, "private note", false); err != nil {
		t.Fatal(err)
	}
	v = pullLive(t, a, q)
	v2 := boardEdit(t, b, v, "v2")
	if err := collabAction(t, a, v, "branch", v.Version, 0, "stale", false); err == nil {
		t.Fatal("stale fork")
	}
	if err := collabAction(t, a, v2, "branch", v.Version, 0, "variant", false); err != nil {
		t.Fatal(err)
	}
	list := fetchWork(t, a).Work.Studio.Boards
	if len(list) != 2 || len(fetchWork(t, b).Work.Studio.Boards) != 1 {
		t.Fatal("branch membership")
	}
	child := pullLive(t, a, link.CanvasSync{ID: list[1].ID, History: true})
	if child.Name != "variant" || child.Origin != v.Name || child.Version == v.Version || child.Submitted || child.Pinned || len(child.Runs)+len(child.History)+len(child.Comments) != 0 || !workflow.EqualContent(child.Slot.Graph, g) {
		t.Fatal("branch leaked metadata or wrong graph")
	}
	if err := collabAction(t, a, child, "branch", v.Version, 0, "other", false); err == nil {
		t.Fatal("foreign history accepted")
	}
	boardEdit(t, a, child, "v1 with tweaks")
	if now := pullLive(t, b, q); now.Version != v2.Version || now.Slot.Graph.Nodes[0].Text != "v2" || len(now.Comments) != 1 {
		t.Fatal("branch changed parent")
	}
	m.mu.Lock()
	err := m.selectLive(child.ID)
	if err == nil {
		err = m.setLiveMember(m.sharing.host.Devices()[1], true)
	}
	if err == nil {
		err = m.selectLive(v.ID)
	}
	if err == nil {
		err = m.setLiveMember(m.sharing.host.Devices()[1], false)
	}
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	reopenPool(t, m)
	if s := pullLive(t, b, link.CanvasSync{ID: child.ID}); s.Origin != "" || s.Slot.Graph.Nodes[0].Text != "v1 with tweaks" {
		t.Fatal("unauthorized origin disclosed or lost branch")
	}
}

func TestLiveStudioPinGaps(t *testing.T) {
	m := workspaceModel(t)
	a, b := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	g.Nodes[0].Text = "base"
	q := liveFixture(t, m, g, 1)
	base := pullLive(t, a, q)
	if err := collabAction(t, a, base, "label", base.Version, 0, "approved", true); err != nil {
		t.Fatal(err)
	}
	if err := collabAction(t, a, base, "label", base.Version, 0, "stale", false); err == nil {
		t.Fatal("concurrent metadata overwritten")
	}
	first := pullLive(t, a, q)
	if first.Version != base.Version || !first.Pinned || first.Label != "approved" || first.Meta == base.Meta {
		t.Fatal("label bumped content or no token")
	}
	second := boardEdit(t, a, first, "version two")
	if second.Label != "" || second.Pinned {
		t.Fatal("new content inherited pin")
	}
	m.mu.Lock()
	err := m.setLiveMember(m.sharing.host.Devices()[1], true)
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxLiveHistory+4; i++ {
		second = boardEdit(t, a, second, fmt.Sprint(i))
	}
	reopenPool(t, m)
	q.History = true
	host := pullLive(t, a, q)
	guest := pullLive(t, b, q)
	if len(host.History) != maxLiveHistory || len(guest.History) != maxLiveHistory-1 {
		t.Fatalf("history length %d, %d", len(host.History), len(guest.History))
	}
	last := host.History[len(host.History)-1]
	if last.Version != base.Version || !last.Pinned || last.Label != "approved" {
		t.Fatal("pinned version expired")
	}
	for _, mode := range []string{"label", "branch"} {
		if err := collabAction(t, b, guest, mode, base.Version, 0, "hidden", false); err == nil {
			t.Fatal("pin circumvented grant", mode)
		}
	}
	if err := boardAction(t, b, guest, "restore", base.Version); err == nil {
		t.Fatal("restored pre-grant version")
	}
	if err := collabAction(t, a, host, "label", base.Version, 0, "renamed", false); err != nil {
		t.Fatal(err)
	}
	current := pullLive(t, a, q)
	if current.History[len(current.History)-1].Label != "renamed" {
		t.Fatal("historical label")
	}
	boardEdit(t, a, current, "next")
	if slices.ContainsFunc(pullLive(t, a, q).History, func(v link.CanvasRevision) bool { return v.Version == base.Version }) {
		t.Fatal("unpin failed")
	}
}

func TestLiveStudioDiscussion(t *testing.T) {
	m := workspaceModel(t)
	a, b := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	n := g.Add("md")
	g.Nodes[0].Text = "base"
	q := liveFixture(t, m, g, 1)
	v := pullLive(t, a, q)
	for _, text := range []string{" ", strings.Repeat("山", 501), "a\u202eb"} {
		if err := collabAction(t, a, v, "comment", "", n, text, false); err == nil {
			t.Fatal("unsafe comment accepted")
		}
	}
	send := func(c link.Client, mode, text string) link.LiveCanvas {
		t.Helper()
		x := pullLive(t, c, q)
		if err := collabAction(t, c, x, mode, "", n, text, false); err != nil {
			t.Fatal(err)
		}
		return pullLive(t, c, q)
	}
	before := send(a, "comment", "before invite")
	if len(before.Comments) != 1 || before.Comments[0].Author == "" || before.Version != v.Version {
		t.Fatal("bad comment")
	}
	m.mu.Lock()
	err := m.setLiveMember(m.sharing.host.Devices()[1], true)
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	guest := pullLive(t, b, q)
	if len(guest.Comments) > 0 || collabAction(t, b, guest, "resolve", "", n, before.Comments[0].ID, false) == nil {
		t.Fatal("pre-invite discussion")
	}
	after := send(b, "comment", "A\nB")
	if len(after.Comments) != 1 || after.Comments[0].Text != "A\nB" {
		t.Fatal("new discussion")
	}
	id := after.Comments[0].ID
	if err := collabAction(t, a, after, "resolve", "", n+1, id, false); err == nil {
		t.Fatal("wrong node")
	}
	updated := send(a, "resolve", id)
	if len(updated.Comments) != 2 || !updated.Comments[1].Resolved {
		t.Fatal("resolve")
	}
	if err := collabAction(t, b, after, "resolve", "", n, id, false); err == nil {
		t.Fatal("stale decision")
	}
	reopened := send(b, "reopen", id)
	if reopened.Comments[0].Resolved {
		t.Fatal("reopen")
	}
	if same := pullLive(t, b, link.CanvasSync{ID: q.ID, Version: reopened.Version, Meta: reopened.Meta}); !same.CommentsUnchanged || len(same.Comments) != 0 || same.Slot != nil {
		t.Fatal("idle poll repeated payload")
	}
	current := boardEdit(t, b, reopened, "updated")
	reopenPool(t, m)
	if len(pullLive(t, b, q).Comments) != 1 || len(pullLive(t, a, q).Comments) != 2 {
		t.Fatal("visibility after restart")
	}
	if len(fetchWork(t, a).Work.Studio.Boards[0].Comments) != 0 {
		t.Fatal("comments in inactive snapshot")
	}
	empty := workflow.Canvas{}
	drop := pullLive(t, a, link.CanvasSync{ID: q.ID, Version: current.Version, Graph: &empty})
	if len(drop.Comments) != 0 || !drop.Applied {
		t.Fatal("orphan comment")
	}
	if err := boardAction(t, a, drop, "restore", current.Version); err != nil {
		t.Fatal(err)
	}
	if len(pullLive(t, a, q).Comments) != 0 {
		t.Fatal("restored deleted comments")
	}
}

func TestLiveStudioMetadataGuards(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	var g workflow.Canvas
	node := g.Add("md")
	g.Nodes[0].Text = "draft"
	q := liveFixture(t, m, g, 1)
	v := pullLive(t, phone, q)
	for i := 0; i < maxLivePins; i++ {
		if err := collabAction(t, phone, v, "label", v.Version, 0, "key", true); err != nil {
			t.Fatal(err)
		}
		v = boardEdit(t, phone, v, fmt.Sprintf("scene %d", i))
	}
	if collabAction(t, phone, v, "label", v.Version, 0, "extra", true) == nil {
		t.Fatal("pin quota bypassed")
	}
	if collabAction(t, phone, v, "label", v.Version, 0, strings.Repeat("潮", 41), false) == nil {
		t.Fatal("label limit bypassed")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.markPartialSubmitted(q.ID, v.Version, node, true); err != nil {
		t.Fatal(err)
	}
	if err := m.markLiveSubmitted(q.ID, v.Version, true); err != nil {
		t.Fatal(err)
	}
	act := func(mode, text string) error {
		_, err := m.editLiveBoard(link.Operation{Peer: q.ID, Target: v.Version, CanvasVersion: v.Version, CanvasNode: node, Meta: m.liveRoom().Meta, Mode: "canvas-live-" + mode, Text: text})
		return err
	}
	for i := 0; i < maxLiveComments; i++ {
		if err := act("comment", fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	if act("comment", "extra") == nil {
		t.Fatal("lost open feedback")
	}
	first := m.liveRoom().Comments[0].ID
	if act("resolve", first) != nil || act("comment", "next") != nil {
		t.Fatal("resolved space not reusable")
	}
	r := m.liveRoom()
	if len(r.Comments) != maxLiveComments || len(r.CommentAt) != maxLiveComments || r.CommentAt[first] != 0 || r.Comments[0].Text != "1" {
		t.Fatal("unbounded or wrong comment eviction")
	}
	if !r.Submitted || !m.partialSubmitted(r.ID, v.Version, node) || r.Version != v.Version {
		t.Fatal("metadata rearmed a run")
	}
}
