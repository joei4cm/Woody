package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/team"
	"woody/internal/workspace"
)

type moduleKind int

const (
	implementation moduleKind = iota
	planning
	inspection
)

type module struct {
	relayStep
	kind         moduleKind
	number       int
	position     ui.Point // normalized top-left position in the available space
	status, note string
}

type flowDraft struct {
	preview  [2]int
	scan     *flowScan
	editing  bool
	reveal   bool
	nodes    []module
	selected int
	linking  int // source + 1, zero when not connecting
	dragging bool
	pointer  ui.Point
	order    []int // execution index -> editor index
}

func (m *Model) relayModules() []module {
	var nodes []module
	add := func(n module) {
		n.After = nil
		if len(nodes) > 0 {
			n.After = []int{len(nodes) - 1}
		}
		nodes = append(nodes, n)
	}
	if !m.skipPlan {
		add(module{kind: planning, relayStep: relayStep{Job: team.Job{Member: m.planner, Goal: "规划与验收条件"}, backup: m.planBackup}})
	}
	for _, step := range m.steps {
		add(module{relayStep: step})
	}
	if !m.skipReview {
		add(module{kind: inspection, relayStep: relayStep{Job: team.Job{Member: m.reviewer, Goal: "复核差异与风险"}, backup: m.reviewBackup}})
	}
	return nodes
}

func (m *Model) openFlow() {
	f := flowDraft{editing: true}
	if m.relay {
		f.nodes = m.relayModules()
	} else {
		for _, job := range m.jobs {
			job.After = slices.Clone(job.After)
			f.nodes = append(f.nodes, module{relayStep: relayStep{Job: job}})
		}
	}
	if len(f.nodes) == 0 {
		return
	}
	f.arrange()
	m.flow = f
	m.teamError = ""
}

// The editor permits edges in either direction. Stable topological order is
// computed separately, so adding a prerequisite never renumbers the cards.
func flowOrder(nodes []module) ([]int, error) {
	var order []int
	for len(order) < len(nodes) {
		found := false
		for i, n := range nodes {
			if slices.Contains(order, i) {
				continue
			}
			ready := true
			for _, d := range n.After {
				if !slices.Contains(order, d) {
					ready = false
					break
				}
			}
			if ready {
				order = append(order, i)
				found = true
				break
			}
		}
		if !found {
			return nil, errors.New("这条连线会形成循环依赖，请更换起点或终点")
		}
	}
	return order, nil
}
func (f *flowDraft) connect(from, to int) error {
	f.linking, f.dragging = 0, false
	if from < 0 || to < 0 || from >= len(f.nodes) || to >= len(f.nodes) || from == to {
		return errors.New("请选择另一个模块")
	}
	n := &f.nodes[to]
	if slices.Contains(n.After, from) {
		return errors.New("已有这条连线，可在上游列表中移除")
	}
	n.After = append(n.After, from)
	if _, e := flowOrder(f.nodes); e != nil {
		n.After = n.After[:len(n.After)-1]
		return e
	}
	f.selected = to
	return nil
}

func (f *flowDraft) remove(i int) {
	if len(f.nodes) <= 1 {
		return
	}
	f.nodes = slices.Delete(f.nodes, i, i+1)
	for k := range f.nodes {
		a := f.nodes[k].After
		next := a[:0]
		for _, d := range a {
			if d == i {
				continue
			}
			if d > i {
				d--
			}
			next = append(next, d)
		}
		f.nodes[k].After = next
	}
	f.selected = min(i, len(f.nodes)-1)
	f.linking, f.dragging = 0, false
}

// Keep hand-positioned cards where they are when adding a module.
func (f *flowDraft) vacant() ui.Point {
	var best ui.Point
	distance := float32(-1)
	for _, y := range []float32{.5, 0, 1} {
		for _, x := range []float32{0, .5, 1} {
			nearest := float32(10)
			for _, n := range f.nodes {
				dx, dy := n.position.X-x, n.position.Y-y
				nearest = min(nearest, dx*dx+dy*dy)
			}
			if nearest > distance {
				best = ui.Point{X: x, Y: y}
				distance = nearest
			}
		}
	}
	return best
}

