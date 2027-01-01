package assets

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/arena"
)

var (
	arenaTargets = Icon("source")
	arenaSandbox = Icon("monitor")
	arenaStart   = Icon("play")
	arenaPlus    = Icon("plus")
	arenaEdit    = Icon("compose-note")
	arenaShield  = Icon("keep")
	arenaCheck   = Icon("check")
)

// ArenaPanel contains only the local selection. A confirmation is scoped to
// this device and a single revision. Never infer approval from a host update.
type ArenaPanel struct {
	scope, token, pending                string
	recipient                            arenaRecipient
	reviewer                             string
	timeline, delta                      bool
	query, member, strategy, mode, image string
	selected                             []string
	expanded, editImage, rationale       bool
	more                                 int
	harness, copiedBuild                 string
	profileOpen, help, challenging       bool
	profileLimit                         int
}

// Dismiss clears device-local decisions without resetting the shared run.
func (p *ArenaPanel) Dismiss() bool {
	open := p.pending != "" || p.rationale || p.profileOpen || p.help || p.timeline || p.delta
	p.delta = false
	p.recipient = arenaRecipient{}
	p.pending, p.rationale, p.profileOpen, p.help, p.timeline = "", false, false, false, false
	return open
}

// Use the same compact control faces, hit areas and typography as the
// adjacent project learning panel. No learning decisions are shared.
type arenaUI struct {
	*ArenaPanel
	learningUI
	view     *arena.View
	dispatch func(arena.Action)
}

func (p *ArenaPanel) Show(c *ui.Context, v *arena.View, touch, busy bool, act func(arena.Action)) {
	uiKit := learningUI{c: c, touch: touch, busy: busy || act == nil}
	if v == nil {
		*p = ArenaPanel{}
		uiKit.note(uiKit.tr("请先打开一个项目"))
		return
	}
	scope := v.Scope
	if scope == "" {
		scope = v.Token
	}
	if p.scope != scope {
		*p = ArenaPanel{scope: scope, mode: "balanced", image: defaultArenaImage(v.Test)}
	}
	if v.Rival != nil && !p.challenging {
		// Leave choice open to a different route on the same frozen task.
		p.member, p.strategy, p.harness, p.reviewer = "", "", "", ""
	}
	p.challenging = v.Rival != nil
	if p.token != v.Token {
		p.delta = false
		p.recipient = arenaRecipient{}
		p.token, p.pending, p.rationale, p.profileOpen, p.help, p.timeline = v.Token, "", false, false, false, false
	}
	uiKit.busy = uiKit.busy || v.Token == ""
	stage := "setup"
	switch {
	case v.Run != nil:
		stage = "run." + v.Run.Record.State + "." + v.Run.Record.ID
	case v.Preview != nil:
		stage = "preview"
	case v.Busy:
		stage = "preflight"
	}
	body := Change(c, ui.Column(c).Gap(9), stage)
	uiKit.wide = body.Bounds().W >= 460
	u := arenaUI{ArenaPanel: p, learningUI: uiKit, view: v, dispatch: act}
	body.Children(func() {
		if v.Problem != "" {
			u.problem(v.Problem)
		}
		if v.Rival != nil && v.Run == nil && !v.Busy {
			u.rivalSetup()
		}
		switch {
		case v.Run != nil:
			u.outcome(v.Run)
		case v.Preview != nil:
			u.review(v.Preview)
		case v.Busy:
			u.preparing()
			u.stop()
		case !v.Ready:
			if v.Problem == "" {
				u.note(u.tr("请先为项目生成执行计划，再用副本试跑。"))
			}
		case len(v.Members) == 0:
			if v.Problem == "" {
				u.note(u.tr("暂无可用成员"))
			}
		default:
			u.setup()
		}
	})
}

