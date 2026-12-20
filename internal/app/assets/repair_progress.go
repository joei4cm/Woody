package assets

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

const RecheckNotice = "重新运行项目测试。通过后，由原审查成员复核脱敏后的差异。可能产生费用，不会让 Agent 修改代码。"

const RepairNotice = "发现问题后，原执行成员可在原权限内返修最多两轮。每轮运行项目测试，再由原审查成员复核脱敏差异，可能计费。不会自动验收。"

var reviewDetails = Icon("scan")
var repairStop = Icon("stop")

// The same compact status strip follows the user across task transitions.
// No progress animation runs when stopped or when reduced motion is enabled.
func RepairProgress(c *ui.Context, p *link.RepairLoop, touch bool, stop, recheck, details func()) {
	t := c.Theme()
	col := t.Accent
	label := locale.T(c, "自动返修")
	if !p.Active {
		label = locale.T(c, p.Reason)
		col = t.TextMuted
		if p.Reason == "等待人工验收" {
			col = t.Success
		}
	} else if p.Stopping {
		label = locale.T(c, "正在安全停止…")
	} else if p.InspectOnly() {
		label = locale.T(c, "独立复核")
	} else if p.CheckOnly {
		label = locale.T(c, "复测并复核")
	}
	retry := func() {
		if !p.CanRecheck || recheck == nil {
			return
		}
		size := float32(30)
		if touch {
			size = 48
		}
		name := locale.T(c, "复测并复核")
		b := Control(c).MinHeight(size).Center().Padding(4, 10).Label(name).Background(t.Accent.Alpha(.09)).Radius(7)
		b.Children(func() { ui.Text(c, name).FontSize(13).FontWeight(600).TextColor(t.Accent) })
		if b.Clicked() {
			recheck()
		}
	}
	ui.Column(c).Radius(10).Padding(8, 12).Gap(5).Background(col.Alpha(.055)).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if !p.CheckOnly {
						ui.Text(c, fmt.Sprintf("%d/%d", p.Round, link.MaxRepairs)).FontFeatures("tnum").FontSize(11).TextColor(col).Bold()
					}
					Change(c, ui.Text(c, label).Grow(1).Basis(0).FontSize(13).FontWeight(600).TextColor(col), label)
				})
				names := p.Writer + "  ·  " + p.Reviewer
				if p.CheckOnly {
					names = p.Reviewer
				}
				if !touch && !p.Active && len(p.Issues) > 0 {
					ui.Text(c, issueSummary(c, p)+"    ·    "+names).FontSize(12).TextColor(t.TextMuted)
				} else {
					ui.Text(c, names).SingleLine().FontSize(12).TextColor(t.TextMuted)
				}
			})
			if !touch && !p.Active {
				retry()
			}
			if p.Active {
				size := float32(32)
				if touch {
					size = 48
				}
				name := locale.T(c, "停止返修")
				if p.InspectOnly() {
					name = locale.T(c, "停止复核")
				} else if p.CheckOnly {
					name = locale.T(c, "停止验证")
				}
				b := Control(c).Size(size, size).Label(name).Tooltip(name).Disabled(p.Stopping).Radius(8).Center()
				b.Children(func() {
					iconFace(c, b, size, t.Surface)
					PressIcon(c, b, repairStop).TextColor(t.Danger)
				})
				if b.Clicked() {
					stop()
				}
			}
		})
		if !p.Active {
			if touch {
				if details != nil {
					name := locale.T(c, "独立复核")
					b := Control(c).MinHeight(48).Padding(4, 8).Gap(6).AlignItems(ui.Center).Label(name).Radius(7).Background(t.Surface)
					b.Children(func() {
						PressIcon(c, b, reviewDetails).TextColor(t.Accent)
						ui.Text(c, issueSummary(c, p)).Grow(1).Basis(0).FontSize(13)
						Inline(c, nextChange).TextColor(t.TextMuted)
					})
					if b.Clicked() {
						details()
					}
				}
				retry()
			}
			return
		}
		if p.InspectOnly() {
			return
		}
		ui.Row(c).Gap(5).Children(func() {
			for _, s := range []struct{ stage, title string }{{"edit", "继续修改"}, {"test", "验证"}, {"review", "独立复核"}} {
				if p.CheckOnly && s.stage == "edit" {
					continue
				}
				active := s.stage == p.Stage
				color := t.TextMuted
				if active {
					color = t.Accent
				}
				ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
					Change(c, ui.Text(c, locale.T(c, s.title)).FontSize(12).TextColor(color), active)
					if active && !p.Stopping {
						Activity(c, color)
					} else {
						ui.Box(c).Height(3).Radius(2).Background(t.Border)
					}
				})
			}
		})
	})
}

func issueSummary(c *ui.Context, p *link.RepairLoop) string {
	counts := map[string]int{}
	for _, item := range p.Issues {
		switch {
		case !item.Open:
			counts["未再报告"]++
		case p.Pending:
			counts["待复核"]++
		case item.First == item.Last:
			counts["新发现"]++
		default:
			counts["仍存在"]++
		}
	}
	var parts []string
	for _, key := range []string{"待复核", "仍存在", "新发现", "未再报告"} {
		if n := counts[key]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", locale.T(c, key), n))
		}
	}
	return strings.Join(parts, "   ·   ")
}

// Previous line numbers belong to older patches. Keep the evidence readable
// without linking it into a different diff or allowing one-click adoption.
func IssueHistory(c *ui.Context, p *link.RepairLoop, touch bool) {
	if p == nil {
		return
	}
	size := float32(30)
	if touch {
		size = 48
	}
	t := c.Theme()
	for _, pending := range []bool{true, false} {
		var group []link.ReviewIssue
		for _, item := range p.Issues {
			if item.Open == pending && (!pending || p.Pending) {
				group = append(group, item)
			}
		}
		if len(group) == 0 {
			continue
		}
		title := locale.T(c, "未再报告")
		if pending {
			title = locale.T(c, "待复核")
		}
		label := fmt.Sprintf("%s  ·  %d", title, len(group))
		b := Control(c).Label(label).MinHeight(size).Radius(7).Padding(4, 8).Gap(6).AlignItems(ui.Center).Background(t.Accent.Alpha(.06))
		open := ui.Local(b, title, func() bool { return false })
		b.Children(func() {
			ui.Text(c, label).Grow(1).Basis(0).FontSize(13).TextColor(t.Accent)
			arrow := nextChange
			if *open {
				arrow = dropdown
			}
			PressIcon(c, b, arrow).TextColor(t.Accent)
		})
		if b.Clicked() {
			*open = !*open
		}
		if !*open {
			continue
		}
		Enter(c, ui.Column(c).Gap(8).Padding(4, 8)).Children(func() {
			for _, item := range group {
				loc := FindingLocation(c, link.Finding{File: item.File, Line: item.Line})
				ui.Text(c, fmt.Sprintf("#%02d  ·  %s  ·  %s", item.ID, fmt.Sprintf(locale.T(c, "第 %d 轮审查"), item.Last), loc)).FontSize(12).TextColor(t.TextMuted)
				ui.Text(c, item.Reason).FontSize(13).Selectable()
			}
		})
	}
}
