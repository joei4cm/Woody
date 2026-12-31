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
	v, p, r := arenaFixture()
	v.Goal = strings.Repeat("Very-long-target ", 4)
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
		for _, s := range []string{"省钱", "均衡", "质量"} {
			check(ui.RoleRadio, s)
		}
		check(ui.RolePopUpButton, "执行成员")
		check(ui.RolePopUpButton, "运行方式")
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
		r.Record.State, r.Diff = "passed", "- old\n+ new"
		frame()
		check(ui.RoleButton, "送交审查")
		panel.pending = "apply"
		frame()
		check(ui.RoleButton, "执行本次代码修改")
		panel.pending = ""
	}
}
