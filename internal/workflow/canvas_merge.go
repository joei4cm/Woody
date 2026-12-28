package workflow

import (
	"math"
	"slices"
)

// Selection is device-local. Converting between the desktop grid and canvas
// space introduces subpixel rounding, which must not cause an edit echo.
func EqualContent(a, b Canvas) bool {
	return a.Image == b.Image && a.Aspect == b.Aspect && slices.EqualFunc(a.Nodes, b.Nodes, equalNode)
}

// EqualRenderInputs ignores only the editor geometry, never model or media inputs.
func EqualRenderInputs(a, b Canvas) bool {
	return a.Image == b.Image && a.Aspect == b.Aspect && slices.EqualFunc(a.Nodes, b.Nodes, func(x, y CanvasNode) bool {
		x.X, x.Y = y.X, y.Y
		return equalNode(x, y)
	})
}

// SameVideoSource compares a clip and its actual input frames. Timeline
// order, trims, overlay positions and audio belong only to the final mix.
func SameVideoSource(a, b Canvas, id int) bool {
	if a.Image != b.Image || a.Aspect != b.Aspect {
		return false
	}
	x, y := a.Node(id), b.Node(id)
	if x == nil || y == nil || x.Tool != "video" || y.Tool != "video" {
		return false
	}
	left, right := *x, *y
	left.X, left.Y, left.Trim = right.X, right.Y, right.Trim
	if !equalNode(left, right) {
		return false
	}
	for _, src := range x.Inputs {
		i, j := a.Node(src), b.Node(src)
		if i == nil || j == nil || i.Tool != "shot" || len(i.Inputs) > 0 {
			return false
		}
		f := *i
		f.X, f.Y = j.X, j.Y
		if !equalNode(f, *j) {
			return false
		}
	}
	return true
}

func samePosition(a, b CanvasNode) bool {
	return math.Abs(float64(a.X-b.X)) <= .01 && math.Abs(float64(a.Y-b.Y)) <= .01
}

func equalNode(a, b CanvasNode) bool {
	return a.ID == b.ID && a.Tool == b.Tool && a.Text == b.Text && a.Model == b.Model && a.Frame == b.Frame && samePosition(a, b) && a.Sampling == b.Sampling && a.Trim == b.Trim && slices.Equal(a.Inputs, b.Inputs)
}

// MergeCanvas rebases local edits onto the latest remote snapshot. All frame
// IDs must belong to the same reference namespace. Conflicts are unique node
// IDs (0 for global settings or incompatible graphs). A conflicted result is a
// proposal for manual review, never an instruction to overwrite the remote.
// Prefer local conflicting fields while retaining compatible edits elsewhere.
func MergeCanvas(base, local, remote Canvas) (Canvas, []int) {
	g, conflicts, _ := MergeCandidate(base, local, remote)
	return g, conflicts
}

