package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"woody/internal/link"
	"woody/internal/resume"
	"woody/internal/workflow"
)

// Name never crosses the device boundary. Only explicitly sent files and
// this grant's own results enter this index, never the desktop library.
type studioEntry struct {
	References []link.ReferenceCard `json:",omitempty"`
	Output     link.Output
	Name       string
	Blocks     [][32]byte
}

type studioContent struct {
	link.Artifact
	blocks [][32]byte
}

// Bind each block to the file the sender actually selected. A later
// same-length substitution must not send even the first modified block.
func describeStudio(data []byte) studioContent {
	a := studioContent{Artifact: link.Describe(data, "")}
	for len(data) > 0 {
		n := min(len(data), link.OutputBlock)
		a.blocks = append(a.blocks, sha256.Sum256(data[:n]))
		data = data[n:]
	}
	return a
}

type deviceStudio struct {
	storyID            string
	story              *link.CanvasSlot
	storyUntil         time.Time
	album              *materialCollection
	nodeOutputs        map[string]nodeHandles
	incoming           *canvasInvitation
	peerID             string
	canvas             link.CanvasSlot
	canvasStore        *resume.Store
	temporaryRecipient string
	loras, controls    []string
	items              []studioEntry
	store              *resume.Store
	cancel             context.CancelFunc
	active, problem    string
	models             []string
}

const studioLimit = 2*workflow.MaxIdeas + 1

func (m *Model) studioFor(d *link.Device) *deviceStudio {
	if !d.CanReceiveDraft() || m.appearancePath == "" {
		return nil
	}
	if m.sharing.studios == nil {
		m.sharing.studios = make(map[*link.Device]*deviceStudio)
	}
	if s := m.sharing.studios[d]; s != nil {
		return s
	}
	s := &deviceStudio{peerID: rand.Text(), album: m.materialLibrary()}
	if key := d.ContinuityID(); key != "" {
		root, err := m.outputRoot(true)
		if err != nil {
			return nil
		}
		defer root.Close()
		s.store, err = resume.New(root.Name(), "workflow-inbox", []byte(key))
		if err != nil {
			return nil
		}
		s.canvasStore, err = resume.New(root.Name(), "workflow-canvas", []byte(key))
		if err != nil {
			return nil
		}
		var saved canvasState
		if err = s.canvasStore.Load(&saved); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil
		}
		s.canvas, s.incoming = saved.CanvasSlot, saved.Incoming
		if err = s.store.Load(&s.items); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil
		}
	}
	m.sharing.studios[d] = s
	return s
}

func (s *deviceStudio) save(items []studioEntry) error {
	if s.store != nil && s.store.Save(items) != nil {
		return workflow.ErrStore
	}
	s.items = items
	return nil
}
func (s *deviceStudio) lookup(id string) studioEntry {
	for _, item := range s.items {
		if item.Output.ID == id {
			return item
		}
	}
	return studioEntry{}
}

// Album grants are scoped to the canvas and explicit transfers. They do
// not implicitly turn into private chat or one-shot generation inputs.
func (s *deviceStudio) canvasItem(id string) studioEntry {
	if item := s.lookup(id); item.Name != "" {
		return item
	}
	item := s.album.find(id)
	item.References = nil
	return item
}

func (s *deviceStudio) add(name string, a studioContent, replace string) error {
	ext := strings.TrimPrefix(filepath.Ext(name), ".")
	out := link.Output{ID: rand.Text(), Format: ext, Created: time.Now().UTC(), Size: a.Size, Digest: a.Digest}
	if ext != "job" && !out.Valid() {
		return workflow.ErrStore
	}
	next := []studioEntry{{Output: out, Name: name, Blocks: a.blocks}}
	for _, item := range s.items {
		if item.Name != name && item.Output.ID != replace {
			next = append(next, item)
		}
	}
	// Evict the oldest finished item first. Never drop a pending job.
	if len(next) > studioLimit {
		for i := len(next) - 1; i > 0; i-- {
			if next[i].Output.Format != "job" {
				next = slices.Delete(next, i, i+1)
				break
			}
		}
	}
	if len(next) > studioLimit {
		return workflow.ErrStore
	}
	return s.save(next)
}