func (u arenaUI) problem(key string) {
	ui.Text(u.c, u.tr(key)).FontSize(LabelSize(u.c, 13)).TextColor(u.c.Theme().Danger)
}
func (u arenaUI) preparing() {
	u.note(u.tr("检查中…"))
	StepTrack(u.c, 0, 1, true)
}
func (u arenaUI) stop() {
	ui.Row(u.c).Justify(ui.End).Children(func() {
		if u.button(u.tr("停止"), learnStop, false, u.busy) {
			u.command("cancel")
		}
	})
}
func (u arenaUI) command(kind string) {
	u.ArenaPanel.pending = ""
	if !u.busy {
		u.dispatch(arena.Action{Token: u.view.Token, Kind: kind, AllowAutonomous: u.view.Autonomous && (kind == "run" || kind == "revise" || kind == "apply")})
	}
}
func arenaUSD(n int) string {
	// Keep the full precision of the reservation for small local model rates.
	s := fmt.Sprintf("$%.6f", float64(n)/1e6)
	for strings.HasSuffix(s, "0") && len(s)-strings.Index(s, ".") > 3 {
		s = strings.TrimSuffix(s, "0")
	}
	return s
}

func (u arenaUI) strategyName(s string) string {
	switch s {
	case "direct":
		return u.tr("单次修改")
	case "repair":
		return u.tr("自动返修")
	case "autonomous":
		return u.tr("自主试跑")
	default:
		return u.tr("自动")
	}
}
func (u arenaUI) pick(label string, values, labels []string, selected *string) {
	c, t := u.c, u.c.Theme()
	ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
		u.note(label)
		// Keep the identifier stable across host refreshes and locale changes.
		// A model name may repeat, or be longer than the phone is wide.
		picker := ui.SelectBase(c, selected)
		i := slices.Index(values, *selected)
		if i < 0 {
			i, *selected = 0, values[0]
		}
		name := labels[i]
		b := Feedback(c, picker.Trigger).Height(u.height()).Label(label).Value(name).Tooltip(name).Gap(6).Padding(0, 9).AlignItems(ui.Center).Border(1, t.Border).Radius(7).Background(t.Surface)
		if b.Hovered() || b.Focused() {
			b.Border(1, t.Accent)
		}
		b.Children(func() {
			if selected == &u.harness {
				u.engineMark(values[i], 18)
			}
			ui.Text(c, name).Grow(1).Basis(0).SingleLine().FontSize(LabelSize(c, 13))
			Inline(c, dropdown).TextColor(t.TextMuted)
		})
		picker.Popup(func(panel ui.Element) {
			w, _ := c.Size()
			Enter(c, panel).Width(min(w-24, 354)).Padding(4).Radius(10).Border(1, t.Border).Background(t.Surface).Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, .13))
			ui.Scroll(c).MaxHeight(336).Children(func() {
				for j, value := range values {
					item := picker.Item(value).Label(labels[j]).MinHeight(u.height()).Shrink(0).Gap(7).Padding(5, 8).Radius(6).AlignItems(ui.Center)
					if item.Highlighted() {
						item.Background(t.Surface.Mix(t.Accent, .13))
					}
					item.Children(func() {
						if selected == &u.harness {
							u.engineMark(value, 20)
						}
						ui.Text(c, labels[j]).Grow(1).Basis(0).FontSize(LabelSize(c, 13))
						if value == *selected {
							Inline(c, arenaCheck).TextColor(t.Accent)
						}
					})
				}
			})
		})
	})
}
func (u arenaUI) headline(icon *ui.SVG, title, detail string) {
	c := u.c
	ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
		Inline(c, icon).TextColor(c.Theme().Accent)
		ui.Text(c, title).FontWeight(600).FontSize(LabelSize(c, 13)).Grow(1).Basis(0)
		if detail != "" {
			ui.Text(c, detail).Direction(ui.LeftToRight).FontSize(LabelSize(c, 12)).FontFeatures("tnum").TextColor(c.Theme().TextMuted).MaxWidthPercent(46)
		}
	})
}

func (u arenaUI) modeName(mode string) string {
	switch mode {
	case "economy":
		return u.tr("省钱")
	case "quality":
		return u.tr("质量")
	default:
		return u.tr("均衡")
	}
}

