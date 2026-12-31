package assets

import (
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/learning"
	"woody/internal/locale"
)

var (
	Experiment   = Icon("experiment")
	learnHistory = Icon("history")
	learnRecords = Icon("plan")
	learnSave    = Icon("save")
	learnStop    = Icon("stop")
	learnUndo    = Icon("edit-undo")
	learnTrash   = Icon("trash")
	learnAgent   = Icon("agent-local")
	learnOpen    = Icon("down")
	learnClose   = Icon("up")
)

// LearningPanel keeps only local navigation and IDs. Revisions invalidate
// confirmations, including those opened while a second device is editing.
type LearningPanel struct {
	tab, more                  int
	token, reader, skill, open string
	repeat, configure          bool
	pending                    learning.Action
}

type learningUI struct {
	*LearningPanel
	c                 *ui.Context
	v                 *learning.View
	touch, busy, wide bool
	act               func(learning.Action)
}

func (p *LearningPanel) Show(c *ui.Context, v *learning.View, touch, busy bool, act func(learning.Action)) {
	if v == nil {
		*p = LearningPanel{}
		if busy {
			Activity(c, c.Theme().Accent)
		} else {
			ui.Text(c, locale.T(c, "请先打开一个项目")).FontSize(13).TextColor(c.Theme().TextMuted)
		}
		return
	}
	if v.Token != p.token {
		*p = LearningPanel{tab: p.tab, token: v.Token, skill: v.Suggested}
	}
	u := learningUI{LearningPanel: p, c: c, v: v, touch: touch, busy: v.Busy || busy || act == nil || v.Token == "", act: act}
	view := ui.Column(c).Gap(9)
	u.wide = view.Bounds().W >= 454
	view.Children(func() {
		ui.Row(c).Gap(4).Children(func() {
			for i, k := range []string{"A / B", u.tr("版本历史"), u.tr("执行记录")} {
				if u.choice(k, p.tab == i, []*ui.SVG{Experiment, learnHistory, learnRecords}[i]) {
					p.tab, p.more, p.pending = i, 0, learning.Action{}
				}
			}
		})
		if v.Problem != "" {
			u.note(u.tr(v.Problem))
			return
		}
		Change(c, ui.Column(c).Gap(8), p.tab).Children(func() {
			switch p.tab {
			case 1:
				u.versions()
			case 2:
				u.records()
			default:
				if t := v.Trial; t != nil && (t.State == "running" || !p.configure) {
					u.results(t)
				} else {
					u.setup()
				}
			}
		})
	})
}

func (u learningUI) tr(s string) string { return locale.T(u.c, s) }
func (u learningUI) note(s string) {
	ui.Text(u.c, s).FontSize(LabelSize(u.c, 12)).TextColor(u.c.Theme().TextMuted)
}
func (u learningUI) calls(n int) string { return fmt.Sprintf(u.tr("%d 次调用"), n) }
func (u learningUI) height() float32 {
	if u.touch {
		return 48
	}
	return 30
}

func (u learningUI) choice(label string, on bool, icon *ui.SVG) bool {
	c := u.c
	inset := (u.height() - 28) / 2
	b := Control(c).Label(label).Grow(1).Basis(0).MinWidth(52).MinHeight(u.height()).Padding(inset+4, 5).Center().Gap(5)
	if icon != nil {
		b.Role(ui.RoleTab).AccessSelected(on)
	} else {
		b.Role(ui.RoleRadio).Checked(on)
	}
	b.Children(func() {
		face := Feedback(c, ui.Box(c).Absolute().ZIndex(-1).IgnoreInput(true).Top(inset).Bottom(inset).Left(0).Right(0).Radius(7))
		ink := Selection(c, b, face, on)
		if icon != nil && u.wide {
			TabInk(c, b, on, icon, ink)
		}
		ui.Text(c, label).FontSize(LabelSize(c, 13)).TextColor(ink).TextAlign(ui.Center).Shrink(1).FontWeight(500)
	})
	return b.Clicked()
}

