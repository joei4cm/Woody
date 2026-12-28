package app

import (
	"maps"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/workflow"
)

type desktopPosters struct {
	assets.NodePosters
	epoch              uint64
	room, project, run string
	graph              workflow.Canvas
	refs               map[int]workflow.Reference
	files              map[int]workflow.Step
}

func (m *Model) preparePosters(active bool) {
	d := &m.director
	cache := &d.posters
	if !active && (d.cache.Empty() || d.nodeCount() == 0) {
		cache.reset()
		return
	}
	var room string
	if d.live != nil {
		room = d.live.room
	}
	var files map[int]workflow.Step
	if active {
		i := d.index(d.active)
		if i < 0 {
			return
		}
		files = map[int]workflow.Step{}
		for j, n := range d.Tasks[i].Steps {
			if n.Output != "" && (n.Tool == "shot" || n.Tool == "video" || n.Tool == "join") {
				files[j+1] = workflow.Step{Output: n.Output, Digest: n.Digest}
			}
		}
		cache.run = d.active
	} else {
		g, refs, err := m.desktopCanvas()
		if err != nil {
			cache.reset()
			return
		}
		if cache.run == "" && cache.epoch == d.cacheEpoch && cache.project == m.repoPath && cache.room == room && workflow.EqualRenderInputs(g, cache.graph) && maps.Equal(cache.refs, refs) {
			return
		}
		cache.epoch, cache.project, cache.room, cache.run, cache.graph, cache.refs = d.cacheEpoch, m.repoPath, room, "", g, refs
		files = map[int]workflow.Step{}
		r := m.cacheDraft(g, room, "", func(i int) workflow.Reference { return refs[i] })
		for i, entry := range m.canvasCache(r).Preview(r) {
			n := g.Nodes[i]
			if (entry.Hit || entry.PreviousMatch) && len(entry.History) > 0 && (n.Tool == "shot" || n.Tool == "video" || n.Tool == "join") {
				first := entry.History[0]
				files[n.ID] = workflow.Step{Output: first.Name, Digest: first.Digest}
			}
		}
	}
	current := map[int]string{}
	for id, f := range files {
		current[id] = f.Digest
	}
	cache.Limit(current)
	cache.files = files
}
func (s *desktopPosters) reset() {
	s.Pause()
	*s = desktopPosters{}
}
func (m *Model) poster(id int, fetch bool) *ui.Bitmap {
	d := &m.director
	p := &d.posters
	file, ok := p.files[id]
	if !ok {
		return nil
	}
	if !fetch || m.resident.shuttingDown {
		return p.Picture(id, file.Digest)
	}
	ctx, req := p.Start(id, file.Digest)
	if req == nil {
		return p.Picture(id, file.Digest)
	}
	dir, err := m.outputRoot(false)
	if err != nil {
		p.Finish(req, nil, true)
		return nil
	}
	epoch, run, room, project := p.epoch, p.run, p.room, m.repoPath
	go func() {
		data, err := workflow.Poster(ctx, dir, file)
		img := assets.PosterBitmap(data)
		invalid := ""
		if err == workflow.ErrOutput && ctx.Err() == nil {
			invalid = nodeResultInvalidation(dir, file)
		}
		dir.Close()
		m.mu.Lock()
		defer m.mu.Unlock()
		same := !m.resident.shuttingDown && m.creative.open && m.repoPath == project && p.run == run && p.files[id].Digest == file.Digest
		if same && run == "" {
			same = epoch == d.cacheEpoch && (room == "" && d.live == nil || d.live != nil && d.live.room == room)
		} else if same {
			same = d.active == run
		}
		p.Finish(req, img, same)
		if same && invalid != "" && d.cache.Invalidate(file.Output, invalid) {
			m.saveNodeCache()
		}
		if same {
			m.poke()
		}
	}()
	return nil
}
