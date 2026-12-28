package workflow

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

// A proposal contains content only. Routing, timing, local file names and
// execution settings are never deserialized from the planning model.
type Proposal struct {
	Steps []Idea `json:"steps"`
}
type Idea struct {
	Tool string `json:"tool"`
	Text string `json:"text"`
}

const MaxIdeas = 8

var ErrPlan = errors.New("invalid workflow plan")

func ParsePlan(raw string) (Proposal, error) {
	var p Proposal
	if len(raw) > 64000 || !utf8.ValidString(raw) {
		return Proposal{}, ErrPlan
	}
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```json\n") && strings.HasSuffix(raw, "```") {
		raw = strings.TrimSuffix(strings.TrimPrefix(raw, "```json\n"), "```")
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&p) != nil || dec.Decode(new(any)) != io.EOF || !p.Valid() {
		return Proposal{}, ErrPlan
	}
	return p, nil
}
func (p Proposal) Valid() bool {
	if len(p.Steps) == 0 || len(p.Steps) > MaxIdeas {
		return false
	}
	total := 0
	for _, node := range p.Steps {
		total += len(node.Text)
		if total > 48000 || strings.TrimSpace(node.Text) == "" || strings.ContainsRune(node.Text, 0) || !utf8.ValidString(node.Text) {
			return false
		}
		switch node.Tool {
		case "md":
		case "ics":
			if _, bad := Agenda(node.Text); bad != 0 {
				return false
			}
		case "shot":
			if len(node.Text) > 8192 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

type Step struct {
	Trim                    Trim        `json:",omitzero"`
	Submitting              bool        `json:",omitempty"`
	CacheResult             CacheResult `json:",omitzero"`
	CacheNode               int         `json:",omitempty"`
	CacheKey, CacheRevision string      `json:",omitempty"`
	Cached                  bool        `json:",omitempty"`
	Reference               Reference
	Sampling                Sampling
	Idea
	Model          string
	Inputs         []int
	Output, Digest string
	Pending        *Job
}
type Routine struct {
	Trial                   Trial       `json:",omitzero"`
	Quality                 Quality     `json:",omitzero"`
	Incident                Incident    `json:",omitzero"`
	Budget                  CloudBudget `json:",omitzero"`
	CloudApproved           bool        `json:",omitempty"`
	CacheOwner              string      `json:",omitempty"`
	CacheScope              string      `json:",omitempty"`
	Aspect                  string
	Wired                   bool
	ID                      string
	Created, Due            time.Time
	Trigger, Project, State string
	Image, Video            string
	Recipient, Label, Title string
	Steps                   []Step
	Runs                    int
}

const (
	Waiting   = "waiting"
	Running   = "running"
	Paused    = "paused"
	Failed    = "failed"
	Finished  = "done"
	Uncertain = "uncertain"
)

// Compile reconstructs pre-canvas journals with a single video model and
// fixed edges. New plans use Board.Compile for explicit, per-clip inputs.
func (p Proposal) Compile(image, video string, join bool) (Routine, error) {
	var r Routine
	if !p.Valid() {
		return r, ErrPlan
	}
	var clips []int
	for _, idea := range p.Steps {
		r.Steps = append(r.Steps, Step{Idea: idea})
		if idea.Tool != "shot" {
			continue
		}
		if !validModel(image) {
			return Routine{}, ErrPlan
		}
		r.Image = image
		if video != "" {
			if !validModel(video) {
				return Routine{}, ErrPlan
			}
			r.Video = video
			r.Steps = append(r.Steps, Step{Idea: Idea{Tool: "video"}, Inputs: []int{len(r.Steps) - 1}})
			clips = append(clips, len(r.Steps)-1)
		}
	}
	if join {
		if len(clips) < 2 {
			return Routine{}, ErrPlan
		}
		r.Steps = append(r.Steps, Step{Idea: Idea{Tool: "join"}, Inputs: clips})
	}
	return r, nil
}
func (r Routine) Cursor() int {
	for i, s := range r.Steps {
		if s.Output == "" {
			return i
		}
	}
	return len(r.Steps)
}
func (r Routine) IsDue(now time.Time) bool {
	return r.State == Waiting && !r.Due.IsZero() && !r.Due.After(now)
}
func (r *Routine) Finish(now time.Time) {
	r.Runs++
	r.State = Finished
	if r.Trigger == "daily" {
		// Coalesce missed occurrences. Use the local wall clock across DST.
		at := r.Due.In(now.Location())
		r.Due = time.Date(now.Year(), now.Month(), now.Day(), at.Hour(), at.Minute(), 0, 0, now.Location())
		if !r.Due.After(now) {
			r.Due = r.Due.AddDate(0, 0, 1)
		}
		r.State = Waiting
	}
}
func (r *Routine) Begin() {
	r.Incident = Incident{}
	if r.Trigger == "daily" && r.State == Waiting && r.Cursor() == len(r.Steps) {
		for i := range r.Steps {
			r.Steps[i].Output, r.Steps[i].Digest = "", ""
		}
	}
	r.State = Running
}
