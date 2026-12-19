package assets

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestMotionScenes(t *testing.T) {
	for _, scene := range Scenes {
		t.Run(scene.ID, func(t *testing.T) {
			for _, reduced := range []bool{false, true} {
				tt := ui.NewTester(func(c *ui.Context) {
					Panorama(c, ui.Box(c).Fill(), scene.ID)
				}, 420, 88)
				tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
				tt.Frame()
				before := bytes.Clone(tt.Image().Pix)
				tt.Advance(900 * time.Millisecond)
				tt.Frame()
				if bytes.Equal(before, tt.Image().Pix) != reduced {
					t.Fatalf("wrong change with ReduceMotion=%v", reduced)
				}
			}
		})
	}
}

func TestMotionNavigation(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		page := 0
		tt := ui.NewTester(func(c *ui.Context) {
			Change(c, ui.Box(c).Size(56, 32).Background(ui.Hex("#32456a")), page)
		}, 80, 60)
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
		tt.Frame()
		final := bytes.Clone(tt.Image().Pix)
		page++
		tt.Frame()
		if bytes.Equal(final, tt.Image().Pix) != reduced {
			t.Fatalf("wrong entrance with ReduceMotion=%v", reduced)
		}
		tt.Advance(ChangeTime + time.Second/30)
		tt.Frame()
		if !bytes.Equal(final, tt.Image().Pix) {
			t.Fatal("navigation did not settle")
		}
	}
}

func TestMotionCycleIdle(t *testing.T) {
	for _, tc := range []struct{ offscreen, disabled, reduced bool }{{true, false, false}, {false, true, false}, {false, false, true}, {}} {
		builds := 0
		tt := ui.NewTester(func(c *ui.Context) {
			builds++
			e := ui.Box(c).Size(30, 30)
			if tc.offscreen {
				e.Absolute().Top(180)
			}
			Cycle(c, e, time.Second, !tc.disabled)
		}, 60, 60)
		tt.SetPreferences(ui.Preferences{ReduceMotion: tc.reduced})
		tt.Frame()
		builds = 0
		tt.Advance(time.Second / 2)
		if tc.offscreen || tc.disabled || tc.reduced {
			if builds != 0 {
				t.Errorf("%+v scheduled %d extra frames", tc, builds)
			}
		} else if builds < 10 || builds > 13 {
			t.Errorf("expected 24 Hz cap, got %d builds per 500 ms", builds)
		}
	}
}

func TestProviderMarks(t *testing.T) {
	for id, name := range providerNames {
		if providerMarks[name] == nil {
			t.Errorf("%s points to missing %s", id, name)
		}
	}
	for _, id := range []string{"anthropic", "openai", "google", "deepseek", "openrouter", "ollama", "lmstudio", "claude", "codex", "agy"} {
		if providerMarks[providerID(id)] == nil {
			t.Error(id)
		}
	}
	if providerMarks[providerID("openai.invalid")] != nil {
		t.Fatal("unrecognized endpoint claimed a brand")
	}
	for name, svg := range providerMarks {
		img := svg.Image(24, 24, nil)
		visible := 0
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] > 32 {
				visible++
			}
		}
		if visible < 20 || visible >= 24*24 {
			t.Errorf("invalid mark %s (%d pixels)", name, visible)
		}
	}
}

func TestProviderSelectKeyboard(t *testing.T) {
	id := "origin"
	options := []SourceOption{{ID: id, Label: "Shared", Provider: "openai"}, {ID: "other", Label: "Shared", Provider: "ollama"}}
	tt := ui.NewTester(func(c *ui.Context) { SourceSelect(c, &id, options, "", 44).Width(230) }, 280, 208)
	tt.Frame()
	if err := tt.Click("Shared"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEscape)
	if id != "origin" {
		t.Fatal("escape changed selection")
	}
	if err := tt.Click("Shared"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	if id != "other" {
		t.Fatal("duplicate labels lost selection")
	}
}

func TestLandscapeRest(t *testing.T) {
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) { builds++; landscapePhase(c, ui.Box(c).Size(30, 30), true) }, 60, 60)
	tt.Frame()
	tt.Advance(25 * time.Second)
	builds = 0
	tt.Advance(46 * time.Second)
	if builds != 0 {
		t.Fatal("background kept building during rest", builds)
	}
	tt.Advance(2 * time.Second)
	if builds < 15 || builds > 26 {
		t.Fatal("unexpected restart frequency", builds)
	}
}

func TestMotionPausedCover(t *testing.T) {
	builds := 0
	active := true
	var phase float32
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		phase = landscapePhase(c, ui.Box(c).Size(30, 30), active)
	}, 60, 60)
	tt.Frame()
	tt.Advance(time.Second)
	active = false
	tt.Frame()
	parked := phase
	tt.Advance(100 * time.Millisecond)
	builds = 0
	tt.Advance(10 * time.Second)
	if builds != 0 || phase != parked || parked == 0 {
		t.Fatalf("sleep built %d frames, pose %f -> %f", builds, parked, phase)
	}
	active = true
	tt.Frame()
	if phase > parked+.005 {
		t.Fatal("jump after dismissing modal")
	}
	tt.Advance(time.Second)
	if phase <= parked || builds < 20 {
		t.Fatal("motion did not resume")
	}
}

func TestStepTrackMotion(t *testing.T) {
	for _, tc := range []struct{ live, reduced, finished, offscreen bool }{{true, false, false, false}, {true, true, false, false}, {false, false, false, false}, {true, false, true, false}, {true, false, false, true}} {
		frames := 0
		tt := ui.NewTester(func(c *ui.Context) {
			frames++
			row := ui.Column(c).Width(300)
			if tc.offscreen {
				row.Absolute().Top(180)
			}
			row.Children(func() {
				done := 1
				if tc.finished {
					done = 4
				}
				StepTrack(c, done, 4, tc.live)
			})
		}, 320, 50)
		tt.SetPreferences(ui.Preferences{ReduceMotion: tc.reduced})
		tt.Frame()
		tt.Frame()
		tt.Advance(time.Second)
		before := bytes.Clone(tt.Image().Pix)
		frames = 0
		tt.Advance(time.Second / 2)
		moving := tc.live && !tc.reduced && !tc.finished && !tc.offscreen
		if moving != (!bytes.Equal(before, tt.Image().Pix)) || frames > 13 || !moving && frames != 0 {
			t.Errorf("motion %+v, frames=%d", tc, frames)
		}
	}
}
