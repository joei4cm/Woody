package workflow

import "slices"

// Subgraph isolates an executable target and its transitive inputs. Check the
// whole draft for malformed IDs and wires, but only require complete prompts,
// models and connections on the selected branch. Inputs keep their stable IDs
// and playback order. Compile maps them to the new step indices.
func (g Canvas) Subgraph(node int) (Canvas, error) {
	if node <= 0 || !g.ValidDraft() || g.Node(node) == nil {
		return Canvas{}, ErrPlan
	}
	// ValidDraft guarantees that every input precedes its consumer. Visiting
	// in reverse includes shared ancestors exactly once, even for a join.
	needed := map[int]bool{node: true}
	for i := len(g.Nodes) - 1; i >= 0; i-- {
		n := &g.Nodes[i]
		if needed[n.ID] {
			for _, id := range n.Inputs {
				needed[id] = true
			}
		}
	}
	branch := Canvas{Selected: node, Image: g.Image, Aspect: g.Aspect}
	for _, n := range g.Nodes {
		if needed[n.ID] {
			n.Inputs = slices.Clone(n.Inputs)
			branch.Nodes = append(branch.Nodes, n)
		}
	}
	if _, _, err := branch.Compile(); err != nil {
		return Canvas{}, err
	}
	return branch, nil
}
