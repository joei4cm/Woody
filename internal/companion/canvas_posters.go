package companion

import (
	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/workflow"
)

// A phone can see the same node ID on multiple boards. Obtain the current
// authorization first; neither stale history nor the studio inbox is a tile.
func (h *host) posterItem(id int) (resultScope, link.Output) {
	scope, entry, ok := h.resultEntry(id)
	if !ok || (!entry.Hit && !entry.PreviousMatch) || len(entry.Results) == 0 {
		return resultScope{}, link.Output{}
	}
	out := entry.Results[0]
	if !out.Valid() || out.Format != "png" && out.Format != "mp4" {
		return resultScope{}, link.Output{}
	}
	return scope, out
}

type phonePosters struct {
	m       *Model
	h       *host
	visible map[int]link.Output
}

func (m *Model) phonePosters(h *host, g *workflow.Canvas) *phonePosters {
	if m.suspended || m.selected != h || !fullAccess(h) || h.view.Work.Studio == nil || !h.view.Work.Studio.NodePosters {
		h.studio.posters.Limit(nil)
		return nil
	}
	items := map[int]link.Output{}
	active := map[int]string{}
	for _, n := range g.Nodes {
		if _, item := h.posterItem(n.ID); item.ID != "" {
			items[n.ID] = item
			active[n.ID] = item.Digest
		}
	}
	h.studio.posters.Limit(active)
	if len(items) == 0 {
		return nil
	}
	return &phonePosters{m, h, items}
}

func (p *phonePosters) image(id int, fetch bool) *ui.Bitmap {
	if p == nil {
		return nil
	}
	item, ok := p.visible[id]
	if !ok {
		return nil
	}
	m, h := p.m, p.h
	s := &h.studio
	if !fetch || s.transfer != nil || s.results != nil || h.client.ActiveEndpoint() == "" {
		return s.posters.Picture(id, item.Digest)
	}
	ctx, req := s.posters.Start(id, item.Digest)
	if req == nil {
		return s.posters.Picture(id, item.Digest)
	}
	scope, _ := h.posterItem(id)
	client := h.client
	go func() {
		data, _ := client.FetchPoster(ctx, item)
		img := assets.PosterBitmap(data)
		m.mu.Lock()
		defer m.mu.Unlock()
		active, now := h.posterItem(id)
		valid := !m.suspended && m.selected == h && active == scope && now == item
		s.posters.Finish(req, img, valid)
		if valid {
			m.refresh()
		}
	}()
	return nil
}
func (p *phonePosters) open(id int) {
	m, h := p.m, p.h
	if _, item := h.posterItem(id); item.ID == "" || p.visible[id] != item {
		return
	}
	m.inspectResult(h, id)
	// This tap explicitly requests a motion preview, never an original video.
	if r := h.studio.results; r != nil && r.scope.node == id && r.selected.Format == "mp4" && h.client.ActiveEndpoint() != "" {
		m.chooseResult(h, r, r.selected, true)
	}
}
