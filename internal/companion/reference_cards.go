package companion

import (
	"woody/internal/app/assets"
	"woody/internal/link"
)

func (m *Model) cueLibrary(h *host, v *link.StudioView) assets.CueLibrary {
	if !fullAccess(h) || v == nil || !v.ReferenceSupport {
		return assets.CueLibrary{}
	}
	s := &h.studio
	return assets.CueLibrary{Items: v.Materials, Cards: v.References, Album: &s.album, Busy: h.busy || h.outstanding != nil || v.Active != "" || s.transfer != nil, Load: func(o link.Output) {
		s.album.Select(o)
		m.fetchOutput(h, o, true)
		s.album.Pending = s.transfer != nil
	}, Edit: func(r link.ReferenceCard, remove bool) bool {
		mode := "material-card"
		if remove {
			mode = "material-unpin-card"
		}
		m.studioSend(h, link.Operation{Mode: mode, Target: r.ID, Reference: &r})
		return h.outstanding != nil
	}}
}