// MergeCandidate also reports whether all independent edits could be
// preserved. A fallback to an entire input graph is unsafe for publication.
func MergeCandidate(base, local, remote Canvas) (Canvas, []int, bool) {
	if !local.ValidDraft() {
		return Canvas{}, []int{0}, false
	}
	if !base.ValidDraft() || !remote.ValidDraft() {
		return local.Clone(), []int{0}, false
	}
	var conflicts []int
	conflict := func(id int) {
		if !slices.Contains(conflicts, id) {
			conflicts = append(conflicts, id)
		}
	}
	var global bool
	out := Canvas{
		Image:    resolveValue(base.Image, local.Image, remote.Image, &global),
		Aspect:   resolveValue(base.Aspect, local.Aspect, remote.Aspect, &global),
		Selected: local.Selected,
	}
	if global {
		conflict(0)
	}
	// Pick membership before merging edges. If a deletion races with an
	// edit or a new downstream dependency, keep the local choice and its wires.
	keepWires := map[int]bool{}
	for _, b := range base.Nodes {
		l, r := local.Node(b.ID), remote.Node(b.ID)
		switch {
		case l == nil && r == nil:
		case l == nil:
			if touched(base, remote, b, *r) {
				conflict(b.ID)
				keepWires[b.ID] = true
			}
		case r == nil:
			if touched(base, local, b, *l) {
				conflict(b.ID)
				keepWires[b.ID] = true
				out.Nodes = append(out.Nodes, *l)
			}
		default:
			// ValidDraft orders every wire source before its destination,
			// so all upstream deletion conflicts are known by this point.
			n, bad := mergeNode(b, *l, *r, keepWires)
			if bad {
				conflict(b.ID)
			}
			out.Nodes = append(out.Nodes, n)
		}
	}
	for _, g := range []Canvas{local, remote} {
		for _, n := range g.Nodes {
			if base.Node(n.ID) != nil {
				continue
			}
			if existing := out.Node(n.ID); existing != nil {
				// A replay of an acknowledged insert is harmless. In the exceptional
				// case of an ID collision, never redirect the new node's dependents.
				if !equalNode(*existing, n) {
					return local.Clone(), []int{n.ID}, false
				}
				continue
			}
			out.Nodes = append(out.Nodes, n)
		}
	}
	for i := range out.Nodes {
		n := &out.Nodes[i]
		l := local.Node(n.ID)
		if l != nil && n.Tool == "video" && (referencesAny(l.Inputs, keepWires) || referencesAny(n.Inputs, keepWires)) {
			n.Inputs = l.Inputs
		}
		n.Inputs = slices.Clone(n.Inputs)
		lost := func(id int) bool { return keepWires[id] && out.Node(id) == nil }
		if n.Tool == "video" && len(n.Inputs) > 0 && lost(n.Inputs[0]) {
			n.Inputs = nil // Never promote the end frame to the first slot.
		} else {
			n.Inputs = slices.DeleteFunc(n.Inputs, lost)
		}
	}
	ordered := make([]CanvasNode, 0, len(out.Nodes))
	for col := 0; col < 3; col++ {
		ids, ok := mergeOrder(columnIDs(base, col), columnIDs(local, col), columnIDs(remote, col), columnIDs(out, col))
		if !ok {
			conflict(0)
			return local.Clone(), conflicts, false
		}
		for _, id := range ids {
			ordered = append(ordered, *out.Node(id))
		}
	}
	out.Nodes = ordered
	if out.Selected != 0 && out.Node(out.Selected) == nil {
		out.Selected = 0
		if len(out.Nodes) > 0 {
			out.Selected = out.Nodes[0].ID
		}
	}
	separateInserts(&out, base, local, remote)
	// Individually valid changes can combine into an invalid graph (e.g.
	// too many nodes, or a text-only model paired with a new image edge).
	if id, ok := out.validate(false); !ok {
		conflict(id)
		conflict(0)
		return local.Clone(), conflicts, false
	}
	return out, conflicts, true
}

func referencesAny(inputs []int, ids map[int]bool) bool {
	return slices.ContainsFunc(inputs, func(id int) bool { return ids[id] })
}

// A new connection changes the source too, although the wire itself is
// stored only on its destination.
func touched(base, other Canvas, b, n CanvasNode) bool {
	if !equalNode(b, n) {
		return true
	}
	for _, dst := range other.Nodes {
		if !slices.Contains(dst.Inputs, b.ID) {
			continue
		}
		prev := base.Node(dst.ID)
		if prev == nil || !slices.Contains(prev.Inputs, b.ID) || reordered(prev.Inputs, dst.Inputs, b.ID) {
			return true
		}
	}
	col := canvasColumn(n.Tool)
	return reordered(columnIDs(base, col), columnIDs(other, col), b.ID)
}

func resolveValue[T comparable](base, local, remote T, bad *bool) T {
	if local == base {
		return remote
	}
	if remote != base && local != remote {
		*bad = true
	}
	return local
}

