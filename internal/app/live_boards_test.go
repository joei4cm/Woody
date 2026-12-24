package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"woody/internal/link"
	"woody/internal/resume"
	"woody/internal/workflow"
)

func boardEdit(t *testing.T, c link.Client, v link.LiveCanvas, text string) link.LiveCanvas {
	t.Helper()
	g := v.Slot.Graph.Clone()
	if len(g.Nodes) == 0 {
		g.Add("md")
	}
	g.Nodes[0].Text = text
	next := pullLive(t, c, link.CanvasSync{ID: v.ID, Version: v.Version, Graph: &g})
	if !next.Applied || next.Version == v.Version {
		t.Fatal("edit rejected")
	}
	return next
}

func boardAction(t *testing.T, c link.Client, v link.LiveCanvas, mode, text string) error {
	t.Helper()
	op := link.Operation{Mode: "canvas-live-" + mode, Peer: v.ID, Target: v.Version, Text: text}
	return c.Send(t.Context(), studioCommand(t, c, op))
}

func TestLiveBoardsIsolationAndRestart(t *testing.T) {
	m := workspaceModel(t)
	phone, pad := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	g.Nodes[0].Text = "Private storyboard"
	q := liveFixture(t, m, g, 1)
	first := pullLive(t, phone, q)
	if err := boardAction(t, pad, link.LiveCanvas{}, "create", "Film B"); err != nil {
		t.Fatal(err)
	}
	a, b := fetchWork(t, phone).Work.Studio, fetchWork(t, pad).Work.Studio
	if !a.MultiCanvas || len(a.Boards) != 1 || len(b.Boards) != 1 || a.Boards[0].ID != q.ID || b.Boards[0].ID == q.ID || b.Boards[0].Name != "Film B" {
		t.Fatal("capability, creation or board filtering")
	}
	second := pullLive(t, pad, link.CanvasSync{ID: b.Boards[0].ID})
	if len(second.Slot.Graph.Nodes) != 0 || b.Boards[0].Slot != nil || b.Live == nil || b.Live.ID != second.ID {
		t.Fatal("creating a new board copied private data")
	}
	for _, test := range []struct {
		c link.Client
		v link.LiveCanvas
	}{{phone, second}, {pad, first}} {
		if _, err := test.c.SyncCanvas(t.Context(), link.CanvasSync{ID: test.v.ID, History: true}); !errors.Is(err, link.ErrAccess) {
			t.Fatal("cross-board read", err)
		}
		if err := boardAction(t, test.c, test.v, "rename", "stolen"); err == nil {
			t.Fatal("cross-board rename")
		}
		if err := boardAction(t, test.c, test.v, "run", ""); err == nil {
			t.Fatal("cross-board execution")
		}
	}
	// Both editors race, but each has an independent base and version.
	var wg sync.WaitGroup
	for i, client := range []link.Client{phone, pad} {
		board := []link.LiveCanvas{first, second}[i]
		wg.Go(func() {
			draft := board.Slot.Graph.Clone()
			if len(draft.Nodes) == 0 {
				draft.Add("md")
			}
			draft.Nodes[0].Text = []string{"first phone", "second tablet"}[i]
			if v, err := client.SyncCanvas(t.Context(), link.CanvasSync{ID: board.ID, Version: board.Version, Graph: &draft}); err != nil || !v.Applied {
				t.Errorf("concurrent edit %d: %v", i, err)
			}
		})
	}
	wg.Wait()
	second = pullLive(t, pad, link.CanvasSync{ID: second.ID})
	if err := boardAction(t, pad, second, "rename", "Studio B"); err != nil {
		t.Fatal(err)
	}
	next := reopenPool(t, m)
	a, b = fetchWork(t, phone).Work.Studio, fetchWork(t, pad).Work.Studio
	if len(a.Boards) != 1 || len(b.Boards) != 1 || b.Boards[0].Name != "Studio B" || b.Boards[0].ID != second.ID {
		t.Fatal("board roster lost on restart")
	}
	if pullLive(t, phone, q).Slot.Graph.Nodes[0].Text != "first phone" || pullLive(t, pad, link.CanvasSync{ID: second.ID}).Slot.Graph.Nodes[0].Text != "second tablet" {
		t.Fatal("edits crossed boards")
	}
	next.mu.Lock()
	if len(next.liveBoards()) != 2 || next.selectLive(q.ID) != nil || next.endLive() != nil || next.liveByID(second.ID) == nil {
		t.Error("closing one desktop board affected another")
	}
	next.mu.Unlock()
	if _, err := phone.SyncCanvas(t.Context(), q); !errors.Is(err, link.ErrAccess) {
		t.Fatal("closed board still reachable", err)
	}
	if latest := pullLive(t, pad, link.CanvasSync{ID: second.ID}); latest.Slot.Graph.Nodes[0].Text != "second tablet" {
		t.Fatal("surviving board lost")
	}
}

