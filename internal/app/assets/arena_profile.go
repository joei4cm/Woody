package assets

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/arena"
)

func (u arenaUI) kind(kind string) string {
	switch kind {
	case "fix":
		return u.tr("修复问题")
	case "feature":
		return u.tr("新功能")
	case "refactor":
		return u.tr("重构代码")
	default:
		return u.tr("常规任务")
	}
}

func (u arenaUI) engineName(id string) string {
	switch id {
	case "":
		return u.tr("自动")
	case "api":
		return u.tr("直连 API")
	case "codex":
		return "Codex"
	case "claude":
		return "Claude Code"
	case "opencode":
		return "OpenCode"
	}
	return id
}

func (u arenaUI) engineMark(id string, size float32) {
	if id == "" {
		symbol(u.c, Experiment, size-3).TextColor(u.c.Theme().Accent)
	} else {
		ProviderMark(u.c, id, id != "api", size)
	}
}

// The host uses an empty string for direct API results, while the picker
// uses it to mean automatic. Keep those two states separate on the wire.
func explicitEngine(id string) string {
	if id == "" {
		return "api"
	}
	return id
}

func (u arenaUI) choices() bool {
	c, v := u.c, u.view
	engines := []string{"", "api"}
	for _, id := range v.Harnesses {
		if (id == "codex" || id == "claude" || id == "opencode") && !slices.Contains(engines, id) {
			engines = append(engines, id)
		}
	}
	version2 := v.TaskKind != "" || len(engines) > 2
	engine := func() {
		labels := make([]string, len(engines))
		for i, id := range engines {
			labels[i] = u.engineName(id)
		}
		u.pick(u.tr("执行引擎"), engines, labels, &u.harness)
	}
	strategy := func() {
		choices := []string{"", "direct", "repair"}
		if v.Autonomous {
			choices = append(choices, "autonomous")
			if v.Rival != nil && len(v.RivalFiles) > 4 {
				choices = []string{"autonomous"}
			}
		}
		labels := make([]string, len(choices))
		for i, value := range choices {
			labels[i] = u.strategyName(value)
		}
		u.pick(u.tr("运行方式"), choices, labels, &u.strategy)
	}
	available := false
	member := func() {
		names, ids := []string{u.tr("自动分配")}, []string{""}
		for _, a := range v.Members {
			id := explicitEngine(v.MemberHarness[a.ID])
			if u.harness != "" && id != u.harness {
				continue
			}
			name := a.Name
			if len(engines) > 2 && u.harness == "" {
				name = u.engineName(id) + " · " + name
			}
			names = append(names, fmt.Sprintf("%02d  %s", len(ids), name))
			ids = append(ids, a.ID)
		}
		available = len(ids) > 1
		if !available {
			names[0] = u.tr("暂无可用成员")
		}
		u.pick(u.tr("执行成员"), ids, names, &u.member)
	}
	ui.Row(c).Gap(8).Children(func() {
		if version2 {
			engine()
		}
		if !version2 || u.wide {
			member()
		}
		strategy()
	})
	if version2 && !u.wide {
		ui.Row(c).Children(member)
	}
	if v.Rival != nil && v.Rival.Record.Route.Key != "" && v.Rival.Record.Route.Key == u.member && v.Rival.Record.Route.Strategy == u.strategy {
		u.note(u.tr("保留原结果，换一条路线试跑相同文件。确认后另计预算。"))
		return false
	}
	if u.strategy == "autonomous" {
		return u.selectReviewer() && available
	}
	return available
}