func (u arenaUI) setup() {
	c, v := u.c, u.view
	if v.Goal != "" {
		// Keep long tasks from burying the controls. The full, unabridged
		// text appears in the mandatory review before anything is sent.
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			Inline(c, learnRecords).TextColor(c.Theme().Accent)
			ui.Text(c, v.Goal).MaxLines(2).Tooltip(v.Goal).FontWeight(600).FontSize(LabelSize(c, 13)).Grow(1).Basis(0)
		})
	}
	u.profiles()
	ui.Row(c).Gap(5).Children(func() {
		for _, mode := range []string{"economy", "balanced", "quality"} {
			if u.choice(u.modeName(mode), u.mode == mode, nil) {
				u.mode = mode
			}
		}
	})
	canPreview := u.choices()
	if v.TaskKind != "" {
		u.engineHelp()
	}
	if v.Rival == nil {
		u.workspace()
		ui.Box(c).Height(1).Background(c.Theme().Border)
		u.files()
	} else {
		ui.Text(c, "Docker  ·  "+v.RivalImage+"  ·  "+v.Test).Direction(ui.LeftToRight).FontSize(LabelSize(c, 12)).TextColor(c.Theme().TextMuted)
		u.headline(arenaTargets, u.tr("发送范围"), "")
		for _, path := range v.RivalFiles {
			(Typefaces{}).Monospace(ui.Text(c, path)).FontSize(LabelSize(c, 12)).Direction(ui.LeftToRight)
		}
	}
	limit := arenaUSD(min(arena.ModeLimit(u.mode), arena.DailyCost-v.UsedCost))
	calls := 1
	if u.strategy == "repair" {
		calls = 2
	}
	if u.strategy == "autonomous" || v.Rival != nil && len(v.RivalFiles) > 4 {
		calls = arena.AgentTurns + 1
	}
	noCredit := v.UsedCalls+calls > arena.DailyCalls || v.UsedCost >= arena.DailyCost
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if v.UsedCost >= arena.DailyCost {
			ui.Text(c, u.tr("额度耗尽")).FontSize(LabelSize(c, 13)).Grow(1).Basis(0).TextColor(c.Theme().Danger)
		} else if noCredit {
			ui.Text(c, u.tr("已达到调用上限")).FontSize(LabelSize(c, 13)).Grow(1).Basis(0).TextColor(c.Theme().Danger)
		} else {
			Change(c, ui.Text(c, u.tr("预估上限")+"  "+limit), u.mode).Grow(1).Basis(0).FontSize(LabelSize(c, 13)).FontWeight(550).TextColor(c.Theme().Accent)
		}
		missing := v.Rival == nil && (len(u.selected) == 0 || len(u.selected) > u.fileLimit() || strings.TrimSpace(u.image) == "")
		if u.button(u.tr("预览"), arenaStart, true, u.busy || !canPreview || noCredit || missing) {
			a := arena.Action{Token: v.Token, Kind: "preview", AllowAutonomous: v.Autonomous, Harness: u.harness, Member: u.member, Strategy: u.strategy, Mode: u.mode}
			if v.Rival == nil {
				a.Image, a.Files = strings.TrimSpace(u.image), slices.Clone(u.selected)
			}
			if u.strategy == "autonomous" && !u.fixedReviewer() {
				a.Reviewer = u.reviewer
			}
			u.dispatch(a)
		}
	})
	u.quota()
}

// Only suggest local image tags. The host verifies the image and pins its
// content digest before asking the user to approve the run.
func defaultArenaImage(test string) string {
	if i := strings.LastIndex(test, " · "); i >= 0 {
		test = test[i+len(" · "):]
	}
	switch {
	case strings.HasPrefix(test, "node "):
		return "node:lts"
	case strings.HasPrefix(test, "python "), strings.HasPrefix(test, "python3 "), strings.HasPrefix(test, "pytest "):
		return "python:3"
	}
	return "golang:1.27"
}

func (u arenaUI) workspace() {
	c := u.c
	b := Control(c).Gap(7).AlignItems(ui.Center).Label("Docker").MinHeight(u.height())
	b.Children(func() {
		Inline(c, arenaSandbox).TextColor(c.Theme().TextMuted)
		detail := u.image
		if detail == "" {
			detail = u.tr("未设置")
		}
		ui.Text(c, detail+"  ·  "+u.view.Test).Grow(1).Basis(0).SingleLine().Direction(ui.LeftToRight).FontSize(LabelSize(c, 12)).TextColor(c.Theme().TextMuted).Tooltip(u.view.Test)
		if u.editImage {
			PressIcon(c, b, learnClose)
		} else {
			PressIcon(c, b, arenaEdit)
		}
	})
	if b.Clicked() {
		u.editImage = !u.editImage
	}
	if u.editImage {
		Enter(c, ui.Column(c).Gap(5)).Children(func() {
			u.note(u.tr("主机上的本地 Docker 镜像，需预装项目测试依赖。"))
			Field(c.Key("image"), &u.image, u.height()).Label("Docker").Direction(ui.LeftToRight).Capitalize(ui.CapitalizeNone).Autocorrect(false).Placeholder(defaultArenaImage(u.view.Test)).FontSize(LabelSize(c, 13))
		})
	}
}