func TestLiveBoardsHistoryAndRestore(t *testing.T) {
	m := workspaceModel(t)
	phone, pad := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	g.Starter(2, "first scene")
	q := liveFixture(t, m, g, 2)
	first := pullLive(t, phone, q)
	second := boardEdit(t, pad, first, "second scene")
	third := boardEdit(t, phone, second, "third scene")
	read := link.CanvasSync{ID: q.ID, History: true, Preview: first.Version}
	review := pullLive(t, pad, read)
	if len(review.History) < 2 || review.History[0].Version != second.Version || review.Preview == nil || !workflow.EqualContent(review.Preview.Graph, g) || review.Version != third.Version {
		t.Fatal("history/preview disagrees with original")
	}
	read.Version, read.Graph = third.Version, &g
	if _, err := pad.SyncCanvas(t.Context(), read); !errors.Is(err, link.ErrConflict) {
		t.Fatal("history request also accepted a write", err)
	}
	// A new edit between preview and confirmation must invalidate the decision.
	fourth := boardEdit(t, phone, third, "another edit")
	if err := boardAction(t, pad, third, "restore", first.Version); err == nil {
		t.Fatal("stale restore overwrote working copy")
	}
	cmd := studioCommand(t, pad, link.Operation{Mode: "canvas-live-restore", Peer: q.ID, Target: fourth.Version, Text: first.Version})
	if err := pad.Send(t.Context(), link.Command{Op: cmd.Op}); err == nil {
		t.Fatal("restore without a receipt")
	}
	if err := pad.Send(t.Context(), cmd); err != nil {
		t.Fatal(err)
	}
	if err := pad.Send(t.Context(), cmd); err == nil {
		t.Fatal("replayed restore ticket")
	}
	restored := pullLive(t, phone, link.CanvasSync{ID: q.ID, History: true, Preview: fourth.Version})
	if restored.Version == first.Version || restored.Version == fourth.Version || restored.Submitted || !workflow.EqualContent(restored.Slot.Graph, g) || restored.Preview == nil || !workflow.EqualContent(restored.Preview.Graph, fourth.Slot.Graph) {
		t.Fatal("restore must be a new reversible draft")
	}
	if err := boardAction(t, pad, restored, "restore", fourth.Version); err != nil {
		t.Fatal(err)
	}
	reopened := reopenPool(t, m)
	again := pullLive(t, phone, link.CanvasSync{ID: q.ID, History: true})
	if !workflow.EqualContent(again.Slot.Graph, fourth.Slot.Graph) || len(again.History) == 0 || again.History[0].Version != restored.Version || again.History[0].RestoredFrom != first.Version {
		t.Fatal("restore lineage lost")
	}
	reopened.mu.Lock()
	defer reopened.mu.Unlock()
	if len(reopened.director.Tasks) != 0 {
		t.Fatal("restoring a revision enqueued an execution")
	}
}