func (f *flowDraft) arrange() {
	order, e := flowOrder(f.nodes)
	if e != nil {
		return
	}
	levels := make([]int, len(order))
	depth := 0
	for _, i := range order {
		for _, d := range f.nodes[i].After {
			levels[i] = max(levels[i], levels[d]+1)
		}
		depth = max(depth, levels[i])
	}
	// Spread large independent groups across columns instead of stacking
	// all six modules on a single vertical line.
	if depth == 0 {
		for i := range levels {
			levels[i] = i % min(3, len(levels))
		}
		depth = min(2, len(levels)-1)
	}
	counts, seen := make([]int, depth+1), make([]int, depth+1)
	for _, l := range levels {
		counts[l]++
	}
	for i, l := range levels {
		x, y := float32(.5), float32(.5)
		if depth > 0 {
			x = float32(l) / float32(depth)
		}
		if counts[l] > 1 {
			y = .5 + (float32(seen[l])-float32(counts[l]-1)/2)*min(.62, 1/float32(counts[l]-1))
		}
		seen[l]++
		f.nodes[i].position = ui.Point{X: x, Y: y}
	}
}

// Compile a fresh immutable graph for approval, preserving the same worker,
// file and fallback checks that apply in the linear relay editor.
func (m *Model) compileFlow(nodes []module) ([]team.Job, string, error) {
	order, err := flowOrder(nodes)
	if err != nil {
		return nil, "", err
	}
	readers, writers := m.readerIDs(), m.teamMembers()
	var jobs []team.Job
	leader := ""
	for _, i := range order {
		n := nodes[i]
		j := team.Job{Member: n.Member, Goal: strings.TrimSpace(n.Goal), Scope: strings.TrimSpace(n.Scope)}
		ids := writers
		if n.kind == implementation {
			if j.Goal == "" {
				return nil, "", fmt.Errorf("请填写模块 %d 的任务", i+1)
			}
			if !slices.Contains(writers, j.Member) {
				return nil, "", fmt.Errorf("请为模块 %d 选择可执行成员", i+1)
			}
			if _, cli := m.binding(j.Member); cli == "" {
				if _, err := editSource(m.repoPath, j.Scope); err != nil {
					return nil, "", fmt.Errorf("模块 %d 需要单个文件 · %w", i+1, err)
				}
			}
			j.Name = m.relayName(j.Member)
			j.Worker, _ = m.workerFor(j.Member)
			if leader == "" {
				leader = j.Member
			}
		} else {
			ids = readers
			j, err = m.relayReader(n.Member, n.kind == inspection)
			if err != nil {
				return nil, "", err
			}
		}
		if m.flow.editing {
			if n.kind != implementation && strings.TrimSpace(n.Goal) != "" {
				role, _, _ := strings.Cut(j.Goal, " · ")
				j.Goal = role + " · " + strings.TrimSpace(n.Goal)
			}
			j.Name = fmt.Sprintf("模块 %02d · %s", i+1, j.Name)
		}
		if err = m.routeJob(&j, n.backup, ids, n.kind == implementation, n.kind == inspection); err != nil {
			return nil, "", err
		}
		for _, d := range n.After {
			j.After = append(j.After, slices.Index(order, d))
		}
		slices.Sort(j.After)
		jobs = append(jobs, j)
	}
	if leader == "" {
		return nil, "", errors.New("至少需要一个实现模块")
	}
	if m.flow.editing {
		m.flow.order = order
	}
	return jobs, leader, nil
}

func recordedFlow(parts []workspace.Part) []module {
	f := flowDraft{}
	for _, p := range parts {
		f.nodes = append(f.nodes, module{relayStep: relayStep{Job: team.Job{Member: p.Member, Goal: p.Goal, Scope: p.Scope, After: p.After}}, status: p.Status, note: p.Note})
	}
	f.arrange()
	for i, p := range parts {
		if l := p.Layout; l != nil {
			f.nodes[i].position = ui.Point{X: l.X, Y: l.Y}
			f.nodes[i].number = l.Number
		}
	}
	return f.nodes
}
