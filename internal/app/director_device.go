package app

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"time"

	"woody/internal/link"
	"woody/internal/workflow"
)

// Keep the continuity store key out of the personal journal and link payload.
func planRecipient(device *link.Device) string {
	if id := device.ContinuityID(); id != "" {
		return fmt.Sprintf("%x", sha256.Sum256([]byte("woody/launch/v1/"+id)))
	}
	return ""
}

func (m *Model) deviceFor(r workflow.Routine) *link.Device {
	if r.Trigger != "device" || m.sharing.host == nil || m.opening || m.repoPath == "" || m.repoPath != r.Project || r.Recipient == "" {
		return nil
	}
	for _, dev := range m.sharing.host.Devices() {
		if dev.CanReceiveDraft() && (planRecipient(dev) == r.Recipient || m.sharing.studios[dev] != nil && m.sharing.studios[dev].temporaryRecipient == r.Recipient) {
			return dev
		}
	}
	return nil
}

// Finished runs never become launch actions. Report only the requesting
// device's own cache counts, even when other devices edited the same graph.
func (m *Model) recentCanvasRuns(dev *link.Device) []link.Launch {
	var out []link.Launch
	for _, r := range m.director.Tasks {
		if r.State != workflow.Finished || r.CacheScope == "" || m.deviceFor(r) != dev {
			continue
		}
		var handles [3]string
		if r.Trial.Pick != 0 {
			if studio := m.sharing.studios[dev]; studio != nil {
				for index, n := range []int{r.Trial.A, r.Trial.B, len(r.Steps)} {
					if n < 1 || n > len(r.Steps) {
						continue
					}
					s := r.Steps[n-1]
					if index == 2 && s.Tool != "join" {
						continue
					}
					for _, item := range studio.items {
						if item.Name == s.Output && item.Output.Digest == s.Digest && item.Output.Format == "mp4" {
							handles[index] = item.Output.ID
							break
						}
					}
				}
			}
		}
		out = append(out, link.Launch{Takes: handles, Quality: r.Quality, Trial: r.Trial, ID: r.ID, Title: scrub(r.Title), Created: r.Created, Steps: len(r.Steps), Done: r.Completed(), State: r.State, CacheHits: r.CacheHits()})
		if len(out) == 3 {
			break
		}
	}
	return out
}

func (m *Model) devicePlans(dev *link.Device) []link.Launch {
	var plans []link.Launch
	for _, r := range m.director.Tasks {
		if dev == nil || r.State == workflow.Finished || m.deviceFor(r) != dev {
			continue
		}
		state := r.State
		if state == workflow.Waiting && !r.Due.IsZero() {
			state = "queued"
		}
		providers, count, upload := r.CloudNodes()
		plans = append(plans, link.Launch{Repair: m.repairStatus(r, dev), ResumeToken: m.director.resumeWaitToken(r), WaitToken: m.director.waitToken(r), Nodes: m.director.activeNodes(r), Budget: r.Budget, Providers: strings.Join(providers, " + "), CloudNodes: count, UploadFrame: upload, UploadEnd: r.UploadEnd(), ID: r.ID, Title: scrub(r.Title), Created: r.Created, Steps: len(r.Steps), Done: r.Completed(), CacheHits: r.CacheHits(), State: state, Image: r.Image != "", Video: r.Video != ""})
	}
	return plans
}

// The single-use transition is durable before acknowledging the phone.
// No fields from the caller can alter the reviewed graph or its models.
func (m *Model) launchFromDevice(dev *link.Device, id string, cloudApproved bool) error {
	i := m.director.index(id)
	if i < 0 {
		return changed
	}
	r := &m.director.Tasks[i]
	if dev == nil || m.deviceFor(*r) != dev || r.State != workflow.Waiting || !r.Due.IsZero() || cloudApproved != r.CloudApproved || !m.cloud.client.Ready(*r) {
		return changed
	}
	r.Due = time.Now()
	if !m.saveDirector() {
		r.Due = time.Time{}
		return changed
	}
	m.wakeDirector()
	return nil
}

func collectDelivery(dir *os.Root, r workflow.Routine) ([]studioContent, error) {
	results := make([]studioContent, len(r.Steps))
	for i, node := range r.Steps {
		b, err := workflow.Read(dir, node.Output)
		if err != nil {
			return nil, err
		}
		results[i] = describeStudio(b)
		if results[i].Digest != node.Digest {
			return nil, workflow.ErrOutput
		}
	}
	return results, nil
}

func (m *Model) deliverRoutine(dev *link.Device, r workflow.Routine, results []studioContent) error {
	s := m.studioFor(dev)
	if s == nil || len(results) != len(r.Steps) {
		return workflow.ErrStore
	}
	// Build the complete inbox off to the side, then publish it atomically.
	draft := deviceStudio{items: s.items}
	for i, node := range r.Steps {
		// A cache hit may already be in this grant's inbox. Keep its
		// opaque ID so existing canvas references remain usable.
		var previous string
		for _, item := range draft.items {
			if item.Name == node.Output && item.Output.Digest == node.Digest {
				previous = item.Output.ID
				break
			}
		}
		if err := draft.add(node.Output, results[i], ""); err != nil {
			return err
		}
		if previous != "" {
			draft.items[0].Output.ID = previous
		}
	}
	for i, node := range r.Steps {
		if draft.items[len(results)-1-i].Name != node.Output {
			return workflow.ErrStore
		}
	}
	return s.save(draft.items)
}

// Re-approval resumes the same reviewed graph. Finished nodes and receipts
// remain attached. A device can renew only its own paused task, once.
func (m *Model) raiseCloudBudget(dev *link.Device, id string, count int) error {
	d := &m.director
	i := d.index(id)
	if i < 0 || d.active == id || m.resident.shuttingDown {
		return changed
	}
	r := &d.Tasks[i]
	if dev != nil && (!dev.CanReceiveDraft() || m.deviceFor(*r) != dev) {
		return changed
	}
	_, total, _ := r.CloudNodes()
	if !r.CloudApproved || r.State != workflow.Paused || !r.Budget.Enabled || !r.Budget.Blocked || r.HasUnconfirmed() || total != count || !m.cloud.client.Ready(*r) {
		return changed
	}
	old := *r
	r.Budget = workflow.CloudBudget{Enabled: true, Limit: count}
	r.State, r.Due = workflow.Waiting, time.Now()
	if !m.saveDirector() {
		*r = old
		return changed
	}
	d.problem = ""
	m.wakeDirector()
	return nil
}
