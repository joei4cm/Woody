package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/team"
)

var moveEarlier = assets.Icon("move-earlier")
var moveLater = assets.Icon("move-later")

func (m *Model) relayForm(c *ui.Context, p paint, ids []string) {
	readers := m.readerIDs()
	_, h := c.Size()
	planning, review := !m.skipPlan, !m.skipReview
	ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Checkbox(c, &planning, locale.T(c, "只读规划"))
		ui.Checkbox(c, &review, locale.T(c, "只读复核"))
		m.skipPlan, m.skipReview = !planning, !review
		ui.Box(c).Grow(1)
		ui.Checkbox(c, &m.failover, locale.T(c, "自动切换"))
		if glyph(c, p, iconPlus, locale.T(c, "添加实现步骤"), locale.T(c, "添加实现步骤"), false, len(m.steps) >= team.MaxJobs-2 || len(ids) == 0, true) {
			m.steps = append(m.steps, relayStep{Job: team.Job{Member: ids[0]}})
			m.expanded = len(m.steps) + 1
			m.customized = true
		}
	})
	var action func()
	total, covered := 0, 0
	ui.Scroll(c).MaxHeight(max(145, min(440, h-390))).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			stage := func(key int, title string, icon *ui.SVG, id, backup *string, choices []string, step *relayStep) {
				total++
				hasBackup, edit := m.relayStage(c, p, key, title, icon, id, backup, choices, step)
				if hasBackup {
					covered++
				}
				if edit != nil {
					action = edit
				}
			}
			if planning {
				stage(1, locale.T(c, "规划"), iconPlan, &m.planner, &m.planBackup, readers, nil)
			}
			for i := range m.steps {
				j := &m.steps[i]
				stage(i+2, fmt.Sprintf(locale.T(c, "实现 %02d"), i+1), iconAgentLocal, &j.Member, &j.backup, ids, j)
			}
			if review {
				stage(team.MaxJobs, locale.T(c, "复核"), iconDiff, &m.reviewer, &m.reviewBackup, readers, nil)
			}
		})
	})
	if action != nil {
		action()
		m.customized = true
		m.teamError = ""
	}
	note := locale.T(c, "展开阶段可调整分工和顺序。调用失败时停止，已完成的阶段不会写入当前仓库。")
	if m.failover {
		note = fmt.Sprintf(locale.T(c, "%d / %d 个阶段有候补 · 额度耗尽、限流或调用失败时，按顺序从上一步成果继续。"), covered, total)
	}
	if m.teamError != "" {
		ui.Text(c, locale.T(c, m.teamError)).TextColor(p.red).FontSize(12)
	} else {
		ui.Text(c, note).FontSize(12).TextColor(p.ink2)
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf(locale.T(c, "%d 个阶段 · 每次调用可能单独计费"), total)).Grow(1).TextColor(p.ink2).FontSize(12)
		m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { m.teamOpen = false })
		m.actionButton(c, p, locale.T(c, "核对接力"), iconRelay, true, (planning || review) && len(readers) == 0 || len(ids) == 0 || strings.TrimSpace(m.goal) == "", m.planTeam)
	})
}

