package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"woody/internal/link"
	"woody/internal/redact"
	"woody/internal/workflow"
)

func canvasAssets(names []string) []string {
	var out []string
	for _, name := range names {
		if name != "" && len(name) < 512 && scrub(name) == name {
			out = append(out, name)
		}
		if len(out) == 64 {
			break
		}
	}
	return out
}

// Frame IDs are opaque and grant-local. Host filenames, authorizations,
// schedules, and receipts never form part of the editable document.
func (s *deviceStudio) canvasReference(id string) (workflow.Reference, bool) {
	item := s.canvasItem(id)
	ref := workflow.Reference{Name: item.Name, Digest: item.Output.Digest}
	return ref, item.Output.Format == "png" && ref.Valid()
}

func (s *deviceStudio) acceptsCanvas(g workflow.Canvas) bool {
	if !g.ValidDraft() {
		return false
	}
	b, err := json.Marshal(g)
	if err != nil || len(b) > 220<<10 {
		return false
	}
	safe := redact.Environment()
	if safe.String(g.Image) != g.Image {
		return false
	}
	for _, n := range g.Nodes {
		if !n.Sampling.Continuity.Safe(safe.String) {
			return false
		}
		for _, v := range []string{n.Text, n.Model, n.Sampling.LoRA, n.Sampling.Control, n.Sampling.Negative} {
			if safe.String(v) != v {
				return false
			}
		}
		if n.Frame != "" {
			if _, ok := s.canvasReference(n.Frame); !ok {
				return false
			}
		}
	}
	return true
}

func (s *deviceStudio) storeCanvas(next link.CanvasSlot) error {
	return s.commitCanvas(next, s.incoming)
}
func (s *deviceStudio) commitCanvas(next link.CanvasSlot, incoming *canvasInvitation) error {
	if s.canvasStore != nil && s.canvasStore.Save(canvasState{next, incoming}) != nil {
		return workflow.ErrStore
	}
	s.canvas, s.incoming = next, incoming
	return nil
}

func (s *deviceStudio) publishCanvas(base string, g workflow.Canvas) error {
	if s.canvas.Version != base || !s.acceptsCanvas(g) {
		return changed
	}
	return s.storeCanvas(link.CanvasSlot{Version: rand.Text(), Graph: g.Clone()})
}

