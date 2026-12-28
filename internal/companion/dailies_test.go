package companion

import (
	"crypto/rand"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestQualityTouch(t *testing.T) {
	for _, size := range [][2]int{{390, 844}, {1024, 768}} {
		m, h := uxStudio()
		h.studio.files = true
		v := h.view.Work.Studio
		v.Incremental = true
		v.Plans = nil
		v.RecentRuns = []link.Launch{{ID: rand.Text(), Created: time.Now(), Title: "北岸 · 暮色中的灯塔", State: workflow.Finished, Steps: 6, CacheHits: 2,
			Trial:   workflow.Trial{A: 3, B: 5, Pick: 5, Used: true, Grades: [2]workflow.Quality{{Samples: 24, Black: 42, Still: 82}, {Samples: 24, Black: 4, Still: 8}}},
			Quality: workflow.Quality{Checked: true, Assembled: true, Width: 1920, Height: 1080, Millis: 8200, Samples: 24, Black: 4, Still: 12, Audio: true, DriftMS: 17}}}
		take := v.Items[1]
		v.Items = nil
		for i, id := range []string{"F", "B", "A"} {
			take.ID = strings.Repeat(id, 26)
			take.Size -= i * 1700000
			v.RecentRuns[0].Takes[2-i] = take.ID
			v.Items = append(v.Items, take)
		}
		tt := ui.NewTester(m.View, size[0], size[1])
		tt.SetLocale("zh-Hans")
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
		tt.Frame()
		tt.Frame()
		tt.Frame()
		if !strings.Contains(strings.Join(tt.Texts(), " "), "B 05 ✓") || !strings.Contains(strings.Join(tt.Texts(), " "), "成片抽检") {
			t.Fatal(tt.Texts())
		}
		if size[0] == 390 {
			testui.Capture(t, tt, "quality-phone")
		} else {
			testui.Capture(t, tt, "quality-tablet")
		}
	}
}
