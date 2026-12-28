package workflow

import "slices"

// Fragment exports only the selected dependency closure. A template never
// conveys reference identities, execution approval, outputs or receipts.
func (g Canvas) Fragment(id int) (string, error) {
	part, err := g.Subgraph(id)
	if err != nil {
		return "", err
	}
	r, _, err := part.Compile()
	if err != nil {
		return "", err
	}
	return r.Template()
}

// InsertFragment is atomic. Never reinterpret another shot's checkpoint,
// canvas ratio or cut order to make a pasted graph fit.
func (g *Canvas) InsertFragment(raw string) error {
	if !g.ValidDraft() {
		return ErrPlan
	}
	r, err := ParseTemplate(raw)
	if err != nil {
		return err
	}
	src := CanvasFromRoutine(r)
	if len(src.Nodes) == 0 {
		return ErrPlan
	}
	next := g.Clone()
	if src.Image != "" {
		hasShots := slices.ContainsFunc(g.Nodes, func(n CanvasNode) bool { return n.Tool == "shot" })
		if (hasShots || g.Image != "") && g.Image != src.Image {
			return ErrPlan
		}
		next.Image = src.Image
	}
	media := func(n CanvasNode) bool { return n.Tool == "shot" || n.Tool == "video" }
	if slices.ContainsFunc(src.Nodes, media) {
		if slices.ContainsFunc(g.Nodes, media) && g.Aspect != src.Aspect {
			return ErrPlan
		}
		next.Aspect = src.Aspect
	}
	ids := map[int]int{}
	for _, n := range src.Nodes {
		id := next.Add(n.Tool)
		if id == 0 {
			return ErrPlan
		}
		ids[n.ID] = id
		dst := next.Node(id)
		dst.Trim = n.Trim
		dst.Text, dst.Model, dst.Sampling = n.Text, n.Model, n.Sampling
		dst.Inputs = nil
		for _, in := range n.Inputs {
			dst.Inputs = append(dst.Inputs, ids[in])
		}
		next.Selected = id
	}
	if !next.ValidDraft() {
		return ErrPlan
	}
	*g = next
	return nil
}

func TakeModels(model string, models []string) []string {
	p := VideoProfile(model)
	if p.Name == "" {
		return nil
	}
	var options []string
	for _, m := range models {
		if other := VideoProfile(m); other.Name != "" && m != model && other.TextOnly == p.TextOnly {
			options = append(options, m)
		}
	}
	return options
}

// AddTake creates a sibling, leaving the cut and its shared sources alone.
// Model-specific sampler fields never cross an engine boundary.
func (g *Canvas) AddTake(id int, model string) error {
	if !g.ValidDraft() {
		return ErrPlan
	}
	next := g.Clone()
	source := next.Node(id)
	if source == nil || source.Tool != "video" || len(TakeModels(source.Model, []string{model})) == 0 {
		return ErrPlan
	}
	index := slices.IndexFunc(next.Nodes, func(n CanvasNode) bool { return n.ID == id })
	copyID := next.Duplicate(id)
	if copyID == 0 {
		return ErrPlan
	}
	next.Node(copyID).Sampling = Sampling{Seed: source.Sampling.Seed, Continuity: source.Sampling.Continuity}
	next.SetModel(copyID, model)
	for j := slices.IndexFunc(next.Nodes, func(n CanvasNode) bool { return n.ID == copyID }); j > index+1; j-- {
		next.Move(copyID, -1)
	}
	next.Selected = copyID
	if !next.ValidDraft() {
		return ErrPlan
	}
	*g = next
	return nil
}

func (r Routine) UploadEnd() bool {
	return slices.ContainsFunc(r.Steps, func(n Step) bool { return n.Model == SeedanceFrame && len(n.Inputs) == 2 })
}
