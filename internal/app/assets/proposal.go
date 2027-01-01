package assets

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"woody/internal/conductor"
	"woody/internal/deps"
	"woody/internal/link"
	"woody/internal/locale"
)

// Proposal stores preferences only. A changed goal, group or available
// runtime immediately invalidates the old suggestion on both clients.
type Proposal struct {
	Open bool
	conductor.Options
}

func (p *Proposal) Preview(c *ui.Context, goal string, crew []conductor.Agent, touch bool) []link.Part {
	t := c.Theme()
	toggle := func(value *bool, label string) {
		if !touch {
			ui.Checkbox(c, value, label)
			return
		}
		if TouchChoice(c, label, label, *value, 13).Role(ui.RoleCheckBox).Clicked() {
			*value = !*value
		}
	}
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		memory, review := !p.IgnoreHistory, !p.SkipReview
		toggle(&memory, locale.T(c, "项目记忆"))
		toggle(&p.Serial, locale.T(c, "串行执行"))
		if conductor.HasReader(crew) {
			toggle(&review, locale.T(c, "只读复核"))
		}
		p.IgnoreHistory, p.SkipReview = !memory, !review
	})
	plan := conductor.Propose(goal, crew, p.Options)
	var parts []link.Part
	wide := false
	for _, s := range plan.Steps {
		kind := "实现"
		if s.Role == deps.Review {
			kind = "复核"
			s.Goal = locale.T(c, "复核差异与风险")
		} else if s.Scope == "" {
			wide = true
		}
		parts = append(parts, link.Part{Kind: kind, Goal: s.Goal, Member: s.Agent.ID, Scope: s.Scope, After: s.After})
	}
	hint := locale.T(c, "每行一项，@文件 限定范围，→ 表示下一阶段。")
	if plan.Problem != "" {
		hint = locale.T(c, plan.Problem) + " · " + hint
	}
	ui.Text(c, hint).FontSize(LabelSize(c, 12)).TextColor(t.TextMuted)
	if len(parts) == 0 {
		return nil
	}
	Change(c, ui.Column(c).Gap(6), p.Options).Children(func() {
		for wave, indices := range plan.Waves {
			parallel := len(indices) > 1
			color := t.TextMuted
			if parallel {
				color = t.Accent
			}
			ui.Row(c).Gap(10).Radius(10).Padding(9, 10).Background(color.Alpha(.065)).AlignItems(ui.Center).Children(func() {
				ui.Column(c).AlignItems(ui.Center).Gap(2).Children(func() {
					ui.Text(c, fmt.Sprintf("%02d", wave+1)).FontFeatures("tnum").Bold().FontSize(13).TextColor(color)
					if parallel {
						Inline(c, proposalFlow).TextColor(color)
					}
				})
				ui.Column(c).Grow(1).Gap(6).Children(func() {
					if parallel {
						ui.Text(c, locale.T(c, "可并行")).TextColor(color).Bold().FontSize(LabelSize(c, 12))
					}
					for _, i := range indices {
						s := plan.Steps[i]
						ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
							StageIcon(c, parts[i].Kind)
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								title := s.Goal
								if s.Role == deps.Review {
									title = locale.T(c, "只读复核")
								}
								ui.Text(c, title).FontSize(ReadingSize(c, 14)).MaxLines(2)
								detail := s.Scope
								if s.Role == deps.Write && detail == "" {
									detail = locale.T(c, "未限定范围")
								}
								if detail != "" {
									ui.Text(c, detail).SingleLine().FontSize(LabelSize(c, 12)).TextColor(t.TextMuted)
								}
							})
							ui.Column(c).Shrink(1).AlignItems(ui.End).Gap(2).Children(func() {
								ui.Text(c, s.Agent.Name).SingleLine().FontSize(LabelSize(c, 13)).FontWeight(550)
								reason := locale.T(c, "均衡分配")
								if s.Agent.Matches[s.Skill] {
									reason = locale.T(c, "专长匹配")
								}
								if s.Evidence > 0 {
									reason = fmt.Sprintf(locale.T(c, "同类验收 %d 次"), s.Evidence)
								}
								ui.Text(c, reason).TextColor(t.TextMuted).FontSize(LabelSize(c, 12)).SingleLine()
							})
						})
					}
				})
			})
		}
	})
	if wide {
		ui.Text(c, locale.T(c, "未限定范围的模块将串行执行，请在画布中核对权限。")).TextColor(t.TextMuted).FontSize(LabelSize(c, 12))
	}
	return parts
}

var proposalFlow = Icon("flow")