func (u learningUI) button(label string, icon *ui.SVG, primary, disabled bool) bool {
	c := u.c
	if u.touch {
		return (Typefaces{}).TouchAction(c, label, icon, primary, disabled).Clicked() && !disabled
	}
	b := Control(c).Label(label).MinHeight(29).Padding(5, 10).Center().Gap(5).Shrink(1).Disabled(disabled).DimDisabled(false)
	b.Children(func() {
		ink := ActionFace(c, b, primary, disabled, 1, 6)
		if icon != nil {
			PressIcon(c, b, icon).TextColor(ink)
		}
		ui.Text(c, label).FontSize(LabelSize(c, 13)).TextColor(ink).TextAlign(ui.Center).Shrink(1).FontWeight(500)
	})
	return b.Clicked() && !disabled
}

// Never reuse a confirmation for a changed model, checklist, cost, or version.
func (u learningUI) decision(a learning.Action, label, confirm, notice string, icon *ui.SVG) {
	c := u.c
	a.Token = u.v.Token
	if a != u.pending {
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if a.Kind == "adopt" {
				u.retest()
			}
			if u.button(label, icon, a.Kind == "run" || a.Kind == "adopt", u.busy) {
				u.pending = a
			}
		})
		return
	}
	Enter(c, ui.Column(c).Key(a.Kind).Gap(6).Padding(10).Radius(8).Background(c.Theme().SurfaceHover)).Children(func() {
		if a.Kind == "run" {
			for _, reader := range u.v.Readers {
				if reader.ID == a.Reader {
					ui.Text(c, reader.Name).Direction(ui.LeftToRight).FontSize(LabelSize(c, 13)).FontWeight(600)
					break
				}
			}
		}
		ui.Text(c, notice).FontSize(LabelSize(c, 13))
		if a.Kind == "run" {
			budget := learning.Limits(a.Mode)
			line := u.calls(budget.Calls) + fmt.Sprintf("  ·  ≤ %d KB  ·  %d s", budget.InputBytes/1000, budget.Seconds)
			if u.wide {
				line += "  ·  "
			} else {
				line += "\n"
			}
			line += fmt.Sprintf("%s %d tokens", u.tr("输出上限"), budget.OutputTokens)
			ui.Text(c, line).FontSize(LabelSize(c, 12)).FontWeight(550).TextColor(c.Theme().Accent).FontFeatures("tnum")
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if u.button(u.tr("取消"), nil, false, false) {
				u.pending = learning.Action{}
			}
			if u.button(u.tr(confirm), icon, true, u.busy) && u.pending == a {
				u.pending = learning.Action{}
				u.act(a)
			}
		})
	})
}

func (u learningUI) method(id string) (title, detail string, known bool) {
	if id == "" {
		return u.tr("标准"), u.tr("默认提示词"), true
	}
	for _, s := range u.v.Skills {
		if s.ID == id {
			return u.tr(s.Title), u.tr(s.Detail), true
		}
	}
	return u.tr("未知 ID"), "", false
}

func (u learningUI) pick(label string, ids, names []string, id string) string {
	i := slices.Index(ids, id)
	if i < 0 {
		i = 0
	}
	value := names[i]
	if ui.Select(u.c, &value, names).Label(label).Tooltip(value).Height(u.height()).FontSize(LabelSize(u.c, 13)).Clip().Grow(1).Basis(0).Changed() {
		if j := slices.Index(names, value); j >= 0 && j != i {
			u.pending = learning.Action{}
			i = j
		}
	}
	return ids[i]
}

