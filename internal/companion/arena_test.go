package companion

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/arena"
	"woody/internal/link"
	"woody/internal/testui"
)

func TestEngineeringMobile(t *testing.T) {
	for _, screen := range []struct {
		width, height int
		name          string
	}{{390, 844, "bullseye-engineering"}, {1024, 768, "tablet-engineering"}} {
		m, h, _ := pairedTask()
		h.view.Goal = "重试上传时保留断点，避免重复提交。"
		a := &arena.View{Scope: "run", Token: "select", Goal: h.view.Goal, Test: "go test ./...", Ready: true, UsedCalls: 2, UsedCost: 160000, Files: []string{"upload/client.go", "upload/store.go"}, Members: []arena.Candidate{{ID: "mira", Name: "api.example.org · Mira · model-pro"}}}
		h.view.Work.Arena = a
		tt := ui.NewTester(m.View, screen.width, screen.height)
		tt.SetLocale("zh-Hans")
		tt.SetInsets(24, 0, 18, 0)
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
		frame := func() {
			for range 3 {
				tt.Frame()
			}
		}
		frame()
		if err := tt.Click("工程试跑"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
		if h.arenaScope != a.Scope || slices.Contains(tt.Texts(), "确认计划") {
			t.Fatal(tt.Texts())
		}
		a.Token = "preview"
		a.Preview = &arena.Preview{Mode: "quality", Alternatives: []arena.Choice{{Route: arena.Route{Key: "mira", Strategy: "direct", Calls: 1, Limit: 162500}, Stats: arena.Stats{Score: 63, Runs: 6, Passed: 4, Millis: 85000, Cost: 661000}}}, Name: a.Members[0].Name, Image: "golang:1.27 · 581a566fbf52", Test: a.Test, Files: a.Files[:1], Choice: arena.Choice{Route: arena.Route{Strategy: "repair", Calls: 2, Limit: 325000}, Stats: arena.Stats{Score: 82, Runs: 8, Passed: 7, Repairs: 2, Millis: 168000, Cost: 1225000}}}
		h.view.CanConfirm = false
		frame()
		if !slices.Contains(tt.Texts(), "确认执行") {
			t.Fatal(tt.Texts())
		}
		testui.Capture(t, tt, screen.name)
		if err := tt.Click("推荐依据"); err != nil {
			t.Fatal(err)
		}
		frame()
		testui.Capture(t, tt, screen.name+"-ranking")
		a.Token = "done"
		a.Run = &arena.Run{Name: a.Preview.Name, Before: "5/6", After: "6/6", Record: arena.Record{State: "passed", Route: a.Preview.Choice.Route, Calls: 2, Repairs: 1, Millis: 23541, Cost: 11400}, Diff: "--- a/upload/client.go\n+++ b/upload/client.go\n@@ -16 +16 @@\n-\treturn start(0)\n+\treturn start(offset)\n"}
		frame()
		if err := tt.Click("送交审查"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
		if !slices.Contains(tt.Texts(), "执行本次代码修改") || h.outstanding != nil {
			t.Fatal(tt.Texts())
		}
		a.Token = "superseded"
		frame()
		if slices.Contains(tt.Texts(), "执行本次代码修改") {
			t.Fatal("retained stale confirmation")
		}
		testui.Capture(t, tt, screen.name+"-result")
	}
	if trackedWrite(link.Command{Op: &link.Operation{Kind: "arena"}}) != "arena" {
		t.Fatal("no receipt")
	}
}

func TestEngineeringMobileRival(t *testing.T) {
	for _, size := range []struct {
		w, h int
		name string
	}{{390, 844, "bullseye"}, {1024, 780, "tablet"}} {
		m, h, _ := pairedTask()
		h.view.Goal = "修复断网重连后重复上传的问题，保留已完成的分片。"
		a := &arena.View{
			Scope: "transfer", Token: "ready", Ready: true, TaskKind: "fix", Test: "go test ./...", Goal: h.view.Goal,
			Harnesses:     []string{"codex", "claude", "opencode"},
			Members:       []arena.Candidate{{ID: "a", Name: "api.example.org · model-pro · Mira"}, {ID: "b", Name: "api.example.org · model-mini · Kai"}},
			MemberHarness: map[string]string{"a": "codex", "b": "claude"},
		}
		a.Profiles = []arena.Profile{
			{Key: "a", Name: a.Members[0].Name, Harness: "codex", Strategy: "repair", Strongest: "fix", Matching: 7, Confidence: "medium", Recent: []bool{true, true, false, true, true, true, true, true}, Stats: arena.Stats{Runs: 8, Passed: 7, Score: 78, Repairs: 2, Millis: 168000, Cost: 1104000}},
			{Key: "b", Name: a.Members[1].Name, Harness: "claude", Strategy: "direct", Strongest: "feature", Matching: 2, Confidence: "low", Recent: []bool{true, false, false, true, true, true}, Stats: arena.Stats{Runs: 6, Passed: 4, Score: 66, Millis: 61800, Cost: 228000}},
		}
		h.view.Work.Arena = a
		tt := ui.NewTester(m.View, size.w, size.h)
		tt.SetLocale("zh-Hans")
		tt.SetInsets(24, 0, 18, 0)
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
		frame := func() {
			for range 3 {
				tt.Frame()
			}
		}
		frame()
		for _, label := range []string{"工程试跑", "项目能力画像"} {
			if err := tt.Click(label); err != nil {
				t.Fatal(err, tt.Texts())
			}
			frame()
		}
		testui.Capture(t, tt, size.name+"-arena-profile")
		h.view.CanConfirm = false
		h.arenaScope = "" // a different paired device started a challenge
		a.Token = "second"
		a.Rival = &arena.Run{Name: a.Members[0].Name, Before: "5/6", After: "6/6", Record: arena.Record{ID: "one", Harness: "codex", State: "passed", Route: arena.Route{Strategy: "repair"}, Repairs: 1, Calls: 2, Millis: 21400, Cost: 115000}}
		a.RivalFiles = []string{"upload/client.go"}
		a.RivalImage = "golang:1.27"
		a.UsedCalls = 2
		frame()
		if h.backArena() || !h.taskNeedsAction() || slices.Contains(tt.Texts(), "确认计划") {
			t.Fatal(tt.Texts())
		}
		a.Token = "compare"
		a.Run = &arena.Run{Name: a.Members[1].Name, Before: "5/6", After: "6/6", Record: arena.Record{ID: "two", Harness: "claude", State: "passed", Route: arena.Route{Strategy: "direct"}, Calls: 1, Millis: 15300, Cost: 48000}, Diff: "--- a/upload/client.go\n+++ b/upload/client.go\n@@ -16 +16 @@\n-\treturn start(0)\n+\treturn start(offset)\n"}
		frame()
		if !slices.Contains(tt.Texts(), "切换结果") {
			t.Fatal(tt.Texts())
		}
		testui.Capture(t, tt, size.name+"-arena-duel")
	}
}
