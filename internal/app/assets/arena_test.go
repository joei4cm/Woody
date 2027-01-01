package assets

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/arena"
	"woody/internal/locale"
	"woody/internal/testui"
)

func arenaFixture() (*arena.View, *arena.Preview, *arena.Run) {
	name := "api.example.org · Mira · model-pro"
	route := arena.Route{Strategy: "repair", Calls: 2, Limit: 325000}
	v := &arena.View{Token: "1", Scope: "goal", Ready: true, Goal: "重试上传时保留断点，避免重复提交。", Test: "go test ./...", Files: []string{"upload/client.go", "upload/queue.go", "upload/store.go"}, Members: []arena.Candidate{{ID: "A", Name: name}}, UsedCalls: 2, UsedCost: 160000}
	p := &arena.Preview{Name: name, Image: "golang:1.27", Test: v.Test, Files: v.Files[:1], Choice: arena.Choice{Route: route, Stats: arena.Stats{Runs: 8, Passed: 7, Repairs: 2, Millis: 168000, Cost: 1225000, Score: 86}}}
	p.Mode, p.Choice.Route.Key = "quality", "A"
	r := &arena.Run{Name: name, Stage: "baseline", Before: "7/8", Record: arena.Record{Route: route, State: "running", Calls: 1, Millis: 18500, Cost: 123000}}
	return v, p, r
}

func TestArenaFlow(t *testing.T) {
	for _, touch := range []bool{false, true} {
		t.Run(fmt.Sprint(touch), func(t *testing.T) {
			v, preview, r := arenaFixture()
			var p ArenaPanel
			var sent []arena.Action
			w, h, name := 556, 560, "arena-desktop"
			if touch {
				w, h, name = 370, 800, "arena-mobile"
			}
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(Theme(Scenes[1].Tokens(touch), touch, c.Preferences(), 4))
				ui.Column(c).Fill().Padding(12).Background(c.Theme().Background).Children(func() {
					ui.Scroll(c.Key(v.Token)).Grow(1).Children(func() {
						ui.Column(c).Padding(12).Gap(10).Radius(12).Background(c.Theme().Surface).Children(func() {
							ui.Text(c, "工程试跑").FontWeight(600).FontSize(15)
							p.Show(c, v, touch, false, func(a arena.Action) { sent = append(sent, a) })
						})
					})
				})
			}, w, h)
			tt.SetLocale("zh-Hans")
			if touch {
				tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
			}
			frame := func() {
				for range 3 {
					tt.Frame()
				}
			}
			click := func(label string) {
				t.Helper()
				if e := tt.Click(label); e != nil {
					t.Fatal(label, e, tt.Texts())
				}
				frame()
			}
			expect := func(a arena.Action) {
				t.Helper()
				a.Token = v.Token
				if len(sent) != 1 || !reflect.DeepEqual(a, sent[0]) {
					t.Fatal("unexpected action", sent, a)
				}
				sent = nil
			}
			capture := func(page string) {
				frame()
				tt.Advance(ChangeTime * 2)
				frame()
				testui.Capture(t, tt, name+"-"+page)
			}
			capture("plan")
			click("质量")
			click(v.Files[0])
			click("预览")
			expect(arena.Action{Kind: "preview", Mode: "quality", Image: "golang:1.27", Files: v.Files[:1]})
			v.Preview, v.Token = preview, "2"
			capture("confirm")
			for _, expected := range []string{preview.Name, v.Goal, v.Files[0], preview.Image, "88%", "$0.325", "2048 tokens × 2"} {
				if !tt.HasText(expected) {
					t.Fatal(expected, tt.Texts())
				}
			}
			click("确认执行")
			expect(arena.Action{Kind: "run"})
			v.Preview, v.Run, v.Busy, v.Token = nil, r, true, "3"
			frame()
			click("停止")
			expect(arena.Action{Kind: "cancel"})
			r.Stage = "repair"
			capture("repair")
			if !tt.HasText("自动返修") {
				t.Fatal(tt.Texts())
			}
			r.Record.State, r.After, r.Record.Repairs, r.Record.Calls = "passed", "8/8", 1, 2
			r.Diff = "--- a/upload/client.go\n+++ b/upload/client.go\n@@ -22,2 +22,2 @@\n- return upload(0)\n+ return upload(offset)\n }"
			v.Token, v.Busy = "4", false
			capture("result")
			click("送交审查")
			if len(sent) > 0 || !tt.HasText("执行本次代码修改") {
				t.Fatal("write without confirmation")
			}
			v.Token = "5"
			frame()
			if tt.HasText("执行本次代码修改") {
				t.Fatal("confirmation leaked across revisions")
			}
			click("送交审查")
			click("执行本次代码修改")
			expect(arena.Action{Kind: "apply"})
			r.Record.State = "failed"
			frame()
			if tt.HasText("送交审查") {
				t.Fatal("apply after failed run")
			}
			click("返回修改")
			expect(arena.Action{Kind: "reset"})
			v.Run = nil
			v.Token = "6"
			frame()
			if len(p.selected) != 1 || p.mode != "quality" {
				t.Fatal("lost form while editing within the same scope")
			}
			v.Scope = "new"
			frame()
			if len(p.selected) > 0 || p.mode != "balanced" {
				t.Fatal("scope leak")
			}
		})
	}
}

