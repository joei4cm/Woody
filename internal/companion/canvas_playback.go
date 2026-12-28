package companion

import (
	"context"
	"fmt"
	"time"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/workflow"
)

func (m *Model) cutPreview(h *host, g *workflow.Canvas) *assets.TimelinePreview {
	room := ""
	if l := h.studio.activeLive(); l != nil {
		room = l.current.ID
	}
	return &assets.TimelinePreview{Scope: fmt.Sprintf("%p/%s/%d", h, room, g.Selected), Aspect: g.Aspect, Source: func(id int) assets.CutSource {
		var out assets.CutSource
		if m.suspended || m.selected != h || h.studio.results != nil || h.studio.transfer != nil {
			return out
		}
		_, item := h.posterItem(id)
		if item.ID == "" || item.Format != "mp4" {
			return out
		}
		if img := h.studio.posters.Picture(id, item.Digest); img != nil {
			out.Still = img
		}
		client := h.client
		if client.ActiveEndpoint() == "" {
			return out
		}
		out.Digest = item.Digest
		out.Load = func(ctx context.Context) ([]byte, error) {
			// Other paired editors or a poster fetch may briefly occupy the
			// single host decoder. Never retry a revoked grant or download MP4.
			for attempt := 0; ; attempt++ {
				m.mu.Lock()
				_, current := h.posterItem(id)
				valid := !m.suspended && m.selected == h && current == item
				m.mu.Unlock()
				if !valid || ctx.Err() != nil {
					return nil, link.ErrAccess
				}
				data, err := client.FetchPreview(ctx, item, true)
				if err != link.ErrConflict || attempt >= 2 {
					return data, err
				}
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(240 * time.Millisecond << attempt):
				}
			}
		}
		return out
	}}
}
