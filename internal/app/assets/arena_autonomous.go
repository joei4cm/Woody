package assets

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"woody/internal/arena"
)

var (
	arenaExplore = Icon("flow")
	arenaSearch  = Icon("search")
	arenaRead    = Icon("show")
	arenaTest    = Icon("test-flask")
)

func (u arenaUI) fileLimit() int {
	if u.view.Autonomous && u.strategy == "autonomous" {
		return 12
	}
	return 4
}

func (u arenaUI) fixedReviewer() bool {
	return u.view.Rival != nil && u.view.Rival.Record.Route.Reviewer != ""
}

// Never present CLI mirrors as separate reviewers. Only the host can check
// model and endpoint identity, and it resolves Auto before confirmation.
func (u arenaUI) selectReviewer() bool {
	c, v := u.c, u.view
	if !v.Autonomous {
		return false
	}
	available := false
	Enter(c, ui.Column(c).Gap(6).Radius(9).Padding(9).Background(c.Theme().SurfaceHover)).Children(func() {
		if u.fixedReviewer() {
			u.reviewerName(v.Rival.Record.Route.Reviewer)
			available = true
		} else {
			names, ids := []string{u.tr("自动分配")}, []string{""}
			direct := 0
			executor := ""
			for _, m := range v.Members {
				if m.ID == u.member {
					executor = m.Name
				}
			}
			for _, m := range v.Members {
				if v.MemberHarness[m.ID] != "" {
					continue
				}
				direct++
				if m.ID == u.member || (executor != "" && executor == m.Name) {
					continue
				}
				names = append(names, m.Name)
				ids = append(ids, m.ID)
			}
			if direct < 2 || len(ids) == 1 {
				u.note(u.tr("请另选一位使用不同模型或地址的复核成员。"))
				return
			}
			ui.Row(c).Children(func() { u.pick(u.tr("独立复核"), ids, names, &u.reviewer) })
			available = true
		}
		u.note(u.tr("自主检索、修改所选文件并自测，不开放终端。"))
	})
	return available
}

func (u arenaUI) reviewerName(key string) {
	for _, m := range u.view.Members {
		if m.ID == key && u.view.MemberHarness[key] == "" {
			u.note(u.tr("独立复核") + " · " + m.Name)
			return
		}
	}
}

func (u arenaUI) qualityHistory(s arena.Stats) {
	if s.Reviewed < 1 {
		return
	}
	u.headline(arenaShield, u.tr("复核评分"), fmt.Sprintf("%.0f / 100", float64(s.Quality)/float64(s.Reviewed)))
	u.note(fmt.Sprintf("%s  %d / %d    ·    %s  %.1f", u.tr("通过"), s.Approved, s.Reviewed, u.tr("工具调用"), float64(s.Tools)/float64(max(1, s.Runs))))
}

// Present both recipients from the host's frozen preview. A paired device
// may not have been the one to select the files, strategy or reviewer.
func (u arenaUI) permissions(p *arena.Preview) {
	c, t := u.c, u.c.Theme()
	ui.Column(c).Gap(6).Radius(9).Padding(10).Background(t.SurfaceHover).Children(func() {
		u.headline(arenaExplore, u.tr("执行成员"), u.calls(arena.AgentTurns))
		u.note(u.tr("自主检索、修改所选文件并自测，不开放终端。"))
		ui.Box(c).Height(1).Background(t.Border)
		u.headline(arenaShield, u.tr("独立复核"), u.calls(1))
		ui.Text(c, p.Reviewer).Direction(ui.LeftToRight).FontSize(LabelSize(c, 13)).FontWeight(550)
		u.note(fmt.Sprintf(u.tr("仅接收任务、差异和测试计数。测试通过、复核同意且评分至少 %d 分方可送审。"), arena.MinQuality))
	})
}

func (u arenaUI) toolLabel(kind string) (*ui.SVG, string) {
	switch kind {
	case "baseline":
		return arenaSandbox, u.tr("初始测试")
	case "search":
		return arenaSearch, u.tr("检索源码")
	case "read":
		return arenaRead, u.tr("读取源码")
	case "edit":
		return arenaEdit, u.tr("编辑")
	case "test":
		return arenaTest, u.tr("项目测试")
	case "retest":
		return arenaTest, u.tr("重新验证")
	case "review":
		return arenaShield, u.tr("独立复核")
	case "verdict":
		return arenaShield, u.tr("复核评分")
	default:
		return arenaExplore, u.tr("探索")
	}
}

