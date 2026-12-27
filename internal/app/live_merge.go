package app

import (
	"crypto/rand"
	"maps"
	"slices"

	"woody/internal/link"
	"woody/internal/workflow"
)

// The base survives the rolling history window. Store immutable graphs
// separately so an ordinary edit never rewrites all child branches.
func (l *liveSpace) saveBase(g workflow.Canvas) (string, error) {
	key := rand.Text()
	if l.store != nil {
		if err := l.write("base/"+key, g); err != nil {
			return "", err
		}
	} else {
		if l.temporaryBases == nil {
			l.temporaryBases = map[string]workflow.Canvas{}
		}
		l.temporaryBases[key] = g.Clone()
	}
	return key, nil
}

func (l *liveSpace) dropBase(key string) {
	if key == "" {
		return
	}
	if l.store != nil {
		l.drop("base/" + key)
	}
	delete(l.temporaryBases, key)
}

func (l *liveSpace) loadBase(key string) (workflow.Canvas, bool) {
	if key == "" {
		return workflow.Canvas{}, false
	}
	if l.store == nil {
		g, ok := l.temporaryBases[key]
		return g, ok
	}
	var g workflow.Canvas
	f, err := l.file("base/" + key)
	if err != nil || f.Load(&g) != nil || !g.ValidDraft() {
		return workflow.Canvas{}, false
	}
	return g, true
}

// Normalize IDs into the destination namespace without granting access to
// either board's historical files. Rebuild references at commit time.
func mergeFrames(origin, branch *liveRoom) (workflow.Canvas, map[string]workflow.Reference, error) {
	refs := map[string]workflow.Reference{}
	g := branch.Graph.Clone()
	for _, r := range []*liveRoom{origin, branch} {
		for id, ref := range r.Frames {
			if !ref.Valid() || liveFrameID(r.ID, ref) != id {
				return workflow.Canvas{}, nil, changed
			}
			refs[liveFrameID(origin.ID, ref)] = ref
		}
	}
	for i, n := range g.Nodes {
		if n.Frame != "" {
			ref, ok := branch.Frames[n.Frame]
			if !ok {
				return workflow.Canvas{}, nil, changed
			}
			g.Nodes[i].Frame = liveFrameID(origin.ID, ref)
		}
	}
	return g, refs, nil
}

func (m *Model) compareLive(id string) (*link.CanvasComparison, error) {
	branch := m.liveByID(id)
	if branch == nil || branch.OriginID == "" || branch.OriginID == id {
		return nil, changed
	}
	origin := m.liveByID(branch.OriginID)
	if origin == nil {
		return nil, changed
	}
	g, _, err := mergeFrames(origin, branch)
	if err != nil {
		return nil, err
	}
	c := &link.CanvasComparison{
		OriginID: origin.ID, OriginName: origin.Name, OriginVersion: origin.Version, OriginMeta: origin.Meta,
		BranchID: branch.ID, BranchVersion: branch.Version, BranchMeta: branch.Meta,
		Origin: origin.Graph.Clone(), Branch: g,
	}
	// After integrating a branch, compare subsequent edits to its last
	// integrated tip, never to the merged destination or the initial fork.
	key := origin.Integrated[id]
	if key == "" {
		key = branch.ForkBase
	}
	base, ok := m.sharing.live.loadBase(key)
	if !ok {
		return c, nil
	}
	c.HasBase = true
	c.Keep, c.Conflicts, ok = workflow.MergeCandidate(base, c.Origin, c.Branch)
	if !ok {
		c.Blocked = true
		return c, nil
	}
	if len(c.Conflicts) == 0 {
		return c, nil
	}
	var other []int
	c.Take, other, ok = workflow.MergeCandidate(base, c.Branch, c.Origin)
	slices.Sort(other)
	slices.Sort(c.Conflicts)
	c.Blocked = !ok || !slices.Equal(c.Conflicts, other)
	return c, nil
}

// A client submits decisions, never a replacement graph or file handles.
// Host lock covers reauthorization, reconstruction and durable publication.
func (m *Model) mergeBranch(branch *liveRoom, o link.Operation, grant, author string) (string, error) {
	origin := m.liveByID(branch.OriginID)
	if origin == nil || origin.ID != o.OriginID || origin.Version != o.OriginVersion || origin.Meta != o.OriginMeta || (grant != "" && !origin.allows(grant)) {
		return "", changed
	}
	c, err := m.compareLive(branch.ID)
	if err != nil {
		return "", err
	}
	g, ok := c.Result(o.MergeChoices)
	if !ok || workflow.EqualContent(origin.Graph, g) {
		return "", changed
	}
	_, all, err := mergeFrames(origin, branch)
	if err != nil {
		return "", err
	}
	refs := map[int]workflow.Reference{}
	for i, n := range g.Nodes {
		if n.Frame == "" {
			continue
		}
		ref, ok := all[n.Frame]
		if !ok {
			return "", changed
		}
		refs[i] = ref
	}
	if len(refs) > 0 {
		dir, err := m.outputRoot(false)
		if err != nil {
			return "", changed
		}
		defer dir.Close()
		checked := map[workflow.Reference]bool{}
		for _, ref := range refs {
			if checked[ref] {
				continue
			}
			if _, err := ref.Read(dir); err != nil {
				return "", changed
			}
			checked[ref] = true
		}
	}
	l := &m.sharing.live
	next := *origin
	next.Integrated = maps.Clone(origin.Integrated)
	if next.Integrated == nil {
		next.Integrated = map[string]string{}
	}
	maps.DeleteFunc(next.Integrated, func(id, key string) bool { return l.rooms[id] == nil })
	key, err := l.saveBase(c.Branch)
	if err != nil {
		return "", err
	}
	next.Integrated[branch.ID] = key
	if err := m.publishLive(next, g, refs, nil, author); err != nil {
		l.dropBase(key)
		return "", err
	}
	l.dropBase(origin.Integrated[branch.ID])
	return origin.ID, nil
}
