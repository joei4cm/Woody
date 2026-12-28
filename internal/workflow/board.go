package workflow

import (
	"strings"
	"unicode/utf8"
)

// Clip references a shot in Proposal.Steps. -1 is only valid for a
// text-to-video model. The graph is authored locally, never by an agent.
type Clip struct {
	Trim          Trim `json:",omitzero"`
	Source        int
	End           int `json:",omitempty"` // Optional final shot, one-based so older templates omit it.
	Model, Prompt string
}

// Cut contains clip indices in playback order. Source nodes, then clips,
// then the optional cut form a topological order by construction.
type Board struct {
	Clips []Clip
	Cut   []int
}

func (b Board) Compile(p Proposal, image string) (Routine, error) {
	var r Routine
	if len(b.Clips) > MaxIdeas || len(p.Steps) == 0 && len(b.Clips) == 0 || len(p.Steps) > 0 && !p.Valid() {
		return r, ErrPlan
	}
	r.Wired = true
	size := 0
	for _, idea := range p.Steps {
		size += len(idea.Text)
		if idea.Tool == "shot" {
			if !IsImage(image) {
				return Routine{}, ErrPlan
			}
			r.Image = image
		}
		r.Steps = append(r.Steps, Step{Idea: idea})
	}
	for _, clip := range b.Clips {
		profile := VideoProfile(clip.Model)
		size += len(clip.Prompt)
		if !clip.Trim.Valid() || profile.Name == "" || len(clip.Prompt) > 8192 || size > 48000 || strings.ContainsRune(clip.Prompt, 0) || !utf8.ValidString(clip.Prompt) || !profile.AcceptsPrompt() && clip.Prompt != "" {
			return Routine{}, ErrPlan
		}
		step := Step{Idea: Idea{Tool: "video", Text: clip.Prompt}, Model: clip.Model, Trim: clip.Trim}
		if clip.End != 0 && (clip.Model != SeedanceFrame || clip.End < 1 || clip.End > len(p.Steps) || p.Steps[clip.End-1].Tool != "shot" || clip.End-1 == clip.Source) {
			return Routine{}, ErrPlan
		}
		if profile.TextOnly {
			if clip.Source != -1 || strings.TrimSpace(clip.Prompt) == "" {
				return Routine{}, ErrPlan
			}
		} else {
			if clip.Source < 0 || clip.Source >= len(p.Steps) || p.Steps[clip.Source].Tool != "shot" {
				return Routine{}, ErrPlan
			}
			step.Inputs = []int{clip.Source}
			if clip.End > 0 {
				step.Inputs = append(step.Inputs, clip.End-1)
			}
		}
		if r.Video == "" {
			r.Video = clip.Model
		}
		r.Steps = append(r.Steps, step)
	}
	if b.Cut != nil {
		if len(b.Cut) < 2 || len(b.Cut) > len(b.Clips) {
			return Routine{}, ErrPlan
		}
		seen := [MaxIdeas]bool{}
		primary := false
		step := Step{Idea: Idea{Tool: "join"}}
		for _, v := range b.Cut {
			if v < 0 || v >= len(b.Clips) || seen[v] {
				return Routine{}, ErrPlan
			}
			seen[v] = true
			primary = primary || b.Clips[v].Trim.Track.Width == 0
			step.Inputs = append(step.Inputs, len(p.Steps)+v)
		}
		if !primary {
			return Routine{}, ErrPlan
		}
		r.Steps = append(r.Steps, step)
	}
	return r, nil
}

// Draft copies the content and links of a validated graph, leaving out
// approvals, schedules, device grants, job receipts and generated files.
func (r Routine) Draft() (Proposal, Board) {
	var p Proposal
	var b Board
	for _, s := range r.Steps {
		switch s.Tool {
		case "md", "shot", "ics":
			p.Steps = append(p.Steps, s.Idea)
		case "video":
			source := -1
			if len(s.Inputs) > 0 {
				source = s.Inputs[0]
			}
			clip := Clip{Source: source, Model: s.Model, Prompt: s.Text, Trim: s.Trim}
			if len(s.Inputs) == 2 {
				clip.End = s.Inputs[1] + 1
			}
			b.Clips = append(b.Clips, clip)
		case "join":
			b.Cut = []int{}
			for _, in := range s.Inputs {
				b.Cut = append(b.Cut, in-len(p.Steps))
			}
		}
	}
	return p, b
}
