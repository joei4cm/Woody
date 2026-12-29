package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/workflow"
)

// Disjoint ranges keep a node's identity independent of its visual position
// and of the number of source nodes preceding the video stage.
const (
	firstClip = workflow.MaxIdeas
	cutNode   = 2 * firstClip
)

type cuttingRoom struct {
	cardRestore map[int]referenceChange
	cue         *assets.CueEdit
	sweep       workflow.Sweep
	forecast    *canvasForecast
	canvasIDs   [cutNode + 1]int
	workflow.Board
	sample           [cutNode]nodeSettings
	aspect           string
	tuning           bool
	paintMask, erase bool
	brush            int
	painting         bool
	lastX, lastY     int
	pausedPrompt     [firstClip]string
	selected         int
	draft, partial   bool
	offset           [cutNode + 1]ui.Point
	pan, pointer     ui.Point
	zoom             float32
	manualView       bool
	mapOpen          bool
	viewCenter       ui.Point
	reveal           bool
	linking          int // source + 1, zero when idle
	dragging         bool
}

func (d *personalDirector) nodeCount() int {
	n := len(d.proposal.Steps) + len(d.Clips)
	if d.Cut != nil {
		n++
	}
	return n
}

func (d *personalDirector) selectNode(id int) {
	d.cue = nil
	d.sweep = workflow.Sweep{}
	d.tuning, d.paintMask, d.painting = false, false, false
	d.selected, d.draft, d.linking, d.dragging, d.armed = id, false, 0, false, ""
}

func (d *personalDirector) resetBoard() {
	d.cuttingRoom = cuttingRoom{}
	d.proposal = workflow.Proposal{}
	d.problem, d.armed = "", ""
}

func (d *personalDirector) addNode(tool, text string) {
	if d.planning {
		return
	}
	switch tool {
	case "video":
		if len(d.Clips) >= firstClip {
			return
		}
		source := -1
		if d.selected < len(d.proposal.Steps) && d.proposal.Steps[d.selected].Tool == "shot" {
			source = d.selected
		}
		if source < 0 {
			for i, idea := range d.proposal.Steps {
				if idea.Tool == "shot" && !slices.ContainsFunc(d.Clips, func(c workflow.Clip) bool { return c.Source == i }) {
					source = i
					break
				}
			}
		}
		d.selectNode(firstClip + len(d.Clips))
		d.Clips = append(d.Clips, workflow.Clip{Source: source})
	case "join":
		if d.Cut != nil {
			return
		}
		d.Cut = []int{}
		for i := range d.Clips {
			d.Cut = append(d.Cut, i)
		}
		d.selectNode(cutNode)
	default:
		if len(d.proposal.Steps) >= firstClip {
			return
		}
		if len(d.proposal.Steps) > 0 {
			text = ""
		}
		d.selectNode(len(d.proposal.Steps))
		d.proposal.Steps = append(d.proposal.Steps, workflow.Idea{Tool: tool, Text: text})
	}
	d.problem = ""
	d.manualView = false
	d.pan = ui.Point{}
	d.zoom = 0
}

func (d *personalDirector) removeNode(id int) {
	if id != cutNode {
		end := firstClip
		if id >= firstClip {
			end = cutNode
		}
		copy(d.canvasIDs[id:end], d.canvasIDs[id+1:end])
		d.canvasIDs[end-1] = 0
		copy(d.sample[id:end], d.sample[id+1:end])
		d.sample[end-1] = nodeSettings{}
	}
	switch {
	case id == cutNode:
		d.canvasIDs[cutNode] = 0
		d.Cut = nil
	case id >= firstClip:
		idx := id - firstClip
		d.Clips = slices.Delete(d.Clips, idx, idx+1)
		copy(d.pausedPrompt[idx:], d.pausedPrompt[idx+1:])
		d.pausedPrompt[firstClip-1] = ""
		d.Cut = slices.DeleteFunc(d.Cut, func(n int) bool { return n == idx })
		for i, n := range d.Cut {
			if n > idx {
				d.Cut[i]--
			}
		}
	default:
		d.proposal.Steps = slices.Delete(d.proposal.Steps, id, id+1)
		for i, c := range d.Clips {
			if c.End == id+1 || c.Source == id {
				d.Clips[i].End = 0
			} else if c.End > id+1 {
				d.Clips[i].End--
			}
			if c.Source == id {
				d.Clips[i].Source = -1
			} else if c.Source > id {
				d.Clips[i].Source--
			}
		}
	}
	d.offset = [cutNode + 1]ui.Point{}
	d.pan = ui.Point{}
	d.manualView = false
	next := 0
	if len(d.proposal.Steps) == 0 {
		next = firstClip
		if len(d.Clips) == 0 && d.Cut != nil {
			next = cutNode
		}
	}
	d.selectNode(next)
}

