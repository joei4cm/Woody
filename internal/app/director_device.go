package app

import (
	"crypto/sha256"
	"fmt"
	"os"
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

func (m *Model) devicePlans(dev *link.Device) []link.Launch {
	var plans []link.Launch
	for _, r := range m.director.Tasks {
		if r.State == workflow.Finished || m.deviceFor(r) != dev {
			continue
		}
		state := r.State
		if state == workflow.Waiting && !r.Due.IsZero() {
			state = "queued"
		}
		plans = append(plans, link.Launch{ID: r.ID, Title: scrub(r.Title), Created: r.Created, Steps: len(r.Steps), Done: r.Cursor(), State: state, Image: r.Image != "", Video: r.Video != ""})
	}
	return plans
}

// The single-use transition is durable before acknowledging the phone.
// No fields from the caller can alter the reviewed graph or its models.
func (m *Model) launchFromDevice(dev *link.Device, id string) error {
	i := m.director.index(id)
	if i < 0 {
		return changed
	}
	r := &m.director.Tasks[i]
	if dev == nil || m.deviceFor(*r) != dev || r.State != workflow.Waiting || !r.Due.IsZero() {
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
		if err := draft.add(node.Output, results[i], ""); err != nil {
			return err
		}
	}
	for i, node := range r.Steps {
		if draft.items[len(results)-1-i].Name != node.Output {
			return workflow.ErrStore
		}
	}
	return s.save(draft.items)
}
