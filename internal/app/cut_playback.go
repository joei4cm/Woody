package app

import (
	"context"
	"fmt"

	"woody/internal/app/assets"
	"woody/internal/workflow"
)

// Reading a preview does not compile or submit the graph. Only stable source
// IDs with matching graph fingerprints are mapped to local output files.
func (m *Model) cutPreview() *assets.TimelinePreview {
	d := &m.director
	room := ""
	if d.live != nil {
		room = d.live.room
	}
	prepared := false
	return &assets.TimelinePreview{Scope: fmt.Sprintf("%s\x00%s/%d", m.repoPath, room, d.canvasIDs[cutNode]), Aspect: d.aspect, Source: func(slot int) assets.CutSource {
		var out assets.CutSource
		if !prepared {
			m.preparePosters(false)
			prepared = true
		}
		if slot <= 0 || slot > len(d.Clips) {
			return out
		}
		id := d.canvasIDs[firstClip+slot-1]
		p := &d.posters
		file, ok := p.files[id]
		if !ok || file.Digest == "" {
			return out
		}
		out.Digest = file.Digest
		if img := p.Picture(id, file.Digest); img != nil {
			out.Still = img
		}
		project, epoch := m.repoPath, d.cacheEpoch
		out.Load = func(ctx context.Context) ([]byte, error) {
			m.mu.Lock()
			if ctx.Err() != nil || m.resident.shuttingDown || !m.creative.open || project != m.repoPath || epoch != d.cacheEpoch || p.room != room || p.files[id].Digest != file.Digest {
				m.mu.Unlock()
				return nil, workflow.ErrOutput
			}
			dir, err := m.outputRoot(false)
			m.mu.Unlock()
			if err != nil {
				return nil, err
			}
			defer dir.Close()
			return workflow.MotionPreview(ctx, dir, file)
		}
		return out
	}}
}
