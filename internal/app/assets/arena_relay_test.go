package assets

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/arena"
	"woody/internal/testui"
)

func relayFixture() []arena.Relay {
	return []arena.Relay{
		{Name: "api.example.org · model-pro · Ren", Harness: "claude", HarnessImage: "woody-arena:claude · 02db05dc9ff2", Recommended: true, Attempts: 5, Recovered: 4, Choice: arena.Choice{Route: arena.Route{Key: "C", Reviewer: "B", Strategy: "autonomous", Calls: 3, Limit: 219000}, Why: arena.Explanation{Reason: "delivery", Total: 7240, Margin: 656, Eligible: 2}}},
		{Name: "api.example.org · model-mini · Sky", Harness: "opencode", Choice: arena.Choice{Route: arena.Route{Key: "D", Reviewer: "B", Strategy: "autonomous", Calls: 3, Limit: 75000}, Why: arena.Explanation{Reason: "delivery", Total: 6584, Margin: 656, Eligible: 2}}},
	}
}

func TestArenaRelay(t *testing.T) {
	for _, touch := range []bool{false, true} {
		v, p, r := autonomousFixture()
		p.Mode = "balanced"
		p.Choice.Why = arena.Explanation{Reason: "cost", Confidence: "medium", Total: 8244, Margin: 415, Points: [4]int{5500, 800, 750, 1194}, Eligible: 2, OverMode: 2, OverCost: 1}
		v.Relays = relayFixture()
		alt := v.Relays[0].Choice
		alt.Why = arena.Explanation{Reason: "cost", Confidence: "medium", Total: 7829, Margin: 415, Eligible: 2}
		alt.Route.Limit = 890000
		alt.Route.Calls = 6
		alt.Stats = arena.Stats{Runs: 6, Passed: 4, Matching: 5}
		p.Alternatives = []arena.Choice{alt}
		v.Members = append(v.Members, arena.Candidate{ID: "C", Name: v.Relays[0].Name})
		v.MemberHarness["C"] = "claude"
		v.Preview = p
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
						ui.Text(c, "工程试跑").FontSize(15).FontWeight(600)
						panel.Show(c, v, touch, false, func(a arena.Action) { actions = append(actions, a) })
					})
				})
			})
		}, width, 1030)
		tt.SetLocale("zh-Hans")
		tt.SetPreferences(ui.Preferences{ReduceMotion: touch})
		frame := func() {
			for range 3 {
				tt.Frame()
			}
		}
		click := func(label string) {
			t.Helper()
			if err := tt.Click(label); err != nil {
				t.Fatal(err, label, tt.Texts())
			}
			frame()
		}
		shot := func(label string) {
			frame()
			tt.Advance(ChangeTime * 2)
			frame()
			testui.Capture(t, tt, name+"-relay-"+label)
		}
		frame()
		click("推荐依据")
		shot("ranking")
		if tt.HasText("86 / 100") {
			t.Fatal("duplicate rounded rank")
		}
		for _, s := range []string{"4.15", "55.00 / 65", "11.94 / 15", "超出限制", "82.44", "78.29", "落后"} {
			if !tt.HasText(s) {
				t.Fatal(s, tt.Texts())
			}
		}
		p.Choice.Why.Reason = "stable"
		frame()
		if !tt.HasText("固定顺序") {
			t.Fatal(tt.Texts())
		}
		p.Choice.Why.Reason, p.Choice.Why.Margin = "time", 0
		frame()
		if !tt.HasText("<0.01") {
			t.Fatal(tt.Texts())
		}
		v.Token, v.Run, v.UsedCalls, v.UsedCost, v.RevisionLimit = "rejected", r, 6, 710000, 310000
		r.Record.State, r.Record.Reviewed, r.Record.Quality, r.Record.Calls = "failed", true, 63, 6
		r.After, r.Diff = "8/8", "- return upload(0)\n+ return upload(offset)"
		r.Findings = []string{"upload/client.go 重试前未核对文件版本，可能使用失效的偏移量。"}
		frame()
		click("换人接力")
		shot("choose")
		if !tt.HasText("接力首选") || !tt.HasText("4 / 5") || !tt.HasText("暂无同类返修记录") {
			t.Fatal(tt.Texts())
		}
		target := "Claude Code · " + v.Relays[0].Name
		click(target)
		shot("confirm")
		for _, s := range []string{r.Reviewer, v.Relays[0].Name, p.Files[0], "核对接力", "$0.219", v.Relays[0].HarnessImage} {
			if !tt.HasText(s) {
				t.Fatal(s, tt.Texts())
			}
		}
		if tt.HasText("$0.31") || tt.HasText(v.Relays[1].Name) {
			t.Fatal("reviewing wrong recipient")
		}
		v.Relays = v.Relays[1:]
		frame()
		if panel.pending != "" || tt.HasText("确认并执行") {
			t.Fatal("stale recipient")
		}
		v.Relays = relayFixture()
		v.Relays[1].Choice.Route.Reviewer = "wrong"
		frame()
		click("换人接力")
		if tt.HasText(v.Relays[1].Name) {
			t.Fatal("offered a different reviewer")
		}
		click(target)
		v.Relays[0].Choice.Route.Limit++
		frame()
		if panel.pending != "" || tt.HasText("确认并执行") {
			t.Fatal("reviewed price changed")
		}
		v.Relays = relayFixture()
		frame()
		click("换人接力")
		click(target)
		v.Token = "changed"
		frame()
		if panel.pending != "" || tt.HasText("确认并执行") || len(actions) > 0 {
			t.Fatal("confirmation persisted or was sent")
		}
		v.UsedCost = arena.DailyCost - 230000
		frame()
		if tt.HasText("按意见返修") {
			t.Fatal("offered unaffordable route")
		}
		click("换人接力")
		if !tt.HasText(v.Relays[0].Name) {
			t.Fatal("lost cheaper route")
		}
		click(target)
		click("确认并执行")
		if !reflect.DeepEqual(actions, []arena.Action{{Kind: "revise", Token: v.Token, Member: "C", AllowAutonomous: true}}) {
			t.Fatal(actions)
		}
		v.Token = "revised"
		v.Relays = nil
		v.RevisionLimit = 0
		r.Prior = &arena.PriorReview{Name: r.Name, Harness: r.Record.Harness, Findings: r.Findings, Quality: 63, Calls: 6}
		r.Name, r.Record.Harness, r.Record.RelayFrom = relayFixture()[0].Name, "claude", "X"
		r.Record.State, r.Record.Approved, r.Record.Quality, r.Record.Calls = "passed", true, 91, 3
		r.HarnessImage = relayFixture()[0].HarnessImage
		r.Findings = []string{"重试前已经核对版本。"}
		r.Amendment = "+ if stale { offset = 0 }"
		r.Diff = "- return upload(0)\n" + r.Amendment + "\n+ return upload(offset)"
		r.Record.Tools = 2
		r.Record.Route = relayFixture()[0].Choice.Route
		r.Record.Route.RevisionOf = "parent"
		shot("result")
		if !tt.HasText(r.Prior.Name) || !tt.HasText(r.Name) || !tt.HasText("63 → 91") {
			t.Fatal(tt.Texts())
		}
	}
}

func TestArenaRelayOnlyProfile(t *testing.T) {
	v, _, _ := autonomousFixture()
	p := v.Profiles[0]
	p.Stats, p.Matching, p.Confidence = arena.Stats{}, 0, ""
	p.Revisions, p.Recovered = 3, 2
	v.Profiles = []arena.Profile{p}
	var panel ArenaPanel
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { panel.Show(c, v, true, false, func(arena.Action) { t.Fatal("profile sent a request") }) })
	}, 360, 1150)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	for range 3 {
		tt.Frame()
	}
	if err := tt.Click("项目能力画像"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		tt.Frame()
	}
	if !tt.HasText("返修通过") || !tt.HasText("2 / 3") || tt.HasText("0 / 100") || tt.HasText("使用此方案") {
		t.Fatal(tt.Texts())
	}
}
