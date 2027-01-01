package assets

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/arena"
)

func points(n int) string { return fmt.Sprintf("%.2f", float64(n)/100) }

// Margin is a comparison to the runner-up for the leader, and to the
// leader for every other route. Zero displayed points can still be a lead.
func (u arenaUI) choiceSummary(choice arena.Choice, first bool) {
	c, e := u.c, choice.Why
	if e.Reason == "" {
		return
	}
	var factor string
	switch e.Reason {
	case "only":
		factor = u.tr("唯一可用方案")
	case "limit":
		factor = u.tr("同分优先") + " · " + u.tr("预留更低")
	case "calls":
		factor = u.tr("同分优先") + " · " + u.tr("调用更少")
	case "direct":
		factor = u.tr("同分优先") + " · " + u.tr("直连 API")
	case "stable":
		factor = u.tr("同分优先") + " · " + u.tr("固定顺序")
	default:
		index := slices.Index([]string{"delivery", "repair", "time", "cost"}, e.Reason)
		if index == -1 {
			return
		}
		delta := points(e.Margin)
		if e.Margin == 0 {
			delta = "<0.01"
		}
		lead := u.tr("领先")
		if !first {
			lead = u.tr("落后")
		}
		reason := u.tr(arenaMetrics[index])
		if index == 0 && choice.Route.Strategy == "autonomous" {
			reason += " / " + u.tr("复核评分")
		}
		factor = lead + " " + delta + "  ·  " + reason
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ink := c.Theme().TextMuted
		if first {
			ink = c.Theme().Accent
		}
		ui.Text(c, points(e.Total)+" / 100").Direction(ui.LeftToRight).FontSize(LabelSize(c, 13)).FontWeight(600).FontFeatures("tnum").TextColor(ink).MaxWidthPercent(47)
		ui.Text(c, factor).FontSize(LabelSize(c, 12)).Grow(1).Basis(0).FontFeatures("tnum").TextColor(ink)
	})
}

// Use the host's actual weighted components, not a locally re-scored
// history. A bar shows the fraction of that criterion's available points.
func (u arenaUI) ranking(p *arena.Preview) {
	c, t, e := u.c, u.c.Theme(), p.Choice.Why
	u.choiceSummary(p.Choice, true)
	weights := arena.Weights(p.Mode)
	ui.Column(c).Padding(9, 11).Radius(8).Gap(7).Background(t.SurfaceHover).Children(func() {
		u.headline(Experiment, u.tr("得分构成"), fmt.Sprintf("%s  %d", u.tr("可用方案"), e.Eligible))
		for i, value := range e.Points {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				ui.Text(c, u.tr(arenaMetrics[i])).FontSize(LabelSize(c, 12)).WidthPercent(27)
				ui.Column(c).Grow(1).Basis(0).Children(func() { StepTrack(c, value, weights[i]*100, false) })
				ui.Text(c, points(value)+fmt.Sprintf(" / %d", weights[i])).Direction(ui.LeftToRight).FontSize(LabelSize(c, 12)).FontFeatures("tnum").MaxWidthPercent(44)
			})
		}
		u.note(u.tr("参考近 30 天同类试跑。优先通过率，返修、耗时和成本越低越好。"))
		if p.Choice.Route.Strategy == "autonomous" || slices.ContainsFunc(p.Alternatives, func(a arena.Choice) bool { return a.Route.Strategy == "autonomous" }) {
			u.note(u.tr("自主试跑将通过率权重的 20% 分配给复核评分。"))
		}
	})
	if p.Choice.Route.Strategy == "autonomous" {
		u.history(p.Choice.Stats)
		u.qualityHistory(p.Choice.Stats)
	}
	var skipped []string
	for i, key := range []string{u.modeName(p.Mode) + " · " + arenaUSD(arena.ModeLimit(p.Mode)), "24 h · " + u.calls(arena.DailyCalls), "24 h · " + arenaUSD(arena.DailyCost)} {
		if count := []int{e.OverMode, e.OverCalls, e.OverCost}[i]; count > 0 {
			skipped = append(skipped, key+fmt.Sprintf(" (%d)", count))
		}
	}
	if len(skipped) > 0 {
		u.note(u.tr("超出限制") + "  ·  " + strings.Join(skipped, "    /    "))
	}
	for i, x := range p.Alternatives {
		id := slices.IndexFunc(u.view.Members, func(m arena.Candidate) bool { return m.ID == x.Route.Key })
		if id < 0 {
			continue
		}
		ui.Box(c).Height(1).Background(t.Border)
		u.headline(learnAgent, fmt.Sprintf("%s %d", u.tr("备选方案"), i+1), "≤ "+arenaUSD(x.Route.Limit))
		u.route(u.view.Members[id].Name, x.Route, u.view.MemberHarness[x.Route.Key])
		u.choiceSummary(x, false)
		if x.Route.Strategy == "autonomous" {
			u.reviewerName(x.Route.Reviewer)
		}
		if x.Stats.Runs > 0 {
			u.match(x.Stats.Matching, x.Stats.Runs, x.Why.Confidence)
		} else {
			u.note("n = 0 · " + u.tr("暂无同类试跑记录，按预算和所选偏好推荐。"))
		}
	}
}