func mergeNode(b, l, r CanvasNode, keepWires map[int]bool) (CanvasNode, bool) {
	if b.Tool != l.Tool || b.Tool != r.Tool {
		// Replacing a node's type changes the meaning of its settings.
		if equalNode(b, l) {
			return r, false
		}
		return l, !equalNode(b, r) && !equalNode(l, r)
	}
	var bad bool
	n := l
	n.Text = resolveValue(b.Text, l.Text, r.Text, &bad)
	n.Model = resolveValue(b.Model, l.Model, r.Model, &bad)
	// A sound edit can merge with an independent video trim or inset move.
	n.Trim = mergeTrim(b.Trim, l.Trim, r.Trim, &bad)
	if samePosition(b, l) {
		n.X, n.Y = r.X, r.Y
	} else if !samePosition(b, r) && !samePosition(l, r) {
		bad = true
	}
	if n.Tool == "join" {
		n.Inputs = mergeCut(b.Inputs, l.Inputs, r.Inputs, keepWires, &bad)
	} else if slices.Equal(b.Inputs, l.Inputs) {
		n.Inputs = r.Inputs
	} else if !slices.Equal(b.Inputs, r.Inputs) && !slices.Equal(l.Inputs, r.Inputs) {
		bad = true
	}
	x, y, z := b.Sampling, l.Sampling, r.Sampling
	s := &n.Sampling
	s.Continuity.Character = resolveValue(x.Continuity.Character, y.Continuity.Character, z.Continuity.Character, &bad)
	s.Continuity.Scene = resolveValue(x.Continuity.Scene, y.Continuity.Scene, z.Continuity.Scene, &bad)
	s.Compact = resolveValue(x.Compact, y.Compact, z.Compact, &bad)
	s.Seed = resolveValue(x.Seed, y.Seed, z.Seed, &bad)
	s.Steps = resolveValue(x.Steps, y.Steps, z.Steps, &bad)
	s.CFG = resolveValue(x.CFG, y.CFG, z.CFG, &bad)
	s.Sampler = resolveValue(x.Sampler, y.Sampler, z.Sampler, &bad)
	s.Scheduler = resolveValue(x.Scheduler, y.Scheduler, z.Scheduler, &bad)
	s.Negative = resolveValue(x.Negative, y.Negative, z.Negative, &bad)
	s.Seconds = resolveValue(x.Seconds, y.Seconds, z.Seconds, &bad)
	s.Resolution = resolveValue(x.Resolution, y.Resolution, z.Resolution, &bad)
	s.Motion = resolveValue(x.Motion, y.Motion, z.Motion, &bad)
	// Weights and preprocessing are specific to the selected resource.
	type adapter struct {
		file   string
		weight float64
		edges  bool
	}
	a := resolveValue(adapter{x.LoRA, x.LoRAWeight, false}, adapter{y.LoRA, y.LoRAWeight, false}, adapter{z.LoRA, z.LoRAWeight, false}, &bad)
	s.LoRA, s.LoRAWeight = a.file, a.weight
	type guide struct {
		frame   string
		control adapter
		mask    string
		denoise float64
	}
	settings := func(n CanvasNode) guide {
		s := n.Sampling
		return guide{n.Frame, adapter{s.Control, s.ControlWeight, s.Edges}, s.Mask, s.Denoise}
	}
	i, j, k := settings(b), settings(l), settings(r)
	if i.frame != j.frame || i.frame != k.frame {
		// Never transplant brush strokes or control settings onto a different image.
		j = resolveValue(i, j, k, &bad)
	} else {
		j.control = resolveValue(i.control, j.control, k.control, &bad)
		j.denoise = resolveValue(i.denoise, j.denoise, k.denoise, &bad)
		if j.mask == i.mask {
			j.mask = k.mask
		} else if k.mask != i.mask && k.mask != j.mask {
			// A binary mask has only one possible change for each original bit.
			// Merge the union of changes, preserving both painting and erasure.
			a, _ := DecodeMask(i.mask)
			b, _ := DecodeMask(j.mask)
			c, _ := DecodeMask(k.mask)
			for p := range a {
				a[p] ^= (a[p] ^ b[p]) | (a[p] ^ c[p])
			}
			j.mask = a.Encode()
			if j.mask == "" {
				j.denoise = 0
			} else if j.denoise == 0 {
				// One side erased the entire old mask, but the other added
				// strokes. Retain the active side's strength for those pixels.
				j.denoise = max(y.Denoise, z.Denoise)
			}
		}
	}
	n.Frame = j.frame
	s.Control, s.ControlWeight, s.Edges = j.control.file, j.control.weight, j.control.edges
	s.Mask, s.Denoise = j.mask, j.denoise
	return n, bad
}

func columnIDs(g Canvas, col int) []int {
	var ids []int
	for _, n := range g.Nodes {
		if canvasColumn(n.Tool) == col {
			ids = append(ids, n.ID)
		}
	}
	return ids
}

// A cut is an ordered set of video edges. Merge membership separately
// from playback order so independent insertions/removals don't conflict.
func mergeCut(b, l, r []int, keepWires map[int]bool, bad *bool) []int {
	var ids []int
	for _, id := range l {
		if !keepWires[id] && slices.Contains(b, id) && !slices.Contains(r, id) {
			if !reordered(b, l, id) {
				continue
			}
			*bad = true
		}
		ids = append(ids, id)
	}
	for _, id := range r {
		if keepWires[id] || slices.Contains(l, id) {
			continue
		}
		if slices.Contains(b, id) {
			if reordered(b, r, id) {
				*bad = true
			}
			continue
		}
		ids = append(ids, id)
	}
	result, ok := mergeOrder(b, l, r, ids)
	if !ok {
		*bad = true
		return l
	}
	return result
}

