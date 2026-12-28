package workflow

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strings"
	"unicode/utf8"
)

// Zero values keep the native checkpoint profile and pre-studio journals.
type Sampling struct {
	Compact                            bool       `json:",omitempty"`
	Continuity                         Continuity `json:",omitzero"`
	Seconds                            int        `json:",omitempty"`
	Resolution                         string     `json:",omitempty"`
	LoRA, Control, Mask                string
	Edges                              bool
	LoRAWeight, ControlWeight, Denoise float64
	Seed                               int64
	Steps                              int
	CFG                                float64
	Sampler, Scheduler, Negative       string
	Motion                             int
}

func (s Sampling) Valid(model, aspect string) bool {
	if s.Compact && s.UsesFrame() || !s.Continuity.Character.Valid() || !s.Continuity.Scene.Valid() {
		return false
	}
	if IsCloud(model) {
		seconds, res := s.ClipSettings()
		return seconds >= 4 && seconds <= 15 && (res == "480p" || res == "720p" || res == "1080p") && s == s.ForModel(model) && s.Seed >= 0 && s.Seed < 1<<52 && (aspect == "" || aspect == "9:16" || aspect == "1:1")
	}
	p := VideoProfile(model)
	if s.Seconds != 0 || s.Resolution != "" || !s.guideValid(model) || !IsImage(model) && p.Name == "" || s.Seed < 0 || s.Seed >= 1<<52 || s.Steps < 0 || s.Steps > 80 ||
		math.IsNaN(s.CFG) || s.CFG < 0 || s.CFG > 20 || len(s.Negative) > 2048 || !utf8.ValidString(s.Negative) || strings.IndexByte(s.Negative, 0) >= 0 {
		return false
	}
	if p.Name != "" && !p.Wan {
		if s.Continuity != (Continuity{}) || s.Negative != "" || s.Motion < 0 || s.Motion > 255 {
			return false
		}
	} else if s.Motion != 0 {
		return false
	}
	switch s.Sampler {
	case "", "euler", "euler_ancestral", "dpmpp_2m", "uni_pc":
	default:
		return false
	}
	switch s.Scheduler {
	case "", "normal", "karras", "simple", "exponential":
	default:
		return false
	}
	return aspect == "" || aspect == "9:16" || aspect == "1:1"
}

func dimensions(aspect string, wan bool) (int, int) {
	w, h, s := 1024, 576, 768
	if wan {
		w, h, s = 832, 480, 640
	}
	switch aspect {
	case "9:16":
		return h, w
	case "1:1":
		return s, s
	}
	return w, h
}

func (s *Sampling) Pin() {
	if s.Seed == 0 {
		n, _ := rand.Int(rand.Reader, big.NewInt(1<<52-1))
		s.Seed = 1 + n.Int64()
	}
}

// Build the actual API prompt for both export and queue submission.
func (s Sampling) graph(model, text, name, aspect string) object {
	p := VideoProfile(model)
	var g object
	inputs := func(id string) object { return g[id].(object)["inputs"].(object) }
	latent := "3"
	switch {
	case p.Wan:
		g = wanGraph(model, text, name, s.Seed)
		inputs("14")["text"] = s.Negative
	case p.Name != "":
		g = videoGraph(model, name, s.Seed)
		if s.Motion != 0 {
			inputs("3")["motion_bucket_id"] = s.Motion
		}
	default:
		g = imageGraph(model, text, s.Seed)
		inputs("3")["text"] = s.Negative
		latent = "4"
	}
	inputs(latent)["width"], inputs(latent)["height"] = s.dimensions(aspect, p.Wan)
	k := inputs("5")
	if s.Steps > 0 {
		k["steps"] = s.Steps
	}
	if s.CFG > 0 {
		k["cfg"] = s.CFG
	}
	if s.Sampler != "" {
		k["sampler_name"] = s.Sampler
	}
	if s.Scheduler != "" {
		k["scheduler"] = s.Scheduler
	}
	s.adapt(g, name)
	return g
}

func (s Sampling) Summary(model, aspect string) string {
	if IsCloud(model) {
		if aspect == "" {
			aspect = "16:9"
		}
		switch model {
		case SeedanceText, SeedanceFrame:
			if model == SeedanceFrame {
				aspect = "I2V"
			}
			seconds, res := s.ClipSettings()
			return fmt.Sprintf("%s · %d s · %s", res, seconds, aspect)
		case Soul:
			return aspect
		}
		return "MCP · " + aspect
	}
	if !s.Valid(model, aspect) {
		return ""
	}
	p := VideoProfile(model)
	w, h := s.dimensions(aspect, p.Wan)
	k := s.graph(model, "", "", aspect)["5"].(object)["inputs"].(object)
	label := fmt.Sprintf("%d × %d  ·  %v / %v  ·  %v steps  ·  CFG %v", w, h, k["sampler_name"], k["scheduler"], k["steps"], k["cfg"])
	if p.Name != "" && !p.Wan {
		label += fmt.Sprintf("  ·  Motion %d", mapMotion(s.Motion))
	}
	if s.Seed != 0 {
		label += fmt.Sprintf("  ·  Seed %d", s.Seed)
	}
	if s.LoRA != "" {
		label += fmt.Sprintf("\nLoRA  %.2f × %s", s.LoRAWeight, s.LoRA)
	}
	if s.Control != "" {
		label += fmt.Sprintf("\nControlNet  %.2f × %s", s.ControlWeight, s.Control)
		if s.Edges {
			label += " · Canny"
		}
	}
	if s.Mask != "" {
		label += fmt.Sprintf("\nDenoise  %.2f", s.Denoise)
	}
	return label
}
func mapMotion(v int) int {
	if v == 0 {
		return 127
	}
	return v
}

func (s Sampling) API(model, text, aspect string) ([]byte, error) {
	p := VideoProfile(model)
	if IsCloud(model) || !s.Valid(model, aspect) || len(text) > 8192 || ((p.Name == "" || p.TextOnly) && strings.TrimSpace(text) == "") || p.Name != "" && !p.Wan && text != "" {
		return nil, ErrPlan
	}
	text = s.Continuity.Prompt(text)
	if len(text) > 8192 {
		return nil, ErrPlan
	}
	s.Pin()
	return json.MarshalIndent(s.graph(model, text, "woody-frame.png", aspect), "", "  ")
}
