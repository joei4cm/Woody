package app

import (
	"crypto/rand"
	"slices"

	"woody/internal/link"
	"woody/internal/workflow"
)

// Keep the current version and a single incoming offer together so that
// accepting and retiring the offer are one durable operation.
type canvasState struct {
	link.CanvasSlot
	Incoming *canvasInvitation
}

type canvasInvitation struct {
	Offer  link.CanvasOffer
	Frames []studioEntry
}

func (m *Model) canvasPeers(d *link.Device, s *deviceStudio, v *link.StudioView) {
	if s.incoming != nil {
		offer := s.incoming.Offer
		offer.Graph = offer.Graph.Clone()
		v.Incoming = &offer
	}
	if m.sharing.host == nil {
		return
	}
	for _, other := range m.sharing.host.Devices() {
		if other == d || !other.CanReceiveDraft() {
			continue
		}
		if dst := m.studioFor(other); dst != nil {
			v.CanvasPeers = append(v.CanvasPeers, link.CanvasPeer{ID: dst.peerID, Name: scrub(deviceLabel(other))})
		}
	}
}

func (m *Model) routeCanvas(d *link.Device, s *deviceStudio, o link.Operation) error {
	if o.Canvas != nil || o.Target == "" {
		return changed
	}
	if o.Mode == "canvas-share" {
		if o.Target != s.canvas.Version || len(s.canvas.Graph.Nodes) == 0 || !s.acceptsCanvas(s.canvas.Graph) || m.sharing.host == nil || o.Peer == "" {
			return changed
		}
		for _, dev := range m.sharing.host.Devices() {
			dst := m.sharing.studios[dev]
			if dev == d || dst == nil || dst.peerID != o.Peer || !dev.CanReceiveDraft() || dst.incoming != nil {
				continue
			}
			offer := &canvasInvitation{Offer: link.CanvasOffer{ID: rand.Text(), From: scrub(deviceLabel(d)), Graph: s.canvas.Graph.Clone()}}
			// Remap only the selected PNGs and never expose a source grant's
			// identifiers. The offer is inert until explicitly accepted.
			refs := map[string]string{}
			for i, n := range offer.Offer.Graph.Nodes {
				if n.Frame == "" {
					continue
				}
				if refs[n.Frame] == "" {
					entry := s.canvasItem(n.Frame)
					entry.Output.ID = rand.Text()
					refs[n.Frame] = entry.Output.ID
					offer.Frames = append(offer.Frames, entry)
				}
				offer.Offer.Graph.Nodes[i].Frame = refs[n.Frame]
			}
			return dst.commitCanvas(dst.canvas, offer)
		}
		return changed
	}
	offer := s.incoming
	if offer == nil || offer.Offer.ID != o.Target {
		return changed
	}
	if o.Mode == "canvas-decline" {
		return s.commitCanvas(s.canvas, nil)
	}
	if o.Mode != "canvas-accept" || s.canvas.Version != o.Peer {
		return changed
	}
	// Retain live jobs and the receiver's existing rows. Never evict a
	// locally pending job or reuse an ID across devices.
	draft := &deviceStudio{items: slices.Clone(s.items)}
	g := offer.Offer.Graph.Clone()
	for _, entry := range offer.Frames {
		if err := draft.add(entry.Name, studioContent{Artifact: link.Artifact{Digest: entry.Output.Digest, Size: entry.Output.Size}, blocks: entry.Blocks}, ""); err != nil {
			return err
		}
		for i, n := range g.Nodes {
			if n.Frame == entry.Output.ID {
				g.Nodes[i].Frame = draft.items[0].Output.ID
			}
		}
	}
	if !draft.acceptsCanvas(g) {
		return changed
	}
	if len(offer.Frames) > 0 && s.save(draft.items) != nil {
		return workflow.ErrStore
	}
	return s.commitCanvas(link.CanvasSlot{Version: rand.Text(), Graph: g}, nil)
}