func (u learningUI) arms(a, b string, choose bool, t *learning.Trial) {
	c := u.c
	row := ui.Column(c)
	if u.wide {
		row.Row().AlignItems(ui.Stretch)
	}
	row.Gap(7).Children(func() {
		for i, id := range []string{a, b} {
			letter, ink := []string{"A", "B"}[i], c.Theme().TextMuted
			if i == 1 {
				ink = c.Theme().Accent
			}
			card := ui.Column(c).Gap(5).Padding(10).Radius(9).Background(c.Theme().Surface.Mix(ink, .055)).InsetShadow(0, 0, 0, 1, c.Theme().Surface.Mix(ink, .18))
			if u.wide {
				card.Grow(1).Basis(0)
			}
			card.Children(func() {
				ui.Row(c).AlignItems(ui.Center).MinHeight(28).Gap(8).Children(func() {
					ui.Box(c).Size(22, 22).Radius(6).Background(c.Theme().Surface).Center().Children(func() {
						ui.Text(c, letter).FontWeight(650).FontSize(13).TextColor(ink)
					})
					if i == 1 && choose {
						var ids, names []string
						for _, s := range u.v.Skills {
							if s.ID != a && s.ID != "" {
								ids = append(ids, s.ID)
								names = append(names, u.tr(s.Title))
							}
						}
						if len(ids) > 0 {
							u.skill = u.pick("B · "+u.tr("技能"), ids, names, id)
							id = u.skill
							return
						}
					}
					title, _, _ := u.method(id)
					ui.Text(c, title).Grow(1).Basis(0).FontWeight(600).FontSize(LabelSize(c, 14))
				})
				_, detail, _ := u.method(id)
				if detail != "" {
					Change(c, ui.Column(c), id).Children(func() { u.note(detail) })
				}
				if t != nil && t.State == "done" {
					arm, other := t.A, t.B
					if i == 1 {
						arm, other = other, arm
					}
					ui.Box(c).Height(1).Background(ink.Alpha(.18))
					if len(arm.Findings) == 0 {
						u.note(u.tr("未报告"))
					}
					for j, f := range arm.Findings {
						newPoint := i == 1 && !slices.ContainsFunc(other.Findings, func(g learning.Finding) bool { return f.File == g.File && f.Line == g.Line && f.Severity == g.Severity })
						u.finding(fmt.Sprint(letter, j), f, newPoint)
					}
				}
			})
		}
	})
}

func (u learningUI) finding(key string, f learning.Finding, newPoint bool) {
	c := u.c
	label := f.File
	if f.Line != 0 {
		label += fmt.Sprintf(":%d", f.Line)
	}
	sev := u.tr(map[string]string{"low": "低", "medium": "中", "high": "高"}[f.Severity])
	open := u.open == key
	b := Control(c).Key(key).Label(label).MinHeight(u.height()).Gap(5).AlignItems(ui.Center)
	b.Children(func() {
		ink := c.Theme().TextMuted
		if f.Severity == "high" {
			ink = c.Theme().Danger
		}
		if newPoint {
			ui.Text(c, "+").Tooltip(u.tr("新发现")).FontSize(14).FontWeight(650).TextColor(c.Theme().Accent)
		}
		ui.Text(c, sev).FontSize(12).FontWeight(550).TextColor(ink).MaxWidthPercent(30)
		ui.Text(c, label).Grow(1).Basis(0).FontSize(LabelSize(c, 12))
		arrow := learnOpen
		if open {
			arrow = learnClose
		}
		Inline(c, arrow).TextColor(c.Theme().TextMuted)
	})
	if b.Clicked() {
		u.open = key
		if open {
			u.open = ""
		}
	}
	if open {
		Enter(c, ui.Column(c).Gap(4)).Children(func() {
			ui.Text(c, f.Reason).FontSize(LabelSize(c, 13))
			if f.Fix != "" {
				u.note(f.Fix)
			}
		})
	}
}

