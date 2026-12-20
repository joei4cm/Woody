package app

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/perf"
)

// Opt-in process sampling. Advance the view clock at wall speed without
// forcing frames on an idle window. This does not measure presentation.
func TestDailyResourceSample(t *testing.T) {
	if os.Getenv("WOODY_RESOURCE_SAMPLE") != "1" {
		t.Skip("opt-in procfs sampler")
	}
	m := collaborationModel(t)
	m.page = pageDM
	m.draft = ""
	m.thread().mode = askMode
	m.thread().turns = nil
	frames := 0
	tt := ui.NewTester(func(c *ui.Context) { frames++; m.View(c) }, 1280, 800)
	for _, stage := range []struct {
		name   string
		active bool
		warm   time.Duration
	}{
		{"flight", true, time.Second}, {"rest", true, 26 * time.Second}, {"unfocused", false, time.Second},
	} {
		tt.SetWindowActive(stage.active)
		tt.Frame()
		tt.Advance(stage.warm)
		frames = 0
		done := make(chan struct{})
		var sample perf.Sample
		var err error
		go func() {
			defer close(done)
			sample, err = perf.SampleProcess(stage.name, 3*time.Second)
		}()
		timer := time.NewTicker(time.Second / 60)
		last := time.Now()
	sampling:
		for {
			select {
			case now := <-timer.C:
				tt.Advance(now.Sub(last))
				last = now
			case <-done:
				timer.Stop()
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("%s: %.2f MiB RSS, %.2f%% single core CPU, %d view builds / 3s", stage.name, sample.RSSMiB, sample.CPUPct, frames)
				break sampling
			}
		}
	}
}
