package workflow

import (
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Canvas is an editable, unapproved graph. Its order is always sources,
// videos, then the optional join. Wires use IDs so moving or deleting a
// node cannot silently redirect another node's input.
type Canvas struct {
	Nodes         []CanvasNode
	Selected      int
	Image, Aspect string
}

type CanvasNode struct {
	Trim     Trim `json:",omitzero"`
	ID       int
	Tool     string
	Text     string `json:",omitempty"`
	Model    string `json:",omitempty"`
	Inputs   []int  `json:",omitempty"`
	X, Y     float32
	Sampling Sampling `json:",omitzero"`
	Frame    string   `json:",omitempty"` // grant-scoped item ID, never a path
}

func (g Canvas) Clone() Canvas {
	g.Nodes = slices.Clone(g.Nodes)
	for i := range g.Nodes {
		g.Nodes[i].Inputs = slices.Clone(g.Nodes[i].Inputs)
	}
	return g
}

func (g Canvas) Node(id int) *CanvasNode {
	for i := range g.Nodes {
		if g.Nodes[i].ID == id {
			return &g.Nodes[i]
		}
	}
	return nil
}

func canvasColumn(tool string) int {
	switch tool {
	case "md", "ics", "shot":
		return 0
	case "video":
		return 1
	case "join":
		return 2
	}
	return -1
}

func (g *Canvas) Layout() {
	var count [3]int
	for i := range g.Nodes {
		n := &g.Nodes[i]
		col := canvasColumn(n.Tool)
		if col < 0 {
			continue
		}
		n.X, n.Y = float32(col)*240, float32(count[col])*144
		if col == 2 {
			n.Y = float32(max(0, count[1]-1)) * 72
		}
		count[col]++
	}
}

func (g Canvas) CanConnect(from, to int) bool {
	src, dst := g.Node(from), g.Node(to)
	if src == nil || dst == nil || slices.Contains(dst.Inputs, from) {
		return false
	}
	switch dst.Tool {
	case "video":
		return src.Tool == "shot" && !VideoProfile(dst.Model).TextOnly
	case "join":
		return src.Tool == "video" && len(dst.Inputs) < MaxIdeas
	}
	return false
}

func (g *Canvas) Connect(from, to int) bool {
	if !g.CanConnect(from, to) {
		return false
	}
	dst := g.Node(to)
	if dst.Tool == "video" {
		if len(dst.Inputs) > 0 {
			dst.Inputs[0] = from
		} else {
			dst.Inputs = []int{from}
		}
	} else {
		dst.Inputs = append(dst.Inputs, from)
	}
	g.Selected = to
	return true
}

func (g *Canvas) Disconnect(from, to int) bool {
	dst := g.Node(to)
	if dst == nil {
		return false
	}
	i := slices.Index(dst.Inputs, from)
	if i < 0 {
		return false
	}
	if dst.Tool == "video" && i == 0 {
		dst.Inputs = nil
	} else {
		dst.Inputs = slices.Delete(dst.Inputs, i, i+1)
	}
	if len(dst.Inputs) == 0 {
		dst.Inputs = nil
	}
	g.Selected = to
	return true
}

// Use the selected shot first, then the first unconnected one.
func (g Canvas) nextShot() int {
	if n := g.Node(g.Selected); n != nil && n.Tool == "shot" {
		return n.ID
	}
	for _, n := range g.Nodes {
		if n.Tool == "shot" && !slices.ContainsFunc(g.Nodes, func(v CanvasNode) bool { return v.Tool == "video" && slices.Contains(v.Inputs, n.ID) }) {
			return n.ID
		}
	}
	return 0
}

// NewCanvasID allocates a positive 31-bit identity independently on each
// editor, even offline. It is not an access token. Concurrent editors must
// not both choose max(existing)+1, or resurrect a just-deleted identity.
func NewCanvasID(used []int) int {
	for {
		id := 1 + rand.IntN(math.MaxInt32)
		if !slices.Contains(used, id) {
			return id
		}
	}
}

func (g *Canvas) Add(tool string) int {
	col := canvasColumn(tool)
	if col < 0 {
		return 0
	}
	at, count := 0, 0
	used := make([]int, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		used = append(used, n.ID)
		if canvasColumn(n.Tool) <= col {
			at++
		}
		if canvasColumn(n.Tool) == col {
			count++
		}
	}
	if count >= MaxIdeas || col == 2 && count != 0 {
		return 0
	}
	id := NewCanvasID(used)
	n := CanvasNode{ID: id, Tool: tool, X: float32(col) * 240}
	switch tool {
	case "video":
		if shot := g.nextShot(); shot != 0 {
			n.Inputs = []int{shot}
		}
	case "join":
		for _, clip := range g.Nodes {
			if clip.Tool == "video" {
				n.Inputs = append(n.Inputs, clip.ID)
			}
		}
		n.Y = float32(max(0, len(n.Inputs)-1)) * 72
	}
	// Preserve manual placement. Find the next free slot, even after a drag.
	for slices.ContainsFunc(g.Nodes, func(v CanvasNode) bool {
		return v.X > n.X-200 && v.X < n.X+200 && v.Y > n.Y-110 && v.Y < n.Y+110
	}) {
		n.Y += 144
	}
	g.Nodes = slices.Insert(g.Nodes, at, n)
	g.Selected = id
	return id
}

func (g *Canvas) Remove(id int) {
	i := slices.IndexFunc(g.Nodes, func(n CanvasNode) bool { return n.ID == id })
	if i < 0 {
		return
	}
	g.Nodes = slices.Delete(g.Nodes, i, i+1)
	for j := range g.Nodes {
		n := &g.Nodes[j]
		if n.Tool == "video" && len(n.Inputs) > 0 && n.Inputs[0] == id {
			n.Inputs = nil
		} else {
			n.Inputs = slices.DeleteFunc(n.Inputs, func(v int) bool { return v == id })
		}
		if len(n.Inputs) == 0 {
			n.Inputs = nil
		}
	}
	if g.Selected == id {
		g.Selected = 0
		if len(g.Nodes) > 0 {
			g.Selected = g.Nodes[min(i, len(g.Nodes)-1)].ID
		}
	}
}

func (g *Canvas) Duplicate(id int) int {
	src := g.Node(id)
	if src == nil || src.Tool == "join" {
		return 0
	}
	copyNode := *src
	newID := g.Add(src.Tool)
	if newID != 0 {
		dst := g.Node(newID)
		copyNode.ID, copyNode.X, copyNode.Y = newID, dst.X, dst.Y
		copyNode.Inputs = slices.Clone(copyNode.Inputs)
		*dst = copyNode
	}
	return newID
}

func (g *Canvas) SetModel(id int, model string) {
	n := g.Node(id)
	if n == nil {
		return
	}
	if n.Tool == "shot" && (model == "" || IsImage(model)) {
		g.Image = model
		for i := range g.Nodes {
			if g.Nodes[i].Tool == "shot" {
				g.Nodes[i].Sampling = g.Nodes[i].Sampling.ForModel(model)
			}
		}
	}
	if n.Tool != "video" {
		return
	}
	profile := VideoProfile(model)
	if model != "" && profile.Name == "" {
		return
	}
	n.Model = model
	if model != SeedanceFrame && len(n.Inputs) > 1 {
		n.Inputs = n.Inputs[:1]
	}
	n.Sampling = n.Sampling.ForModel(model)
	if profile.TextOnly {
		n.Inputs = nil
	}
	if profile.AcceptsPrompt() {
		n.Sampling.Motion = 0
	} else if model != "" {
		n.Text, n.Sampling.Negative = "", ""
	}
}

func (g *Canvas) Move(id, delta int) {
	i := slices.IndexFunc(g.Nodes, func(n CanvasNode) bool { return n.ID == id })
	j := i + delta
	if i < 0 || j < 0 || j >= len(g.Nodes) || canvasColumn(g.Nodes[i].Tool) != canvasColumn(g.Nodes[j].Tool) {
		return
	}
	a, b := &g.Nodes[i], &g.Nodes[j]
	a.X, b.X = b.X, a.X
	a.Y, b.Y = b.Y, a.Y
	*a, *b = *b, *a
	g.Selected = id
}

func (g *Canvas) Starter(count int, text string) {
	if count < 1 || count > MaxIdeas {
		return
	}
	g.Nodes = nil
	g.Selected = 0
	for range count {
		g.Add("shot")
		g.Add("video")
	}
	if count > 1 {
		g.Add("join")
	}
	g.Selected = g.Nodes[0].ID
	g.Nodes[0].Text = text
}

// Validation permits unfinished wiring, prompts and model selection, but
// never accepts a malformed edge or unchecked setting into a stored draft.
var canvasFrameID = regexp.MustCompile("^[A-Z2-7]{26}$")

// Model references may be relative registry names (including checkpoint
// folders) but never local filesystem roots or traversal components.
func canvasModelName(name string) bool {
	return name == "" || len(name) < 512 && utf8.ValidString(name) && validModel(name)
}

func (g Canvas) ValidDraft() bool {
	_, ok := g.validate(false)
	return ok
}

func (g Canvas) validate(complete bool) (int, bool) {
	if len(g.Nodes) > 2*MaxIdeas+1 || g.Selected != 0 && g.Node(g.Selected) == nil {
		return 0, false
	}
	if g.Aspect != "" && g.Aspect != "1:1" && g.Aspect != "9:16" || g.Image != "" && (!IsCloud(g.Image) && !canvasModelName(g.Image) || !IsImage(g.Image)) {
		return 0, false
	}
	last, total := 0, 0
	var counts [3]int
	seen := map[int]string{}
	for _, n := range g.Nodes {
		col := canvasColumn(n.Tool)
		if col < last || n.ID <= 0 || n.ID > math.MaxInt32 || seen[n.ID] != "" {
			return n.ID, false
		}
		// Positive comparisons reject NaN as well as unbounded coordinates.
		if !(n.X >= -32768 && n.X <= 32768 && n.Y >= -32768 && n.Y <= 32768) {
			return n.ID, false
		}
		last = col
		seen[n.ID] = n.Tool
		counts[col]++
		total += len(n.Sampling.Continuity.Prompt(n.Text))
		if !n.Sampling.Continuity.fits(n.Text) {
			return n.ID, false
		}
		if counts[col] > MaxIdeas || len(n.Inputs) > MaxIdeas || total > 48000 || !utf8.ValidString(n.Text) || strings.ContainsRune(n.Text, 0) {
			return n.ID, false
		}
		if !IsCloud(n.Model) && !canvasModelName(n.Model) || !canvasModelName(n.Sampling.LoRA) || !canvasModelName(n.Sampling.Control) {
			return n.ID, false
		}
		if !n.Trim.Valid() || n.Tool != "video" && (n.Model != "" || n.Trim != (Trim{})) || n.Tool != "shot" && n.Frame != "" {
			return n.ID, false
		}
		if col == 0 {
			if len(n.Inputs) != 0 {
				return n.ID, false
			}
			if complete && !(Proposal{Steps: []Idea{{Tool: n.Tool, Text: n.Text}}}).Valid() {
				return n.ID, false
			}
		}
		switch n.Tool {
		case "shot":
			if len(n.Text) > 8192 || n.Frame != "" && !canvasFrameID.MatchString(n.Frame) || complete && (g.Image == "" || n.Sampling.UsesFrame() && n.Frame == "") {
				return n.ID, false
			}
			if !(g.Image == "" && n.Sampling == (Sampling{Continuity: n.Sampling.Continuity})) && n.Sampling != (Sampling{}) && !n.Sampling.Valid(g.Image, g.Aspect) {
				return n.ID, false
			}
		case "video":
			profile := VideoProfile(n.Model)
			if len(n.Text) > 8192 || len(n.Inputs) > 2 || len(n.Inputs) == 2 && (n.Model != SeedanceFrame || n.Inputs[1] == n.Inputs[0] || seen[n.Inputs[1]] != "shot") || len(n.Inputs) > 0 && (seen[n.Inputs[0]] != "shot" || profile.TextOnly) {
				return n.ID, false
			}
			if n.Model == "" {
				if complete || n.Sampling != (Sampling{Continuity: n.Sampling.Continuity}) {
					return n.ID, false
				}
				continue
			}
			if profile.Name == "" || !profile.AcceptsPrompt() && n.Text != "" || !n.Sampling.Valid(n.Model, g.Aspect) {
				return n.ID, false
			}
			if complete && (profile.TextOnly && strings.TrimSpace(n.Text) == "" || !profile.TextOnly && len(n.Inputs) == 0) {
				return n.ID, false
			}
		default:
			if n.Sampling != (Sampling{}) {
				return n.ID, false
			}
			if n.Tool == "join" {
				if n.Text != "" || counts[col] > 1 || complete && len(n.Inputs) < 2 {
					return n.ID, false
				}
				for i, src := range n.Inputs {
					if seen[src] != "video" || slices.Contains(n.Inputs[:i], src) {
						return n.ID, false
					}
				}
			}
		}
	}
	return 0, true
}

// CanvasFromDraft copies editable content and links without requiring a
// complete graph. The caller fills in the editor's sampling and placement.
func CanvasFromDraft(p Proposal, b Board) Canvas {
	if len(p.Steps) > MaxIdeas || len(b.Clips) > MaxIdeas || len(b.Cut) > MaxIdeas {
		return Canvas{}
	}
	var g Canvas
	for _, idea := range p.Steps {
		g.Nodes = append(g.Nodes, CanvasNode{ID: len(g.Nodes) + 1, Tool: idea.Tool, Text: idea.Text})
	}
	for _, clip := range b.Clips {
		n := CanvasNode{ID: len(g.Nodes) + 1, Tool: "video", Model: clip.Model, Text: clip.Prompt, Trim: clip.Trim}
		if clip.Source != -1 {
			n.Inputs = []int{clip.Source + 1}
			if clip.End != 0 {
				n.Inputs = append(n.Inputs, clip.End)
			}
		}
		g.Nodes = append(g.Nodes, n)
	}
	if b.Cut != nil {
		n := CanvasNode{ID: len(g.Nodes) + 1, Tool: "join"}
		for _, in := range b.Cut {
			n.Inputs = append(n.Inputs, len(p.Steps)+in+1)
		}
		g.Nodes = append(g.Nodes, n)
	}
	if len(g.Nodes) > 0 {
		g.Selected = g.Nodes[0].ID
	}
	g.Layout()
	return g
}

// Draft maps stable wire IDs to per-column ordinals after ValidDraft.
// A join with no connections remains distinct from a graph without a join.
func (g Canvas) Draft() (Proposal, Board) {
	if !g.ValidDraft() {
		return Proposal{}, Board{}
	}
	return g.draft()
}

func (g Canvas) draft() (Proposal, Board) {
	var p Proposal
	var b Board
	index := map[int]int{}
	for _, n := range g.Nodes {
		switch n.Tool {
		case "video":
			source := -1
			if len(n.Inputs) > 0 {
				source = index[n.Inputs[0]]
			}
			index[n.ID] = len(b.Clips)
			clip := Clip{Source: source, Model: n.Model, Prompt: n.Text, Trim: n.Trim}
			if len(n.Inputs) == 2 {
				clip.End = index[n.Inputs[1]] + 1
			}
			b.Clips = append(b.Clips, clip)
		case "join":
			b.Cut = make([]int, 0, len(n.Inputs))
			for _, in := range n.Inputs {
				b.Cut = append(b.Cut, index[in])
			}
		default:
			index[n.ID] = len(p.Steps)
			p.Steps = append(p.Steps, Idea{Tool: n.Tool, Text: n.Text})
		}
	}
	return p, b
}

// Compile returns an unapproved routine and the first offending node ID if
// incomplete. The host must resolve Frame IDs against its grant before use.
func (g Canvas) Compile() (Routine, int, error) {
	if id, ok := g.validate(true); !ok {
		return Routine{}, id, ErrPlan
	}
	p, b := g.draft()
	r, err := b.Compile(p, g.Image)
	if err != nil {
		return Routine{}, 0, err
	}
	r.Aspect = g.Aspect
	for i, n := range g.Nodes {
		r.Steps[i].Sampling = n.Sampling
	}
	return r, 0, nil
}

// CanvasFromRoutine imports only editable fields. No paths, pending jobs,
// schedules, results or grants can be transferred by this conversion.
func CanvasFromRoutine(r Routine) Canvas {
	if len(r.Steps) > 2*MaxIdeas+1 {
		return Canvas{}
	}
	g := Canvas{Image: r.Image, Aspect: r.Aspect}
	for i, s := range r.Steps {
		if len(s.Inputs) > MaxIdeas {
			return Canvas{}
		}
		n := CanvasNode{ID: i + 1, Tool: s.Tool, Text: s.Text, Model: s.Model, Sampling: s.Sampling, Trim: s.Trim}
		if s.Tool == "video" && !r.Wired {
			n.Model = r.Video
		}
		for _, in := range s.Inputs {
			n.Inputs = append(n.Inputs, in+1)
		}
		g.Nodes = append(g.Nodes, n)
	}
	// Early journals interleaved shot and video steps.
	if !r.Wired {
		slices.SortStableFunc(g.Nodes, func(a, b CanvasNode) int { return canvasColumn(a.Tool) - canvasColumn(b.Tool) })
	}
	if len(g.Nodes) > 0 {
		g.Selected = g.Nodes[0].ID
	}
	g.Layout()
	if !g.ValidDraft() {
		return Canvas{}
	}
	return g
}