func (m *Model) studioView(d *link.Device) *link.StudioView {
	s := m.studioFor(d)
	if s == nil {
		return nil
	}
	v := &link.StudioView{PairPreview: true, TrialSupport: true, TrackSupport: true, KeyframeSupport: true, CurveSupport: true, TransitionSupport: true, NodePosters: true, BudgetSupport: true, MotionPreview: true, AudioPreview: true, Active: s.active, Problem: s.problem, Models: m.canvasModels(s.models)}
	if a := m.materialLibrary(); !a.blocked {
		v.MaterialSupport = true
		v.Materials = a.outputs()
		v.ReferenceSupport, v.References = true, a.references()
	}
	if m.selectedID != "" && m.selectedID != "fake" {
		v.Planner, v.PlannerName = m.selectedID, scrub(m.agentDisplayName(m.selectedID))
	}
	if s.story != nil {
		if time.Now().Before(s.storyUntil) {
			v.Story = s.story
		} else {
			s.story = nil
		}
	}
	slot := s.canvas
	slot.Graph = s.canvas.Graph.Clone()
	slot.Submitted = slot.Submitted || slot.Version != "" && m.director.index(slot.Version) >= 0
	v.Canvas = &slot
	v.MultiCanvas = true
	if grant := m.liveGrant(d); grant != "" {
		v.Boards = m.boardsFor(grant)
		if len(v.Boards) > 0 {
			v.Live = &v.Boards[0]
		}
	}
	m.canvasPeers(d, s, v)
	v.LoRAs, v.Controls = slices.Clone(s.loras), slices.Clone(s.controls)
	v.Plans = m.devicePlans(d)
	v.Incremental = true
	nodes := m.deviceNodeCache(d, "")
	v.Cached, v.NodeCache = nodes.hits, nodes.nodes
	v.AutoSeeds = canvasAutoSeeds(slot.Graph, m.canvasScope("", m.liveGrant(d)))
	v.RecentRuns = m.recentCanvasRuns(d)
	for _, item := range s.items {
		v.Items = append(v.Items, item.Output)
	}
	return v
}

func (m *Model) readOutput(d *link.Device, r link.OutputRead) ([]byte, error) {
	s := m.studioFor(d)
	if s == nil {
		return nil, changed
	}
	item := s.canvasItem(r.ID)
	if item.Name == "" {
		item = m.nodeOutput(d, s, r.ID)
	}
	if l := m.liveSpace(); item.Name == "" && l != nil {
		grant := m.liveGrant(d)
		for _, room := range l.rooms {
			if room.allows(grant) {
				live := deviceStudio{items: room.Images}
				if item = live.lookup(r.ID); item.Name != "" {
					break
				}
			}
		}
	}
	if !item.Output.Valid() || item.Output.Digest != r.Digest {
		return nil, changed
	}
	dir, err := m.outputRoot(false)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	if r.Offset < 0 || r.Offset%link.OutputBlock != 0 || r.Offset/link.OutputBlock >= len(item.Blocks) {
		return nil, changed
	}
	data, err := workflow.Block(dir, item.Name, item.Output.Size, r.Offset, link.OutputBlock)
	if err != nil || sha256.Sum256(data) != item.Blocks[r.Offset/link.OutputBlock] {
		reason := "changed"
		if _, statErr := dir.Lstat(item.Name); errors.Is(statErr, os.ErrNotExist) {
			reason = "missing"
		}
		if m.director.cache.Invalidate(item.Name, reason) {
			m.saveNodeCache()
		}
		return nil, changed
	}
	return data, nil
}

func (m *Model) forgetOutput(name string) {
	m.forgetMaterial(name)
	m.loadNodeCache()
	if m.director.cache.Remove(name) {
		m.saveNodeCache()
	}
	for _, s := range m.sharing.studios {
		next := slices.DeleteFunc(slices.Clone(s.items), func(i studioEntry) bool { return i.Name == name })
		if len(next) != len(s.items) {
			_ = s.save(next)
		}
	}
}