func (u arenaUI) files() {
	c, v := u.c, u.view
	maxFiles, kb := u.fileLimit(), 24
	if maxFiles > 4 {
		kb = 96
	}
	u.headline(arenaTargets, u.tr("发送范围"), fmt.Sprintf("%d / %d  ·  %d KB", len(u.selected), maxFiles, kb))
	if maxFiles > 4 {
		u.note(u.tr("自主执行最多可选 12 个源码文件，单个不超过 24 KB，合计不超过 96 KB。"))
	}
	if len(u.selected) > maxFiles {
		u.problem("请选择最多 4 个授权范围内的普通源码文件，合计不超过 24 KB。")
	}
	ui.Column(c).Gap(2).Children(func() {
		for i, path := range u.selected {
			if u.fileRow(path, true) {
				u.selected = slices.Delete(u.selected, i, i+1)
				u.expanded = true
				return
			}
		}
		if len(u.selected) >= maxFiles {
			return
		}
		if len(u.selected) > 0 && !u.expanded {
			ui.Row(c).Children(func() {
				if u.button(u.tr("选择文件"), arenaPlus, false, false) {
					u.expanded = true
				}
			})
			return
		}
		Enter(c, ui.Column(c).Gap(2)).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				hint := u.tr("输入项目内相对路径")
				if Field(c.Key("arena-query"), &u.query, u.height()).Grow(1).Basis(0).Label(hint).Direction(ui.LeftToRight).Placeholder(hint).Capitalize(ui.CapitalizeNone).Autocorrect(false).FontSize(LabelSize(c, 13)).Changed() {
					u.more = 0
				}
				if len(u.selected) > 0 && u.button(u.tr("收起"), nil, false, false) {
					u.expanded = false
					u.query = ""
				}
			})
			q := strings.TrimSpace(u.query)
			var paths []string
			for _, path := range v.Files {
				if !slices.Contains(u.selected, path) && strings.Contains(strings.ToLower(path), strings.ToLower(q)) {
					paths = append(paths, path)
				}
			}
			if q != "" && !slices.Contains(paths, q) && !slices.Contains(u.selected, q) {
				paths = append(paths, q)
			}
			for i, path := range paths {
				if i >= 2+u.more {
					ui.Row(c).Children(func() {
						if u.button(u.tr("加载更多"), learnOpen, false, false) {
							u.more += 6
						}
					})
					return
				}
				if u.fileRow(path, false) {
					u.selected = append(u.selected, path)
					u.expanded, u.more, u.query = false, 0, ""
					return
				}
			}
		})
	})
}

func (u arenaUI) fileRow(path string, selected bool) bool {
	c := u.c
	b := Control(c).Key(path).Label(path).Tooltip(path).MinHeight(u.height()).AlignItems(ui.Center).Gap(7).Padding(3, 7).Radius(7).Role(ui.RoleCheckBox).Checked(selected)
	ink := c.Theme().TextMuted
	if selected {
		b.Background(c.Theme().Accent.Alpha(.07))
		ink = c.Theme().Accent
	} else if b.Pressed() || b.Hovered() || b.Focused() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() {
		icon := arenaPlus
		if selected {
			icon = arenaCheck
		}
		PressIcon(c, b, icon).TextColor(ink)
		(Typefaces{}).Monospace(ui.Text(c, path)).Grow(1).Basis(0).Direction(ui.LeftToRight).FontSize(LabelSize(c, 12.5))
		if selected {
			Inline(c, loanClose).TextColor(ink)
		}
	})
	return b.Clicked()
}

func (u arenaUI) quota() {
	v := u.view
	ui.Text(u.c, fmt.Sprintf("24 h  ·  %s  %s / %d    ·    %s / %s", u.tr("已用"), u.calls(v.UsedCalls), arena.DailyCalls, arenaUSD(v.UsedCost), arenaUSD(arena.DailyCost))).FontSize(LabelSize(u.c, 12)).FontFeatures("tnum").TextColor(u.c.Theme().TextMuted)
}