func (d *personalDirector) moveSource(i, j int) {
	steps := d.proposal.Steps
	d.canvasIDs[i], d.canvasIDs[j] = d.canvasIDs[j], d.canvasIDs[i]
	d.sample[i], d.sample[j] = d.sample[j], d.sample[i]
	steps[i], steps[j] = steps[j], steps[i]
	for k, clip := range d.Clips {
		switch clip.End {
		case i + 1:
			d.Clips[k].End = j + 1
		case j + 1:
			d.Clips[k].End = i + 1
		}
		switch clip.Source {
		case i:
			d.Clips[k].Source = j
		case j:
			d.Clips[k].Source = i
		}
	}
	d.selectNode(j)
}

func (d *personalDirector) canConnect(from, to int) bool {
	if from >= 0 && from < len(d.proposal.Steps) && d.proposal.Steps[from].Tool == "shot" && to >= firstClip && to < firstClip+len(d.Clips) {
		return !workflow.VideoProfile(d.Clips[to-firstClip].Model).TextOnly && d.Clips[to-firstClip].End != from+1
	}
	return from >= firstClip && from < firstClip+len(d.Clips) && to == cutNode && d.Cut != nil
}

func (d *personalDirector) connect(from, to int) {
	d.linking, d.dragging = 0, false
	if !d.canConnect(from, to) {
		d.problem = "无法连接这些端口"
		return
	}
	if to == cutNode {
		if !slices.Contains(d.Cut, from-firstClip) {
			d.Cut = append(d.Cut, from-firstClip)
		}
	} else {
		d.Clips[to-firstClip].Source = from
	}
	d.problem = ""
	d.selectNode(to)
}

// Preserve a motion prompt while browsing SVD checkpoints. Inactive text
// never reaches the approved steps, the journal or ComfyUI.
func (d *personalDirector) setClipModel(idx int, model string) {
	c := &d.Clips[idx]
	p := workflow.VideoProfile(model)
	if model != workflow.SeedanceFrame {
		c.End = 0
	}
	if p.TextOnly {
		c.Source = -1
	}
	if !p.AcceptsPrompt() && c.Prompt != "" {
		d.pausedPrompt[idx], c.Prompt = c.Prompt, ""
	}
	if p.AcceptsPrompt() && c.Prompt == "" {
		c.Prompt, d.pausedPrompt[idx] = d.pausedPrompt[idx], ""
	}
	c.Model = model
	d.linking, d.problem = 0, ""
}

// Return the editable graph ID, not the display ordinal. Clips live after
// a fixed range of source IDs regardless of the number of sources.
func (d *personalDirector) issue(models []string, image string) (int, string) {
	for i, s := range d.proposal.Steps {
		if s.Tool == "shot" && !slices.Contains(models, image) {
			return i, "请选择图片模型"
		}
		if s.Tool == "shot" {
			if d.sample[i].UsesFrame() && d.sample[i].refPreview == nil {
				return i, "选择参考图"
			}
			if _, ok := d.sample[i].values(image, d.aspect); !ok {
				return i, "请检查采样参数"
			}
		}
		if s.Tool == "ics" {
			if _, bad := workflow.Agenda(s.Text); bad != 0 {
				return i, "请检查工作流"
			}
		}
		if strings.TrimSpace(s.Text) == "" {
			return i, "请填写节点内容"
		}
	}
	for i, clip := range d.Clips {
		p := workflow.VideoProfile(clip.Model)
		if p.Name == "" || !slices.Contains(models, clip.Model) {
			return firstClip + i, "请选择视频模型"
		}
		if _, ok := d.sample[firstClip+i].values(clip.Model, d.aspect); !ok {
			return firstClip + i, "请检查采样参数"
		}
		if p.TextOnly && strings.TrimSpace(clip.Prompt) == "" {
			return firstClip + i, "请填写节点内容"
		}
		if !p.TextOnly && clip.Source < 0 {
			return firstClip + i, "请连接分镜"
		}
	}
	if d.Cut != nil && len(d.Cut) < 2 {
		return cutNode, "请连接至少两个视频"
	}
	return -1, "请检查工作流"
}

// Traverse in execution order, skipping unused slots between sources,
// clips and the optional join. This also works with only a single clip.
func (d *personalDirector) stepID(ordinal int) int {
	if ordinal < 0 || ordinal >= d.nodeCount() {
		return -1
	}
	if ordinal < len(d.proposal.Steps) {
		return ordinal
	}
	if i := ordinal - len(d.proposal.Steps); i < len(d.Clips) {
		return firstClip + i
	}
	return cutNode
}
func (d *personalDirector) revealNode(id int) {
	d.selectNode(id)
	d.reveal = true
}