func (m *Model) runStudio(d *link.Device, o link.Operation) error {
	s := m.studioFor(d)
	if s != nil && o.Confirmed && o.Mode == "pause" && s.cancel != nil && s.active == "storyboard" && o.Node != "" && o.Node == s.storyID {
		s.cancel()
		return nil
	}
	if s != nil && o.Confirmed && o.Mode == "pause" && s.cancel != nil && s.lookup(o.Target).Output.Format == "job" && (s.active == "png" || s.active == "mp4" || s.active == "resume") {
		s.cancel()
		return nil
	}
	if s == nil || s.cancel != nil || s.active != "" || !o.Confirmed {
		return changed
	}
	if strings.HasPrefix(o.Mode, "material-") {
		return m.deviceMaterial(d, s, o)
	}
	if o.Mode == "story-dismiss" {
		if s.story == nil || s.story.Version != o.Node {
			return changed
		}
		s.story = nil
		return nil
	}
	if o.Mode == "repair-apply" {
		return m.applyRemedy(d, o)
	}
	if o.Mode == "repair-review" {
		return m.reviewRun(d, o.Target, o.OriginVersion, o.Node, o.Meta)
	}
	if o.Mode == "repair-retry" {
		return m.retryRun(d, o)
	}
	if o.Mode == "storyboard" {
		return m.requestStoryboard(d, s, o)
	}
	if strings.HasPrefix(o.Mode, "canvas-") {
		return m.canvasAction(d, s, o)
	}
	if o.Mode == "resume-wait" {
		return m.resumeDeviceWait(d, o)
	}
	if o.Mode == "stop-wait" {
		return m.stopDeviceWait(d, o.Target)
	}
	if o.Mode == "renew-cloud" {
		if !o.CloudApproved {
			return changed
		}
		return m.raiseCloudBudget(d, o.Target, o.CloudLimit)
	}
	if o.Mode == "launch" {
		return m.launchFromDevice(d, o.Target, o.CloudApproved)
	}
	chosen := s.lookup(o.Target)
	var data []byte
	if o.Mode == "dismiss" && chosen.Output.Format == "job" {
		s.problem = ""
		return s.save(slices.DeleteFunc(slices.Clone(s.items), func(i studioEntry) bool { return i.Output.ID == o.Target }))
	}
	switch o.Mode {
	case "scan":
	case "md":
		if strings.TrimSpace(o.Text) == "" {
			return changed
		}
		data = []byte(o.Text)
	case "ics":
		events, bad := workflow.Agenda(o.Text)
		if bad != 0 {
			return changed
		}
		data = workflow.Calendar(events, time.Now())
	case "resume":
		if chosen.Output.Format != "job" {
			return changed
		}
	case "png", "mp4":
		if m.director.GPUHold {
			return changed
		}
		if !slices.Contains(workflow.ModelsFor(s.models, o.Mode == "mp4"), o.Model) {
			return changed
		}
		if o.Mode == "png" && (strings.TrimSpace(o.Text) == "" || len(o.Text) > 8192) {
			return changed
		}
		if o.Mode == "mp4" && (chosen.Output.Format != "png" || o.Text != "") {
			return changed
		}
		if slices.ContainsFunc(s.items, func(i studioEntry) bool { return i.Output.Format == "job" }) {
			return changed
		}
	default:
		return changed
	}
	if data == nil && o.Mode != "scan" {
		if m.creative.cancel != nil || m.director.active != "" {
			return changed
		}
		for _, other := range m.sharing.studios {
			if other.cancel != nil {
				return changed
			}
		}
	}
	dir, err := m.outputRoot(true)
	if err != nil {
		return workflow.ErrStore
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	s.cancel, s.active, s.problem = cancel, o.Mode, ""
	go func() {
		defer cancel()
		defer dir.Close()
		var name string
		var file studioContent
		var models, loras, controls []string
		var failure error
		replace := ""
		defer func() {
			m.mu.Lock()
			if m.sharing.studios[d] == s && d.CanReceiveDraft() {
				s.cancel, s.active = nil, ""
				if o.Mode == "scan" {
					s.models, s.loras, s.controls = models, loras, controls
				}
				if failure == nil && name != "" {
					failure = s.add(name, file, replace)
				}
				switch {
				case failure == nil:
				case ctx.Err() != nil:
					s.problem = "已停止"
				case errors.Is(failure, workflow.ErrLocal):
					s.problem = "无法连接本机 ComfyUI"
				case errors.Is(failure, workflow.ErrStore):
					s.problem = "保存失败，请检查目录权限"
				case errors.Is(failure, workflow.ErrOutput):
					s.problem = "无效的媒体文件"
				default:
					s.problem = "生成失败，请检查模型与节点"
				}
				if o.Mode != "scan" {
					m.loadOutputs()
				}
				if o.Mode != "scan" && !m.creative.open {
					m.creative.unread = true
				}
			}
			m.mu.Unlock()
			m.poke()
		}()
		engine := workflow.Local()
		if o.Mode == "scan" {
			var lib workflow.Library
			lib, failure = engine.Library(ctx)
			// Keep video choices visible even with a large collection of stills.
			loras, controls = canvasAssets(lib.LoRAs), canvasAssets(lib.Controls)
			var all []string
			for _, name := range lib.Models {
				if workflow.VideoProfile(name).Name != "" {
					all = append(all, name)
				}
			}
			all = append(all, workflow.ModelsFor(lib.Models, false)...)
			for _, model := range all {
				if scrub(model) == model {
					models = append(models, model)
				}
				if len(models) >= 128 {
					break
				}
			}
			if len(models) == 0 && failure == nil {
				failure = workflow.ErrJob
			}
			return
		}
		if data != nil {
			name, failure = workflow.Save(dir, "."+o.Mode, data)
			file = describeStudio(data)
			return
		}
		job := chosen.Name
		if o.Mode != "resume" {
			var frame []byte
			if o.Mode == "mp4" {
				frame, failure = workflow.Read(dir, chosen.Name)
				if failure != nil || link.Describe(frame, "").Digest != chosen.Output.Digest {
					failure = workflow.ErrOutput
					return
				}
			}
			var ack workflow.Job
			ack, failure = engine.Submit(ctx, o.Model, o.Text, frame)
			if failure != nil {
				return
			}
			job, failure = workflow.Remember(dir, ack)
			if failure != nil {
				return
			}
			m.mu.Lock()
			if m.sharing.studios[d] != s || !d.CanReceiveDraft() {
				m.mu.Unlock()
				return
			}
			failure = s.add(job, studioContent{}, "")
			if failure == nil {
				replace = s.items[0].Output.ID
			}
			m.mu.Unlock()
			if failure != nil {
				return
			}
		} else {
			replace = o.Target
		}
		name, failure = engine.Collect(ctx, dir, job)
		if failure != nil {
			return
		}
		var b []byte
		b, failure = workflow.Read(dir, name)
		if failure == nil {
			file = describeStudio(b)
		}
	}()
	return nil
}

func (m *Model) sendOutput(name string, d *link.Device) {
	s := m.studioFor(d)
	if s == nil || m.creative.cancel != nil || filepath.Ext(name) == ".job" {
		return
	}
	dir, err := m.outputRoot(false)
	if err != nil {
		m.creative.problem = "保存失败，请检查目录权限"
		return
	}
	m.startCreative("交给设备继续", func(ctx context.Context) (func(), error) {
		defer dir.Close()
		data, err := workflow.Read(dir, name)
		if err != nil {
			return nil, err
		}
		a := describeStudio(data)
		return func() {
			if !d.CanReceiveDraft() || m.sharing.studios[d] != s {
				m.creative.problem = "任务或权限已变化，请刷新后重新核对"
				return
			}
			if s.add(name, a, "") != nil {
				m.creative.problem = "保存失败，请检查目录权限"
				return
			}
			m.creative.status = "已共享文件"
			m.creative.sending = ""
		}, nil
	})
}