func (u arenaUI) route(name string, r arena.Route, harness string) {
	c := u.c
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if harness != "" || u.view.TaskKind != "" {
			u.engineMark(explicitEngine(harness), 22)
		} else {
			Symbol(c, learnAgent).TextColor(c.Theme().Accent)
		}
		if harness != "" || u.view.TaskKind != "" {
			name = u.engineName(explicitEngine(harness)) + " · " + name
		}
		ui.Text(c, name).FontWeight(600).FontSize(LabelSize(c, 14)).Direction(ui.LeftToRight).Grow(1).Basis(0)
		ui.Text(c, u.strategyName(r.Strategy)).FontSize(LabelSize(c, 12)).TextColor(c.Theme().Accent).MaxWidthPercent(36).FontWeight(550)
	})
}

var arenaMetrics = [...]string{"通过率", "返修", "耗时", "成本"}

func (u arenaUI) metrics(first string, repairs, elapsed, cost string) {
	c := u.c
	values := []string{first, repairs, elapsed, cost}
	cols := 2
	if u.wide {
		cols = 4
	}
	ui.Column(c).Padding(9, 10).Radius(9).Gap(8).Background(c.Theme().SurfaceHover).Children(func() {
		for i := 0; i < 4; i += cols {
			ui.Row(c).Gap(7).Children(func() {
				for j := i; j < i+cols; j++ {
					ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
						u.note(u.tr(arenaMetrics[j]))
						ui.Text(c, values[j]).FontFeatures("tnum").Direction(ui.LeftToRight).FontWeight(600).FontSize(LabelSize(c, 14))
					})
				}
			})
		}
	})
}
func withEstimate(cost int, estimated bool) string {
	text := arenaUSD(cost)
	if estimated {
		return "≈ " + text
	}
	return text
}

func (u arenaUI) history(s arena.Stats) {
	if s.Runs == 0 {
		u.note("n = 0  ·  " + u.tr("暂无同类试跑记录，按预算和所选偏好推荐。"))
		return
	}
	score := ""
	if u.view.Preview == nil || u.view.Preview.Choice.Why.Reason == "" {
		score = fmt.Sprintf("%d / 100", s.Score)
	}
	u.headline(learnHistory, u.tr("同类试跑均值")+fmt.Sprintf("  ·  n = %d", s.Runs), score)
	n := float64(s.Runs)
	u.metrics(fmt.Sprintf("%.0f%%", 100*float64(s.Passed)/n), fmt.Sprintf("%.1f", float64(s.Repairs)/n), fmt.Sprintf("%.1f s", float64(s.Millis)/1000/n), withEstimate((s.Cost+s.Runs-1)/s.Runs, s.Estimated))
}

