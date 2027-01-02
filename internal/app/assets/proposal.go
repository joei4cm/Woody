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

func (p *Proposal) Preview(c *ui.Context, goal string, crew []conductor.Agent, touch bool, avatar func(string, float32)) []link.Part {
	t := c.Theme()
	memory, review := !p.IgnoreHistory, !p.SkipReview
	options := []struct {
		label string
		value *bool
	}{
		{locale.T(c, "项目记忆"), &memory},
		{locale.T(c, "串行执行"), &p.Serial},
		{locale.T(c, "只读复核"), &review},
	}
	if !conductor.HasReader(crew) {
		options = options[:2]
	}
	// Never force labels into equal thirds on a narrow or zoomed screen.
	var widest float32
	for _, o := range options {
		w, _ := c.MeasureText(640, ui.Span{Font: t.Font, Text: o.label, Size: LabelSize(c, 12), Weight: 500})
		widest = max(widest, w)
	}
	width, _ := c.Size()
	stacked := touch && (widest+51)*float32(len(options)) > min(width-36, 680)
	row := ui.Row(c).Gap(6).AlignItems(ui.Center)
	if stacked {
		row.Column().AlignItems(ui.Stretch).Gap(0)
	}
	row.Children(func() {
		for _, o := range options {
			proposalSwitch(c, o.label, o.value, touch, stacked)
		}
	})
	p.IgnoreHistory, p.SkipReview = !memory, !review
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
	Change(c, ui.Column(c).Gap(0), p.Options).Children(func() {
		for wave, indices := range plan.Waves {
			parallel := len(indices) > 1
			tone := t.TextMuted
			if parallel {
				tone = t.Accent
			}
			if plan.Steps[indices[0]].Role == deps.Review {
				tone = ui.Hex("#7256b5")
				if t.Dark {
					tone = tone.Mix(t.Text, .45)
				}
			}
			if c.Preferences().HighContrast {
				tone = t.Text
			}
			ui.Row(c).Gap(10).AlignItems(ui.Stretch).Children(func() {
				// Continuous rail. The marker stays on the leading side in either direction.
				ui.Column(c).Width(26).AlignItems(ui.Center).Children(func() {
					above, below := t.Border, t.Border
					if wave == 0 {
						above = above.Alpha(0)
					}
					if wave+1 == len(plan.Waves) {
						below = below.Alpha(0)
					}
					lead := float32(22)
					if parallel {
						lead = 4
					}
					ui.Box(c).Width(1).Height(lead).Background(above)
					ui.Box(c).Size(26, 26).Center().Radius(13).Background(t.Surface.Mix(tone, .085)).InsetShadow(0, 0, 0, 1, tone.Alpha(.22)).Children(func() {
						ui.Text(c, fmt.Sprintf("%02d", wave+1)).FontSize(12).FontFeatures("tnum").FontWeight(600).TextColor(tone)
					})
					ui.Box(c).Width(1).Grow(1).Background(below)
				})
				ui.Column(c).Basis(0).Grow(1).Padding(3, 0).Children(func() {
					card := ui.Column(c).Radius(12).Padding(0, 12).Background(t.Surface).Border(1, t.Border)
					if !c.Preferences().ReduceTransparency && !c.Preferences().HighContrast {
						card.Shadow(0, 2, 4, -1, ui.RGBA(11, 31, 40, .055))
					}
					card.Children(func() {
						if parallel {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(9, 0, 1, 0).Children(func() {
								Inline(c, proposalFlow).TextColor(tone)
								ui.Text(c, locale.T(c, "可并行")).FontSize(LabelSize(c, 12)).FontWeight(600).TextColor(tone)
							})
						}
						for j, i := range indices {
							if j > 0 {
								ui.Box(c).Height(1).Background(t.Border)
							}
							proposalRow(c, plan.Steps[i], avatar, touch)
						}
					})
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

func ProposalField(c *ui.Context, text *string, height float32) ui.Element {
	t := c.Theme()
	field := Feedback(c, ui.TextAreaBase(c, text)).Label(locale.T(c, "工程目标")).Height(height).Padding(9, 12).Radius(11).Background(t.Surface).FontSize(ReadingSize(c, 14))
	edge := t.Border
	if field.FocusWithin() {
		edge = t.Accent
	} else if c.Preferences().HighContrast {
		edge = t.Text
	} else if field.Hovered() {
		edge = t.Border.Mix(t.TextMuted, .25)
	}
	return field.Border(1, edge)
}

var proposalCheck = Icon("check")

// These options are independent. The visible switch stays compact while
// the whole label is a touch target, including its outer padding.
func proposalSwitch(c *ui.Context, label string, on *bool, touch, stacked bool) {
	t := c.Theme()
	h := float32(30)
	if touch {
		h = 48
	}
	b := Control(c).Role(ui.RoleCheckBox).Checked(*on).Label(label).Tooltip(label).MinHeight(h).AlignItems(ui.Center).Gap(6).Radius(8).Padding(4, 5).Shrink(1)
	if touch && !stacked {
		b.Grow(1).Basis(0).MinWidth(48)
	}
	if b.Hovered() || b.Focused() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		base, ink := t.TextMuted, t.TextMuted
		if *on {
			base, ink = t.Accent, t.Text
		}
		if c.Preferences().HighContrast {
			ink = t.Text
		}
		track := Feedback(c, ui.Box(c).Size(26, 16).Shrink(0).Radius(8).Background(t.Surface.Mix(base, .26)).Center())
		if *on {
			track.Background(base)
		} else if c.Preferences().HighContrast {
			track.Border(1, ink)
		}
		track.Children(func() {
			x := float32(-5)
			if *on {
				x = 5
			}
			if c.Direction() == ui.RightToLeft {
				x = -x
			}
			if c.WindowActive() && !c.Preferences().ReduceMotion {
				x = b.Animate("switch", x, FeedbackTime)
			}
			knob := t.Surface
			if *on {
				knob = t.AccentText
			}
			ui.Box(c).Size(12, 12).Center().Radius(6).Translate(x, 0).Background(knob).Children(func() {
				if *on {
					symbol(c, proposalCheck, 10).TextColor(base)
				}
			})
		})
		text := ui.Text(c, label).FontSize(LabelSize(c, 12)).FontWeight(500).Shrink(1).TextColor(ink)
		if touch {
			text.Grow(1).Basis(0)
		}
	})
	if b.Clicked() {
		*on = !*on
	}
}

func proposalRow(c *ui.Context, s conductor.Step, avatar func(string, float32), touch bool) {
	t := c.Theme()
	title, detail := s.Goal, s.Scope
	if s.Role == deps.Review {
		title = locale.T(c, "只读复核")
	} else if detail == "" {
		detail = locale.T(c, "未限定范围")
	}
	reason := locale.T(c, "均衡分配")
	if s.Agent.Matches[s.Skill] {
		reason = locale.T(c, "专长匹配")
	}
	if s.Evidence > 0 {
		reason = fmt.Sprintf(locale.T(c, "同类验收 %d 次"), s.Evidence)
	}
	size := float32(28)
	if touch {
		size = 24
	}
	width, _ := c.Size()
	compact := touch && width < 370
	ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(10, 0).Children(func() {
		avatar(s.Agent.ID, size)
		ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(ReadingSize(c, 14)).FontWeight(500).MaxLines(2).Tooltip(title)
			if detail != "" {
				path := ui.Text(c, detail).SingleLine().FontSize(LabelSize(c, 12)).TextColor(t.TextMuted).Tooltip(detail)
				if s.Scope != "" {
					path.Font(FontMono)
				}
			}
			if compact {
				ui.Text(c, s.Agent.Name+" · "+reason).FontSize(LabelSize(c, 12)).TextColor(t.TextMuted).MaxLines(2)
			}
		})
		if compact {
			return
		}
		ui.Column(c).MaxWidthPercent(36).Shrink(1).AlignItems(ui.End).Gap(3).Children(func() {
			ui.Text(c, s.Agent.Name).SingleLine().Tooltip(s.Agent.Name).FontSize(LabelSize(c, 13)).FontWeight(500)
			tone := t.TextMuted
			if s.Evidence > 0 {
				tone = t.Accent
			}
			ui.Text(c, reason).TextColor(tone).FontSize(LabelSize(c, 12)).MaxLines(2).Tooltip(reason)
		})
	})
}
