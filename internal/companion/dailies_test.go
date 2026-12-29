package companion

import (
	"bytes"
	"context"
	"crypto/rand"
	"github.com/egoist/mygo/ui"
	"image"
	"image/draw"
	"image/jpeg"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"woody/internal/app/assets"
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
		v.PairPreview = true
		srv := resultServer(t, h, func(*link.Device, link.OutputRead) ([]byte, error) {
			t.Error("requested original file")
			return nil, link.ErrAccess
		})
		var calls atomic.Int32
		var strips [2][]byte
		for i := range strips {
			scene := ui.NewTester(func(c *ui.Context) {
				ui.Box(c).Fill().Background(ui.Hex("#eff5eb")).Children(func() { ui.Image(c, assets.Scenes[i].Art).Fill().Fit(ui.Cover) })
			}, 320, 180)
			src := scene.Image()
			img := image.NewRGBA(image.Rect(0, 0, 1920, 900))
			for j := range 30 {
				x, y := j%6*320, j/6*180
				draw.Draw(img, image.Rect(x, y, x+320, y+180), src, image.Point{}, draw.Src)
			}
			var b bytes.Buffer
			if err := jpeg.Encode(&b, img, nil); err != nil {
				t.Fatal(err)
			}
			strips[i] = b.Bytes()
		}
		handles := v.RecentRuns[0].Takes
		srv.PreviewNode = func(_ *link.Device, q link.OutputRead) (link.NodePreview, error) {
			i := int(calls.Add(1) - 1)
			if i > 1 || !q.Motion || q.ID != handles[i] {
				return link.NodePreview{}, link.ErrAccess
			}
			return link.NodePreview{Render: func(context.Context) ([]byte, error) { return strips[i], nil }, Current: func() bool { return true }}, nil
		}
		tt := ui.NewTester(m.View, size[0], size[1])
		tt.SetWindowActive(true)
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
		if calls.Load() != 0 {
			t.Fatal("implicit fetch")
		}
		if err := tt.Click("对比试片"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		for end := time.Now().Add(7 * time.Second); time.Now().Before(end); {
			tt.Frame()
			if _, ok := tt.Access("拖动分隔线对比"); ok {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		tt.Frame()
		tt.Frame()
		field, ok := tt.Access("拖动分隔线对比")
		if !ok || calls.Load() != 2 {
			t.Fatal(calls.Load(), tt.Texts())
		}
		x, y := field.Bounds.X+field.Bounds.W*.42, field.Bounds.Y+field.Bounds.H*.5
		tt.FingerDown(field.Bounds.X+field.Bounds.W*.65, y)
		tt.FingerMove(x, y)
		tt.Frame()
		tt.FingerUp(x, y)
		tt.Frame()
		tt.Frame()
		if size[0] == 390 {
			testui.Capture(t, tt, "compare-phone")
		} else {
			testui.Capture(t, tt, "compare-tablet")
		}
		v.Items = v.Items[:2]
		tt.Frame()
		if _, ok := tt.Access("拖动分隔线对比"); ok {
			t.Fatal("missing take still visible")
		}

	}
}
