package app

import (
	"context"
	"encoding/json"
	"time"

	"woody/internal/agent"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// The deterministic diagnosis belongs to the journal. An optional second
// opinion is scoped to the initiating UI and expires with the failure.
type creativeReview struct {
	device            *link.Device
	incident          string
	cancel            context.CancelFunc
	advice            string
	failed, suggested bool
}

func (a *creativeReview) stop() {
	if a.cancel != nil {
		a.cancel()
	}
	*a = creativeReview{}
}

func hasIncident(r workflow.Routine) bool {
	return (r.State == workflow.Failed || r.State == workflow.Paused || r.State == workflow.Uncertain) && !r.Budget.Blocked && r.Incident.Valid(len(r.Steps))
}

func (m *Model) repairStatus(r workflow.Routine, dev *link.Device) link.Repair {
	if !hasIncident(r) {
		return link.Repair{}
	}
	out := link.Repair{Incident: r.Incident, Remedy: r.Remedy()}
	a := &m.director.repair
	if a.device == dev && a.incident == r.Incident.ID {
		out.Checking = a.cancel != nil
		out.Advice = a.advice
		out.Suggested = a.suggested && out.Remedy.Kind != ""
		out.Unavailable = a.failed
	}
	return out
}

func (m *Model) reviewRun(dev *link.Device, id, incident, member, language string) error {
	d := &m.director
	i := d.index(id)
	if i < 0 || d.repair.cancel != nil || m.resident.shuttingDown || member == "" || member == "fake" {
		return changed
	}
	r := d.Tasks[i]
	if !hasIncident(r) || r.Incident.ID != incident {
		return changed
	}
	if dev != nil {
		if !dev.CanReceiveDraft() || m.deviceFor(r) != dev || member != m.selectedID {
			return changed
		}
	} else if member != d.member {
		return changed
	}
	sp, ok := m.readSpeaker(member)
	if !ok || sp.cli == "fake" {
		return changed
	}
	// Do not marshal Routine, Incident.ID, raw API messages or a user-defined
	// model name. Even a device-supplied locale is normalized to an allowlist.
	facts := struct {
		Candidate        string `json:",omitempty"`
		Language         string
		Completed, Total int
		Uncertain        bool
		Findings         []workflow.Finding
	}{Candidate: r.Remedy().Kind, Language: locale.Tag(language), Completed: r.Completed(), Total: len(r.Steps), Uncertain: r.State == workflow.Uncertain}
	for _, f := range r.Incident.Findings {
		if f.Valid(len(r.Steps)) {
			facts.Findings = append(facts.Findings, f)
		}
	}
	body, err := json.Marshal(facts)
	if err != nil {
		return changed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	d.repair = creativeReview{device: dev, incident: incident, cancel: cancel}
	go func() {
		defer cancel()
		res, err := readReply(ctx, sp.cli, sp.bin, sp.cfg, agent.CreativeRepairPrompt, string(body), func(string) {})
		note, suggest, invalid := agent.ParseCreativeAdvice(res.Text)
		m.mu.Lock()
		a := &d.repair
		if a.incident == incident && a.device == dev {
			a.cancel = nil
			j := d.index(id)
			if j < 0 || d.Tasks[j].Incident.ID != incident || !hasIncident(d.Tasks[j]) || dev != nil && m.deviceFor(d.Tasks[j]) != dev {
				*a = creativeReview{}
			} else if ctx.Err() != nil || invalid != nil || err != nil || scrub(note) != note {
				a.failed = true
			} else {
				a.advice, a.suggested = note, suggest
			}
		}
		m.mu.Unlock()
		m.poke()
	}()
	return nil
}

// A recovery action is bound to a single failure, not just to a reusable
// routine ID. It never takes graph edits or changes the cloud allowance.
func (m *Model) retryRun(dev *link.Device, o link.Operation) error {
	d := &m.director
	i := d.index(o.Target)
	if i < 0 || d.active == o.Target || !dev.CanReceiveDraft() || m.resident.shuttingDown || !o.Confirmed {
		return changed
	}
	r := &d.Tasks[i]
	if m.deviceFor(*r) != dev || !hasIncident(*r) || o.OriginVersion != r.Incident.ID || o.CloudApproved != r.CloudApproved || !m.cloud.client.Ready(*r) || r.State == workflow.Uncertain && !o.AcceptRisk {
		return changed
	}
	old := *r
	r.State, r.Due, r.Incident = workflow.Waiting, time.Now(), workflow.Incident{}
	if !m.saveDirector() {
		*r = old
		return changed
	}
	delete(d.resumeTokens, r.ID)
	m.wakeDirector()
	return nil
}

// Approval grants one host-computed change to this run, never an arbitrary
// patch. Commit the new plan before allowing the scheduler to observe it.
func (m *Model) applyRemedy(dev *link.Device, o link.Operation) error {
	d := &m.director
	i := d.index(o.Target)
	if !o.Confirmed || o.CloudApproved || i < 0 || d.active == o.Target || m.resident.shuttingDown || d.blocked {
		return changed
	}
	r := d.Tasks[i]
	if !hasIncident(r) || r.State == workflow.Uncertain && !o.AcceptRisk || dev != nil && (!dev.CanReceiveDraft() || m.deviceFor(r) != dev) {
		return changed
	}
	if d.repair.incident == r.Incident.ID && d.repair.cancel != nil {
		return changed
	}
	next, err := r.WithRemedy(o.OriginVersion, o.Node)
	if err != nil {
		return changed
	}
	next.Due = time.Now()
	d.Tasks[i] = next
	if !m.saveDirector() {
		d.Tasks[i] = r
		return changed
	}
	if d.repair.incident == r.Incident.ID {
		d.repair.stop()
	}
	delete(d.resumeTokens, r.ID)
	d.problem, d.armed = "", ""
	m.wakeDirector()
	return nil
}