// Call progress tracks the reservation rather than guessing elapsed work.
// Stop stays above the growing trace even on narrow displays.
func (u arenaUI) agentProgress(run *arena.Run) {
	c, t, r := u.c, u.c.Theme(), run.Record
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		icon, label := u.toolLabel(run.Stage)
		Change(c, ui.Row(c).AlignItems(ui.Center).Gap(7).Grow(1).Basis(0), run.Stage).Children(func() {
			Symbol(c, icon).TextColor(t.Accent)
			ui.Text(c, label).FontSize(LabelSize(c, 14)).FontWeight(600).Shrink(1)
		})
		if u.button(u.tr("停止"), learnStop, false, u.busy) {
			u.command("cancel")
		}
	})
	if run.Prior != nil {
		u.note(u.tr("本次返修") + "  ·  " + u.tr("复核评分") + fmt.Sprintf("  %d / 100", run.Prior.Quality))
	}
	StepTrack(c, r.Calls, r.Route.Calls, true)
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, fmt.Sprintf("%s / %d   ·   %s  %d", u.calls(r.Calls), r.Route.Calls, u.tr("工具调用"), r.Tools)).FontSize(LabelSize(c, 12)).TextColor(t.TextMuted).Grow(1).Basis(0)
		ui.Text(c, withEstimate(r.Cost, r.Estimated)+" / "+arenaUSD(r.Route.Limit)).Direction(ui.LeftToRight).MaxWidthPercent(50).FontSize(LabelSize(c, 12)).FontFeatures("tnum")
	})
	if run.Stage == "review" && run.Reviewer != "" {
		u.note(run.Reviewer)
	}
	u.timelineRows(run.Events, true)
}

func approved(r arena.Record) bool {
	return r.Reviewed && r.Approved && r.Quality >= arena.MinQuality && r.Quality <= 100
}

func (u arenaUI) agentResult(run *arena.Run) {
	c, t := u.c, u.c.Theme()
	if run.Reviewer != "" && u.pending != "revise" {
		u.note(u.tr("独立复核") + " · " + run.Reviewer)
	}
	if len(run.Findings) > 0 {
		ui.Column(c).Padding(10).Radius(8).Gap(6).Background(t.SurfaceHover).Children(func() {
			for _, text := range run.Findings {
				ui.Row(c).Gap(7).Children(func() {
					Inline(c, learnRecords).TextColor(t.TextMuted)
					// Reviewer output is untrusted text, never markup or controls.
					ui.Text(c, text).Selectable().FontSize(LabelSize(c, 13)).Grow(1).Basis(0)
				})
			}
		})
	}
	if run.Prior != nil {
		u.revisionChanges(run)
	}
	if len(run.Events) == 0 || u.pending == "revise" {
		return
	}
	label := u.tr("工作时间线")
	b := Control(c).Label(label).MinHeight(u.height()).Gap(7).AlignItems(ui.Center)
	if b.Clicked() {
		u.timeline = !u.timeline
	}
	b.Expanded(u.timeline).Children(func() {
		PressIcon(c, b, learnHistory).TextColor(t.Accent)
		ui.Text(c, label).FontSize(LabelSize(c, 13)).Grow(1).Basis(0)
		ui.Text(c, fmt.Sprintf("%s  %d", u.tr("工具调用"), run.Record.Tools)).FontSize(LabelSize(c, 12)).TextColor(t.TextMuted).MaxWidthPercent(44)
		icon := learnOpen
		if u.timeline {
			icon = learnClose
		}
		PressIcon(c, b, icon).TextColor(t.TextMuted)
	})
	if u.timeline {
		u.timelineRows(run.Events, false)
	}
}

// The newest step is always visible without autoscroll. Stable keys keep
// existing actions from replaying their entrance animations. Collapse
// completed model deliberations into the resulting tool step.
func (u arenaUI) timelineRows(events []arena.Event, live bool) {
	if len(events) == 0 {
		return
	}
	c, t := u.c, u.c.Theme()
	ui.Column(c).Padding(4, 0).Children(func() {
		rail := ui.Box(c).Absolute().ZIndex(-1).Top(21).Bottom(21).Width(1).IgnoreInput(true).Background(t.Border)
		if c.Direction() == ui.RightToLeft {
			rail.Right(12)
		} else {
			rail.Left(12)
		}
		for i := len(events) - 1; i >= 0; i-- {
			ev := events[i]
			if i < len(events)-1 && ev.Kind == "explore" {
				continue
			}
			icon, label := u.toolLabel(ev.Kind)
			ink, bg := t.TextMuted, t.SurfaceHover
			if i == len(events)-1 && live {
				ink, bg = t.Accent, t.Surface.Mix(t.Accent, .13)
			}
			row := ui.Row(c).Key(fmt.Sprint(i)).AlignItems(ui.Center).Gap(9).Padding(5, 0)
			if live || i == len(events)-1 {
				Enter(c, row)
			}
			row.Children(func() {
				ui.Box(c).Size(24, 24).Radius(12).Shrink(0).Background(bg).Center().Children(func() { Inline(c, icon).TextColor(ink) })
				var info ui.Element
				compact := u.wide || ev.Kind != "read" && ev.Kind != "edit"
				if compact {
					info = ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(9)
				} else {
					info = ui.Column(c).Grow(1).Basis(0).Gap(3)
				}
				info.Children(func() {
					title := ui.Text(c, label).FontSize(LabelSize(c, 13)).FontWeight(550)
					if compact {
						title.MaxWidthPercent(46)
					}
					if ev.Detail != "" {
						detail := (Typefaces{}).Monospace(ui.Text(c, ev.Detail)).Direction(ui.LeftToRight).FontSize(LabelSize(c, 12)).TextColor(t.TextMuted)
						if compact {
							detail.Grow(1).Basis(0)
						}
					}
				})
				ui.Text(c, fmt.Sprintf("%.1f s", float64(ev.Millis)/1000)).Direction(ui.LeftToRight).FontSize(LabelSize(c, 12)).FontFeatures("tnum").TextColor(ink)
			})
		}
	})
}