func (u arenaUI) engineHelp() {
	c, t := u.c, u.c.Theme()
	label := u.tr("启用隔离引擎")
	b := Control(c).MinHeight(u.height()).Label(label).Expanded(u.help).Gap(6).AlignItems(ui.Center)
	if b.Clicked() {
		u.help = !u.help
		u.copiedBuild = ""
	}
	b.Children(func() {
		ink := t.TextMuted
		if b.Focused() || b.Hovered() || u.help {
			ink = t.Accent
		}
		PressIcon(c, b, terminalMark).TextColor(ink)
		ui.Text(c, label).Grow(1).Basis(0).FontSize(LabelSize(c, 12)).TextColor(ink)
		for _, id := range u.view.Harnesses {
			u.engineMark(id, 18)
		}
		if u.help {
			Inline(c, learnClose).TextColor(ink)
		} else {
			Inline(c, learnOpen).TextColor(ink)
		}
	})
	if !u.help {
		return
	}
	Enter(c, ui.Column(c).Gap(7).Padding(10).Radius(9).Background(t.SurfaceHover)).Children(func() {
		u.note(u.tr("在主机预装可信的本地 Docker 镜像。Woody 在规划新任务后自动检测，使用已定价的直连 API 成员提供模型。"))
		if len(u.view.Harnesses) < 3 {
			u.note(u.tr("从 Woody 源码根目录运行复制的构建命令。"))
		}
		for _, id := range []string{"codex", "claude", "opencode"} {
			ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
				u.engineMark(id, 20)
				(Typefaces{}).Monospace(ui.Text(c, "woody-arena:"+id)).FontSize(LabelSize(c, 12)).Direction(ui.LeftToRight).Grow(1).Basis(0).Selectable()
				if slices.Contains(u.view.Harnesses, id) {
					ui.Text(c, u.tr("已安装")).TextColor(t.Success).FontSize(LabelSize(c, 12)).MaxWidthPercent(32)
				} else {
					// Build only from local constants, never text sent by a peer.
					cmd := "docker build --build-arg HARNESS=" + id + " -t woody-arena:" + id + " scripts/arena"
					label, icon := u.tr("复制命令"), shelfCopy
					if u.copiedBuild == id {
						label, icon = u.tr("已复制"), arenaCheck
					}
					b := Control(c).MinHeight(u.height()).MaxWidthPercent(45).Gap(4).Padding(0, 5).Label(label + " · " + u.engineName(id)).Tooltip(cmd).AlignItems(ui.Center)
					b.Children(func() {
						PressIcon(c, b, icon).TextColor(t.Accent)
						ui.Text(c, label).TextColor(t.Accent).FontSize(LabelSize(c, 12)).Shrink(1)
					})
					if b.Clicked() {
						c.WriteClipboard(cmd)
						u.copiedBuild = id
					}
				}
			})
		}
	})
}

// A profile is descriptive evidence, never an implicit choice. Selecting
// one fills only this device's form; preview must still verify it on host.
func (u arenaUI) profiles() {
	v, c, t := u.view, u.c, u.c.Theme()
	if v.TaskKind == "" {
		return
	}
	title := u.tr("项目能力画像")
	ui.Column(c).Padding(0, 9).Radius(9).Background(t.SurfaceHover).Children(func() {
		b := Control(c).MinHeight(u.height() + 6).Label(title).Gap(7).AlignItems(ui.Center)
		if b.Clicked() {
			u.profileOpen = !u.profileOpen
			u.profileLimit = 2
		}
		b.Expanded(u.profileOpen).Children(func() {
			ink := t.Text
			if b.Hovered() || b.Focused() || u.profileOpen {
				ink = t.Accent
			}
			PressIcon(c, b, learnHistory).TextColor(t.Accent)
			ui.Text(c, title).Grow(1).Basis(0).FontSize(LabelSize(c, 13)).FontWeight(550).TextColor(ink)
			ui.Text(c, u.kind(v.TaskKind)).FontSize(LabelSize(c, 12)).TextColor(t.Accent).MaxWidthPercent(36)
			if u.profileOpen {
				Inline(c, learnClose).TextColor(ink)
			} else {
				Inline(c, learnOpen).TextColor(ink)
			}
		})
		if !u.profileOpen {
			return
		}
		Enter(c, ui.Column(c).Gap(9).Padding(0, 0, 10, 0)).Children(func() {
			if len(v.Profiles) == 0 {
				u.note(u.tr("暂无同类试跑记录，按预算和所选偏好推荐。"))
				return
			}
			u.note(u.tr("近 30 天同类项目测试，按均衡模式排序。标记从左到右显示最近 8 次结果。"))
			limit := min(max(2, u.profileLimit), len(v.Profiles))
			for _, p := range v.Profiles[:limit] {
				u.profile(p)
			}
			if limit < len(v.Profiles) {
				ui.Row(c).Justify(ui.Center).Children(func() {
					if u.button(u.tr("加载更多"), learnOpen, false, false) {
						u.profileLimit = limit + 3
					}
				})
			}
		})
	})
}

