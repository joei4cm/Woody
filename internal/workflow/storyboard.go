package workflow

import (
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"
)

// Storyboard accepts only authored content and forward references. A model
// cannot supply a checkpoint, an upload, file reference or an execution flag.
type storyCard struct {
	Cue
	Shots []int `json:"shots"`
	Clips []int `json:"clips"`
}
type story struct {
	Characters []storyCard `json:"characters"`
	Scenes     []storyCard `json:"scenes"`
	Steps      []Idea      `json:"steps"`
	Clips      []struct {
		Frame  *int   `json:"frame"` // one-based step number, zero means text only
		End    int    `json:"end"`
		Motion string `json:"motion"`
	} `json:"clips"`
	Order  []int  `json:"order"`
	Aspect string `json:"aspect"`
}

// Storyboard builds an unapproved draft. Prefer a compatible local model
// with motion prompting. Leave unbound clips editable if none is available.
func Storyboard(raw string, models []string) (Canvas, error) {
	if len(raw) > 64000 || !utf8.ValidString(raw) {
		return Canvas{}, ErrPlan
	}
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "\x60\x60\x60json\n") && strings.HasSuffix(raw, "\x60\x60\x60") {
		raw = raw[8 : len(raw)-3]
	}
	var s story
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&s) != nil || dec.Decode(new(any)) != io.EOF || len(s.Clips) > MaxIdeas || len(s.Order) > len(s.Clips) || len(s.Order) == 1 || len(s.Steps) == 0 && len(s.Clips) == 0 || len(s.Steps) > 0 && !(Proposal{Steps: s.Steps}).Valid() {
		return Canvas{}, ErrPlan
	}
	var g Canvas
	if s.Aspect != "16:9" {
		g.Aspect = s.Aspect
	}
	match := func(accept func(string) bool) string {
		var remote string
		for _, m := range models {
			if !accept(m) {
				continue
			}
			if !IsCloud(m) {
				return m
			}
			if remote == "" {
				remote = m
			}
		}
		return remote
	}
	var ids []int
	for _, idea := range s.Steps {
		id := g.Add(idea.Tool)
		g.Node(id).Text = idea.Text
		if idea.Tool == "shot" && g.Image == "" {
			g.Image = match(IsImage)
		}
		ids = append(ids, id)
	}
	shot := func(i int) bool { return i > 0 && i <= len(ids) && s.Steps[i-1].Tool == "shot" }
	var videos []int
	for _, clip := range s.Clips {
		if clip.Frame == nil || strings.TrimSpace(clip.Motion) == "" {
			return Canvas{}, ErrPlan
		}
		frame := *clip.Frame
		if frame != 0 && !shot(frame) || clip.End != 0 && (frame == 0 || clip.End == frame || !shot(clip.End)) {
			return Canvas{}, ErrPlan
		}
		id := g.Add("video")
		videos = append(videos, id)
		n := g.Node(id)
		n.Text, n.Inputs = clip.Motion, nil
		if frame != 0 {
			n.Inputs = []int{ids[frame-1]}
		}
		n.Model = match(func(m string) bool {
			p := VideoProfile(m)
			return p.Name != "" && p.AcceptsPrompt() && p.TextOnly == (frame == 0) && (clip.End == 0 || m == SeedanceFrame)
		})
		if clip.End != 0 {
			if n.Model != SeedanceFrame {
				return Canvas{}, ErrPlan
			}
			n.Inputs = append(n.Inputs, ids[clip.End-1])
		}
	}
	for kind, cards := range [][]storyCard{s.Characters, s.Scenes} {
		if len(cards) > MaxIdeas {
			return Canvas{}, ErrPlan
		}
		names := map[string]bool{}
		for _, card := range cards {
			if card.Name == "" || !card.Cue.Valid() || names[card.Name] || len(card.Shots)+len(card.Clips) == 0 {
				return Canvas{}, ErrPlan
			}
			names[card.Name] = true
			for col, ordinals := range [][]int{card.Shots, card.Clips} {
				dests := ids
				if col == 1 {
					dests = videos
				}
				for _, j := range ordinals {
					if j < 1 || j > len(dests) {
						return Canvas{}, ErrPlan
					}
					n := g.Node(dests[j-1])
					if !n.AcceptsCards() || n.Sampling.Continuity.Card(kind == 1) != (Cue{}) {
						return Canvas{}, ErrPlan
					}
					n.Sampling.Continuity.Set(kind == 1, card.Cue)
				}
			}
		}
	}
	if len(s.Order) > 0 {
		id := g.Add("join")
		join := g.Node(id)
		join.Inputs = nil
		for _, v := range s.Order {
			if v <= 0 || v > len(videos) {
				return Canvas{}, ErrPlan
			}
			join.Inputs = append(join.Inputs, videos[v-1])
		}
	}
	g.Layout()
	g.Selected = g.Nodes[0].ID
	if !g.ValidDraft() {
		return Canvas{}, ErrPlan
	}
	return g, nil
}