// Save and run are separate receipt-protected operations. A run refers to
// one immutable saved revision. Nothing on the wire can select a local
// path, another recipient or a privileged desktop trigger.
func (m *Model) canvasAction(dev *link.Device, s *deviceStudio, o link.Operation) error {
	if !dev.CanReceiveDraft() || !o.Confirmed || m.repoPath == "" || m.opening {
		return changed
	}
	// Keep a distinct operation for partial runs. A host that does not
	// understand the target must never interpret a branch as a full run.
	// Capped requests have distinct modes so older hosts fail closed.
	if strings.HasPrefix(o.Mode, "canvas-trial-") {
		o.Mode = "canvas-" + strings.TrimPrefix(o.Mode, "canvas-trial-")
		if o.Audition.Node <= 0 || o.Mode != "canvas-run" && o.Mode != "canvas-live-run" && o.Mode != "canvas-live-partial" {
			return changed
		}
	} else if o.Audition != (workflow.TrialChoice{}) {
		return changed
	}
	capped := strings.HasPrefix(o.Mode, "canvas-capped-")
	if capped {
		o.Mode = "canvas-" + strings.TrimPrefix(o.Mode, "canvas-capped-")
		if o.Mode != "canvas-run" && o.Mode != "canvas-live-run" && o.Mode != "canvas-live-partial" {
			return changed
		}
	} else if o.CloudLimit != 0 {
		return changed
	}
	partial := o.Mode == "canvas-live-partial"
	if strings.HasPrefix(o.Mode, "canvas-live-") && o.Mode != "canvas-live-run" && !partial {
		return m.manageBoard(dev, o)
	}
	if partial && o.CanvasNode <= 0 || !partial && o.CanvasNode != 0 {
		return changed
	}
	if o.Mode == "canvas-share" || o.Mode == "canvas-accept" || o.Mode == "canvas-decline" {
		return m.routeCanvas(dev, s, o)
	}
	if o.Mode == "canvas-save" {
		if o.Canvas == nil || o.Canvas.Submitted {
			return changed
		}
		return s.publishCanvas(o.Canvas.Version, o.Canvas.Graph)
	}
	slot := s.canvas
	live := o.Mode == "canvas-live-run" || partial
	source := s
	store := s.storeCanvas
	taskID := slot.Version
	if live {
		r := m.liveByID(o.Peer)
		if !r.allows(m.liveGrant(dev)) || o.Target != r.Version || o.Canvas != nil {
			return changed
		}
		source = &deviceStudio{items: r.Images}
		slot = link.CanvasSlot{Version: r.Version, Graph: r.Graph, Submitted: m.partialSubmitted(r.ID, r.Version, o.CanvasNode)}
		taskID = r.Version
		if partial {
			// Rebuild from the authorized revision, never from mobile preview data.
			branch, err := r.Graph.Subgraph(o.CanvasNode)
			if err != nil {
				return changed
			}
			slot.Graph = branch
			taskID = partialTaskID(r.ID, r.Version, o.CanvasNode)
		}
		store = func(v link.CanvasSlot) error {
			return m.markPartialSubmitted(o.Peer, v.Version, o.CanvasNode, v.Submitted)
		}
	}
	if !live && o.Mode != "canvas-run" || o.Canvas != nil || o.Target == "" || o.Target != slot.Version || slot.Submitted || !source.acceptsCanvas(slot.Graph) {
		return changed
	}
	r, _, err := slot.Graph.Compile()
	if err != nil || !m.audioReady(r) || len(r.Steps) > studioLimit {
		return changed
	}
	_, cloudCount, _ := r.CloudNodes()
	if o.CloudApproved != (cloudCount > 0) || !m.cloud.client.Ready(r) {
		return changed
	}
	r.CloudApproved = o.CloudApproved
	if capped {
		r.Budget = workflow.CloudBudget{Enabled: true, Limit: o.CloudLimit}
		if !r.Budget.Valid(cloudCount) {
			return changed
		}
	}
	models := m.canvasModels(s.models)
	if r.Image != "" && !slices.Contains(models, r.Image) {
		return changed
	}
	for i, n := range r.Steps {
		if n.Tool == "video" && !slices.Contains(models, n.Model) || n.Sampling.LoRA != "" && !slices.Contains(s.loras, n.Sampling.LoRA) || n.Sampling.Control != "" && !slices.Contains(s.controls, n.Sampling.Control) {
			return changed
		}
		if n.Sampling.UsesFrame() {
			ref, ok := source.canvasReference(slot.Graph.Nodes[i].Frame)
			if !ok {
				return changed
			}
			r.Steps[i].Reference = ref
		}
	}
	scope := m.canvasScope("", m.liveGrant(dev))
	if live {
		scope = m.canvasScope(o.Peer, "")
	}
	bindDeviceCache(&r, slot.Graph, scope)
	r.CacheOwner = r.CacheScope
	if live {
		r.CacheOwner = m.boardOwner(o.Peer)
	}
	m.loadDirector()
	d := &m.director
	if d.blocked || len(d.Tasks) >= 24 || d.index(taskID) >= 0 || m.resident.shuttingDown {
		return changed
	}
	r.ID, r.Created, r.Trigger, r.State = taskID, time.Now(), "device", workflow.Waiting
	r.Due, r.Project, r.Recipient, r.Label = r.Created, m.repoPath, planRecipient(dev), deviceLabel(dev)
	if r.Recipient == "" {
		// Expiring grants can run only while their exact device is present.
		// The random alias is deliberately not recoverable after a restart.
		if s.temporaryRecipient == "" {
			s.temporaryRecipient = fmt.Sprintf("%x", sha256.Sum256([]byte(rand.Text())))
		}
		r.Recipient = s.temporaryRecipient
	}
	if m.deviceFor(r) != dev {
		return changed
	}
	// Fail closed if power is lost between these writes. Never launch a
	// second paid job by replaying an ambiguous confirmation.
	grant, problem := m.prepareTrial(&r, o.Audition, m.selectedID)
	if problem != nil {
		return changed
	}
	next := slot
	next.Submitted = true
	if err := store(next); err != nil {
		return err
	}
	d.Tasks = append([]workflow.Routine{r}, d.Tasks...)
	if !m.saveDirector() {
		d.Tasks = d.Tasks[1:]
		if err := store(slot); err != nil {
			return err
		}
		return changed
	}
	d.rememberJudge(r.ID, grant)
	m.wakeDirector()
	return nil
}