func TestLiveBoardsNewMemberHistory(t *testing.T) {
	m := workspaceModel(t)
	owner, guest := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	g.Nodes[0].Text = "before invitation"
	q := liveFixture(t, m, g, 1)
	old := pullLive(t, owner, q)
	current := boardEdit(t, owner, old, "public brief")
	member := func(on bool) {
		t.Helper()
		m.mu.Lock()
		defer m.mu.Unlock()
		if err := m.setLiveMember(m.sharing.host.Devices()[1], on); err != nil {
			t.Fatal(err)
		}
	}
	member(true)
	checkHidden := func(version string) {
		t.Helper()
		v := pullLive(t, guest, link.CanvasSync{ID: q.ID, History: true})
		if slices.ContainsFunc(v.History, func(x link.CanvasRevision) bool { return x.Version == version || x.RestoredFrom == version }) {
			t.Fatal("pre-invitation history exposed")
		}
		peek, err := guest.SyncCanvas(t.Context(), link.CanvasSync{ID: q.ID, Preview: version})
		if err == nil || peek.Preview != nil {
			t.Fatal("historical content exposed by direct version")
		}
		if err := boardAction(t, guest, v, "restore", version); err == nil {
			t.Fatal("guest restored inaccessible draft")
		}
	}
	checkHidden(old.Version)
	newest := boardEdit(t, owner, current, "group edit")
	if v := pullLive(t, guest, link.CanvasSync{ID: q.ID, History: true}); len(v.History) != 1 || v.History[0].Version != current.Version {
		t.Fatal("guest history boundary wrong")
	}
	member(false)
	if _, err := guest.SyncCanvas(t.Context(), link.CanvasSync{ID: q.ID, Preview: current.Version}); !errors.Is(err, link.ErrAccess) {
		t.Fatal("history survived membership removal", err)
	}
	newest = boardEdit(t, owner, newest, "after removal")
	member(true)
	checkHidden(current.Version)
	if latest := pullLive(t, owner, q); latest.Version != newest.Version {
		t.Fatal("membership changes should not edit the graph")
	}
	// An existing member can explicitly publish their old snapshot again.
	// This grants access to the new copy, never to the original history.
	if err := boardAction(t, owner, newest, "restore", old.Version); err != nil {
		t.Fatal(err)
	}
	restored := pullLive(t, guest, q)
	if !workflow.EqualContent(restored.Slot.Graph, g) {
		t.Fatal("republished graph not visible")
	}
	boardEdit(t, owner, restored, "next")
	checkHidden(old.Version)
	reopenPool(t, m)
	checkHidden(old.Version)
	checkHidden(current.Version)
}