func TestArenaRationale(t *testing.T) {
	for _, touch := range []bool{false, true} {
		v, preview, _ := arenaFixture()
		v.Preview = preview
		v.Members = append(v.Members, arena.Candidate{ID: "B", Name: "beta.example.org · model-small · Luke"})
		preview.Alternatives = []arena.Choice{
			{Route: arena.Route{Key: "B", Strategy: "direct", Limit: 56000, Calls: 1}, Stats: arena.Stats{Runs: 5, Passed: 4, Millis: 50000, Cost: 150000, Score: 72}},
			{Route: arena.Route{Key: "A", Strategy: "direct", Limit: 162500, Calls: 1}, Stats: arena.Stats{Score: 63}},
		}
		var panel ArenaPanel
		w, h, name := 556, 890, "arena-desktop-ranking"
		if touch {
			w, h, name = 370, 1130, "arena-mobile-ranking"
		}
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(Theme(Scenes[1].Tokens(touch), touch, c.Preferences(), 4))
			ui.Column(c).Fill().Padding(12).Background(c.Theme().Background).Children(func() {
				ui.Column(c).Padding(12).Gap(10).Radius(12).Background(c.Theme().Surface).Children(func() {
					ui.Text(c, "工程试跑").FontWeight(600).FontSize(15)
					panel.Show(c, v, touch, false, func(a arena.Action) { t.Fatal("comparison sent a command", a) })
				})
			})
		}, w, h)
		tt.SetLocale("zh-Hans")
		if touch {
			tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
		}
		tt.Frame()
		if tt.HasText("评分权重") || tt.HasText("72 / 100") {
			t.Fatal("comparison must start collapsed")
		}
		if err := tt.Click("推荐依据"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(ChangeTime * 2)
		tt.Frame()
		for _, expected := range []string{"质量", "通过率  85%", "返修  5%", "耗时  5%", "成本  5%", v.Members[1].Name, "单次修改", "$0.056", "n = 5", "80%", "10.0 s", "$0.03", "72 / 100", "$0.1625", "n = 0"} {
			if !tt.HasText(expected) {
				t.Fatal(expected, tt.Texts())
			}
		}
		if tt.HasText("63 / 100") {
			t.Fatal("displayed an unsupported score")
		}
		testui.Capture(t, tt, name)
		v.Token = "2"
		tt.Frame()
		if tt.HasText("评分权重") || panel.rationale {
			t.Fatal("comparison leaked across revisions")
		}
	}
}

