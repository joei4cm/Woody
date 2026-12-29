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
	return &assets.TimelinePreview{Monitor: &h.studio.activeCanvas().editor.monitor, Scope: fmt.Sprintf("%p/%s/%d", h, room, g.Selected), Aspect: g.Aspect, Session: &h.studio.sound, Sound: func(id int, v string) assets.SoundSource { return m.soundSource(h, id, v) }, Source: func(id int) assets.CutSource {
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

func (m *Model) soundSource(h *host, id int, voice string) assets.SoundSource {
	lookup := func() link.Output {
		if m.selected != h || m.suspended || !fullAccess(h) || h.view.Work.Studio == nil || !h.view.Work.Studio.AudioPreview || h.panel != "studio" || !h.studio.canvas.open || h.studio.results != nil || h.studio.transfer != nil {
			return link.Output{}
		}
		if voice != "" {
			// A shared WAV has its own grant and can accompany a placeholder.
			if l := h.studio.activeLive(); l != nil && (l.offline || l.readFirst) {
				return link.Output{}
			}
			for _, o := range h.view.Work.Studio.Materials {
				if o.ID == voice && o.Format == "wav" {
					return o
				}
			}
		} else if _, o := h.posterItem(id); o.Format == "mp4" {
			return o
		}
		return link.Output{}
	}
	item := lookup()
	if !item.Valid() || h.client.ActiveEndpoint() == "" {
		return assets.SoundSource{}
	}
	client := h.client
	return assets.SoundSource{Key: item.ID + "/" + item.Digest, Load: func(ctx context.Context, w workflow.AudioWindow) ([]byte, error) {
		m.mu.Lock()
		valid := lookup() == item
		m.mu.Unlock()
		if !valid || ctx.Err() != nil {
			return nil, link.ErrAccess
		}
		return client.FetchAudio(ctx, item, w)
	}}
}
