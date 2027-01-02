package companion

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/deps"
	"woody/internal/link"
	"woody/internal/locale"
)

func (m *Model) teamPage(c *ui.Context, h *host, wide bool) {
	w := h.view.Work
	width, _ := viewport(c)
	split := wide && width >= 932 && len(h.parts) > 0 && h.panel != "group" && slices.ContainsFunc(w.Groups, func(g link.Group) bool { return g.ID == w.Group })
	showActions := false
	var draft []link.Part
	preview := h.proposal.Open && len(h.parts) == 0 && len(w.Crew) > 0
	content := func() {
		if h.panel == "group" {
			title(c, locale.T(c, "新建工作组"))
			if h.groupGoal != "" {
				muted(c, h.groupGoal)
			}
			field(c, locale.T(c, "组名"), &h.groupName)
			for _, p := range w.Members {
				if p.Disabled {
					continue
				}
				on := slices.Contains(h.groupMembers, p.ID)
				if ui.Checkbox(c, &on, p.Name+" · "+p.Source).Changed() {
					if on {
						h.groupMembers = append(h.groupMembers, p.ID)
					} else {
						h.groupMembers = slices.DeleteFunc(h.groupMembers, func(id string) bool { return id == p.ID })
					}
				}
			}
			ui.Row(c).Gap(8).Children(func() {
				if m.button(c, locale.T(c, "取消"), false, false) {
					h.panel = ""
					h.groupGoal = ""
				}
				if m.button(c, locale.T(c, "创建并进入群聊"), true, h.busy || !w.Ready || len(h.groupMembers) == 0 || strings.TrimSpace(h.groupName) == "") {
					m.issue(h, link.Operation{Kind: "group", Text: h.groupName, Members: slices.Clone(h.groupMembers)})
				}
			})
			return
		}
		if !wide && !preview {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				title(c, locale.T(c, "协作空间"))
				ui.Box(c).Grow(1)
				if w.Group != "" && glyph(c, add, locale.T(c, "新建工作组"), false, false) {
					h.groupGoal = ""
					h.panel = "group"
				}
			})
		}
		var active *link.Group
		for _, g := range w.Groups {
			if g.ID == w.Group {
				active = &g
			}
			if !wide && !preview && rowItem(c, g.Name, fmt.Sprintf(locale.T(c, "%d 位成员 · 进入讨论"), len(g.Members)), w.Group == g.ID, !w.Ready || h.busy) {
				m.issue(h, link.Operation{Kind: "room", Target: g.ID})
			}
		}
		if active == nil {
			t := c.Theme()
			assets.Enter(c, ui.Column(c).Padding(18).Radius(14).Gap(12).Background(t.Surface)).Children(func() {
				ui.Box(c).Size(44, 44).Radius(12).Background(t.SurfacePressed).Center().Children(func() { assets.Feature(c, people).TextColor(t.Accent) })
				muted(c, locale.T(c, "选择或新建工作组。进入群聊可以讨论、主持和头脑风暴。"))
				available := slices.ContainsFunc(w.Members, func(p link.Member) bool { return !p.Disabled })
				if !available {
					muted(c, locale.T(c, "从会话列表选择可用成员，或在设置中配置成员。"))
				} else if !w.Ready {
					muted(c, locale.T(c, "先处理当前任务"))
				}
				if m.button(c, locale.T(c, "新建工作组"), true, !available || !w.Ready || h.busy) {
					h.groupGoal = ""
					h.panel = "group"
				}
				if goal := strings.TrimSpace(h.view.Goal); goal != "" && available && w.Ready && h.goal == "" && len(h.parts) == 0 {
					line(c)
					ui.Text(c, goal).MaxLines(3).FontSize(assets.ReadingSize(c, 14))
					if m.button(c, locale.T(c, "拆分任务"), false, h.busy) {
						h.groupGoal = goal
						h.panel = "group"
					}
				}
			})
			return
		}
		if !wide && !preview {
			line(c)
		}
		showActions = true
		overview := func() {
			if preview {
				title(c, locale.T(c, "智能分工")+" · "+active.Name)
			} else {
				title(c, active.Name+locale.T(c, " · 模块分工"))
			}
			if goal := strings.TrimSpace(h.view.Goal); goal != "" && h.goal == "" && len(h.parts) == 0 {
				if m.button(c, locale.T(c, "复用任务"), false, h.busy) {
					h.goal = goal
				}
			}
			if preview {
				assets.ProposalField(c, &h.goal, 88).Placeholder(locale.T(c, "项目目标，每行一个实施步骤…"))
				assets.Enter(c, ui.Column(c).Gap(10)).Children(func() {
					draft = h.proposal.Preview(c, h.goal, w.Crew, true, func(id string, size float32) { avatar(c, findMember(w, id), size) })
				})
				return
			}
			ui.TextArea(c, &h.goal).Height(80).Placeholder(locale.T(c, "项目目标，每行一个实施步骤…"))
			ui.Checkbox(c, &h.failover, locale.T(c, "限流、额度不足或失败时切换组内候补"))
			if len(h.parts) == 0 {
				muted(c, locale.T(c, "自动接力会选择规划、实现与复核成员。也可以手动指定每个模块及其上游依赖。"))
				if len(w.Crew) > 0 && m.button(c, locale.T(c, "智能分工"), true, !w.Ready || h.busy) {
					h.proposal.Open = true
				}
				if m.button(c, locale.T(c, "自动接力 · 生成计划"), len(w.Crew) == 0, !w.Ready || h.busy || h.outstanding != nil || strings.TrimSpace(h.goal) == "") {
					m.issue(h, link.Operation{Kind: "team", Mode: "auto", Text: h.goal, Failover: h.failover})
				}
			}
			if len(h.parts) > 0 {
				h.node = min(h.node, len(h.parts)-1)
				a := partGraph(h.parts)
				jump := false
				if len(h.parts) > 1 {
					if i := assets.ExecutionOrder(c, a.Waves, h.node, true, func(i int) string { return h.parts[i].Goal }); i >= 0 {
						h.node = i
						jump = true
					}
				}
				if m.flow(c, h.parts, w, &h.node, jump) || jump {
					h.moduleCollapsed, h.revealModule = false, true
				}
				if len(h.parts) > 1 {
					if s, ok := a.First(); ok {
						ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, locale.T(c, "建议连接")+" · "+locale.T(c, s.Reason)).FontSize(13).Grow(1).TextColor(c.Theme().Accent)
							if m.button(c, fmt.Sprintf("＋ %02d → %02d", s.From+1, s.To+1), false, false) {
								linkParts(h, s)
							}
						})
					}
				}
			}

			if split {
				line(c)
				for i, p := range h.parts {
					name := p.Goal
					if name == "" {
						name = locale.T(c, "模块目标")
					}
					detail := locale.T(c, p.Kind)
					if p.Scope != "" {
						detail += "  ·  " + p.Scope
					}
					if rowItem(c, name, fmt.Sprintf("%02d   %s", i+1, detail), i == h.node, false) {
						h.node = i
					}
				}
			}
		}
		editor := func() {
			remove := -1
			for i := range h.parts {
				if h.node != i {
					continue
				}
				p := &h.parts[i]
				if h.revealModule && !split {
					ui.Box(c).Height(1).ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart})
				}
				h.revealModule = false
				assets.Change(c, ui.Column(c).Gap(8).Radius(12).Background(c.Theme().Surface).Padding(12), fmt.Sprint(i)).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						tag(c, fmt.Sprintf(locale.T(c, "模块 %02d"), i+1), c.Theme().Accent)
						ui.Box(c).Grow(1)
						if !split {
							label := locale.T(c, "收起")
							if h.moduleCollapsed {
								label = locale.T(c, "展开")
							}
							if m.button(c, label, false, false) {
								h.moduleCollapsed = !h.moduleCollapsed
							}
						}
						if glyph(c, xmark, locale.T(c, "移除模块"), false, false) {
							remove = i
						}
					})
					if !split && h.moduleCollapsed {
						ui.Text(c, p.Goal).SingleLine().FontSize(13)
						return
					}
					ui.Row(c).Gap(3).Children(func() {
						for _, role := range []string{"规划", "实现", "复核"} {
							if choice(c, locale.T(c, role), p.Kind == role) && role != p.Kind {
								p.Kind = role
								p.Member = ""
								p.Backup = ""
								p.Node, p.Peer, p.Scope = "", "", ""
							}
						}
					})
					eligible := func(a link.Member) bool {
						return slices.Contains(active.Members, a.ID) && !a.Disabled && (p.Kind == "实现" && a.Writer || p.Kind != "实现" && a.Reader)
					}
					memberPick(c, &p.Member, w, eligible)
					ui.TextArea(c, &p.Goal).Height(54).Placeholder(locale.T(c, "模块目标"))
					if p.Kind == "实现" {
						field(c, locale.T(c, "修改范围 · 仓库相对路径"), &p.Scope)
						route := link.Assignment{Node: p.Node, Peer: p.Peer}
						m.destinationPicker(c, h, &route, false)
						p.Node, p.Peer = route.Node, route.Peer
					}
					if h.failover && p.Node == "" {
						muted(c, locale.T(c, "候补 · 留空自动选择"))
						memberPick(c, &p.Backup, w, func(a link.Member) bool { return eligible(a) && a.ID != p.Member })
						if p.Backup != "" && m.button(c, locale.T(c, "恢复自动选择"), false, false) {
							p.Backup = ""
						}
					}
					if i > 0 {
						muted(c, locale.T(c, "等待以下模块完成 · 不选即并行"))
						ui.Row(c).Gap(4).Wrap().Children(func() {
							for k := range i {
								on := slices.Contains(p.After, k)
								if choice(c, fmt.Sprintf("%02d", k+1), on) {
									if on {
										p.After = slices.DeleteFunc(p.After, func(n int) bool { return n == k })
									} else {
										p.After = append(p.After, k)
									}
								}
							}
						})
					}
				})
			}
			if remove >= 0 {
				h.parts = slices.Delete(h.parts, remove, remove+1)
				for i := range h.parts {
					p := &h.parts[i]
					p.After = slices.DeleteFunc(p.After, func(k int) bool { return k == remove })
					for j, k := range p.After {
						if k > remove {
							p.After[j]--
						}
					}
				}
			}

		}
		if split {
			ui.Row(c).AlignItems(ui.Stretch).Basis(0).Grow(1).Children(func() {
				sectionBody(c, ui.Scroll(c).Key("canvas").Basis(0).Grow(1), 14, overview)
				ui.Box(c).Width(1).Background(c.Theme().Border)
				sectionBody(c, ui.Scroll(c).Key(fmt.Sprint("module", h.node)).Basis(0).Grow(1), 14, editor)
			})
		} else {
			overview()
			editor()
		}
	}
	if split {
		content()
	} else {
		if preview {
			section(c, "preview", func() {
				ui.Row(c).Children(func() {
					ui.Box(c).Grow(1)
					ui.Column(c).Basis(0).MaxWidth(680).Grow(100).Gap(10).Children(content)
					ui.Box(c).Grow(1)
				})
			})
		} else {
			section(c, "groups"+h.panel, content)
		}
	}
	if !showActions || h.panel == "group" {
		return
	}
	if preview {
		line(c)
		ui.Column(c).Padding(4, 12).Gap(4).Children(func() {
			ui.Row(c).Center().Children(func() { muted(c, locale.T(c, "本地预览，不调用模型")) })
			ui.Row(c).Wrap().Justify(ui.Center).AlignItems(ui.Center).Gap(8).Children(func() {
				if m.button(c, locale.T(c, "返回"), false, false) {
					h.proposal.Open = false
				}
				if m.button(c, locale.T(c, "在画布中编辑"), true, len(draft) == 0 || h.busy || !w.Ready || h.outstanding != nil) {
					h.parts = draft
					h.proposal.Open = false
					h.node = 0
					h.moduleCollapsed = false
				}
			})
		})
		return
	}
	invalid := slices.ContainsFunc(h.parts, func(p link.Part) bool {
		return p.Member == "" || (p.Kind == "实现" && strings.TrimSpace(p.Goal) == "") || p.Node != "" && (!m.routeValid(h, p.Node, p.Peer) || strings.TrimSpace(p.Scope) == "")
	})
	suggestion, ok := partGraph(h.parts).First()
	conflict := ok && suggestion.Reason == deps.Overlap
	line(c)
	ui.Column(c).Padding(4, 12).Children(func() {
		switch {
		case !w.Ready:
			muted(c, locale.T(c, "先处理当前任务"))
		case conflict:
			muted(c, locale.T(c, suggestion.Reason))
		case invalid:
			muted(c, locale.T(c, "请核对执行主机、成员和修改范围"))
		}
		ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			if wide {
				ui.Box(c).Grow(1)
			}
			if len(h.parts) < 6 && m.button(c, locale.T(c, "＋ 添加模块"), false, false) {
				h.node = len(h.parts)
				h.moduleCollapsed, h.revealModule = false, true
				h.parts = append(h.parts, link.Part{Kind: "实现"})
			}
			if len(h.parts) > 0 && m.button(c, locale.T(c, "核对协作计划"), true, conflict || invalid || !w.Ready || h.busy || h.outstanding != nil || strings.TrimSpace(h.goal) == "") {
				parts := slices.Clone(h.parts)
				for i := range parts {
					parts[i].After = slices.Clone(parts[i].After)
				}
				m.issue(h, link.Operation{Kind: "team", Text: h.goal, Parts: parts, Failover: h.failover})
			}
		})
	})
}

func partGraph(parts []link.Part) deps.Analysis {
	nodes := make([]deps.Node, len(parts))
	for i, p := range parts {
		role := deps.Write
		switch p.Kind {
		case "规划":
			role = deps.Plan
		case "复核":
			role = deps.Review
		}
		nodes[i] = deps.Node{Role: role, Scope: p.Scope, After: p.After}
	}
	return deps.Analyze(nodes, nil)
}

// Touch cards are displayed in topological order. Remap the full assignment,
// including remote destination and fallback, when linking a later prerequisite.
func linkParts(h *host, s deps.Suggestion) {
	p := &h.parts[s.To]
	p.After = append(p.After, s.From)
	h.node = s.To
	if s.From < s.To {
		return
	}
	var order []int
	for _, wave := range partGraph(h.parts).Waves {
		order = append(order, wave...)
	}
	next := make([]link.Part, len(order))
	for i, k := range order {
		next[i] = h.parts[k]
		for d, prev := range next[i].After {
			next[i].After[d] = slices.Index(order, prev)
		}
	}
	h.node = slices.Index(order, s.To)
	h.parts = next
}
