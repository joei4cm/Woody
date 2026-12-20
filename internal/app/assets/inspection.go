package assets

import (
	"fmt"
	"math/bits"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

const (
	RetryNotice = "仅向原审查成员重发失败的请求，可能计费。不会修改代码。"
	RiskNotice  = "仍有高风险问题或复核尚未完成。请核对后再保留改动。"
	OwnerNotice = "团队返修只派给原文件的本机执行成员，归属不明时暂停。"
	BatchNotice = "每位成员每轮最多复核 8 批脱敏差异，可能分别计费。不发送测试日志。"
)

// DeliverySummary counts validated changed lines, not tokens or estimated progress.
func DeliverySummary(c *ui.Context, r *link.Inspection, files int, tests string, touch bool) {
	if r == nil || r.Batches < 1 {
		return
	}
	t := c.Theme()
	color := t.Accent
	status := locale.T(c, "独立复核")
	if r.Historical {
		status = locale.T(c, "历史报告")
	} else if r.Partial && !r.Running {
		status = locale.T(c, "仅覆盖部分差异")
		color = t.Danger
	}
	var high, medium, low int
	for _, f := range r.Findings {
		switch f.Severity {
		case "high":
			high++
		case "medium":
			medium++
		default:
			low++
		}
	}
	switch {
	case r.Historical:
		color = t.TextMuted
	case high > 0 || tests == "failed":
		color = t.Danger
	case medium > 0:
		color = t.Warning
	}
	test := locale.T(c, "未验证")
	if tests == "passed" {
		test = locale.T(c, "测试通过")
	} else if tests == "failed" {
		test = locale.T(c, "仍有测试失败")
	} else if tests == "running" {
		test = locale.T(c, "运行验证")
	}
	data := fmt.Sprintf("%s %d  ·  %s", locale.T(c, "文件变更"), files, test)
	counts := fmt.Sprintf("%s %d/%d  ·  %s %d/%d", locale.T(c, "复核批次"), r.Completed, r.Batches, locale.T(c, "已复核变更行"), r.Covered, r.Total)
	if r.Running {
		counts = fmt.Sprintf("%s %d/%d", locale.T(c, "复核批次"), r.Completed, r.Batches)
	}
	ui.Column(c).Gap(5).Padding(6, 10).Radius(8).Background(color.Alpha(.055)).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			value := data
			if !touch {
				value += "    ·    " + counts
			}
			ui.Text(c, value).FontSize(12).FontFeatures("tnum").Basis(0).Grow(1)
			if high > 0 {
				ui.Text(c, fmt.Sprintf("P0  %d", high)).Bold().TextColor(t.Danger).FontSize(12)
			}
			if medium > 0 {
				ui.Text(c, fmt.Sprintf("P1  %d", medium)).TextColor(t.Accent).FontSize(12)
			}
			if low > 0 {
				ui.Text(c, fmt.Sprintf("P2  %d", low)).TextColor(t.TextMuted).FontSize(12)
			}
		})
		if touch {
			ui.Text(c, counts).FontSize(12).FontFeatures("tnum")
		}
		if r.Historical || r.Partial && !r.Running {
			ui.Text(c, status).FontSize(12).TextColor(color)
		}
		if r.Running {
			if len(r.Progress) > 0 {
				ReaderTracks(c, r)
			} else {
				StepTrack(c, r.Completed, r.Batches, true)
			}
		}
	})
}

// Keep per-reader gaps visible even when the reviewers finish out of order.
// Counts and failed batch numbers stay readable without motion or color.
func ReaderTracks(c *ui.Context, r *link.Inspection) {
	t := c.Theme()
	for _, p := range r.Progress {
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Text(c, p.Name).FontWeight(500).FontSize(12).SingleLine().Basis(0).Grow(1)
			ui.Text(c, fmt.Sprintf("%d/%d", bits.OnesCount8(p.Done), r.Batches)).FontSize(12).FontFeatures("tnum")
			ui.Row(c).Gap(3).Basis(0).Grow(1).Children(func() {
				for i := range min(8, r.Batches) {
					color := t.SurfacePressed
					if p.Done&(1<<i) != 0 {
						color = t.Accent
					} else if p.Failed&(1<<i) != 0 {
						color = t.Danger
					}
					tile := ui.Box(c).Height(5).Radius(3).Basis(0).Grow(1)
					if r.Running && tile.InView() && !c.Preferences().ReduceMotion && !c.Preferences().HighContrast {
						target := float32(0)
						if (p.Done|p.Failed)&(1<<i) != 0 {
							target = 1
						}
						color = t.SurfacePressed.Mix(color, tile.Animate("fill", target, ChangeTime))
					}
					tile.Background(color)
				}
			})
		})
		if p.Failed != 0 {
			var nums []string
			for i := range min(8, r.Batches) {
				if p.Failed&(1<<i) != 0 {
					nums = append(nums, fmt.Sprintf("#%d", i+1))
				}
			}
			ui.Text(c, locale.T(c, "失败")+"  ·  "+strings.Join(nums, "  ")).FontSize(12).TextColor(t.Danger)
		}
	}
}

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
	}
	if r.Partial && r.Error == "" {
		ui.Text(c, locale.T(c, "仅覆盖部分差异")).FontSize(12).TextColor(t.TextMuted)
	}
	if len(r.Missing) > 0 {
		names := strings.Join(r.Missing[:min(6, len(r.Missing))], " · ")
		if len(r.Missing) > 6 {
			names += " …"
		}
		ui.Text(c, names).FontSize(12).TextColor(t.TextMuted)
	}
	if len(r.Findings) == 0 && !r.Partial && !r.Historical && r.Error == "" {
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
				if r.Historical {
					ui.Text(c, loc).FontSize(12).TextColor(t.TextMuted).Grow(1).Basis(0)
					return
				}
				target := Control(c).MinHeight(size).Label(loc).Tooltip(loc).Basis(0).Grow(1).AlignItems(ui.Center).Gap(4)
				target.Children(func() {
					ui.Text(c, loc).Basis(0).Grow(1).FontSize(12).TextColor(t.Accent)
					Inline(c, nextChange).TextColor(t.Accent)
				})
				if target.Clicked() {
					jump(f)
				}
				label := locale.T(c, "加入修改意见")
				b := Control(c).Size(size, size).Center().Radius(8).Label(label).Tooltip(label)
				b.Children(func() {
					iconFace(c, b, size, t.Accent.Alpha(.09))
					PressIcon(c, b, quoteLocation).TextColor(t.Accent)
				})
				if b.Clicked() {
					adopt(f)
				}
			})
			if r.Readers > 1 && f.By != "" {
				ui.Text(c, f.By).FontSize(12).TextColor(t.TextMuted)
			}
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
