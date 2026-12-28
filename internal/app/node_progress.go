package app

import (
	"crypto/rand"
	"slices"
	"time"

	"woody/internal/link"
	"woody/internal/workflow"
)

// A new trial pair can finish in either order. Keep each meter independent
// of the optional preview, which belongs to just one local receipt.
type nodeMeters [2*workflow.MaxIdeas + 1]link.NodeProgress

func (d *personalDirector) activeNodes(r workflow.Routine) (live [2]link.NodeProgress) {
	if d.active == "" || d.active != r.ID || r.State != workflow.Running {
		return live
	}
	k := 0
	for i, p := range d.gpu.meters {
		if !p.Valid(len(r.Steps)) || r.Steps[i].Output != "" {
			continue
		}
		live[k] = p
		k++
		if k == len(live) {
			break
		}
	}
	return live
}

func (q *gpuQueue) progress(r workflow.Routine, p workflow.Progress) (link.NodeProgress, bool) {
	i := p.Ordinal - 1
	if p.Ordinal == 0 && p.ID != "" {
		// Plain Live consumers have only a receipt.
		i = slices.IndexFunc(r.Steps, func(s workflow.Step) bool {
			return s.Pending != nil && s.Pending.ID == p.ID && !workflow.IsCloud(s.Model) && (s.Tool != "shot" || !workflow.IsCloud(r.Image))
		})
	}
	if i < 0 || i >= len(r.Steps) || i >= len(q.meters) || r.Steps[i].Output != "" {
		return link.NodeProgress{}, false
	}
	s := r.Steps[i]
	model := s.Model
	if s.Tool == "shot" {
		model = r.Image
	}
	provider := workflow.CloudProvider(model)
	if provider == "" {
		provider = "ComfyUI"
	}
	if s.Tool == "join" {
		provider = "FFmpeg"
	}
	if p.ID != "" && (s.Pending == nil || s.Pending.ID != p.ID || provider != "ComfyUI") {
		return link.NodeProgress{}, false
	}
	if p.Stage == "" {
		if p.ID == "" {
			return link.NodeProgress{}, false
		}
		p.Stage = workflow.StageWait
		if p.Total > 0 {
			p.Stage = workflow.StageSample
		}
	}
	n := link.NodeProgress{Ordinal: i + 1, Tool: s.Tool, Provider: provider, Stage: p.Stage, Value: p.Value, Total: p.Total}
	if !n.Valid(len(r.Steps)) || q.meters[i].Stage == workflow.StageReceive {
		return link.NodeProgress{}, false
	}
	// Preview frames may lack counts before the first sampler message.
	if p.Stage == workflow.StageWait && q.meters[i].Stage == workflow.StageGenerate {
		n = q.meters[i]
	}
	q.meters[i] = n
	return n, true
}

// An execution-scoped capability prevents a delayed stop from affecting a
// later retry. Stop waiting only once all current submissions have receipts.
// A provider may keep running; no cancellation or refund is implied.
func (d *personalDirector) waitToken(r workflow.Routine) string {
	if d.active != r.ID || d.cancel == nil || r.State != workflow.Running || r.HasUnconfirmed() {
		return ""
	}
	i := r.Cursor()
	if i >= len(r.Steps) || r.Steps[i].Pending == nil {
		return ""
	}
	for _, n := range d.activeNodes(r) {
		if n.Ordinal != 0 && r.Steps[n.Ordinal-1].Pending == nil {
			return ""
		}
	}
	return d.stopWait
}

func (m *Model) stopDeviceWait(dev *link.Device, token string) error {
	d := &m.director
	i := d.index(d.active)
	if token == "" || i < 0 || !dev.CanReceiveDraft() || d.owner != dev ||
		m.deviceFor(d.Tasks[i]) != dev || d.waitToken(d.Tasks[i]) != token {
		return changed
	}
	d.stopWait = ""
	d.cancel()
	return nil
}

func (d *personalDirector) resumeWaitToken(r workflow.Routine) string {
	i := r.Cursor()
	if r.State != workflow.Paused || r.Budget.Blocked || r.HasUnconfirmed() || i >= len(r.Steps) || r.Steps[i].Pending == nil {
		return ""
	}
	if d.resumeTokens == nil {
		d.resumeTokens = make(map[string]string)
	}
	if d.resumeTokens[r.ID] == "" {
		for id := range d.resumeTokens {
			if d.index(id) < 0 {
				delete(d.resumeTokens, id)
			}
		}
		d.resumeTokens[r.ID] = rand.Text()
	}
	return d.resumeTokens[r.ID]
}

func (m *Model) resumeDeviceWait(dev *link.Device, o link.Operation) error {
	d := &m.director
	i := d.index(o.Target)
	if i < 0 || !dev.CanReceiveDraft() || o.OriginVersion == "" || m.resident.shuttingDown {
		return changed
	}
	r := &d.Tasks[i]
	if m.deviceFor(*r) != dev || r.CloudApproved != o.CloudApproved || !m.cloud.client.Ready(*r) || d.resumeWaitToken(*r) != o.OriginVersion {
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