// Explain the host's frozen decision. Never use the local form's mode or
// recalculate the ranking when this device opens another device's preview.
func (u arenaUI) explain(p *arena.Preview) {
	if arena.ModeLimit(p.Mode) == 0 {
		return
	}
	c, t := u.c, u.c.Theme()
	title := u.tr("推荐依据")
	b := Control(c).Label(title).MinHeight(u.height()).Gap(7).AlignItems(ui.Center)
	if b.Clicked() {
		u.rationale = !u.rationale
	}
	b.Expanded(u.rationale).Children(func() {
		ink := t.Text
		if b.Focused() || b.Hovered() || u.rationale {
			ink = t.Accent
		}
		Inline(c, Experiment).TextColor(ink)
		ui.Text(c, title).FontSize(LabelSize(c, 13)).TextColor(ink).FontWeight(550).Grow(1).Basis(0)
		u.note(u.modeName(p.Mode))
		icon := learnOpen
		if u.rationale {
			icon = learnClose
		}
		PressIcon(c, b, icon).TextColor(ink)
	})
	if !u.rationale {
		return
	}
	Enter(c, ui.Column(c).Gap(8).Padding(10).Radius(9).Border(1, t.Border)).Children(func() {
		if p.Choice.Why.Reason != "" {
			u.ranking(p)
			return
		}
		u.note(u.tr("评分权重"))
		weights := arena.Weights(p.Mode)
		cols := 2
		if u.wide {
			cols = 4
		}
		for i := 0; i < len(weights); i += cols {
			ui.Row(c).Gap(12).Children(func() {
				for j := i; j < i+cols; j++ {
					ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
						ui.Text(c, fmt.Sprintf("%s  %d%%", u.tr(arenaMetrics[j]), weights[j])).FontSize(LabelSize(c, 12)).FontWeight(550)
						ui.Box(c).Height(3).Radius(2).Background(t.SurfacePressed).Children(func() {
							ui.Box(c).WidthPercent(float32(weights[j])).Height(3).Radius(2).Background(t.Accent)
						})
					})
				}
			})
		}
		u.note(u.tr("参考近 30 天同类试跑。优先通过率，返修、耗时和成本越低越好。"))
		if p.Choice.Route.Strategy == "autonomous" || slices.ContainsFunc(p.Alternatives, func(alt arena.Choice) bool { return alt.Route.Strategy == "autonomous" }) {
			u.note(u.tr("自主试跑将通过率权重的 20% 分配给复核评分。"))
		}
		if p.Choice.Route.Strategy == "autonomous" {
			u.history(p.Choice.Stats)
			u.qualityHistory(p.Choice.Stats)
		}
		for i, alt := range p.Alternatives {
			id := slices.IndexFunc(u.view.Members, func(m arena.Candidate) bool { return m.ID == alt.Route.Key })
			if id < 0 {
				continue
			}
			ui.Box(c).Height(1).Background(t.Border)
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%s %d", u.tr("备选方案"), i+1)).FontSize(LabelSize(c, 12)).Grow(1).Basis(0).TextColor(t.TextMuted)
				ui.Text(c, u.tr("预估上限")+"  "+arenaUSD(alt.Route.Limit)).FontSize(LabelSize(c, 12)).MaxWidthPercent(60)
			})
			u.route(u.view.Members[id].Name, alt.Route, u.view.MemberHarness[alt.Route.Key])
			if alt.Route.Strategy == "autonomous" {
				u.reviewerName(alt.Route.Reviewer)
				u.qualityHistory(alt.Stats)
			}
			if alt.Stats.Runs == 0 {
				u.note("n = 0")
			} else {
				u.history(alt.Stats)
			}
		}
	})
}

func (u arenaUI) review(p *arena.Preview) {
	c, v := u.c, u.view
	r := p.Choice.Route
	u.route(p.Name, r, p.Harness)
	autonomous := r.Strategy == "autonomous"
	if autonomous {
		u.permissions(p)
	} else {
		u.history(p.Choice.Stats)
	}
	if v.TaskKind != "" && p.Choice.Stats.Runs > 0 {
		u.match(p.Choice.Stats.Matching, p.Choice.Stats.Runs, p.Choice.Why.Confidence)
	}
	u.explain(p)
	u.headline(arenaTargets, u.tr("发送范围"), "")
	// Restate the recipient next to the disclosure after comparing routes.
	if u.rationale && len(p.Alternatives) > 0 {
		u.route(p.Name, p.Choice.Route, p.Harness)
	}
	ui.Text(c, v.Goal).FontSize(LabelSize(c, 13))
	ui.Column(c).Gap(3).Direction(ui.LeftToRight).Children(func() {
		for _, path := range p.Files {
			(Typefaces{}).Monospace(ui.Text(c, path)).FontSize(LabelSize(c, 12)).Selectable()
		}
	})
	ui.Box(c).Height(1).Background(c.Theme().Border)
	if p.Harness != "" {
		ui.Text(c, "CLI  ·  "+p.HarnessImage).Direction(ui.LeftToRight).FontSize(LabelSize(c, 12)).TextColor(c.Theme().TextMuted)
		if !autonomous {
			u.note(u.tr("引擎在独立离线容器中运行。每次尝试仅由 Woody 按预算向所选 API 转发一次请求，引擎无法读取订阅或主机凭据。"))
		}
	}
	ui.Text(c, "Docker  ·  "+p.Image+"  ·  "+p.Test).Direction(ui.LeftToRight).FontSize(LabelSize(c, 12)).TextColor(c.Theme().TextMuted)
	u.headline(arenaShield, u.tr("预估上限")+"  ·  "+u.calls(r.Calls), arenaUSD(r.Limit)+"  ·  5 min")
	u.note(fmt.Sprintf("32 KB × %d  ·  %s 2048 tokens × %d", r.Calls, u.tr("输出上限"), r.Calls))
	if autonomous {
		u.note(u.tr("所选文件的内容可能发给执行成员。测试在离线容器内运行，调用可能收费，预留额度不退。"))
	} else {
		u.note(u.tr("任务和所列文件全文会发给该模型，可能收费。项目测试在离线容器内运行，额度预留后不退。"))
	}
	u.quota()
	if v.Busy {
		u.preparing()
		return
	}
	ui.Row(c).Gap(7).Justify(ui.End).Children(func() {
		if u.button(u.tr("返回修改"), nil, false, u.busy) {
			u.command("reset")
		}
		if u.button(u.tr("确认执行"), arenaStart, true, u.busy || !v.Ready || autonomous && (!v.Autonomous || p.Reviewer == "" || r.Reviewer == "" || r.Reviewer == r.Key || r.Calls != arena.AgentTurns+1) || r.Calls < 1 || v.UsedCalls+r.Calls > arena.DailyCalls || v.UsedCost+r.Limit > arena.DailyCost) {
			u.command("run")
		}
	})
}

