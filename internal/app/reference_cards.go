package app

import (
	"crypto/rand"
	"slices"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/redact"
	"woody/internal/workflow"
)

func validReferences(item studioEntry) bool {
	if len(item.References) == 0 {
		return true
	}
	if item.Output.Format != "png" || len(item.References) > 2 {
		return false
	}
	for i, r := range item.References {
		if r.ID != item.Output.ID || !r.Valid() || i > 0 && item.References[0].Scene == r.Scene {
			return false
		}
	}
	return true
}

func (a *materialCollection) references() []link.ReferenceCard {
	var cards []link.ReferenceCard
	safe := redact.Environment()
	for _, item := range a.entries {
		for _, r := range item.References {
			if (workflow.Continuity{Character: r.Card}).Safe(safe.String) {
				cards = append(cards, r)
			}
		}
	}
	return cards
}

// One character and one scene may be pinned per PNG. Publication is
// create-only, withdrawal compares the original card and its revision.
// Both live in the album index, so withdrawing a PNG retires its cards too.
func (m *Model) editReference(r link.ReferenceCard, remove bool) error {
	a := m.materialLibrary()
	if a.blocked {
		return changed
	}
	i := slices.IndexFunc(a.entries, func(v studioEntry) bool { return v.Output.ID == r.ID && v.Output.Format == "png" })
	if i < 0 {
		return changed
	}
	next := slices.Clone(a.entries)
	cards := slices.Clone(next[i].References)
	j := slices.IndexFunc(cards, func(v link.ReferenceCard) bool { return v.Scene == r.Scene })
	if remove {
		if j < 0 || cards[j] != r {
			return changed
		}
		cards = slices.Delete(cards, j, j+1)
	} else {
		if j >= 0 || r.Revision != "" || !(workflow.Continuity{Character: r.Card}).Safe(redact.Environment().String) {
			return changed
		}
		r.Revision = rand.Text()
		if !r.Valid() {
			return changed
		}
		cards = append(cards, r)
	}
	next[i].References = cards
	return m.commitMaterials(next)
}

func (m *Model) cueLibrary() assets.CueLibrary {
	a := m.materialLibrary()
	if a.blocked {
		return assets.CueLibrary{}
	}
	return assets.CueLibrary{Items: a.outputs(), Cards: a.references(), Album: &m.director.album, Load: m.viewMaterial, Busy: m.creative.cancel != nil, Edit: func(r link.ReferenceCard, remove bool) bool { return m.editReference(r, remove) == nil }}
}

// One desktop undo spans every shot edited by Apply. Stable IDs survive
// reordering. A later brush stroke or collaborator update invalidates the
// entire revert rather than silently replacing part of a newer edit.
type referenceChange struct {
	before nodeSettings
	after  workflow.Sampling
	source workflow.Reference
}

func (d *personalDirector) undoReference(restore bool) bool {
	if len(d.cardRestore) == 0 {
		return false
	}
	for id, v := range d.cardRestore {
		i := slices.Index(d.canvasIDs[:firstClip], id)
		if i < 0 || i >= len(d.proposal.Steps) || d.sample[i].Sampling != v.after || d.sample[i].reference != v.source {
			return false
		}
	}
	if restore {
		for id, v := range d.cardRestore {
			i := slices.Index(d.canvasIDs[:firstClip], id)
			n := &d.sample[i]
			old := v.before
			n.Continuity, n.Mask, n.Denoise = old.Continuity, old.Mask, old.Denoise
			n.reference, n.refPreview, n.loading = old.reference, old.refPreview, nil
			n.undo, n.redo = old.undo, old.redo
		}
		d.cardRestore = nil
	}
	return true
}
