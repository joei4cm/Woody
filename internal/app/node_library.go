package app

import (
	"context"
	"path/filepath"
	"strings"

	"woody/internal/link"
	"woody/internal/workflow"
)

func cacheReason(code string) string {
	switch code {
	case "hit":
		return "可复用"
	case "prompt":
		return "提示词已变化"
	case "upstream":
		return "上游输入已变化"
	case "model":
		return "模型或权重已变化"
	case "parameters":
		return "参数已变化"
	case "reference":
		return "参考图已变化"
	case "missing":
		return "产物已移除"
	case "changed":
		return "产物校验失败"
	case "unverified":
		return "无法核验模型版本"
	case "disabled":
		return "此节点不使用缓存"
	default:
		return "暂无结果"
	}
}

// Return only bounded, authorized results. The host retains block checksums
// and internal filenames. Output IDs cannot be used as editable frame IDs.
func nodeView(owner, namespace string, result workflow.CacheResult) (link.NodeCache, []studioEntry) {
	view := link.NodeCache{Hit: result.Hit, PreviousMatch: result.PreviousMatch, Shared: result.Hit && result.Owner != "" && owner != result.Owner, Bytes: result.Bytes, Reason: cacheReason(result.Reason)}
	if result.Hit && !view.Shared && len(result.History) > 0 {
		reason := result.History[0].Reason
		if reason != "" && reason != "cold" && reason != "hit" {
			view.LastReason = cacheReason(reason)
		}
	}
	var files []studioEntry
	for _, entry := range result.History {
		id := liveFrameID("node/"+namespace, workflow.Reference{Name: entry.Name, Digest: entry.Digest})
		out := link.Output{ID: id, Format: strings.TrimPrefix(filepath.Ext(entry.Name), "."), Size: int(entry.Bytes), Digest: entry.Digest, Created: entry.Created}
		if !out.Valid() {
			continue
		}
		files = append(files, studioEntry{Output: out, Name: entry.Name, Blocks: entry.Blocks})
		view.Results = append(view.Results, out)
	}
	return view, files
}

type nodeHandles struct {
	project, version, grant string
	epoch                   uint64
	files                   map[string]studioEntry
	nodes                   map[int]link.NodeCache
	hits                    []int
}

func (m *Model) deviceNodeCache(dev *link.Device, board string) nodeHandles {
	s := m.studioFor(dev)
	if s == nil || m.repoPath == "" || m.opening {
		return nodeHandles{}
	}
	grant := m.liveGrant(dev)
	if grant == "" {
		return nodeHandles{}
	}
	graph, version := s.canvas.Graph, s.canvas.Version
	source := s
	if board != "" {
		room := m.liveByID(board)
		if !room.allows(grant) {
			return nodeHandles{}
		}
		graph, version = room.Graph, room.Version
		source = &deviceStudio{items: room.Images}
	}
	m.loadNodeCache()
	if prev, ok := s.nodeOutputs[board]; ok && prev.project == m.repoPath && prev.version == version && prev.epoch == m.director.cacheEpoch && prev.grant == grant {
		return prev
	}
	h := nodeHandles{project: m.repoPath, grant: grant, version: version, epoch: m.director.cacheEpoch, nodes: map[int]link.NodeCache{}, files: map[string]studioEntry{}}
	r := m.cacheDraft(graph, board, grant, func(i int) workflow.Reference { ref, _ := source.canvasReference(graph.Nodes[i].Frame); return ref })
	for i, entry := range m.canvasCache(r).Preview(r) {
		id := r.Steps[i].CacheNode
		n, files := nodeView(r.CacheOwner, grant+"/"+version+"/"+r.CacheOwner, entry)

		h.nodes[id] = n
		if n.Hit {
			h.hits = append(h.hits, id)
		}
		for _, item := range files {
			h.files[item.Output.ID] = item
		}
	}
	if s.nodeOutputs == nil {
		s.nodeOutputs = map[string]nodeHandles{}
	}
	for id, old := range s.nodeOutputs {
		if old.project != m.repoPath || id != "" && !m.sharing.live.rooms[id].allows(grant) {
			delete(s.nodeOutputs, id)
		}
	}
	s.nodeOutputs[board] = h
	return h
}