func (u learningUI) setup() {
	c, v := u.c, u.v
	active := v.Ledger.Active()
	if len(v.Readers) == 0 {
		title, detail, _ := u.method(active)
		ui.Text(c, u.tr("当前版本")+" · "+title).FontWeight(550).FontSize(LabelSize(c, 13))
		if detail != "" {
			u.note(detail)
		}
		if u.busy {
			u.note(u.tr("正在执行"))
		} else {
			u.note(u.tr("请在代码审查时选择独立的 API 成员。"))
		}
		return
	}
	if v.Trial != nil {
		ui.Row(c).Children(func() {
			if u.button(u.tr("查看结果"), learnHistory, false, false) {
				u.configure = false
				u.pending = learning.Action{}
			}
		})
	}
	u.arms(active, u.skill, true, nil)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if u.wide {
			ui.Text(c, u.tr("独立复核")).MaxWidthPercent(36).FontSize(LabelSize(c, 13)).FontWeight(500)
		} else {
			Inline(c, learnAgent).TextColor(c.Theme().TextMuted).Tooltip(u.tr("独立复核"))
		}
		var ids, names []string
		for i, r := range v.Readers {
			ids = append(ids, r.ID)
			names = append(names, fmt.Sprintf("%02d  %s", i+1, r.Name))
		}
		u.reader = u.pick(u.tr("选择成员"), ids, names, u.reader)
	})
	ui.Row(c).Gap(6).Children(func() {
		for i, k := range []string{"轻量", "探索"} {
			mode := []string{"pair", "repeat"}[i]
			if u.choice(u.tr(k)+" · "+u.calls(learning.Limits(mode).Calls), u.repeat == (i == 1), nil) {
				u.repeat = i == 1
				u.pending = learning.Action{}
			}
		}
	})
	u.note(u.tr("轻量各查一次。探索各查两次，仅展示两次都命中同一行且严重度相同的问题。"))
	mode := "pair"
	if u.repeat {
		mode = "repeat"
	}
	budget := learning.Limits(mode)
	over := v.Used+budget.Calls > learning.DailyLimit
	Change(c, ui.Column(c).Gap(7), mode).Children(func() {
		ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(func() { StepTrack(c, v.Used, learning.DailyLimit, false) })
			ui.Text(c, fmt.Sprintf("%d / %d  ·  24 h", v.Used, learning.DailyLimit)).FontSize(12).FontFeatures("tnum").TextColor(c.Theme().TextMuted)
		})
		if over {
			u.note(u.tr("已达到调用上限"))
			return
		}
		if _, _, known := u.method(u.skill); !known || u.skill == "" || u.skill == active || u.reader == "" {
			return
		}
		notice := u.tr("将向所选成员发送脱敏差异摘录和验证状态，可能产生费用。不会发送测试日志。") + " " + u.tr("本项目 24 小时内最多 12 次调用，预留后不退还。")
		u.decision(learning.Action{Kind: "run", Reader: u.reader, Skill: u.skill, Mode: mode}, "A/B · "+u.tr("独立复核"), "确认执行", notice, Experiment)
	})
}

func (u learningUI) state(state string) {
	c := u.c
	text := u.tr(map[string]string{"done": "已完成", "running": "正在执行", "failed": "失败", "cancelled": "已取消", "interrupted": "已中断", "kept": "已保留", "reverted": "已回退"}[state])
	ink := c.Theme().TextMuted
	switch state {
	case "failed", "interrupted":
		ink = c.Theme().Danger
	case "running":
		ink = c.Theme().Accent
	case "done", "kept":
		ink = c.Theme().Success
	}
	ui.Text(c, text).FontWeight(550).FontSize(LabelSize(c, 12)).TextColor(ink).MaxWidthPercent(42)
}

func (u learningUI) results(t *learning.Trial) {
	c := u.c
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		u.state(t.State)
		ui.Text(c, t.Reader).Direction(ui.LeftToRight).Grow(1).Basis(0).FontSize(LabelSize(c, 13)).FontWeight(550)
		ui.Text(c, fmt.Sprintf("%d / %d", t.Calls, t.Budget.Calls)).FontSize(12).TextColor(c.Theme().TextMuted)
	})
	StepTrack(c, t.Calls, t.Budget.Calls, t.State == "running")
	u.arms(t.A.Skill, t.B.Skill, false, t)
	if t.State == "running" {
		ui.Row(c).Justify(ui.End).Children(func() {
			if u.button(u.tr("停止"), learnStop, false, u.busy) {
				u.act(learning.Action{Kind: "cancel", Token: u.v.Token})
			}
		})
		return
	}
	if t.State == "done" {
		if len(t.A.Findings)+len(t.B.Findings) == 0 {
			u.note(u.tr("摘录中未发现明确问题，仍需人工验收。"))
		} else {
			u.note(u.tr("新增标记只表示 B 独有的定位和严重度，不代表更准确。"))
		}
		switch {
		case t.B.Skill == u.v.Ledger.Active():
			u.note(u.tr("已采用"))
		case !t.CanAdopt():
			u.note(u.tr("B 没有发现新的位置或严重度，或遗漏了高风险问题。保留原方案。"))
		case t.A.Skill == u.v.Ledger.Active():
			if title, detail, ok := u.method(t.B.Skill); ok {
				u.decision(learning.Action{Kind: "adopt", Skill: t.B.Skill}, u.tr("保存为技能"), "确认", title+" · "+detail+" "+u.tr("只在本项目的后续复核中使用，不更改权限。"), learnSave)
				return
			}
		}
	}
	ui.Row(c).Justify(ui.End).Children(u.retest)
}

