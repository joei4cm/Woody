package workflow

import "slices"

// Remedy contains only the visible, finite delta for a single incident.
// No task content, local identifiers or executable graph is sent to a client.
type Remedy struct {
	Kind          string
	Node          int
	Width, Height int
	Tracks        int
}

const (
	ReduceFrame = "half-size"
	SkipLoRA    = "omit-lora"
	SilentCut   = "silent-cut"
)

func (s Sampling) dimensions(aspect string, wan bool) (int, int) {
	w, h := dimensions(aspect, wan)
	if s.Compact {
		return w / 2, h / 2
	}
	return w, h
}

// Offer a change only when it cannot resubmit a receipt or spend money.
// A paid upstream that is already complete can still be cut locally.
func (r Routine) Remedy() Remedy {
	if !r.Wired || !r.Incident.Valid(len(r.Steps)) || r.Incident.Findings[1].Code != "" || r.Budget.Blocked ||
		r.State != Failed && r.State != Uncertain || r.Trigger != "device" && r.Trigger != "once" && r.Trigger != "now" {
		return Remedy{}
	}
	f := r.Incident.Findings[0]
	if f.Receipt || f.Node < 1 || f.Node != r.Cursor()+1 {
		return Remedy{}
	}
	for _, s := range r.Steps {
		if s.Pending != nil || s.Submitting || s.Output == "" && (IsCloud(s.Model) || s.Tool == "shot" && IsCloud(r.Image)) {
			return Remedy{}
		}
	}
	s := r.Steps[f.Node-1]
	if s.Tool == "join" && f.Provider == "FFmpeg" && f.Code == FaultAudio {
		n := 0
		for _, j := range s.Inputs {
			if j < 0 || j >= f.Node-1 || r.Steps[j].Tool != "video" {
				return Remedy{}
			}
			t := r.Steps[j].Trim.Track
			if t.Gain != 0 {
				n++
			}
			if t.Voice.ID != "" {
				n++
			}
		}
		if n > 0 && f.Node == len(r.Steps) {
			return Remedy{Node: f.Node, Kind: SilentCut, Tracks: n}
		}
	}
	if f.Provider != "ComfyUI" || s.Tool != "shot" && s.Tool != "video" {
		return Remedy{}
	}
	switch f.Code {
	case FaultMemory:
		if !s.Sampling.Compact && !s.Sampling.UsesFrame() {
			w, h := dimensions(r.Aspect, s.Tool == "video" && VideoProfile(s.Model).Wan)
			return Remedy{Node: f.Node, Kind: ReduceFrame, Width: w, Height: h}
		}
	case FaultLoRA:
		if s.Tool == "shot" && s.Sampling.LoRA != "" {
			return Remedy{Node: f.Node, Kind: SkipLoRA}
		}
	}
	return Remedy{}
}

// WithRemedy builds a copy from trusted host state. The same canvas remains
// editable at full quality. Nothing is changed until the caller journals it.
func (r Routine) WithRemedy(incident, kind string) (Routine, error) {
	p := r.Remedy()
	if incident == "" || incident != r.Incident.ID || p.Kind == "" || p.Kind != kind {
		return Routine{}, ErrPlan
	}
	r.Steps = slices.Clone(r.Steps)
	s := &r.Steps[p.Node-1]
	switch p.Kind {
	case ReduceFrame:
		s.Sampling.Compact = true
	case SkipLoRA:
		s.Sampling.LoRA, s.Sampling.LoRAWeight = "", 0
	case SilentCut:
		for _, j := range s.Inputs {
			t := &r.Steps[j].Trim.Track
			t.Gain, t.Voice = 0, Voice{}
		}
	default:
		return Routine{}, ErrPlan
	}
	if !r.validSampling(nil) {
		return Routine{}, ErrPlan
	}
	s.Cached, s.CacheKey, s.CacheRevision, s.CacheResult = false, "", "", CacheResult{}
	r.Incident = Incident{}
	r.State = Waiting
	return r, nil
}