// The confirmation is local to this device and consumed on any token change.
// Send no editable fields. The host reconstructs the original scope.
func (u arenaUI) returnForReview(run *arena.Run) bool {
	c, v, r := u.c, u.view, run.Record
	if !v.Autonomous || !v.Ready || v.Busy || v.RevisionLimit <= 0 || v.Preview == nil || !r.Reviewed || r.Approved || r.State != "failed" || run.Prior != nil || run.Reviewer == "" || run.Diff == "" || u.pending != "" && u.pending != "revise" {
		return false
	}
	const calls = arena.RevisionTurns + 1
	blocked := v.UsedCalls+calls > arena.DailyCalls || v.UsedCost+v.RevisionLimit > arena.DailyCost || v.RevisionLimit > arena.ModeLimit(v.Preview.Mode)
	if blocked {
		u.pending = ""
		u.note(u.tr("当前预算或模型窗口无法容纳这次试跑。"))
		u.quota()
		return false
	}
	if u.pending != "revise" {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, u.calls(calls)+"  ·  ≤ "+arenaUSD(v.RevisionLimit)).FontSize(LabelSize(c, 12)).FontFeatures("tnum").TextColor(c.Theme().TextMuted).Grow(1).Basis(0)
			if u.button(u.tr("按意见返修"), arenaEdit, true, u.busy) {
				u.pending = "revise"
			}
		})
		return false
	}
	Enter(c, ui.Column(c).Padding(11).Radius(10).Gap(7).Border(1, c.Theme().Border)).Children(func() {
		u.headline(arenaEdit, u.tr("本次返修"), "≤ "+arenaUSD(v.RevisionLimit)+"  ·  5 min")
		ui.Text(c, u.tr("原执行成员将收到复核意见，修改后自动复测并交回原复核员。")).FontSize(LabelSize(c, 13))
		u.headline(arenaExplore, u.tr("执行成员"), u.calls(arena.RevisionTurns))
		u.note(u.engineName(explicitEngine(r.Harness)) + " · " + run.Name)
		if run.HarnessImage != "" {
			u.note(run.HarnessImage)
		}
		u.headline(arenaShield, u.tr("独立复核"), u.calls(1))
		u.note(run.Reviewer)
		ui.Box(c).Height(1).Background(c.Theme().Border)
		u.headline(arenaTargets, u.tr("发送范围"), "")
		u.note("Docker  ·  " + v.Preview.Image + "  ·  " + v.Test)
		ui.Text(c, v.Goal).FontSize(LabelSize(c, 13))
		for _, path := range v.Preview.Files {
			(Typefaces{}).Monospace(ui.Text(c, path)).Direction(ui.LeftToRight).FontSize(LabelSize(c, 12))
		}
		u.note(u.tr("所选文件的内容可能发给执行成员。测试在离线容器内运行，调用可能收费，预留额度不退。"))
		u.quota()
		ui.Row(c).Gap(7).Justify(ui.End).Children(func() {
			if u.button(u.tr("取消"), nil, false, false) {
				u.pending = ""
				return
			}
			if u.button(u.tr("确认执行"), arenaStart, true, u.busy) {
				u.command("revise")
			}
		})
	})
	return true
}

func (u arenaUI) revisionChanges(run *arena.Run) {
	c := u.c
	label := u.tr("本次返修")
	b := Control(c).Label(label).MinHeight(u.height()).Gap(7).AlignItems(ui.Center)
	if b.Clicked() {
		u.delta = !u.delta
	}
	b.Expanded(u.delta).Children(func() {
		PressIcon(c, b, arenaEdit).TextColor(c.Theme().Accent)
		ui.Text(c, label).FontSize(LabelSize(c, 13)).Grow(1).Basis(0)
		ui.Text(c, fmt.Sprintf("%s  ·  %s", u.calls(run.Record.Calls), withEstimate(run.Record.Cost, run.Record.Estimated))).FontSize(LabelSize(c, 12)).TextColor(c.Theme().TextMuted).MaxWidthPercent(55)
		icon := learnOpen
		if u.delta {
			icon = learnClose
		}
		PressIcon(c, b, icon).TextColor(c.Theme().TextMuted)
	})
	if u.delta {
		Enter(c, ui.Column(c).Gap(6).Padding(10).Radius(8).Background(c.Theme().SurfaceHover)).Children(func() {
			u.headline(arenaShield, u.tr("请求修改"), fmt.Sprintf("%d / 100", run.Prior.Quality))
			for _, finding := range run.Prior.Findings {
				ui.Text(c, finding).Selectable().FontSize(LabelSize(c, 13))
			}
			if run.Amendment != "" {
				(Typefaces{}).Patch(c, run.Amendment)
			}
		})
	}
}
