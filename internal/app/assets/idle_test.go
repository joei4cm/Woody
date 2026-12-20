package assets

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
)

// Test the view clock, not GPU presentation. A minimized run must not
// keep waking the UI just to turn a progress indicator.
func TestWorkActivityClock(t *testing.T) {
	frames := 0
	tt := ui.NewTester(func(c *ui.Context) {
		frames++
		ui.Column(c).Fill().Children(func() {
			Activity(c, c.Theme().Accent)
			StepTrack(c, 1, 4, true)
		})
	}, 390, 844)
	tt.Frame()
	tt.Advance(time.Second)
	for _, tc := range []struct {
		name            string
		active, reduced bool
	}{
		{"visible", true, false}, {"unfocused", false, false}, {"reduced", true, true},
	} {
		tt.SetWindowActive(tc.active)
		tt.SetPreferences(ui.Preferences{ReduceMotion: tc.reduced})
		tt.Frame()
		tt.Advance(time.Second)
		frames = 0
		tt.Advance(2 * time.Second)
		t.Logf("%s: %d updates / 2s", tc.name, frames)
		if tc.active && !tc.reduced {
			if frames < 1 || frames > 50 {
				t.Error("unexpected active animation cadence")
			}
		} else if frames > 0 {
			t.Error("unnecessary animation wakeups")
		}
	}
}

func BenchmarkWorkActivity(b *testing.B) {
	for _, tc := range []struct {
		name   string
		active bool
	}{{"foreground", true}, {"background", false}} {
		b.Run(tc.name, func(b *testing.B) {
			frames := 0
			tt := ui.NewTester(func(c *ui.Context) {
				frames++
				ui.Column(c).Fill().Children(func() {
					Activity(c, c.Theme().Accent)
					StepTrack(c, 1, 4, true)
				})
			}, 390, 844)
			tt.SetWindowActive(tc.active)
			tt.Frame()
			tt.Advance(time.Second)
			frames = 0
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				tt.Advance(time.Second)
			}
			b.ReportMetric(float64(frames)/float64(b.N), "updates/sim-s")
		})
	}
}

func TestDailyTimeline(t *testing.T) {
	items := []link.TimelineItem{
		{Name: "↳ read", Status: "done", At: 1000, Detail: "one"},
		{Name: "↳ read", Status: "done", At: 1500, Detail: "two"},
		{Name: "↳ read", Status: "failed", At: 2000, Detail: "failure"},
		{Name: "↳ read", Status: "started", At: 3000},
	}
	var expanded string
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { Timeline(c, items, &expanded, true) }) }, 390, 800)
	tt.Frame()
	if !tt.HasText("失败") || !tt.HasText("进行中") || tt.HasText("one") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("↳ read × 2 · 已完成"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), " "), "one") || !strings.Contains(strings.Join(tt.Texts(), " "), "two") {
		t.Fatal("missing details", tt.Texts())
	}
}