func (u arenaUI) outcome(run *arena.Run) {
	c, v := u.c, u.view
	r := run.Record
	if r.State == "running" {
		u.relayOrigin(run)
		u.route(run.Name, r.Route, r.Harness)
		if r.Route.Strategy == "autonomous" {
			u.agentProgress(run)
			return
		}
		steps := []string{"baseline", "generate", "test", "repair", "retest"}
		stage := max(0, slices.Index(steps, run.Stage))
		total := 3
		if r.Route.Strategy == "repair" {
			total = 5
		}
		label := u.tr([]string{"初始测试", "正在生成", "项目测试", "自动返修", "重新验证"}[stage])
		StepTrack(c, stage, total, true)
		Change(c, ui.Row(c).Gap(7).AlignItems(ui.Center), run.Stage).Children(func() {
			Inline(c, arenaSandbox).TextColor(c.Theme().Accent)
			ui.Text(c, label).FontSize(LabelSize(c, 13)).Grow(1).Basis(0)
			u.note(fmt.Sprintf("%s / %d", u.calls(r.Calls), r.Route.Calls))
		})
		if run.Before != "" {
			u.note(u.tr("初始测试") + "  ·  " + run.Before)
		}
		u.stop()
		return
	}
	if v.Rival != nil && !u.revising() {
		Enter(c, ui.Column(c).Gap(7).Padding(10).Radius(10).Border(1, c.Theme().Border)).Children(func() {
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Text(c, u.tr("备选方案")).FontWeight(550).Grow(1).Basis(0).FontSize(LabelSize(c, 13))
				if u.button(u.tr("切换结果"), learnAgent, false, u.busy || v.Busy || u.pending != "") {
					u.command("swap")
				}
			})
			u.runSummary(v.Rival)
		})
		u.headline(arenaShield, u.tr("当前结果"), "")
	}
	if u.revising() {
		u.headline(arenaShield, u.tr("请求修改"), fmt.Sprintf("%d / 100", r.Quality))
	} else {
		u.runSummary(run)
	}
	if r.Route.Strategy == "autonomous" {
		u.agentResult(run)
		if u.returnForReview(run) {
			return
		}
	}
	feedbackVisible := r.Reviewed && len(run.Findings) > 0 && run.Problem == "复核未通过，请检查反馈。"
	if run.Problem != "" && run.Problem != v.Problem && !feedbackVisible {
		u.problem(run.Problem)
	}
	if run.Diff != "" {
		u.headline(arenaTargets, u.tr("文件变更"), "")
		(Typefaces{}).Patch(c, run.Diff)
	}
	if v.Busy {
		u.preparing()
		return
	}
	p := u.ArenaPanel
	allowed := r.State == "passed" && run.Diff != "" && v.Ready
	if r.Route.Strategy == "autonomous" {
		allowed = allowed && (r.Route.RevisionOf == "" || run.Prior != nil && run.Amendment != "") && v.Autonomous && run.Reviewer != "" && r.Route.Reviewer != "" && r.Route.Reviewer != r.Route.Key && approved(r)
	}
	if p.pending == "apply" && !allowed {
		p.pending = ""
	}
	if p.pending == "apply" || p.pending == "reset" {
		Enter(c, ui.Column(c).Padding(9).Radius(9).Gap(6).Background(c.Theme().SurfaceHover)).Children(func() {
			label, description := u.tr("执行本次代码修改"), u.tr("写入工作区并进入审查，仍需手动验收。")
			if p.pending == "reset" {
				label, description = u.tr("确认移除"), u.tr("放弃本次试跑的修改？")
				if v.Rival != nil {
					description = u.tr("放弃两次试跑的修改？")
				}
			} else if v.Rival != nil {
				u.route(run.Name, r.Route, r.Harness)
			}
			ui.Text(c, description).FontSize(LabelSize(c, 13))
			ui.Row(c).Gap(7).Justify(ui.End).Children(func() {
				if u.button(u.tr("取消"), nil, false, false) {
					p.pending = ""
					return
				}
				if u.button(label, arenaCheck, true, u.busy) {
					u.command(p.pending)
				}
			})
		})
		return
	}
	challenge := run.Prior == nil && v.TaskKind != "" && v.Rival == nil && (r.State == "passed" || r.State == "failed")
	challengeButton := func() {
		if u.button(u.tr("同题挑战"), Experiment, false, u.busy || !v.Ready || v.UsedCalls >= arena.DailyCalls || v.UsedCost >= arena.DailyCost) {
			u.command("challenge")
		}
	}
	separate := allowed && !u.wide
	if challenge && separate {
		ui.Row(c).Justify(ui.End).Children(challengeButton)
	}
	ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
		if challenge && !separate {
			challengeButton()
			ui.Box(c).Grow(1)
		}
		if u.button(u.tr("返回修改"), nil, false, u.busy) {
			if allowed || v.Rival != nil {
				p.pending = "reset"
			} else {
				u.command("reset")
			}
		}
		if allowed && u.button(u.tr("送交审查"), arenaShield, true, u.busy) {
			p.pending = "apply"
		}
	})
}

