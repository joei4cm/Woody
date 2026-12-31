package assets

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/learning"
	"woody/internal/locale"
	"woody/internal/testui"
)

func learningFixture() *learning.View {
	return &learning.View{
		Token: "v1", Used: 4, Skills: learning.Skills(), Suggested: "recovery",
		Readers: []learning.Reader{{ID: "api", Name: "api.example.com · model-pro · Mira"}, {ID: "alt", Name: "api.example.com · model-mini · Mira"}},
		Ledger: learning.Ledger{
			Versions: []learning.Version{{Number: 2, At: 1781449200, Skill: "boundary"}, {Number: 1, At: 1781439200, Skill: "contract"}},
			Records:  []learning.Record{{ID: "r1", Kind: "trial", Skill: "boundary", State: "done", Findings: 2, Files: 4, Calls: 4, Millis: 14000, At: 1781449200}, {ID: "r2", Kind: "task", State: "kept", Files: 2, At: 1781439200}},
		},
	}
}

func TestLearningFlow(t *testing.T) {
	for _, touch := range []bool{false, true} {
		t.Run(fmt.Sprint(touch), func(t *testing.T) {
			var p LearningPanel
			var sent []learning.Action
			v := learningFixture()
			width, height, name := 564, 540, "learning-desktop"
			if touch {
				width, height, name = 368, 790, "learning-mobile"
			}
			busy := false
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(Theme(Scenes[1].Tokens(touch), touch, c.Preferences(), 4))
				ui.Column(c).Fill().Background(c.Theme().Background).Padding(12).Children(func() {
					ui.Scroll(c).Grow(1).Children(func() {
						ui.Column(c).Radius(12).Padding(13).Background(c.Theme().Surface).Gap(8).Children(func() {
							ui.Text(c, "项目经验").FontSize(15).FontWeight(600)
							p.Show(c, v, touch, busy, func(a learning.Action) { sent = append(sent, a) })
						})
					})
				})
			}, width, height)
			tt.SetLocale("zh-Hans")
			if touch {
				tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
			}
			frame := func() {
				for range 3 {
					tt.Frame()
				}
			}
			frame()
			click := func(name string) {
				t.Helper()
				if err := tt.Click(name); err != nil {
					t.Fatal(err, tt.Texts())
				}
				frame()
			}
			expect := func(a learning.Action) {
				t.Helper()
				a.Token = v.Token
				if len(sent) != 1 || sent[0] != a {
					t.Fatal(sent, a, tt.Texts())
				}
				sent = nil
			}
			click("A/B · 独立复核")
			if !tt.HasText("确认执行") || !tt.HasText("api.example.com") || !tt.HasText("60 KB") {
				t.Fatal(tt.Texts())
			}
			v.Token = "v2"
			frame()
			if tt.HasText("确认执行") {
				t.Fatal("confirmation crossed revisions")
			}
			click("A/B · 独立复核")
			click("探索 · 4 次调用")
			if tt.HasText("确认执行") {
				t.Fatal("confirmation crossed modes")
			}
			click("A/B · 独立复核")
			tt.Advance(ChangeTime * 2)
			frame()
			testui.Capture(t, tt, name+"-confirm")
			click("确认执行")
			expect(learning.Action{Kind: "run", Mode: "repeat", Reader: "api", Skill: "recovery"})
			v.Used = 10
			frame()
			if tt.HasText("A/B · 独立复核") || !tt.HasText("已达到调用上限") {
				t.Fatal(tt.Texts())
			}
			t1 := &learning.Trial{ID: "x", State: "running", Reader: v.Readers[0].Name, Mode: "repeat", Budget: learning.Limits("repeat"), Calls: 2, A: learning.Arm{Skill: "boundary"}, B: learning.Arm{Skill: "recovery"}}
			v.Trial = t1
			v.Token = "v3"
			frame()
			click("停止")
			expect(learning.Action{Kind: "cancel"})
			f := learning.Finding{File: "internal/queue.go", Line: 48, Severity: "high", Reason: "空队列可能导致越界。"}
			t1.A.Findings = []learning.Finding{f}
			g := learning.Finding{File: "internal/upload.go", Line: 93, Severity: "medium", Reason: "重试上传时可能再次写入同一文件。", Fix: "复用首次上传的任务 ID。"}
			t1.B.Findings = []learning.Finding{g}
			t1.State, t1.Calls, v.Token = "done", 4, "v4"
			frame()
			if tt.HasText("保存为技能") {
				t.Fatal("allowed loss of high risk issue")
			}
			t1.B.Findings = []learning.Finding{f, g}
			v.Token = "v5"
			frame()
			click("internal/upload.go:93")
			if !tt.HasText(g.Fix) {
				t.Fatal(tt.Texts())
			}
			tt.Advance(ChangeTime * 2)
			frame()
			testui.Capture(t, tt, name+"-result")
			click("保存为技能")
			click("确认")
			expect(learning.Action{Kind: "adopt", Skill: "recovery"})
			click("版本历史")
			click("恢复此版本")
			click("确认恢复")
			expect(learning.Action{Kind: "rollback", Version: 1})
			click("停用")
			click("确认")
			expect(learning.Action{Kind: "disable"})
			click("清空")
			click("取消")
			click("清空")
			click("确认清空")
			expect(learning.Action{Kind: "clear"})
			click("执行记录")
			if !tt.HasText("已保留") {
				t.Fatal(tt.Texts())
			}
			click("A / B")
			click("重新验证")
			busy = true
			frame()
			if b, ok := tt.AccessByRole(ui.RoleButton, "A/B · 独立复核"); !ok || !b.Disabled {
				t.Fatalf("unlocked %+v", b)
			}
			v = nil
			frame()
			if tt.HasText("A/B · 独立复核") || p.pending.Kind != "" {
				t.Fatal("stale project")
			}
		})
	}
}