func (m *Model) relayStage(c *ui.Context, p paint, key int, title string, icon *ui.SVG, id, backup *string, choices []string, step *relayStep) (covered bool, action func()) {
	scope, detail := "", locale.T(c, "梳理约束与验收条件")
	if key == team.MaxJobs {
		detail = locale.T(c, "复核本轮差异与风险")
	}
	if step != nil {
		scope = strings.TrimSpace(step.Scope)
		detail = step.Goal
		if detail == "" {
			detail = locale.T(c, "填写任务内容")
		}
		if scope != "" {
			detail = limited(detail, 16) + "  ·  " + filepath.Base(scope)
		} else if _, cli := m.binding(*id); cli == "" {
			detail += locale.T(c, "  ·  待指定文件")
		}
	}
	options := m.alternatives(*id, scope, choices, step != nil)
	backups := m.queue(options, *backup)
	if len(backups) > 0 {
		covered = true
	}
	open := m.expanded == key
	bg := p.subtle
	if open {
		bg = p.active
	}
	ui.Column(c).Gap(8).Radius(12).Background(bg).Padding(6, 10).Children(func() {
		b := ui.ButtonBase(c).Label(locale.T(c, "编辑")+title).Height(48).AlignItems(ui.Center).Padding(0, 5).Gap(10).Radius(8)
		if b.Hovered() {
			b.Background(p.hover)
		}
		b.Children(func() {
			ui.Icon(c, icon).FontSize(18).TextColor(p.brand)
			ui.Text(c, title).Width(62).FontSize(13).Bold()
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				name := locale.T(c, "待分配")
				if *id != "" {
					name = m.relayName(*id)
				}
				ui.Text(c, limited(name, 26)).Tooltip(name).Bold().SingleLine().FontSize(13)
				ui.Text(c, limited(detail, 38)).SingleLine().FontSize(12).TextColor(p.ink2).Tooltip(strings.TrimSpace(detail + " " + scope))
			})
			if m.failover {
				var names, full []string
				for _, k := range backups {
					names = append(names, m.agentDisplayName(k))
					full = append(full, m.relayName(k))
				}
				hint := locale.T(c, "无可用候补")
				if *backup == noBackup {
					hint = locale.T(c, "本步不切换")
				} else if len(names) > 0 {
					hint = "→  " + strings.Join(names, "  →  ")
				}
				help := hint
				if len(full) > 0 {
					help = strings.Join(full, " → ")
				} else if step != nil && scope == "" && *backup != noBackup {
					help = locale.T(c, "指定单个现有文件后，可由启用文件工具的 API 接手")
				}
				ui.Text(c, limited(hint, 21)).SingleLine().TextColor(p.brand).FontSize(12).Tooltip(help)
			}
			ic := iconDown
			if open {
				ic = iconTune
			}
			ui.Icon(c, ic).FontSize(15).TextColor(p.ink2)
		})
		if b.Clicked() {
			m.expanded = key
			if open {
				m.expanded = 0
			}
		}
		if !open {
			return
		}
		ui.Column(c).Padding(0, 4, 6, 4).Gap(8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locale.T(c, "主选")).FontSize(12).TextColor(p.ink2)
				if len(choices) > 0 {
					old := *id
					m.memberSelect(c, id, choices)
					if old != *id {
						*backup = ""
						m.customized = true
					}
				} else {
					ui.Text(c, locale.T(c, "组内无可用成员")).TextColor(p.amber)
				}
				if m.failover {
					ui.Text(c, locale.T(c, "候补")).FontSize(12).TextColor(p.ink2)
					opts := []option{{"", locale.T(c, "自动推荐")}, {noBackup, locale.T(c, "不切换")}}
					for i, v := range options {
						opts = append(opts, option{v, fmt.Sprintf("%d  %s", i+1, m.relayName(v))})
					}
					choose(c, *backup, opts, func(v string) { *backup = v; m.customized = true })
				}
			})
			if step != nil {
				action = m.relayEdit(c, p, key, step)
			}
		})
	})
	return covered, action
}

func (m *Model) relayEdit(c *ui.Context, p paint, key int, step *relayStep) (action func()) {
	idx := key - 2
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		oldGoal, oldScope := step.Goal, step.Scope
		singleInput(c, &step.Goal, m.currentDensity(), p).Grow(1).Placeholder(locale.T(c, "任务与验收条件"))
		hint := locale.T(c, "文件或目录 · 可选")
		if _, cli := m.binding(step.Member); cli == "" {
			hint = locale.T(c, "必填 · 单个现有文件")
		}
		singleInput(c, &step.Scope, m.currentDensity(), p).Width(194).Placeholder(hint)
		if step.Goal != oldGoal || step.Scope != oldScope {
			m.customized = true
		}
		move := func(to int) {
			action = func() { m.steps[idx], m.steps[to] = m.steps[to], m.steps[idx]; m.expanded = to + 2 }
		}
		if glyph(c, p, moveEarlier, locale.T(c, "上移步骤"), locale.T(c, "提前执行"), false, idx == 0, true) {
			move(idx - 1)
		}
		if glyph(c, p, moveLater, locale.T(c, "下移步骤"), locale.T(c, "稍后执行"), false, idx+1 == len(m.steps), true) {
			move(idx + 1)
		}
		if glyph(c, p, iconClose, locale.T(c, "移除步骤"), locale.T(c, "移除这个实现步骤"), false, len(m.steps) == 1, true) {
			action = func() { m.steps = append(m.steps[:idx], m.steps[idx+1:]...); m.expanded = 0 }
		}
	})
	return action
}