func (u learningUI) retest() {
	if u.button(u.tr("重新验证"), Experiment, false, u.busy) {
		u.configure = true
		u.pending = learning.Action{}
	}
}

func (u learningUI) versionInfo(title string, at int64) {
	c := u.c
	ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).Grow(1).Basis(0).FontWeight(550).FontSize(LabelSize(c, 13))
		ui.Text(c, time.Unix(at, 0).Format("2006-01-02 15:04")).FontFeatures("tnum").FontSize(12).TextColor(c.Theme().TextMuted)
	})
}

func (u learningUI) versions() {
	v, c := u.v, u.c
	if len(v.Ledger.Versions) == 0 {
		u.note(u.tr("暂无历史版本"))
	}
	locked := v.Trial != nil && v.Trial.State == "running"
	for i, r := range v.Ledger.Versions {
		if i >= 5+u.more {
			u.loadMore()
			break
		}
		title, detail, known := u.method(r.Skill)
		line := fmt.Sprintf("v%d · %s", r.Number, title)
		if i == 0 {
			line += " · " + u.tr("当前版本")
		}
		ui.Column(c).Key(fmt.Sprint(r.Number)).Gap(4).Children(func() {
			u.versionInfo(line, r.At)
			if known {
				u.note(detail)
			}
			if locked {
				return
			}
			if i == 0 && r.Skill != "" {
				u.decision(learning.Action{Kind: "disable"}, u.tr("停用"), "确认", line+" → "+u.tr("标准")+" · "+u.tr("默认提示词"), learnStop)
			} else if i > 0 && known && r.Skill != "" && v.Ledger.Active() != r.Skill {
				u.decision(learning.Action{Kind: "rollback", Version: r.Number}, u.tr("恢复此版本"), "确认恢复", line+" · "+detail, learnUndo)
			}
		})
		ui.Box(c).Height(1).Background(c.Theme().Border)
	}
	running := slices.ContainsFunc(v.Ledger.Records, func(r learning.Record) bool { return r.State == "running" })
	if !locked && !running && len(v.Ledger.Versions)+len(v.Ledger.Records) > 0 {
		u.decision(learning.Action{Kind: "clear"}, u.tr("清空"), "确认清空", u.tr("清空本项目的技能版本和执行记录，不恢复额度。"), learnTrash)
	}
}

func (u learningUI) loadMore() {
	if u.button(u.tr("加载更多"), learnOpen, false, false) {
		u.more += 5
	}
}

func (u learningUI) records() {
	c := u.c
	if len(u.v.Ledger.Records) == 0 {
		u.note(u.tr("暂无结果"))
	}
	for i, r := range u.v.Ledger.Records {
		if i >= 5+u.more {
			u.loadMore()
			break
		}
		title := map[string]string{"task": u.tr("任务"), "review": u.tr("复核"), "trial": "A / B"}[r.Kind]
		if r.Skill != "" {
			method, _, _ := u.method(r.Skill)
			if r.Kind == "trial" {
				base, _, _ := u.method(r.Baseline)
				method = base + " → " + method
			}
			title += " · " + method
		}
		ui.Column(c).Key(r.ID).Gap(5).Children(func() {
			u.versionInfo(title, r.At)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				u.state(r.State)
				line := fmt.Sprintf("%s %d", u.tr("文件变更"), r.Files)
				if r.Kind == "trial" && r.State == "done" {
					line += fmt.Sprintf("  ·  A %d  /  B %d", r.BaseFindings, r.Findings)
				} else if r.Kind == "review" {
					line += fmt.Sprintf("  ·  %s %d", u.tr("复核"), r.Findings)
				}
				if r.Calls > 0 {
					line += "  ·  " + u.calls(r.Calls)
				}
				if r.Millis > 0 {
					line += fmt.Sprintf("  ·  %.1f s", float64(r.Millis)/1000)
				}
				ui.Text(c, line).Grow(1).Basis(0).FontSize(LabelSize(c, 12)).TextColor(c.Theme().TextMuted)
			})
		})
		ui.Box(c).Height(1).Background(c.Theme().Border)
	}
}
