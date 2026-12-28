package workflow

import (
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"
)

// Templates have no recipients, host paths, run state or job handles.
// Always recompile the wiring instead of trusting serialized steps.
type template struct {
	Format        string
	Ideas         Proposal
	Graph         Board
	Image, Aspect string
	Nodes         []Sampling
}

func (r Routine) Template() (string, error) {
	ideas, b := r.Draft()
	// Album grants never travel via the clipboard.
	for i := range b.Clips {
		b.Clips[i].Trim.Track.Voice = Voice{}
	}
	t := template{Format: "woody/1", Ideas: ideas, Graph: b, Image: r.Image, Aspect: r.Aspect}
	for _, s := range r.Steps {
		t.Nodes = append(t.Nodes, s.Sampling)
	}
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return "", err
	}
	if _, err := ParseTemplate(string(data)); err != nil {
		return "", err
	}
	return string(data), nil
}

func ParseTemplate(raw string) (Routine, error) {
	var t template
	if len(raw) > 512<<10 || !utf8.ValidString(raw) {
		return Routine{}, ErrPlan
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&t) != nil || d.Decode(new(any)) != io.EOF || t.Format != "woody/1" {
		return Routine{}, ErrPlan
	}
	for _, clip := range t.Graph.Clips {
		if clip.Trim.Track.Voice != (Voice{}) {
			return Routine{}, ErrPlan
		}
	}
	r, err := t.Graph.Compile(t.Ideas, t.Image)
	if err != nil || len(r.Steps) != len(t.Nodes) || r.Image != t.Image {
		return Routine{}, ErrPlan
	}
	r.Aspect = t.Aspect
	if !r.validSampling(t.Nodes) {
		return Routine{}, ErrPlan
	}
	for i, s := range t.Nodes {
		r.Steps[i].Sampling = s
	}
	return r, nil
}

func (r Routine) validSampling(nodes []Sampling) bool {
	if r.Aspect != "" && r.Aspect != "9:16" && r.Aspect != "1:1" {
		return false
	}
	total := 0
	for i, n := range r.Steps {
		s := n.Sampling
		if nodes != nil {
			s = nodes[i]
		}
		total += len(s.Continuity.Prompt(n.Text))
		if total > 48000 || !s.Continuity.fits(n.Text) {
			return false
		}
		model := n.Model
		switch n.Tool {
		case "shot":
			model = r.Image
		case "video":
			if !r.Wired {
				model = r.Video
			}
		default:
			if s != (Sampling{}) {
				return false
			}
			continue
		}
		if !s.Valid(model, r.Aspect) {
			return false
		}
	}
	return true
}
