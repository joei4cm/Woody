package workflow

import (
	"fmt"
	"slices"
)

// Sweep varies one actually supported model parameter. CFG uses tenths.
// The seed shared by local candidates is chosen once when opening the panel.
type Sweep struct {
	Axis                 string
	Start, Stride, Count int
	Seed                 int64
}

func SweepAxes(model string) []string {
	if IsSeedance(model) {
		return []string{"s", "px"}
	}
	if IsCloud(model) {
		return nil
	}
	p := VideoProfile(model)
	if !IsImage(model) && p.Name == "" {
		return nil
	}
	axes := []string{"Steps", "CFG", "Seed"}
	if p.Name != "" && !p.Wan {
		axes = append(axes, "Motion")
	}
	return axes
}

func NewSweep(axis string, s Sampling) Sweep {
	s.Pin()
	x := Sweep{Axis: axis, Seed: s.Seed, Count: 3}
	switch axis {
	case "Steps":
		x.Start, x.Stride = 16, 8
	case "CFG":
		x.Start, x.Stride = 45, 15
	case "Motion":
		x.Start, x.Stride = 64, 48
	case "Seed":
		x.Start, x.Stride = 1, 1
	case "s":
		x.Start, x.Stride = 4, 2
	case "px":
		x.Start, x.Stride = 1, 1
	}
	return x
}

func (x Sweep) Max() int {
	switch x.Axis {
	case "Steps":
		return 80
	case "CFG":
		return 200
	case "Motion":
		return 255
	case "Seed":
		return 1024
	case "s":
		return 15
	case "px":
		return 3
	}
	return 0
}
func (x Sweep) Min() int {
	if x.Axis == "s" {
		return 4
	}
	return 1
}

func (x Sweep) variant(s Sampling, i int) (Sampling, string) {
	v := x.Start + i*x.Stride
	s.Seed = x.Seed
	switch x.Axis {
	case "Steps":
		s.Steps = v
	case "CFG":
		s.CFG = float64(v) / 10
		return s, fmt.Sprintf("%.1f", s.CFG)
	case "Seed":
		s.Seed = 1 + (x.Seed-1+int64(v))%((1<<52)-1)
		return s, fmt.Sprint(s.Seed)
	case "Motion":
		s.Motion = v
	case "s":
		s.Seconds = v
		return s, fmt.Sprintf("%d s", v)
	case "px":
		s.Resolution = []string{"480p", "720p", "1080p"}[v-1]
		return s, s.Resolution
	}
	return s, fmt.Sprint(v)
}

func (x Sweep) Valid() bool {
	return x.Seed > 0 && x.Seed < 1<<52 && x.Count >= 2 && x.Count <= MaxIdeas && x.Start >= x.Min() && x.Start <= x.Max() && x.Stride >= 1 && x.Stride <= x.Max() && x.Start+(x.Count-1)*x.Stride <= x.Max()
}

func (x Sweep) Labels() []string {
	if !x.Valid() {
		return nil
	}
	var labels []string
	for i := range x.Count {
		_, v := x.variant(Sampling{}, i)
		labels = append(labels, v)
	}
	return labels
}

func (g Canvas) SweepCapacity(id int) int {
	n := g.Node(id)
	if n == nil || n.Tool != "shot" && n.Tool != "video" {
		return 0
	}
	count := MaxIdeas
	for _, node := range g.Nodes {
		if canvasColumn(node.Tool) == canvasColumn(n.Tool) {
			count--
		}
	}
	return count
}

// AddSweep never rewires downstream users of the original. Make all
// candidates in one edit, or leave even selection and layout untouched.
func (g *Canvas) AddSweep(id int, x Sweep) error {
	if !g.ValidDraft() || !x.Valid() || x.Count > g.SweepCapacity(id) {
		return ErrPlan
	}
	n := g.Node(id)
	model := n.Model
	if n.Tool == "shot" {
		model = g.Image
	}
	if !slices.Contains(SweepAxes(model), x.Axis) {
		return ErrPlan
	}
	next := g.Clone()
	for i := range x.Count {
		dst := next.Node(next.Duplicate(id))
		if dst == nil {
			return ErrPlan
		}
		dst.Sampling, _ = x.variant(n.Sampling, i)
	}
	if !next.ValidDraft() {
		return ErrPlan
	}
	*g = next
	return nil
}