func TestArenaSelectionAndBudget(t *testing.T) {
	v, preview, _ := arenaFixture()
	var panel ArenaPanel
	var busy bool
	var sent []arena.Action
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(12).Children(func() {
			panel.Show(c, v, true, busy, func(a arena.Action) { sent = append(sent, a) })
		})
	}, 336, 1100)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame() }
	press := func(role ui.Role, label string) {
		t.Helper()
		info, ok := tt.AccessByRole(role, label)
		if !ok || info.Disabled || info.Offscreen {
			t.Fatal(label, info, tt.Texts())
		}
		r := info.Bounds
		tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
		frame()
	}
	checkDisabled := func(label string) {
		t.Helper()
		frame()
		if b, ok := tt.AccessByRole(ui.RoleButton, label); !ok || !b.Disabled {
			t.Fatal("should be disabled", label, tt.Texts())
		}
	}
	checkDisabled("预览")
	v.Members[0].Name = "api.example.org · reasoning-large-extended · Mira"
	frame()
	press(ui.RolePopUpButton, "执行成员")
	testui.Capture(t, tt, "arena-mobile-picker")
	press(ui.RoleOption, "01  "+v.Members[0].Name)
	press(ui.RolePopUpButton, "运行方式")
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	frame()
	if panel.member != "A" || panel.strategy != "repair" {
		t.Fatal("lost explicit selection", panel.member, panel.strategy)
	}
	press(ui.RoleTextField, "输入项目内相对路径")
	const path = "upload/other.go"
	tt.Type(path)
	frame()
	press(ui.RoleCheckBox, path)
	for _, other := range v.Files {
		press(ui.RoleButton, "选择文件")
		press(ui.RoleCheckBox, other)
	}
	if len(panel.selected) != 4 || panel.selected[0] != path || tt.HasText("选择文件") || len(sent) != 0 {
		t.Fatal("paths not explicitly selected", panel.selected, sent)
	}
	v.UsedCost = arena.DailyCost
	checkDisabled("预览")
	v.UsedCost = 0
	v.Busy = true
	frame()
	press(ui.RoleButton, "停止")
	if len(sent) != 1 || sent[0].Kind != "cancel" || sent[0].Token != v.Token {
		t.Fatal("preflight cancellation", sent)
	}
	v.Busy, v.Preview, v.UsedCalls = false, preview, arena.DailyCalls-1
	checkDisabled("确认执行")
	v.UsedCalls = 0
	v.UsedCost = arena.DailyCost - preview.Choice.Route.Limit + 1
	checkDisabled("确认执行")
	v.UsedCost = 0
	busy = true
	checkDisabled("确认执行")
	busy, v.Ready = false, false
	checkDisabled("确认执行")
}

func TestArenaTargets(t *testing.T) {
	for _, makeFixture := range []func() (*arena.View, *arena.Preview, *arena.Run){arenaFixture, autonomousFixture} {
		v, p, r := makeFixture()
		checkArenaTargets(t, v, p, r)
	}
}

