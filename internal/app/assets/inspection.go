package assets

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

func FindingLocation(c *ui.Context, f link.Finding) string {
	if f.Line < 0 {
		return f.File + " · " + fmt.Sprintf(locale.T(c, "原文件第 %d 行"), -f.Line)
	}
	return f.File + " · " + fmt.Sprintf(locale.T(c, "新文件第 %d 行"), f.Line)
}

func Findings(c *ui.Context, r *link.Inspection, touch bool, jump, adopt func(link.Finding)) {
	if r == nil {
		return
	}
	t := c.Theme()
	ui.Text(c, r.Name+"  ·  "+locale.T(c, "只读复核")).FontWeight(600).FontSize(13)
	if r.Running {
		Activity(c, t.Accent)
		return
	}
	if r.Error != "" {
		ui.Text(c, locale.T(c, r.Error)).TextColor(t.Danger).FontSize(13)
		return
	}
	if r.Partial {
		ui.Text(c, locale.T(c, "仅覆盖部分差异")).FontSize(12).TextColor(t.TextMuted)
	}
	if len(r.Findings) == 0 {
		ui.Text(c, locale.T(c, "摘录中未发现明确问题，仍需人工验收。")).FontSize(13)
	}
	size := float32(30)
	if touch {
		size = 48
	}
	for _, f := range r.Findings {
		loc := FindingLocation(c, f)
		Enter(c, ui.Column(c).Radius(8).Background(t.Surface).Border(1, t.Border).Padding(6, 10, 10, 10).Gap(4)).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				tone, priority := t.TextMuted, "P2"
				if f.Severity == "high" {
					tone, priority = t.Danger, "P0"
				} else if f.Severity == "medium" {
					tone, priority = t.Accent, "P1"
				}
				ui.Text(c, priority).FontSize(12).TextColor(tone).Bold()
				target := Control(c).MinHeight(size).Label(loc).Tooltip(loc).Basis(0).Grow(1).AlignItems(ui.Center).Gap(4)
				target.Children(func() {
					ui.Text(c, loc).Basis(0).Grow(1).FontSize(12).TextColor(t.Accent)
					Inline(c, nextChange).TextColor(t.Accent)
				})
				if target.Clicked() {
					jump(f)
				}
				label := locale.T(c, "加入修改意见")
				b := Control(c).Size(size, size).Center().Radius(8).Label(label).Tooltip(label).Background(t.Accent.Alpha(.09))
				b.Children(func() { PressIcon(c, b, quoteLocation).TextColor(t.Accent) })
				if b.Clicked() {
					adopt(f)
				}
			})
			if f.IssueID > 0 && f.FirstRound > 0 {
				label := locale.T(c, "新发现")
				if f.ReportedAgain {
					label = locale.T(c, "仍存在")
				}
				ui.Text(c, fmt.Sprintf("#%02d  ·  %s  ·  %s", f.IssueID, label, fmt.Sprintf(locale.T(c, "首次发现于第 %d 轮"), f.FirstRound))).TextColor(t.TextMuted).FontSize(12)
			}
			ui.Text(c, f.Reason).FontSize(13).Selectable()
			ui.Text(c, f.Fix).FontSize(13).TextColor(t.TextMuted).Selectable()
		})
	}
}

// Separate a model's suggestion from the user's own instructions.
func FindingDraft(c *ui.Context, f link.Finding) string {
	return fmt.Sprintf("%s · %s\n> %s\n> %s", locale.T(c, "独立复核"), FindingLocation(c, f), strings.ReplaceAll(f.Reason, "\n", "\n> "), strings.ReplaceAll(f.Fix, "\n", "\n> "))
}