func (u arenaUI) runSummary(run *arena.Run) {
	c, r := u.c, run.Record
	if old := run.Prior; old != nil {
		r.Calls += old.Calls
		r.Cost += old.Cost
		r.Millis += old.Millis
		r.Repairs += old.Repairs
		if run.Amendment != "" {
			r.Repairs++
		}
		r.Estimated = r.Estimated || old.Estimated
	}
	u.relayOrigin(run)
	u.route(run.Name, r.Route, r.Harness)
	if run.HarnessImage != "" {
		u.note("CLI  ·  " + run.HarnessImage)
	}
	title, ink := u.tr("检查失败"), c.Theme().Danger
	switch r.State {
	case "passed":
		title, ink = u.tr("测试通过"), c.Theme().Success
	case "cancelled":
		title, ink = u.tr("已取消"), c.Theme().TextMuted
	case "interrupted":
		title, ink = u.tr("已中断"), c.Theme().TextMuted
	}
	if r.Route.Strategy == "autonomous" && r.State == "passed" && !r.Reviewed {
		title, ink = u.tr("待复核"), c.Theme().Warning
	}
	if r.Route.Strategy == "autonomous" && r.Reviewed {
		if r.State == "passed" && approved(r) {
			title = u.tr("独立复核") + " · " + u.tr("通过")
		} else if r.State == "failed" || r.State == "passed" {
			title, ink = u.tr("独立复核")+" · "+u.tr("请求修改"), c.Theme().Danger
		}
		if old := run.Prior; old != nil {
			title += fmt.Sprintf("  %d → %d / 100", old.Quality, r.Quality)
		} else {
			title += fmt.Sprintf("  %d / 100", r.Quality)
		}
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, title).TextColor(ink).FontWeight(600).FontSize(LabelSize(c, 14)).Grow(1).Basis(0)
		u.note(u.calls(r.Calls))
	})
	test := run.After
	if test == "" {
		test = "—"
	}
	if run.Before != "" {
		test = run.Before + " → " + test
	}
	u.metrics(test, fmt.Sprint(r.Repairs), fmt.Sprintf("%.1f s", float64(r.Millis)/1000), withEstimate(r.Cost, r.Estimated))
}

func (u arenaUI) rivalSetup() {
	c, v := u.c, u.view
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, u.tr("同题挑战")).FontWeight(600).FontSize(LabelSize(c, 13)).Grow(1).Basis(0)
		if u.button(u.tr("返回原结果"), nil, false, u.busy) {
			u.command("recall")
		}
	})
	u.note(u.tr("保留原结果，换一条路线试跑相同文件。确认后另计预算。"))
	u.note(u.engineName(explicitEngine(v.Rival.Record.Harness)) + " · " + v.Rival.Name + " · " + u.strategyName(v.Rival.Record.Route.Strategy))
}