func TestLiveBoardsReferenceRecovery(t *testing.T) {
	m := workspaceModel(t)
	phone, pad := trustedPair(t, m, true), trustedPair(t, m, true)
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	var raw bytes.Buffer
	if err = png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 128, 128))); err != nil {
		t.Fatal(err)
	}
	ref, err := workflow.ImportReference(dir, raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var g workflow.Canvas
	g.Add("shot")
	g.Image = "sdxl.safetensors"
	m.mu.Lock()
	err = m.createLive(g, map[int]workflow.Reference{0: ref})
	if err == nil {
		err = m.setLiveMember(m.sharing.host.Devices()[0], true)
	}
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	id := fetchWork(t, phone).Work.Studio.Boards[0].ID
	original := pullLive(t, phone, link.CanvasSync{ID: id})
	if len(original.Items) != 1 {
		t.Fatal("original missing image")
	}
	other := liveFixture(t, m, g, 2)
	// Common membership and identical node IDs still do not permit cross-graph
	// frame IDs, historical previews or restores.
	dest := pullLive(t, phone, other)
	if _, err = phone.SyncCanvas(t.Context(), link.CanvasSync{ID: other.ID, Version: dest.Version, Graph: &original.Slot.Graph}); err == nil {
		t.Fatal("room-external reference accepted")
	}
	if err = pad.FetchOutput(t.Context(), original.Items[0], io.Discard, nil); err == nil {
		t.Fatal("granted access to image via unrelated room")
	}
	drop := pullLive(t, phone, link.CanvasSync{ID: id, Version: original.Version, Graph: &g})
	if !drop.Applied || len(drop.Items) > 0 {
		t.Fatal("removing reference failed")
	}
	if err = boardAction(t, phone, dest, "restore", original.Version); err == nil {
		t.Fatal("cross-board restore accepted")
	}
	preview := pullLive(t, phone, link.CanvasSync{ID: id, Preview: original.Version})
	payload, _ := json.Marshal(preview)
	if bytes.Contains(payload, []byte(ref.Name)) || preview.Preview.Graph.Nodes[0].Frame != original.Items[0].ID {
		t.Fatal("preview exposed a path or lost the room ID")
	}
	if err = phone.FetchOutput(t.Context(), original.Items[0], io.Discard, nil); err == nil {
		t.Fatal("preview restored image access")
	}
	if err = collabAction(t, phone, drop, "branch", original.Version, 0, "Keyframe", false); err != nil {
		t.Fatal(err)
	}
	all := fetchWork(t, phone).Work.Studio.Boards
	copy := pullLive(t, phone, link.CanvasSync{ID: all[len(all)-1].ID})
	if len(copy.Items) != 1 || copy.Items[0].ID == original.Items[0].ID || copy.Items[0].Digest != original.Items[0].Digest || copy.Slot.Graph.Nodes[0].Frame != copy.Items[0].ID || phone.FetchOutput(t.Context(), copy.Items[0], io.Discard, nil) != nil || pad.FetchOutput(t.Context(), copy.Items[0], io.Discard, nil) == nil {
		t.Fatal("branch did not rebind image access")
	}
	if err = boardAction(t, phone, drop, "restore", original.Version); err != nil {
		t.Fatal(err)
	}
	back := pullLive(t, phone, link.CanvasSync{ID: id})
	if len(back.Items) != 1 || back.Items[0].Digest != ref.Digest || phone.FetchOutput(t.Context(), back.Items[0], io.Discard, nil) != nil {
		t.Fatal("restored image unavailable")
	}
	noImage := pullLive(t, phone, link.CanvasSync{ID: id, Version: back.Version, Graph: &g})
	if err = dir.WriteFile(ref.Name, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = collabAction(t, phone, noImage, "branch", back.Version, 0, "Tampered", false); err == nil || len(fetchWork(t, phone).Work.Studio.Boards) != len(all) {
		t.Fatal("forked a tampered frame")
	}
	if err = boardAction(t, phone, noImage, "restore", back.Version); err == nil {
		t.Fatal("restored a tampered PNG")
	}
	if latest := pullLive(t, phone, link.CanvasSync{ID: id}); latest.Version != noImage.Version || len(latest.Items) > 0 {
		t.Fatal("failed restore partially applied")
	}
}

func TestLiveBoardsPresenceWatch(t *testing.T) {
	m := workspaceModel(t)
	phone, pad := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	node := g.Add("md")
	q := liveFixture(t, m, g, 2)
	first := pullLive(t, pad, q)
	// Signal under the actual host lock. No sleeps are required to race a
	// presence update or removal against registration of the long poll.
	arrived := make(chan struct{}, 1)
	m.mu.Lock()
	host := m.sharing.host
	syncCanvas := host.CanvasSync
	host.CanvasSync = func(d *link.Device, req link.CanvasSync) (link.LiveCanvas, error) {
		if req.Wait {
			arrived <- struct{}{}
		}
		return syncCanvas(d, req)
	}
	m.mu.Unlock()
	type reply struct {
		v   link.LiveCanvas
		err error
	}
	watch := func(v link.LiveCanvas) <-chan reply {
		done := make(chan reply, 1)
		go func() {
			view, err := pad.SyncCanvas(t.Context(), link.CanvasSync{ID: q.ID, Version: first.Version, Presence: v.Presence, Wait: true, Track: true})
			done <- reply{view, err}
		}()
		select {
		case <-arrived:
		case <-time.After(3 * time.Second):
			t.Fatal("long poll was not admitted")
		}
		return done
	}
	receive := func(done <-chan reply) reply {
		t.Helper()
		select {
		case got := <-done:
			return got
		case <-time.After(2 * time.Second):
			t.Fatal("waiting editor not notified")
		}
		return reply{}
	}
	wait := watch(first)
	pullLive(t, phone, link.CanvasSync{ID: q.ID, Version: first.Version, Track: true, Node: node})
	live := receive(wait)
	if live.err != nil || live.v.Version != first.Version || live.v.Slot != nil || len(live.v.Editors) != 1 || live.v.Editors[0].Node != node || live.v.Editors[0].Name == "" {
		t.Fatal("presence must update without new graph", live)
	}
	if len(pullLive(t, pad, link.CanvasSync{ID: q.ID, History: true}).History) > 0 {
		t.Fatal("presence created history")
	}
	wait = watch(live.v)
	m.mu.Lock()
	err := m.setLiveMember(host.Devices()[1], false)
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if denied := receive(wait); !errors.Is(denied.err, link.ErrAccess) {
		t.Fatal("wait released stale data after removal", denied)
	}
	m.mu.Lock()
	key := planRecipient(host.Devices()[0])
	cursor, ok := m.sharing.live.cursors[key]
	if !ok || len(m.liveEditors(q.ID)) != 1 {
		t.Error("unrelated membership change cleared the phone's position")
	}
	cursor.seen = time.Now().Add(-2 * liveFocusTTL)
	m.sharing.live.cursors[key] = cursor
	if len(m.liveEditors(q.ID)) != 0 {
		t.Error("expired editing position retained")
	}
	m.desktopFocus(q.ID, node)
	m.mu.Unlock()
	desktop := pullLive(t, phone, q)
	if len(desktop.Editors) != 1 || desktop.Editors[0].Node != node {
		t.Fatal("desktop focus not visible")
	}
	m.mu.Lock()
	m.desktopFocus(q.ID, 0)
	m.mu.Unlock()
	if cleared := pullLive(t, phone, q); len(cleared.Editors) > 0 || cleared.Version != first.Version {
		t.Fatal("stale desktop position")
	}
	pullLive(t, phone, link.CanvasSync{ID: q.ID, Version: first.Version, Track: true, Node: node})
	next := reopenPool(t, m)
	next.mu.Lock()
	defer next.mu.Unlock()
	if len(next.liveEditors(q.ID)) != 0 {
		t.Fatal("presence persisted across restart")
	}
}

func TestLiveBoardsPresenceFollowsDevice(t *testing.T) {
	m := workspaceModel(t)
	phone, pad := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	node := g.Add("md")
	a, b := liveFixture(t, m, g, 2), liveFixture(t, m, g, 2)
	focus := func(board link.CanvasSync, id int) {
		t.Helper()
		board.Track, board.Node = true, id
		if len(pullLive(t, phone, board).Editors) != 0 {
			t.Fatal("requesting editor included in peer list")
		}
	}
	focus(a, node)
	if v := pullLive(t, pad, b); len(v.Editors) != 0 || v.Presence != "" {
		t.Fatal("position leaked across boards with identical node IDs")
	}
	focus(b, node)
	if v := pullLive(t, pad, a); len(v.Editors) != 0 || v.Presence != "" {
		t.Fatal("old board still focused")
	}
	// A delayed blur on the previous board must not erase a newer focus.
	focus(a, 0)
	if v := pullLive(t, pad, b); len(v.Editors) != 1 || v.Editors[0].Node != node || v.Presence == "" {
		t.Fatal("late blur cleared another board")
	}
	m.mu.Lock()
	host := m.sharing.host
	err := host.Revoke(host.Devices()[0])
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if v := pullLive(t, pad, b); len(v.Editors) != 0 || v.Presence != "" || len(v.Members) != 1 {
		t.Fatal("revocation did not remove editing status")
	}
	if _, err = phone.SyncCanvas(t.Context(), b); !errors.Is(err, link.ErrAccess) {
		t.Fatal("revoked editor retained access", err)
	}
}

func TestLiveBoardsRetention(t *testing.T) {
	m := workspaceModel(t)
	c := trustedPair(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	q := liveFixture(t, m, g, 1)
	v := pullLive(t, c, q)
	oldest := v.Version
	for i := range maxLiveHistory + 1 {
		v = boardEdit(t, c, v, strings.Repeat("x", i+1))
	}
	// Foreground polling does not carry historical prompts.
	latest := pullLive(t, c, link.CanvasSync{ID: q.ID, Version: v.Version})
	if latest.Slot != nil || latest.Preview != nil || len(latest.History) != 0 {
		t.Fatal("normal poll contained history")
	}
	h := pullLive(t, c, link.CanvasSync{ID: q.ID, Version: v.Version, History: true})
	if len(h.History) != maxLiveHistory || slices.ContainsFunc(h.History, func(r link.CanvasRevision) bool { return r.Version == oldest }) {
		t.Fatal("retention policy")
	}
	if err := boardAction(t, c, v, "restore", oldest); err == nil {
		t.Fatal("restored expired history")
	}
}

func TestLiveBoardsFirstTrustedPair(t *testing.T) {
	m := workspaceModel(t)
	temporary := grantWork(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	g.Nodes[0].Text = "private temporary draft"
	q := liveFixture(t, m, g, 1)
	old := pullLive(t, temporary, q)
	current := boardEdit(t, temporary, old, "ready to share")
	trusted := trustedPair(t, m, true)
	if v := fetchWork(t, trusted).Work.Studio; v.Live != nil || len(v.Boards) != 0 {
		t.Fatal("pairing invited a new member")
	}
	m.mu.Lock()
	err := m.setLiveMember(m.sharing.host.Devices()[1], true)
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	newest := boardEdit(t, trusted, current, "first trusted edit")
	next := reopenPool(t, m)
	v := pullLive(t, trusted, link.CanvasSync{ID: q.ID, History: true})
	if v.Version != newest.Version || len(v.Members) != 1 || len(v.History) != 1 || v.History[0].Version != current.Version {
		t.Fatal("migration lost edits or expanded privileges")
	}
	next.mu.Lock()
	defer next.mu.Unlock()
	if s := next.livePreview(q.ID, old.Version); s == nil || !workflow.EqualContent(s.Graph, g) {
		t.Fatal("desktop lost pre-pairing history")
	}
}

func TestLiveBoardsRestoreRacesEdit(t *testing.T) {
	m := workspaceModel(t)
	phone, pad := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	g.Nodes[0].Text = "original"
	q := liveFixture(t, m, g, 2)
	old := pullLive(t, pad, q)
	current := boardEdit(t, phone, old, "second")
	cmd := studioCommand(t, pad, link.Operation{Mode: "canvas-live-restore", Peer: q.ID, Target: current.Version, Text: old.Version})
	edit := g.Clone()
	edit.Nodes[0].Text = "newest"
	var restoreErr error
	var wg sync.WaitGroup
	wg.Go(func() { restoreErr = pad.Send(t.Context(), cmd) })
	edited := pullLive(t, phone, link.CanvasSync{ID: q.ID, Version: current.Version, Graph: &edit})
	wg.Wait()
	if edited.Applied == (restoreErr == nil) {
		t.Fatal("exactly one writer must win", edited.Applied, restoreErr)
	}
	winner := pullLive(t, pad, link.CanvasSync{ID: q.ID, History: true})
	expected := g
	if edited.Applied {
		expected = edit
	}
	if !workflow.EqualContent(expected, winner.Slot.Graph) || len(winner.History) != 2 || winner.History[0].Version != current.Version {
		t.Fatal("winner not committed atomically")
	}
}

func TestLiveBoardsLimits(t *testing.T) {
	m := workspaceModel(t)
	phone := grantWork(t, m, true)
	reader := grantWork(t, m, false)
	op := link.Operation{Mode: "canvas-live-create", Text: "Board"}
	if err := reader.Send(t.Context(), studioCommand(t, phone, op)); !errors.Is(err, link.ErrAccess) {
		t.Fatal("read-only grant created a board", err)
	}
	t.Setenv("WOODY_TEST_API_KEY", "private-test-value-123456")
	for _, invalid := range []string{"private-test-value-123456", "one\ntwo", "one\u202etwo", strings.Repeat("画", 41)} {
		if err := boardAction(t, phone, link.LiveCanvas{}, "create", invalid); err == nil {
			t.Fatal("created unsafe or oversized name")
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.liveBoards()) != 0 {
		t.Fatal("rejected creation left an entry")
	}
	for i := range maxLiveBoards {
		if err := m.createBlankLive(strings.Repeat("画", 40-i)); err != nil {
			t.Fatal(err)
		}
	}
	current := m.liveRoom().ID
	if err := m.createBlankLive("full"); err == nil || len(m.liveBoards()) != maxLiveBoards || m.liveRoom().ID != current {
		t.Fatal("exceeding limit changed the selection")
	}
}

func TestLiveBoardsLegacyCheckpoint(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	g.Nodes[0].Text = "first release private brief"
	q := liveFixture(t, m, g, 1)
	v := pullLive(t, phone, q)
	m.mu.Lock()
	key := bytes.Clone(m.sharing.pool.config.ResumeKey)
	grant := planRecipient(m.sharing.host.Devices()[0])
	m.mu.Unlock()
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	old, err := resume.New(dir.Name(), "live-workflow/"+m.repoPath, key)
	if err != nil {
		t.Fatal(err)
	}
	// These are exactly the top-level fields from the old single-room format.
	err = old.Save(map[string]any{"ID": q.ID, "Version": v.Version, "Author": "Woody", "Submitted": true, "Graph": v.Slot.Graph, "Grants": []string{grant}})
	if err != nil {
		t.Fatal(err)
	}
	next := reopenPool(t, m)
	loaded := pullLive(t, phone, q)
	if !loaded.Submitted || loaded.Version != v.Version || !workflow.EqualContent(loaded.Slot.Graph, g) {
		t.Fatal("legacy access, graph or submission guard lost")
	}
	next.mu.Lock()
	err = next.createBlankLive(strings.Repeat("画", 41))
	next.mu.Unlock()
	if err == nil {
		t.Fatal("oversize board name")
	}
	if err = boardAction(t, phone, link.LiveCanvas{}, "create", "New canvas"); err != nil {
		t.Fatal(err)
	}
	reopenPool(t, next)
	if len(fetchWork(t, phone).Work.Studio.Boards) != 2 || !pullLive(t, phone, q).Submitted {
		t.Fatal("migration replaced the original board")
	}
}
