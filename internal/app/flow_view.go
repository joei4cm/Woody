package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/team"
)

var iconFlow = assets.Icon("flow")
var iconLayout = assets.Icon("layout")

func (m *Model) flowPanel(c *ui.Context, p paint, back, panel ui.Element) {
	f := &m.flow
	w, h := c.Size()
	styleToolPanel(back, panel, p, min(1210, w-32))
	panel.Height(min(812, h-36)).Padding(18).Gap(12)
	ids := m.teamMembers()
	wg, _ := m.activeWorkgroup()
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		assets.Heading(c, iconFlow).TextColor(p.brand)
		ui.Text(c, locale.T(c, "协作画布")).FontSize(18).Bold()
		ui.Text(c, wg.Name).FontSize(13).TextColor(p.ink2).Grow(1).SingleLine()
		m.toggleInspector(c, p, "模块设置")
		ui.Checkbox(c, &m.failover, locale.T(c, "自动切换"))
		ui.Box(c).Size(1, 18).Background(p.lineStrong)
		if glyph(c, p, iconLayout, locale.T(c, "自动布局"), locale.T(c, "按依赖重新排列"), false, false, true) {
			f.arrange()
		}
		m.actionButton(c, p, locale.T(c, "添加模块"), iconPlus, false, len(f.nodes) >= team.MaxJobs, func() {
			n := module{position: f.vacant()}
			if len(ids) > 0 {
				n.Member = ids[len(f.nodes)%len(ids)]
			}
			f.nodes = append(f.nodes, n)
			f.selected = len(f.nodes) - 1
			f.linking = 0
			m.teamError = ""
		})
	})
	ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Text(c, locale.T(c, "工程目标")).FontSize(13).TextColor(p.ink2)
		if strings.Contains(m.goal, "\n") {
			ui.TextArea(c, &m.goal).Height(52).Grow(1)
		} else {
			singleInput(c, &m.goal, m.currentDensity(), p).Grow(1).Placeholder(locale.T(c, "这次协作要交付什么？"))
		}
	})
	m.dependencyBar(c, p)
	ui.Row(c).Grow(1).Gap(14).AlignItems(ui.Stretch).Children(func() {
		m.flowSurface(c, p, f.nodes, true)
		bar := &m.panelSet("模块设置").Secondary
		if size := bar.Extent(min(256, w*.27), 216, min(420, w*.4)); size > 0 {
			ui.Column(c).Width(size).Padding(0, 0, 0, 6).Children(func() {
				ui.Scroll(c).Key(f.selected).Grow(1).Children(func() {
					assets.Change(c, ui.Column(c).Padding(8).Radius(11).Background(p.elevated).Border(1, p.line), f.selected).Children(func() { m.flowInspector(c, p, ids) })
				})
				bar.Grip(c, locale.T(c, "模块设置"), true, -1, size, 216, min(420, w*.4), m.saveLayout)
			})
		}
	})
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		hint := fmt.Sprintf(locale.T(c, "%d 个模块 · 拖动卡片排布，从右侧圆点连到下游。无依赖的模块可并行。"), len(f.nodes))
		tone := p.ink2
		if f.linking != 0 {
			hint = fmt.Sprintf(locale.T(c, "从 %02d 连接 · 选择下游模块，点空白取消"), f.linking)
			tone = p.brand
		}
		if m.teamError != "" {
			hint = m.teamError
			tone = p.red
		}
		ui.Text(c, hint).TextColor(tone).FontSize(12).Grow(1)
		m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { m.teamOpen = false })
		m.actionButton(c, p, locale.T(c, "核对分工"), iconPlay, true, len(ids) == 0 || strings.TrimSpace(m.goal) == "", m.planTeam)
	})
}