func checkArenaTargets(t *testing.T, v *arena.View, p *arena.Preview, r *arena.Run) {
	v.Goal = strings.Repeat("Very-long-target ", 4)
	v.TaskKind = "feature"
	v.Harnesses = []string{"codex", "opencode", "claude"}
	p.Harness = "claude"
	p.HarnessImage = "woody-arena:claude"

	var panel ArenaPanel
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(16).Children(func() { panel.Show(c, v, true, false, func(a arena.Action) { t.Fatal(a) }) })
	}, 312, 1850)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.25, ReduceMotion: true})
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		tt.SetDirection(ui.LeftToRight)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		}
		frame := func() { tt.Frame(); tt.Frame() }
		check := func(role ui.Role, key string) {
			t.Helper()
			label := locale.Text(tag, key)
			b, ok := tt.AccessByRole(role, label)
			q := b.Bounds
			if !ok || b.Offscreen || q.H < 47.9 || q.W < 47.9 || q.X < 0 || q.X+q.W > 312.5 {
				t.Errorf("%s %s %+v", tag, label, q)
			}
		}
		v.Run, v.Preview = nil, nil
		frame()
		if v.Autonomous {
			panel.strategy = "autonomous"
			frame()
		}
		for _, s := range []string{"省钱", "均衡", "质量"} {
			check(ui.RoleRadio, s)
		}
		check(ui.RoleButton, "项目能力画像")
		check(ui.RolePopUpButton, "执行引擎")
		check(ui.RoleButton, "启用隔离引擎")
		check(ui.RolePopUpButton, "执行成员")
		check(ui.RolePopUpButton, "运行方式")
		if v.Autonomous {
			check(ui.RolePopUpButton, "独立复核")
		}
		check(ui.RoleCheckBox, v.Files[0])
		v.Preview = p
		frame()
		check(ui.RoleButton, "推荐依据")
		check(ui.RoleButton, "确认执行")
		check(ui.RoleButton, "返回修改")
		v.Run = r
		r.Record.State = "running"
		frame()
		check(ui.RoleButton, "停止")
		if v.Autonomous {
			r.Record.Reviewed, r.Record.Approved, r.Record.Quality = true, true, 92
		}
		r.Record.State, r.Diff = "passed", "- old\n+ new"
		frame()
		if v.Autonomous {
			check(ui.RoleButton, "工作时间线")
		}
		check(ui.RoleButton, "送交审查")
		panel.pending = "apply"
		frame()
		check(ui.RoleButton, "执行本次代码修改")
		panel.pending = ""
		if v.Autonomous {
			v.RevisionLimit = 310000
			r.Record.State, r.Record.Approved = "failed", false
			v.Relays = relayFixture()
			frame()
			check(ui.RoleButton, "换人接力")
			check(ui.RoleButton, "按意见返修")
			panel.pending = "relay"
			frame()
			for _, opt := range v.Relays {
				name := map[string]string{"claude": "Claude Code", "opencode": "OpenCode"}[opt.Harness] + " · " + opt.Name
				b, ok := tt.AccessByRole(ui.RoleButton, name)
				q := b.Bounds
				if !ok || b.Offscreen || q.H < 47.9 || q.W < 47.9 || q.X < 0 || q.X+q.W > 312.5 {
					t.Errorf("%s %s %+v", tag, name, q)
				}
			}
			panel.pending = "revise"
			panel.recipient = relayRecipient(v.Relays[0])
			frame()
			check(ui.RoleButton, "确认并执行")
			check(ui.RoleButton, "取消")
			v.Relays = nil
			panel.pending = "revise"
			panel.recipient = arenaRecipient{name: r.Name, harness: r.Record.Harness, image: r.HarnessImage, reviewer: r.Record.Route.Reviewer, limit: v.RevisionLimit}
			frame()
			check(ui.RoleButton, "确认执行")
			check(ui.RoleButton, "取消")
			panel.pending = ""
			v.RevisionLimit = 0
		}
	}
}

