package workflow

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
)

// Local-only personal state. The desktop and headless service already
// acquire an exclusive profile lease before entering the scheduler.
type Journal struct {
	GPUHold bool
	NextGPU string
	Memory  []string
	Tasks   []Routine
}

func (j Journal) valid() bool {
	if len(j.NextGPU) > 26 || len(j.Memory) > 12 || len(j.Tasks) > 24 {
		return false
	}
	for _, v := range j.Memory {
		if len(v) > 4096 {
			return false
		}
	}
	seen := map[string]bool{}
	for _, r := range j.Tasks {
		if !r.validTrial() {
			return false
		}
		if r.Incident != (Incident{}) && !r.Incident.Valid(len(r.Steps)) {
			return false
		}
		if _, count, _ := r.CloudNodes(); !r.Budget.Valid(count) || r.CloudApproved != (count > 0) || !r.validSampling(nil) || len(r.ID) != 26 || seen[r.ID] || len(r.Steps) == 0 || r.Created.IsZero() {
			return false
		}
		seen[r.ID] = true
		switch r.State {
		case Running, Waiting, Paused, Failed, Finished, Uncertain:
		default:
			return false
		}
		switch r.Trigger {
		case "daily", "now", "once":
			if r.Due.IsZero() {
				return false
			}
		case "device":
			if len(r.Title) > 120 || strings.ContainsAny(r.Title, "\r\n\x00") || len(r.Recipient) != 64 || r.Label == "" || r.Project == "" || len(r.Steps) > 2*MaxIdeas+1 {
				return false
			}
		case "review":
			if len(r.Steps) != 1 || r.Project == "" {
				return false
			}
		default:
			return false
		}
		var p Proposal
		for _, step := range r.Steps {
			if (r.Trigger == "daily" || r.Trigger == "review") && step.Tool != "md" {
				return false
			}
			if step.Tool != "video" && step.Tool != "join" {
				p.Steps = append(p.Steps, step.Idea)
			}
		}
		var compiled Routine
		var err error
		if r.Wired {
			ideas, board := r.Draft()
			compiled, err = board.Compile(ideas, r.Image)
		} else {
			compiled, err = p.Compile(r.Image, r.Video, r.Steps[len(r.Steps)-1].Tool == "join")
		}
		if err != nil || compiled.Image != r.Image || compiled.Video != r.Video || len(compiled.Steps) != len(r.Steps) {
			return false
		}
		cursor := r.Cursor()
		for i, node := range r.Steps {
			expected := compiled.Steps[i]
			if node.Sampling.UsesFrame() {
				if node.Tool != "shot" || !node.Reference.Valid() {
					return false
				}
			} else if node.Reference != (Reference{}) {
				return false
			}
			if node.Trim != expected.Trim || node.Model != expected.Model || node.Idea != expected.Idea || !slices.Equal(expected.Inputs, node.Inputs) {
				return false
			}
			// Only the sibling in a reviewed pair may run ahead of the cursor.
			sibling := i == cursor+1 && r.TrialPair(cursor)
			if node.Submitting && (!r.TrialPair(i) && !r.TrialPair(i-1) || node.Pending != nil || node.Output != "" || i != cursor && !sibling) {
				return false
			}
			if node.Pending != nil && (node.Output != "" || i != cursor && !sibling || !idPattern.MatchString(node.Pending.ID) || node.Tool != "shot" && node.Tool != "video" || node.Pending.Video != (node.Tool == "video")) {
				return false
			}
			ext := map[string]string{"md": ".md", "ics": ".ics", "shot": ".png", "video": ".mp4", "join": ".mp4"}[node.Tool]
			if node.Output != "" && (len(node.Digest) != 64 || i > cursor && !sibling || !namePattern.MatchString(node.Output) || !strings.HasSuffix(node.Output, ext)) {
				return false
			}
		}
	}
	return true
}

const journalFile = "plans.json"
const maxJournal = 4 << 20

func LoadJournal(dir *os.Root) (Journal, error) {
	var j Journal
	st, err := dir.Lstat(journalFile)
	if errors.Is(err, os.ErrNotExist) {
		return j, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxJournal {
		return j, ErrStore
	}
	f, err := dir.Open(journalFile)
	if err != nil {
		return j, ErrStore
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxJournal+1))
	if err != nil || len(b) > maxJournal || json.Unmarshal(b, &j) != nil || !j.valid() {
		return Journal{}, ErrStore
	}
	for i := range j.Tasks {
		j.Tasks[i].checkCache()
	}
	return j, nil
}

func (j Journal) Save(dir *os.Root) error {
	if !j.valid() {
		return ErrStore
	}
	b, err := json.Marshal(j)
	if err != nil || len(b) > maxJournal {
		return ErrStore
	}
	tmp := rand.Text() + ".stage"
	if err = write(dir, tmp, b); err != nil {
		return err
	}
	if dir.Rename(tmp, journalFile) != nil {
		dir.Remove(tmp)
		return ErrStore
	}
	if f, err := dir.Open("."); err == nil {
		_ = f.Sync()
		f.Close()
	}
	return nil
}