func (m *Model) flowInspector(c *ui.Context, p paint, ids []string) {
	f := &m.flow
	n := &f.nodes[f.selected]
	ui.Column(c).Gap(10).Padding(4, 3).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf(locale.T(c, "模块 %02d"), f.selected+1)).Bold().FontSize(16).Grow(1)
			if glyph(c, p, iconClose, locale.T(c, "删除模块"), locale.T(c, "删除模块与关联连线"), false, len(f.nodes) == 1, true) {
				f.remove(f.selected)
				m.teamError = ""
			}
		})
		label := func(t string) { ui.Text(c, t).FontSize(12).TextColor(p.ink2) }
		ui.Row(c).Children(func() {
			opts := []option{{"work", locale.T(c, "实现 · 可写入")}, {"plan", locale.T(c, "规划 · 只读")}, {"review", locale.T(c, "复核 · 只读")}}
			choose(c, opts[n.kind].key, opts, func(key string) {
				for i, o := range opts {
					if o.key == key {
						n.kind = moduleKind(i)
					}
				}
				n.backup = ""
				m.teamError = ""
			})
		})
		if n.kind != implementation {
			ids = m.readerIDs()
		}
		label(locale.T(c, "任务与验收条件"))
		ui.TextArea(c, &n.Goal).Height(64).Placeholder(locale.T(c, "这个模块要完成什么？"))
		label(locale.T(c, "负责成员"))
		if len(ids) > 0 {
			ui.Row(c).Children(func() {
				old := n.Member
				m.memberSelect(c, &n.Member, ids)
				if old != n.Member {
					n.backup = ""
					m.teamError = ""
				}
			})
		} else {
			label(locale.T(c, "暂无可用成员"))
		}
		if n.kind == implementation {
			hint := locale.T(c, "文件或目录 · 可选")
			if _, cli := m.binding(n.Member); cli == "" {
				hint = locale.T(c, "必填 · 单个现有文本文件")
			}
			label(locale.T(c, "写入范围"))
			singleInput(c, &n.Scope, m.currentDensity(), p).Placeholder(hint)
		}
		if m.failover {
			options := m.alternatives(n.Member, strings.TrimSpace(n.Scope), ids, n.kind == implementation)
			opts := []option{{"", locale.T(c, "自动推荐")}, {noBackup, locale.T(c, "不切换")}}
			for i, id := range options {
				opts = append(opts, option{id, fmt.Sprintf("%d  %s", i+1, m.relayName(id))})
			}
			label(locale.T(c, "候补成员"))
			ui.Row(c).Children(func() { choose(c, n.backup, opts, func(v string) { n.backup = v }) })
			var names []string
			for _, id := range m.queue(options, n.backup) {
				names = append(names, m.agentDisplayName(id))
			}
			if len(names) == 0 {
				label(locale.T(c, "本模块无候补"))
			} else {
				label(strings.Join(names, " → "))
			}
		}
		ui.Box(c).Height(1).Background(p.line)
		label(locale.T(c, "上游依赖"))
		if len(n.After) == 0 {
			label(locale.T(c, "可直接开始"))
		}
		remove := -1
		for k, d := range n.After {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				p.fonts.Monospace(ui.Text(c, fmt.Sprintf("%02d", d+1))).FontSize(12).TextColor(p.brand)
				ui.Text(c, f.nodes[d].Goal).Grow(1).SingleLine().FontSize(13)
				if glyph(c, p, iconClose, fmt.Sprintf(locale.T(c, "断开上游 %d"), d+1), locale.T(c, "移除这条依赖"), false, false, true) {
					remove = k
				}
			})
		}
		if remove >= 0 {
			n.After = slices.Delete(n.After, remove, remove+1)
			m.teamError = ""
		}
	})
}

func (m *Model) flowHistory(c *ui.Context, p paint) {
	if m.flowPreview == "" {
		return
	}
	for _, task := range m.projectTasks() {
		if task.ID != m.flowPreview || len(task.Parts) == 0 {
			continue
		}
		open := true
		ui.DialogBase(c, &open, func(back, panel ui.Element) {
			assets.Enter(c, panel)
			w, h := c.Size()
			styleToolPanel(back, panel, p, min(w-44, 1100))
			panel.Height(min(680, h-52))
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				assets.Heading(c, iconFlow).TextColor(p.brand)
				ui.Text(c, locale.T(c, "协作画布")).Bold()
				ui.Text(c, task.Description).Grow(1).SingleLine().TextColor(p.ink2)
				statusPill(c, p, task.Status)
				if glyph(c, p, iconClose, locale.T(c, "关闭画布"), locale.T(c, "关闭画布"), false, false, true) {
					open = false
				}
			})
			m.flowSurface(c, p, recordedFlow(task.Parts), false)
		})
		if !open {
			m.flowPreview = ""
		}
		return
	}
	m.flowPreview = ""
}
