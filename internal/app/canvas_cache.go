package app

import (
	"encoding/json"

	"woody/internal/link"
	"woody/internal/workflow"
)

// A host-private canvas, a paired device's private canvas and a shared board
// are separate trust domains. Include the invitation boundary so a later
// member cannot probe pre-invitation prompts by observing estimated hits.
func (m *Model) canvasScope(board, grant string) string {
	switch {
	case board != "":
		room := m.liveByID(board)
		if room == nil {
			return ""
		}
		acl, _ := json.Marshal(room.Since)
		return m.repoPath + "\x00live/" + board + "/" + string(acl)
	case grant != "":
		return m.repoPath + "\x00device/" + grant
	default:
		return m.repoPath + "\x00desktop"
	}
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
}

func bindDeviceCache(r *workflow.Routine, g workflow.Canvas, scope string) {
	ids := make([]int, len(g.Nodes))
	for i := range g.Nodes {
		ids[i] = g.Nodes[i].ID
	}
	r.BindCache(scope, ids)
}

func (m *Model) cacheEstimate(r workflow.Routine) []bool {
	return workflow.CacheFor(m.director.Tasks, r.CacheScope).Estimate(r)
}

func (m *Model) liveCacheNodes(id string) []int {
	if room := m.liveByID(id); room != nil {
		source := deviceStudio{items: room.Images}
		return m.canvasCacheNodes(room.Graph, &source, m.canvasScope(id, ""))
	}
	return nil
}

func (m *Model) privateCacheNodes(dev *link.Device) []int {
	if s := m.studioFor(dev); s != nil {
		return m.canvasCacheNodes(s.canvas.Graph, s, m.canvasScope("", m.liveGrant(dev)))
	}
	return nil
}

// Preview the stored draft without requiring unrelated branches to be
// complete. This projection is never executable. Admission still compiles
// and validates the reviewed subgraph and checks current model permissions.
func (m *Model) canvasCacheNodes(g workflow.Canvas, source *deviceStudio, scope string) []int {
	if len(m.director.Tasks) == 0 || len(g.Nodes) == 0 {
		return nil
	}
	r := workflow.Routine{Wired: true, Image: g.Image, Aspect: g.Aspect}
	index := map[int]int{}
	for i, n := range g.Nodes {
		step := workflow.Step{Idea: workflow.Idea{Tool: n.Tool, Text: n.Text}, Model: n.Model, Sampling: n.Sampling}
		if n.Sampling.UsesFrame() {
			step.Reference, _ = source.canvasReference(n.Frame)
		}
		for _, input := range n.Inputs {
			j, ok := index[input]
			if !ok {
				return nil
			}
			step.Inputs = append(step.Inputs, j)
		}
		r.Steps = append(r.Steps, step)
		index[n.ID] = i
	}
	bindDeviceCache(&r, g, scope)
	var ids []int
	for i, hit := range m.cacheEstimate(r) {
		if hit {
			ids = append(ids, g.Nodes[i].ID)
		}
	}
	return ids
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
