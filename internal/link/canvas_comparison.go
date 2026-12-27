package link

import (
	"maps"
	"slices"

	"woody/internal/workflow"
)

// Only current, authorized graphs and their merge proposals travel over
// the wire. Historical prompts from the common ancestor stay on the host.
type CanvasComparison struct {
	OriginID, OriginName, OriginVersion, OriginMeta string
	BranchID, BranchVersion, BranchMeta             string
	Origin, Branch                                  workflow.Canvas
	Keep, Take                                      workflow.Canvas
	Conflicts                                       []int
	HasBase, Blocked                                bool
}

// Result applies explicit choices to the conflicting fields, retaining
// independent changes on the same node. Zero denotes graph-wide settings.
// Structural choices can also affect other nodes' input lists. Use the
// matching proposal as the skeleton and reject incompatible combinations.
func (c *CanvasComparison) Result(choices map[int]bool) (workflow.Canvas, bool) {
	if c == nil {
		return workflow.Canvas{}, false
	}
	if !c.HasBase || c.Blocked {
		return c.Origin.Clone(), false
	}
	complete := len(choices) == len(c.Conflicts)
	structural, take, mixed := false, false, false
	for _, id := range c.Conflicts {
		use, ok := choices[id]
		complete = complete && ok
		if id != 0 && (c.Keep.Node(id) == nil || c.Take.Node(id) == nil) {
			if structural && take != use {
				mixed = true
			}
			structural, take = true, use
		}
	}
	if mixed && complete {
		return workflow.CombineStructuralChoices(c.Keep, c.Take, choices)
	}
	out := c.Keep.Clone()
	if take {
		out = c.Take.Clone()
	}
	for _, id := range c.Conflicts {
		src := &c.Keep
		if choices[id] {
			src = &c.Take
		}
		if id == 0 {
			out.Image, out.Aspect = src.Image, src.Aspect
			continue
		}
		n, other := out.Node(id), src.Node(id)
		if n != nil && other != nil {
			*n = *other
			n.Inputs = slices.Clone(other.Inputs)
		}
	}
	return out, complete && out.ValidDraft()
}

func (c *CanvasComparison) Operation(choices map[int]bool) Operation {
	return Operation{Mode: "canvas-live-merge", Peer: c.BranchID, Target: c.BranchVersion, Meta: c.BranchMeta,
		OriginID: c.OriginID, OriginVersion: c.OriginVersion, OriginMeta: c.OriginMeta, MergeChoices: maps.Clone(choices)}
}
