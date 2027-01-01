package assets

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"woody/internal/arena"
)

// Bind the local confirmation to the exact disclosure. A missing candidate
// must never silently fall back to the original (or next best) recipient.
type arenaRecipient struct {
	key, name, harness, image, reviewer string
	limit                               int
}

func (u arenaUI) revising() bool { return u.pending == "revise" || u.pending == "relay" }

func (u arenaUI) relayOrigin(run *arena.Run) {
	old := run.Prior
	if old == nil || old.Name == "" || run.Record.RelayFrom == "" {
		return
	}
	c := u.c
	ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
		u.engineMark(explicitEngine(old.Harness), 22)
		ui.Text(c, u.engineName(explicitEngine(old.Harness))+" · "+old.Name).Direction(ui.LeftToRight).Grow(1).Basis(0).FontSize(LabelSize(c, 12)).TextColor(c.Theme().TextMuted)
		Inline(c, arenaExplore).TextColor(c.Theme().Accent)
		ui.Text(c, u.tr("换人接力")).MaxWidthPercent(34).FontSize(LabelSize(c, 12)).TextColor(c.Theme().Accent).FontWeight(550)
	})
}

func relayRecipient(x arena.Relay) arenaRecipient {
	r := x.Choice.Route
	return arenaRecipient{key: r.Key, name: x.Name, harness: x.Harness, image: x.HarnessImage, reviewer: r.Reviewer, limit: r.Limit}
}

// Selection and inspection are local. Send only a member key, never a
// client-supplied budget, reviewer, engine, set of files or assessment.
func (u arenaUI) returnForReview(run *arena.Run) bool {
	c, v, r := u.c, u.view, run.Record
	if !v.Autonomous || !v.Ready || v.Busy || v.RevisionLimit <= 0 || v.Preview == nil || !r.Reviewed || r.Approved || r.State != "failed" || run.Prior != nil || run.Reviewer == "" || run.Diff == "" || u.pending != "" && !u.revising() {
		if u.revising() {
			u.pending = ""
		}
		return false
	}
	const calls = arena.RevisionTurns + 1
	affordable := func(limit int) bool {
		return limit > 0 && limit <= arena.ModeLimit(v.Preview.Mode) && v.UsedCalls+calls <= arena.DailyCalls && v.UsedCost+limit <= arena.DailyCost
	}
	original := arenaRecipient{name: run.Name, harness: r.Harness, image: run.HarnessImage, reviewer: r.Route.Reviewer, limit: v.RevisionLimit}
	var options []arena.Relay
	for _, x := range v.Relays {
		rt := x.Choice.Route
		if rt.Key != "" && x.Name != "" && rt.Key != r.Route.Key &&
			rt.Reviewer != "" && rt.Reviewer == r.Route.Reviewer && rt.Key != rt.Reviewer &&
			rt.Strategy == "autonomous" && rt.Calls == calls && affordable(rt.Limit) {
			options = append(options, x)
		}
	}
	blocked := !affordable(original.limit)
	if u.pending == "revise" {
		if (!blocked && u.recipient == original) || slices.ContainsFunc(options, func(x arena.Relay) bool { return relayRecipient(x) == u.recipient }) {
			u.confirmRevision()
			return true
		}
		u.pending = ""
		u.problem("主机状态已更新，请重新核对")
	}
	if u.pending == "relay" {
		if len(options) > 0 {
			u.relayList(options)
			return true
		}
		u.pending = ""
	}
	if blocked {
		u.note(u.tr("当前预算或模型窗口无法容纳这次试跑。"))
		u.quota()
		if len(options) == 0 {
			return false
		}
	}
	budget := func() {
		ui.Text(c, u.calls(calls)+"  ·  ≤ "+arenaUSD(v.RevisionLimit)).FontSize(LabelSize(c, 12)).FontFeatures("tnum").TextColor(c.Theme().TextMuted).Grow(1).Basis(0)
	}
	ui.Row(c).AlignItems(ui.Center).Gap(7).Justify(ui.End).Children(func() {
		if !blocked && (u.wide || len(options) == 0) {
			budget()
		}
		if len(options) > 0 && u.button(u.tr("换人接力"), arenaExplore, false, u.busy) {
			u.pending = "relay"
		}
		if !blocked && u.button(u.tr("按意见返修"), arenaEdit, true, u.busy) {
			u.pending, u.recipient = "revise", original
		}
	})
	return false
}