func TestArenaHarness(t *testing.T) {
	for _, touch := range []bool{false, true} {
		v, p, r := arenaFixture()
		v.TaskKind = "fix"
		v.Harnesses = []string{"codex", "claude", "opencode"}
		v.MemberHarness = map[string]string{"C": "codex", "D": "claude", "E": "opencode"}
		v.Members = append(v.Members, arena.Candidate{ID: "C", Name: v.Members[0].Name}, arena.Candidate{ID: "D", Name: "api.example.org · Kaori · model-mini"}, arena.Candidate{ID: "E", Name: v.Members[0].Name})
		v.Profiles = []arena.Profile{
			{Key: "C", Name: v.Members[1].Name, Harness: "codex", Strategy: "repair", Matching: 6, Confidence: "medium", Strongest: "fix", Stats: p.Choice.Stats, Recent: []bool{true, true, false, true, true, true, true, true}},
			{Key: "D", Name: v.Members[2].Name, Harness: "claude", Strategy: "direct", Matching: 2, Confidence: "low", Strongest: "feature", Stats: arena.Stats{Runs: 6, Passed: 4, Millis: 60000, Cost: 270000, Score: 64}, Recent: []bool{false, true, true, false, true, true}},
		}
		var panel ArenaPanel
		var actions []arena.Action
		width, height, device := 588, 830, "woody"
		if touch {
			width, height, device = 374, 875, "bullseye"
		}
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(Theme(Scenes[1].Tokens(touch), touch, c.Preferences(), 4))
			ui.Column(c).Fill().Padding(12).Background(c.Theme().Background).Children(func() {
				ui.Scroll(c.Key(v.Token)).Grow(1).Children(func() {
					ui.Column(c).Padding(12).Radius(12).Background(c.Theme().Surface).Gap(9).Children(func() {
						ui.Text(c, "工程试跑").FontWeight(600).FontSize(15)
						panel.Show(c, v, touch, false, func(a arena.Action) { actions = append(actions, a) })
					})
				})
			})
		}, width, height)
		tt.SetLocale("zh-Hans")
		if touch {
			tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
		}
		frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
		click := func(label string) {
			t.Helper()
			if err := tt.Click(label); err != nil {
				t.Fatal(err, tt.Texts())
			}
			frame()
		}
		expect := func(kind string) {
			t.Helper()
			if len(actions) != 1 || actions[0].Kind != kind || actions[0].Token != v.Token {
				t.Fatalf("want %s, got %+v", kind, actions)
			}
			actions = nil
		}
		shot := func(name string) {
			frame()
			tt.Advance(ChangeTime * 2)
			frame()
			testui.Capture(t, tt, device+"-"+name)
		}
		shot("harness")
		v.Harnesses = v.Harnesses[1:]
		click("启用隔离引擎")
		click("复制命令 · Codex")
		if tt.Clipboard() != "docker build --build-arg HARNESS=codex -t woody-arena:codex scripts/arena" || !tt.HasText("已复制") || len(actions) != 0 {
			t.Fatal(tt.Clipboard(), tt.Texts())
		}
		v.Harnesses = append([]string{"codex"}, v.Harnesses...)
		if !tt.HasText("woody-arena:opencode") || !tt.HasText("woody-arena:claude") {
			t.Fatal(tt.Texts())
		}
		click("启用隔离引擎")
		click("项目能力画像")
		shot("profiles")
		if !tt.HasText("Codex") || !tt.HasText("Claude Code") || !tt.HasText("可信度") || !tt.HasText("88%") {
			t.Fatal(tt.Texts())
		}
		click("使用此方案")
		if panel.harness != "codex" || panel.member != "C" || panel.strategy != "repair" || len(actions) != 0 || panel.profileOpen {
			t.Fatal(panel, actions)
		}
		click(v.Files[0])
		click("预览")
		if len(actions) != 1 || actions[0].Harness != "codex" || actions[0].Member != "C" || actions[0].Strategy != "repair" {
			t.Fatal(actions)
		}
		expect("preview")
		p.Harness, p.HarnessImage = "codex", "woody-arena:codex · a80258057992"
		p.Choice.Stats.Matching = 6
		v.Preview, v.Token = p, "2"
		shot("harness-preview")
		if !tt.HasText(p.HarnessImage) || !tt.HasText("订阅") {
			t.Fatal(tt.Texts())
		}
		r.Record.State, r.Record.Harness, r.After, r.Diff = "passed", "codex", "8/8", "- old\n+ primary"
		r.Record.Route.Key = "C"
		v.Preview, v.Run, v.Token = nil, r, "3"
		frame()
		click("同题挑战")
		expect("challenge")
		v.Rival, v.RivalFiles, v.RivalImage, v.Run, v.Token = r, v.Files[:1], p.Image, nil, "4"
		shot("challenge")
		if panel.member != "" || panel.harness != "" || tt.HasText("输入项目内相对路径") {
			t.Fatal(panel, tt.Texts())
		}
		v.Ready = false
		frame()
		click("返回原结果")
		expect("recall")
		v.Ready = true
		frame()
		click("预览")
		if len(actions) != 1 || actions[0].Image != "" || actions[0].Files != nil {
			t.Fatal(actions)
		}
		expect("preview")
		duel := *p
		duel.Harness, duel.HarnessImage, duel.Name = "claude", "woody-arena:claude", v.Members[2].Name
		v.Preview, v.Token = &duel, "4.1"
		frame()
		click("返回修改")
		expect("reset")
		v.Preview = nil
		v.Run = &arena.Run{Name: v.Members[2].Name, Before: "7/8", After: "7/8", Diff: "- old\n+ secondary", Record: arena.Record{State: "failed", Harness: "claude", Route: arena.Route{Key: "D", Strategy: "direct", Calls: 1}, Calls: 1, Cost: 31000, Millis: 11000}}
		v.Token = "5"
		shot("compare")
		if tt.HasText("送交审查") || tt.HasText("primary") || !tt.HasText("secondary") {
			t.Fatal(tt.Texts())
		}
		click("返回修改")
		if !tt.HasText("放弃两次试跑的修改？") || len(actions) > 0 {
			t.Fatal(tt.Texts(), actions)
		}
		click("取消")
		click("切换结果")
		expect("swap")
		// A rejected swap cannot change the local selection or reveal the other diff.
		v.Problem = "主机状态已更新，请重新核对"
		frame()
		if tt.HasText("primary") || !tt.HasText("secondary") || tt.HasText("送交审查") {
			t.Fatal(tt.Texts())
		}
		v.Problem = ""
		v.Run, v.Rival, v.Token = v.Rival, v.Run, "6"
		frame()
		if !tt.HasText("送交审查") || !tt.HasText("primary") || tt.HasText("secondary") {
			t.Fatal(tt.Texts())
		}
		click("送交审查")
		click("执行本次代码修改")
		expect("apply")
	}
}

