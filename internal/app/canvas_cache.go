package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"woody/internal/link"
	"woody/internal/workflow"
)

// A family shares semantic node IDs and automatic seeds, never an access
// list. Preserve the previous root seed even if membership changes later.
func (r *liveRoom) cacheFamily() string {
	if r.CacheFamily != "" {
		return r.CacheFamily
	}
	acl, _ := json.Marshal(r.Since)
	return r.ID + "/" + string(acl)
}

func (m *Model) canvasScope(board, grant string) string {
	switch {
	case board != "":
		room := m.liveByID(board)
		if room == nil {
			return ""
		}
		return m.repoPath + "\x00live/" + room.cacheFamily()
	case grant != "":
		return m.repoPath + "\x00device/" + grant
	default:
		return m.repoPath + "\x00desktop"
	}
}

// Rotate on every real grant change, even a revoke/reinvite at the same
// version. Branches inherit neither the owner's identity nor its history.
func (m *Model) boardOwner(id string) string {
	r := m.sharing.live.rooms[id]
	if r == nil {
		return ""
	}
	acl, _ := json.Marshal(r.Since)
	owner := m.repoPath + "\x00live/" + id + "/" + string(acl)
	if r.CacheGrant != "" {
		owner += "/" + r.CacheGrant
	}
	sum := sha256.Sum256([]byte("woody/canvas/v1/" + owner))
	return hex.EncodeToString(sum[:])
}

// A result becomes visible to everyone on the destination board. Therefore
// every one of them must also be authorized on its source. Rebuild this list
// for each launch and inspection, never from a client's saved decisions.
func (m *Model) canvasCache(r workflow.Routine) workflow.Cache {
	d := &m.director
	if r.CacheOwner == "" {
		return workflow.Cache{}
	}
	owners := []string{r.CacheOwner}
	l := &m.sharing.live
	if l.project == m.repoPath && !l.failed {
		for _, room := range l.rooms {
			if m.boardOwner(room.ID) != r.CacheOwner {
				continue
			}
			for _, id := range l.order {
				other := l.rooms[id]
				if other == nil || other == room || other.cacheFamily() != room.cacheFamily() {
					continue
				}
				if !slices.ContainsFunc(room.Grants, func(grant string) bool { return !other.allows(grant) }) {
					owners = append(owners, m.boardOwner(id))
				}
			}
			break
		}
	}
	return d.cache.Lookup(r.CacheScope, owners)
}

func (m *Model) bindDesktopCache(r *workflow.Routine, scope *runScope) {
	d := &m.director
	var board string
	if d.live != nil {
		board = d.live.room
	}
	ids := make([]int, len(r.Steps))
	for i := range r.Steps {
		slot := scope.slots[i]
		if d.canvasIDs[slot] == 0 {
			d.canvasIDs[slot] = workflow.NewCanvasID(d.canvasIDs[:])
		}
		ids[i] = d.canvasIDs[slot]
	}
	r.BindCache(m.canvasScope(board, ""), ids)
	r.CacheOwner = r.CacheScope
	if board != "" && r.CacheScope != "" {
		r.CacheOwner = m.boardOwner(board)
	}
}

func bindDeviceCache(r *workflow.Routine, g workflow.Canvas, scope string) {
	ids := make([]int, len(g.Nodes))
	for i := range g.Nodes {
		ids[i] = g.Nodes[i].ID
	}
	r.BindCache(scope, ids)
}

func (m *Model) cacheEstimate(r workflow.Routine) []bool {
	return m.canvasCache(r).Estimate(r)
}

// Draft projections accept unfinished siblings. They never authorize a run.
func (m *Model) cacheDraft(g workflow.Canvas, board, grant string, ref func(int) workflow.Reference) workflow.Routine {
	r := workflow.Routine{Wired: true, Image: g.Image, Aspect: g.Aspect}
	index := map[int]int{}
	for i, n := range g.Nodes {
		step := workflow.Step{Idea: workflow.Idea{Tool: n.Tool, Text: n.Text}, Model: n.Model, Sampling: n.Sampling, Trim: n.Trim}
		if n.Sampling.UsesFrame() {
			step.Reference = ref(i)
		}
		for _, input := range n.Inputs {
			j, ok := index[input]
			if !ok {
				return workflow.Routine{}
			}
			step.Inputs = append(step.Inputs, j)
		}
		r.Steps = append(r.Steps, step)
		index[n.ID] = i
	}
	bindDeviceCache(&r, g, m.canvasScope(board, grant))
	r.CacheOwner = r.CacheScope
	if board != "" {
		r.CacheOwner = m.boardOwner(board)
	}
	return r
}

func (m *Model) desktopNodeCache(id int) (link.NodeCache, []workflow.Step) {
	g, frames, err := m.desktopCanvas()
	if err != nil {
		return link.NodeCache{Reason: "参数已变化"}, nil
	}
	var board string
	if live := m.director.live; live != nil {
		board = live.room
	}
	r := m.cacheDraft(g, board, "", func(i int) workflow.Reference { return frames[i] })
	for i, entry := range m.canvasCache(r).Preview(r) {
		if r.Steps[i].CacheNode != id {
			continue
		}
		view, items := nodeView(r.CacheOwner, r.CacheOwner, entry)
		var steps []workflow.Step
		for _, item := range items {
			steps = append(steps, workflow.Step{Idea: workflow.Idea{Tool: r.Steps[i].Tool}, Output: item.Name, Digest: item.Output.Digest})
		}
		return view, steps
	}
	return link.NodeCache{Reason: "暂无结果"}, nil
}

// Exports may use the exact sampling seed without writing it into the
// shared graph or exposing the underlying project or invitation data.
func canvasAutoSeeds(g workflow.Canvas, scope string) map[int]int64 {
	var seeds map[int]int64
	r := workflow.Routine{Wired: true}
	for _, n := range g.Nodes {
		r.Steps = append(r.Steps, workflow.Step{Idea: workflow.Idea{Tool: n.Tool}, Sampling: n.Sampling})
	}
	bindDeviceCache(&r, g, scope)
	for i, step := range r.Steps {
		n := g.Nodes[i]
		if n.Sampling.Seed == 0 && step.Sampling.Seed != 0 {
			if seeds == nil {
				seeds = make(map[int]int64)
			}
			seeds[n.ID] = step.Sampling.Seed
		}
	}
	return seeds
}