func (u arenaUI) match(matching, total int, confidence string) {
	detail := fmt.Sprintf("%s  %d / %d", u.kind(u.view.TaskKind), matching, total)
	if confidence != "" {
		level := "低"
		if confidence == "high" {
			level = "高"
		} else if confidence == "medium" {
			level = "中"
		}
		detail += "    ·    " + u.tr("可信度") + "  " + u.tr(level)
	}
	u.note(detail)
}

func (u arenaUI) profile(p arena.Profile) {
	c, v, t := u.c, u.view, u.c.Theme()
	s := p.Stats
	if s.Runs == 0 && p.Revisions == 0 {
		return
	}
	engine := explicitEngine(p.Harness)
	ui.Column(c).Gap(7).Radius(8).Padding(9).Background(t.Surface).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			u.engineMark(engine, 22)
			ui.Text(c, u.engineName(engine)).Grow(1).Basis(0).FontWeight(600).FontSize(LabelSize(c, 13))
			ui.Text(c, u.strategyName(p.Strategy)).TextColor(t.Accent).FontSize(LabelSize(c, 12)).MaxWidthPercent(45)
		})
		ui.Text(c, p.Name).Direction(ui.LeftToRight).FontSize(LabelSize(c, 12)).TextColor(t.TextMuted)
		if s.Runs == 0 {
			u.headline(arenaExplore, u.tr("返修通过"), fmt.Sprintf("%d / %d", p.Recovered, p.Revisions))
			u.reviewerName(p.Reviewer)
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%d / 100   ·   n = %d", s.Score, s.Runs)).Direction(ui.LeftToRight).Grow(1).Basis(0).FontFeatures("tnum").FontWeight(550).FontSize(LabelSize(c, 12))
			u.recent(p.Recent)
		})
		n := float64(s.Runs)
		u.metrics(fmt.Sprintf("%.0f%%", 100*float64(s.Passed)/n), fmt.Sprintf("%.1f", float64(s.Repairs)/n), fmt.Sprintf("%.1f s", float64(s.Millis)/1000/n), withEstimate((s.Cost+s.Runs-1)/s.Runs, s.Estimated))
		if p.Strategy == "autonomous" {
			u.qualityHistory(s)
			if p.Revisions > 0 {
				u.note(fmt.Sprintf("%s  %d / %d", u.tr("返修通过"), p.Recovered, p.Revisions))
			}
			u.reviewerName(p.Reviewer)
		}
		u.match(p.Matching, s.Runs, p.Confidence)
		present := slices.ContainsFunc(v.Members, func(m arena.Candidate) bool { return m.ID == p.Key && explicitEngine(v.MemberHarness[p.Key]) == engine })
		if v.Rival != nil && v.Rival.Record.Route.Key == p.Key && v.Rival.Record.Route.Strategy == p.Strategy {
			present = false
		}
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			if p.Strongest != "" {
				ui.Text(c, u.tr("擅长")+"  "+u.kind(p.Strongest)).Grow(1).Basis(0).FontSize(LabelSize(c, 12)).TextColor(t.TextMuted)
			} else {
				ui.Box(c).Grow(1)
			}
			if p.Strategy == "autonomous" {
				present = present && v.Autonomous && p.Reviewer != "" && (!u.fixedReviewer() || v.Rival.Record.Route.Reviewer == p.Reviewer)
			}
			if u.button(u.tr("使用此方案"), arenaCheck, false, !present || u.busy) {
				u.harness, u.member, u.strategy, u.reviewer = engine, p.Key, p.Strategy, p.Reviewer
				u.profileOpen = false
			}
		})
	})
}

func (u arenaUI) recent(recent []bool) {
	c, t := u.c, u.c.Theme()
	if len(recent) == 0 {
		return
	}
	recent = recent[max(0, len(recent)-8):]
	results := make([]string, len(recent))
	for i, pass := range recent {
		results[i] = u.tr("失败")
		if pass {
			results[i] = u.tr("通过")
		}
	}
	label := strings.Join(results, " · ")
	ui.Row(c).Gap(3).Direction(ui.LeftToRight).Label(label).Tooltip(label).AlignItems(ui.Center).Children(func() {
		for _, pass := range recent {
			if pass {
				ui.Box(c).Size(7, 12).Radius(2).Background(t.Success)
			} else {
				ui.Box(c).Size(7, 7).Radius(4).Background(t.Danger)
			}
		}
	})
}