func autonomousFixture() (*arena.View, *arena.Preview, *arena.Run) {
	v, p, r := arenaFixture()
	v.Autonomous, v.TaskKind = true, "fix"
	v.Harnesses = []string{"codex"}
	v.MemberHarness = map[string]string{"X": "codex"}
	v.Members = append(v.Members, arena.Candidate{ID: "B", Name: "review.example.org · veritas · Kai"}, arena.Candidate{ID: "X", Name: v.Members[0].Name})
	p.Harness, p.HarnessImage, p.Reviewer = "codex", "woody-arena:codex · 1d9f79c0a295", v.Members[1].Name
	p.Choice.Route = arena.Route{Key: "X", Strategy: "autonomous", Reviewer: "B", Calls: 6, Limit: 710000}
	p.Choice.Stats.Matching = 6
	p.Choice.Stats.Reviewed, p.Choice.Stats.Approved, p.Choice.Stats.Quality, p.Choice.Stats.Tools = 8, 7, 720, 34
	v.Profiles = []arena.Profile{{Key: "X", Harness: "codex", Reviewer: "B", Strategy: "autonomous", Name: p.Name, Matching: 6, Stats: p.Choice.Stats, Confidence: "medium"}}
	r.Record.Repairs = 1
	r.Reviewer, r.HarnessImage, r.Record.Route, r.Record.Harness = p.Reviewer, p.HarnessImage, p.Choice.Route, p.Harness
	r.Events = []arena.Event{{Kind: "baseline", Detail: "7/8", Millis: 1190}}
	for i, kind := range []string{"search", "read", "edit", "test", "edit"} {
		label := []string{"3", "upload/client.go", "upload/client.go", "7/8", "upload/client.go"}[i]
		r.Events = append(r.Events, arena.Event{Kind: "explore", Millis: 2000 + 3000*i}, arena.Event{Kind: kind, Detail: label, Millis: 4200 + 3000*i})
	}
	r.Events = append(r.Events, arena.Event{Kind: "retest", Detail: "8/8", Millis: 17700}, arena.Event{Kind: "review", Millis: 18100}, arena.Event{Kind: "verdict", Detail: "92/100", Millis: 20920})
	return v, p, r
}