func (u arenaUI) relayList(options []arena.Relay) {
	c, t := u.c, u.c.Theme()
	Enter(c, ui.Column(c).Gap(7)).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			Inline(c, arenaExplore).TextColor(t.Accent)
			ui.Text(c, u.tr("换人接力")).FontSize(LabelSize(c, 14)).FontWeight(600).Grow(1).Basis(0)
			if u.button(u.tr("取消"), nil, false, false) {
				u.pending = ""
			}
		})
		u.note(u.tr("新成员将收到任务、首轮反馈及所选文件的候选版本。修改后自动复测，由原复核员重评。"))
		for _, x := range options {
			a := relayRecipient(x)
			name := u.engineName(explicitEngine(a.harness)) + " · " + a.name
			b := Control(c).Key(a.key).Disabled(u.busy).Label(name).Value(arenaUSD(a.limit)).MinHeight(u.height()).Padding(10).Gap(8).Radius(10).AlignItems(ui.Center)
			edge, bg := t.Border, t.Surface
			if x.Recommended {
				edge, bg = t.Border.Mix(t.Accent, .32), t.Surface.Mix(t.Accent, .055)
			}
			if (!u.touch && b.Hovered()) || b.Focused() {
				edge, bg = t.Accent, t.SurfaceHover
			}
			if b.Pressed() {
				bg = t.SurfacePressed
			}
			b.Border(1, edge).Background(bg).Children(func() {
				ui.Column(c).Gap(5).Grow(1).Basis(0).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						u.engineMark(explicitEngine(a.harness), 21)
						ui.Text(c, u.engineName(explicitEngine(a.harness))).Grow(1).Basis(0).FontWeight(600).FontSize(LabelSize(c, 13))
						if x.Recommended {
							ui.Text(c, u.tr("接力首选")).TextColor(t.Accent).MaxWidthPercent(37).FontSize(LabelSize(c, 12)).FontWeight(550)
						}
						ui.Text(c, "≤ "+arenaUSD(a.limit)).Direction(ui.LeftToRight).FontFeatures("tnum").FontSize(LabelSize(c, 12)).MaxWidthPercent(40)
					})
					ui.Text(c, a.name).Direction(ui.LeftToRight).FontSize(LabelSize(c, 13))
					if x.Attempts > 0 {
						u.note(fmt.Sprintf("%s · %s  %d / %d", u.kind(u.view.TaskKind), u.tr("返修通过"), x.Recovered, x.Attempts))
					} else {
						u.note(u.tr("暂无同类返修记录"))
					}
					if x.Choice.Why.Reason != "" {
						u.choiceSummary(x.Choice, x.Recommended)
					}
				})
				arrow := nextTask
				if c.Direction() == ui.RightToLeft {
					arrow = prevTask
				}
				PressIcon(c, b, arrow).TextColor(t.TextMuted)
			})
			if b.Clicked() && !u.busy {
				u.pending, u.recipient = "revise", a
			}
		}
		u.quota()
	})
}

func (u arenaUI) confirmRevision() {
	c, v, a := u.c, u.view, u.recipient
	label, submit := u.tr("本次返修"), u.tr("确认执行")
	disclosure := u.tr("原执行成员将收到复核意见，修改后自动复测并交回原复核员。")
	if a.key != "" {
		label, submit = u.tr("核对接力"), u.tr("确认并执行")
		disclosure = u.tr("新成员将收到任务、首轮反馈及所选文件的候选版本。修改后自动复测，由原复核员重评。")
	}
	Enter(c, ui.Column(c).Padding(11).Radius(10).Gap(7).Border(1, c.Theme().Border)).Children(func() {
		u.headline(arenaEdit, label, "≤ "+arenaUSD(a.limit)+"  ·  5 min")
		ui.Text(c, disclosure).FontSize(LabelSize(c, 13))
		u.headline(arenaExplore, u.tr("执行成员"), u.calls(arena.RevisionTurns))
		ui.Text(c, u.engineName(explicitEngine(a.harness))+" · "+a.name).Direction(ui.LeftToRight).FontSize(LabelSize(c, 13)).FontWeight(550).TextColor(c.Theme().Accent)
		if a.image != "" {
			u.note(a.image)
		}
		u.headline(arenaShield, u.tr("独立复核"), u.calls(1))
		u.note(v.Run.Reviewer)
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
			if u.button(submit, arenaStart, true, u.busy) {
				u.pending = ""
				u.dispatch(arena.Action{Kind: "revise", Token: v.Token, Member: a.key, AllowAutonomous: true})
			}
		})
	})
}