func reordered(base, other []int, id int) bool {
	for _, v := range base {
		if v != id && slices.Contains(other, v) && precedence(base, id, v) != precedence(other, id, v) {
			return true
		}
	}
	return false
}

// Zero means that the pair never coexisted in this revision.
func precedence(ids []int, a, b int) int {
	i, j := slices.Index(ids, a), slices.Index(ids, b)
	if i < 0 || j < 0 {
		return 0
	}
	if i < j {
		return -1
	}
	return 1
}

// Preserve the changed relative order of each pair. For independent
// additions no order is specified, so tie-break by ID on every device.
// A cycle is an incompatible reorder and must never silently reshuffle a cut.
func mergeOrder(base, local, remote, ids []int) ([]int, bool) {
	var result []int
	slices.Sort(ids)
	for len(ids) > 0 {
		next := -1
		for i, a := range ids {
			first := true
			for _, b := range ids {
				if a == b {
					continue
				}
				l, r := precedence(local, a, b), precedence(remote, a, b)
				if l == 0 {
					l = r
				} else if r != 0 && l != r {
					orig := precedence(base, a, b)
					if orig == 0 {
						return nil, false
					}
					if l == orig {
						l = r
					}
				}
				if l > 0 {
					first = false
					break
				}
			}
			if first {
				next = i
				break
			}
		}
		if next < 0 {
			return nil, false
		}
		result = append(result, ids[next])
		ids = slices.Delete(ids, next, next+1)
	}
	return result, true
}

// Parallel additions often choose the same empty slot. Move only inserts
// that collide across branches, preserving the layout of all existing nodes.
func separateInserts(out *Canvas, base, local, remote Canvas) {
	for i := range out.Nodes {
		n := &out.Nodes[i]
		if base.Node(n.ID) != nil || local.Node(n.ID) != nil && remote.Node(n.ID) != nil {
			continue
		}
		for _, prev := range out.Nodes[:i] {
			if !samePosition(*n, prev) || local.Node(n.ID) != nil && local.Node(prev.ID) != nil || remote.Node(n.ID) != nil && remote.Node(prev.ID) != nil {
				continue
			}
			for slices.ContainsFunc(out.Nodes, func(v CanvasNode) bool { return v.ID != n.ID && samePosition(*n, v) }) {
				n.Y += 144
			}
			break
		}
	}
}

// CombineStructuralChoices permits independent delete/edit decisions in the
// same review. A wire must agree with its chosen endpoint. If two decisions
// require incompatible versions of a wire, leave the graph for manual edits.
func CombineStructuralChoices(keep, take Canvas, choices map[int]bool) (Canvas, bool) {
	out := Canvas{Image: keep.Image, Aspect: keep.Aspect}
	if choices[0] {
		out.Image, out.Aspect = take.Image, take.Aspect
	}
	for col := 0; col < 3; col++ {
		var ids []int
		for _, proposal := range []Canvas{keep, take} {
			for _, id := range columnIDs(proposal, col) {
				source := &keep
				if choices[id] {
					source = &take
				}
				if source.Node(id) != nil && !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
		}
		ordered, ok := mergeOrder(nil, columnIDs(keep, col), columnIDs(take, col), ids)
		if !ok {
			return keep.Clone(), false
		}
		for _, id := range ordered {
			side, explicit := choices[id]
			a, b := keep.Node(id), take.Node(id)
			if a != nil && b != nil && !slices.Equal(a.Inputs, b.Inputs) {
				for _, inputs := range [][]int{a.Inputs, b.Inputs} {
					for _, input := range inputs {
						if keep.Node(input) != nil && take.Node(input) != nil {
							continue
						}
						if explicit && side != choices[input] {
							return keep.Clone(), false
						}
						side, explicit = choices[input], true
					}
				}
			}
			if side {
				a = b
			}
			if a == nil {
				return keep.Clone(), false
			}
			n := *a
			n.Inputs = slices.Clone(a.Inputs)
			out.Nodes = append(out.Nodes, n)
		}
	}
	if len(out.Nodes) > 0 {
		out.Selected = out.Nodes[0].ID
	}
	return out, out.ValidDraft()
}