func TestLearningTargets(t *testing.T) {
	v := learningFixture()
	var p LearningPanel
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(16).Children(func() { p.Show(c, v, true, false, func(learning.Action) { t.Fatal("unexpected action") }) })
	}, 312, 1400)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.25, ReduceMotion: true})
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		tt.SetDirection(ui.LeftToRight)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		}
		tt.Frame()
		tt.Frame()
		check := func(role ui.Role, label string) {
			t.Helper()
			b, ok := tt.AccessByRole(role, label)
			r := b.Bounds
			if !ok || r.W < 47.9 || r.H < 47.9 || r.X < 0 || r.X+r.W > 312.5 || b.Offscreen {
				t.Errorf("%s %s %+v", tag, label, r)
			}
		}
		for _, label := range []string{"A / B", locale.Text(tag, "版本历史"), locale.Text(tag, "执行记录")} {
			check(ui.RoleTab, label)
		}
		run := "A/B · " + locale.Text(tag, "独立复核")
		check(ui.RoleButton, run)
		if err := tt.Click(run); err != nil {
			t.Fatal(tag, err)
		}
		tt.Frame()
		check(ui.RoleButton, locale.Text(tag, "取消"))
		check(ui.RoleButton, locale.Text(tag, "确认执行"))
		p.pending = learning.Action{}
	}
}

func TestLearningUnavailable(t *testing.T) {
	v := learningFixture()
	v.Readers = nil
	v.Ledger.Versions[1].Skill = "retired"
	p := LearningPanel{}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { p.Show(c, v, false, false, func(learning.Action) { t.Fatal("unexpected action") }) })
	}, 490, 580)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if tt.HasText("A/B · 独立复核") || !tt.HasText("边界条件") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("版本历史"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("恢复此版本") || !tt.HasText("未知 ID") {
		t.Fatal(tt.Texts())
	}
	v.Token, v.Problem = "", "文件变更"
	tt.Frame()
	if tt.HasText("停用") || tt.HasText("清空") || !tt.HasText(v.Problem) {
		t.Fatal(tt.Texts())
	}
}