func TestArenaAutonomousControls(t *testing.T) {
	for _, touch := range []bool{false, true} {
		v, p, r := autonomousFixture()
		var panel ArenaPanel
		var actions []arena.Action
		width, name := 620, "woody"
		if touch {
			width, name = 360, "bullseye"
		}
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(Theme(Scenes[1].Tokens(touch), touch, c.Preferences(), 4))
			ui.Column(c).Fill().Background(c.Theme().Background).Padding(12).Children(func() {
				ui.Scroll(c.Key(v.Token)).Grow(1).Children(func() {
					ui.Column(c).Padding(12).Gap(9).Radius(12).Background(c.Theme().Surface).Children(func() {
						ui.Text(c, "工程试跑").FontWeight(600).FontSize(15)
						panel.Show(c, v, touch, false, func(a arena.Action) { actions = append(actions, a) })
					})
				})
			})
		}, width, 985)
		tt.SetLocale("zh-Hans")
		tt.SetPreferences(ui.Preferences{ReduceMotion: touch})
		frame := func() {
			for range 3 {
				tt.Frame()
			}
		}
		press := func(role ui.Role, label string) {
			t.Helper()
			b, ok := tt.AccessByRole(role, label)
			if !ok || b.Disabled || b.Offscreen {
				t.Fatal(label, b, tt.Texts())
			}
			x := b.Bounds
			tt.ClickAt(x.X+x.W/2, x.Y+x.H/2)
			frame()
		}
		click := func(label string) { t.Helper(); press(ui.RoleButton, label) }
		disabled := func(label string) {
			t.Helper()
			frame()
			b, ok := tt.AccessByRole(ui.RoleButton, label)
			if !ok || !b.Disabled {
				t.Fatal("enabled", label, tt.Texts())
			}
		}
		capture := func(page string) {
			frame()
			tt.Advance(ChangeTime * 2)
			frame()
			testui.Capture(t, tt, name+"-agent-"+page)
		}
		frame()
		press(ui.RolePopUpButton, "运行方式")
		press(ui.RoleOption, "自主试跑")
		press(ui.RolePopUpButton, "独立复核")
		press(ui.RoleOption, p.Reviewer)
		press(ui.RoleCheckBox, v.Files[0])
		if panel.reviewer != "B" || len(actions) != 0 || !tt.HasText("96 KB") {
			t.Fatal(panel, actions)
		}
		v.UsedCalls = 7
		disabled("预览")
		v.UsedCalls = 2
		members := v.Members
		v.Members = members[:1]
		disabled("预览")
		v.Members = members
		frame()
		click("项目能力画像")
		if !tt.HasText("90 / 100") || !tt.HasText("7 / 8") {
			t.Fatal(tt.Texts())
		}
		click("使用此方案")
		if panel.member != "X" || panel.reviewer != "B" || panel.strategy != "autonomous" {
			t.Fatal(panel)
		}
		capture("setup")
		panel.strategy = ""
		frame()
		click("预览")
		if len(actions) != 1 || !actions[0].AllowAutonomous || actions[0].Reviewer != "" || actions[0].Strategy != "" {
			t.Fatal("Auto leaked previous reviewer or lost capability", actions)
		}
		actions = nil
		panel.strategy = "autonomous"
		frame()
		click("预览")
		if len(actions) != 1 || !actions[0].AllowAutonomous || actions[0].Reviewer != "B" || actions[0].Strategy != "autonomous" {
			t.Fatal(actions)
		}
		v.Token, v.Preview = "2", p
		p.Reviewer = ""
		disabled("确认执行")
		p.Reviewer = r.Reviewer
		capture("preview")
		if !tt.HasText(r.Reviewer) || !tt.HasText("70") || !tt.HasText("5 次调用") || !tt.HasText("1 次调用") {
			t.Fatal(tt.Texts())
		}
		click("确认执行")
		if len(actions) != 2 || actions[1].Kind != "run" || !actions[1].AllowAutonomous {
			t.Fatal(actions)
		}
		v.Token, v.Run, v.Busy = "3", r, true
		events := r.Events
		r.Events, r.Stage, r.Record.Calls, r.Record.Tools = events[:13], "review", 5, 5
		capture("timeline")
		click("停止")
		if len(actions) != 3 || actions[2].Kind != "cancel" {
			t.Fatal(actions)
		}
		v.Token, v.Busy = "4", false
		r.Events, r.Stage, r.Record.State, r.After = events, "verdict", "passed", "8/8"
		r.Diff = "- return upload(0)\n+ return upload(offset)"
		r.Findings = []string{"upload/client.go 使用已确认的偏移量，重连后不会重复提交已完成的分片。"}
		for _, val := range []struct {
			reviewed, approved bool
			quality            int
		}{{false, false, 0}, {true, false, 92}, {true, true, 69}} {
			r.Record.Reviewed, r.Record.Approved, r.Record.Quality = val.reviewed, val.approved, val.quality
			frame()
			if tt.HasText("送交审查") {
				t.Fatal("offered unapproved patch", val)
			}
		}
		r.Record.Quality, r.Record.Calls = 92, 6
		capture("result")
		if !tt.HasText(r.Findings[0]) || !tt.HasText("92 / 100") {
			t.Fatal(tt.Texts())
		}
		click("工作时间线")
		if !tt.HasText("92/100") || !tt.HasText("读取源码") {
			t.Fatal(tt.Texts())
		}
		if !panel.Dismiss() || panel.timeline {
			t.Fatal("timeline disclosure did not close")
		}
		frame()
		click("送交审查")
		click("执行本次代码修改")
		if len(actions) != 4 || actions[3].Kind != "apply" || !actions[3].AllowAutonomous {
			t.Fatal(actions)
		}
		v.Token, v.RevisionLimit, v.UsedCalls = "reject", 310000, 6
		r.Record.State, r.Record.Approved, r.Record.Quality = "failed", false, 63
		r.Findings = []string{"upload/client.go 需要校验偏移量，避免越界重试。"}
		capture("declined")
		click("按意见返修")
		capture("return")
		if len(actions) != 4 || !tt.HasText("$0.31") || !tt.HasText(r.Reviewer) || !tt.HasText(p.Files[0]) {
			t.Fatal(actions, tt.Texts())
		}
		v.Token = "other"
		frame()
		if panel.pending != "" || tt.HasText("确认执行") {
			t.Fatal("stale confirmation")
		}
		v.UsedCalls = 10
		frame()
		if tt.HasText("按意见返修") {
			t.Fatal("over quota")
		}
		v.UsedCalls = 6
		frame()
		click("按意见返修")
		click("取消")
		click("按意见返修")
		click("确认执行")
		if len(actions) != 5 || !reflect.DeepEqual(actions[4], arena.Action{Kind: "revise", Token: v.Token, AllowAutonomous: true}) {
			t.Fatal(actions)
		}
		actions = actions[:4]
		v.Token, v.RevisionLimit, v.UsedCalls = "revised", 0, 9
		r.Record.State, r.Record.Approved, r.Record.Quality, r.Record.Calls = "passed", true, 93, 3
		r.Record.Tools = 2
		r.Events = []arena.Event{{Kind: "baseline", Detail: "7/8"}, {Kind: "read", Detail: "upload/client.go"}, {Kind: "edit", Detail: "upload/client.go"}, {Kind: "retest", Detail: "8/8"}, {Kind: "verdict", Detail: "93/100"}}
		r.Prior = &arena.PriorReview{Quality: 63, Calls: 6, Cost: 250000, Millis: 18200, Findings: r.Findings}
		r.Findings = []string{"已在重试前校验偏移量，越界时返回错误。"}
		r.Amendment = "+ if !valid(offset) { return errOffset }"
		r.Diff = "- return upload(0)\n" + r.Amendment + "\n+ return upload(offset)"
		frame()
		click("本次返修")
		capture("revised")
		if !tt.HasText("63 → 93") || !tt.HasText(r.Prior.Findings[0]) || !tt.HasText("9 次调用") || tt.HasText("同题挑战") {
			t.Fatal(tt.Texts())
		}
		if !panel.Dismiss() || panel.delta {
			t.Fatal("revision disclosure did not close")
		}
		r.Prior = nil
		v.Token, v.Preview, v.Run = "5", nil, nil
		panel.selected = make([]string, 12)
		for i := range panel.selected {
			panel.selected[i] = fmt.Sprintf("x%d.go", i)
		}
		frame()
		if !tt.HasText("12 / 12") || tt.HasText("选择文件") {
			t.Fatal(tt.Texts())
		}
		panel.strategy = "repair"
		disabled("预览")
		if len(panel.selected) != 12 {
			t.Fatal("silently removed files")
		}
		v.Token, v.Rival, v.RivalFiles = "6", r, panel.selected
		frame()
		if panel.strategy != "autonomous" || !tt.HasText(r.Reviewer) {
			t.Fatal(tt.Texts())
		}
		if _, ok := tt.AccessByRole(ui.RolePopUpButton, "独立复核"); ok {
			t.Fatal("challenger can change reviewer")
		}
	}
}