// A handle is useful only while this device can still see that exact
// version. Refresh the projection on eviction, ACL or lineage changes.
func (m *Model) nodeOutput(dev *link.Device, s *deviceStudio, id string) studioEntry {
	for board, old := range s.nodeOutputs {
		if _, ok := old.files[id]; !ok {
			continue
		}
		return m.deviceNodeCache(dev, board).files[id]
	}
	return studioEntry{}
}

func (m *Model) bumpCache() {
	m.director.cacheEpoch++
	if h := m.sharing.host; h != nil {
		h.CanvasChanged()
	}
}

func (m *Model) loadNodeCache() {
	d := &m.director
	if d.cacheLoaded {
		return
	}
	dir, err := m.directorRoot()
	if err != nil {
		return
	}
	defer dir.Close()
	// Corruption only invalidates an optimization, never the execution queue.
	d.cache, _ = workflow.LoadCacheIndex(dir)
	d.cacheLoaded = true
}

func (m *Model) saveNodeCache() {
	d := &m.director
	m.bumpCache()
	dir, err := m.directorRoot()
	if err == nil {
		defer dir.Close()
		err = d.cache.Save(dir)
	}
	if err != nil {
		d.problem = "缓存保存失败，重启后可能需要重新计算。"
	}
}

// Upgrade retained pre-index runs once, without blocking the UI on video
// reads. Their old per-board scope remains their sole authorization key.
// A job may be queued meanwhile, but must see the imported results first.
func (m *Model) indexLegacyRuns() {
	d := &m.director
	var older []workflow.Routine
	for i := len(d.Tasks) - 1; i >= 0; i-- {
		r := &d.Tasks[i]
		if r.CacheOwner != "" || r.CacheScope == "" {
			continue
		}
		r.CacheOwner = r.CacheScope
		if r.State == workflow.Finished {
			older = append(older, cloneRoutine(*r))
		}
	}
	if len(older) == 0 {
		return
	}
	dir, err := m.outputRoot(false)
	if err != nil {
		return
	}
	d.indexing = true
	go func() {
		defer dir.Close()
		var delta workflow.CacheIndex
		for _, r := range older {
			delta.Record(dir, r)
		}
		m.mu.Lock()
		defer m.poke()
		defer m.mu.Unlock()
		d.indexing = false
		if m.resident.shuttingDown {
			return
		}
		delta.Merge(d.cache)
		d.cache = delta
		m.saveNodeCache()
		m.saveDirector()
		m.wakeDirector()
	}()
}

func (m *Model) previewNodeOutput(dev *link.Device, read link.OutputRead) (link.NodePreview, error) {
	s := m.studioFor(dev)
	if s == nil {
		return link.NodePreview{}, changed
	}
	lookup := func() studioEntry {
		if read.Motion && read.Audio == nil && !read.Poster {
			if e := s.lookup(read.ID); e.Name != "" {
				for _, run := range m.recentCanvasRuns(dev) {
					if run.Trial.Pick > 0 && (run.Takes[0] == read.ID || run.Takes[1] == read.ID) {
						return e
					}
				}
			}
		}
		if e := s.album.find(read.ID); e.Name != "" {
			return e
		}
		return m.nodeOutput(dev, s, read.ID)
	}
	item := lookup()
	if !item.Output.Valid() || item.Output.Digest != read.Digest {
		return link.NodePreview{}, changed
	}
	if read.Audio != nil {
		if !read.Audio.Valid() || read.Motion || read.Poster || item.Output.Format != "mp4" && item.Output.Format != "wav" {
			return link.NodePreview{}, changed
		}
	} else if read.Poster && read.Motion || item.Output.Format != "mp4" && !(read.Poster && item.Output.Format == "png") {
		return link.NodePreview{}, changed
	}
	dir, err := m.outputRoot(false)
	if err != nil {
		return link.NodePreview{}, err
	}
	return link.NodePreview{
		Render: func(ctx context.Context) ([]byte, error) {
			defer dir.Close()
			step := workflow.Step{Output: item.Name, Digest: item.Output.Digest}
			if read.Audio != nil {
				return workflow.PreviewAudio(ctx, dir, step, *read.Audio)
			}
			if read.Poster {
				return workflow.Poster(ctx, dir, step)
			}
			if read.Motion {
				return workflow.MotionPreview(ctx, dir, step)
			}
			return workflow.Preview(ctx, dir, step)
		},
		Current: func() bool {
			return m.studioFor(dev) == s && lookup().Output == item.Output
		},
	}, nil
}
