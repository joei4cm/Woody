package assets

import (
	"math"
	"testing"

	"woody/internal/workflow"
)

func TestCurvePreviewFrameTimes(t *testing.T) {
	path := workflow.Motion{Enabled: true, From: workflow.InsetPoint{X: 100, Y: 0}, To: workflow.InsetPoint{X: 0, Y: 100}, Curve: bezier(44, 4, 59, 82)}
	clips := []TimelineClip{
		{ID: 1, Model: "svd_xt.safetensors", Trim: &workflow.Trim{}},
		{ID: 2, Model: "svd_xt.safetensors", Trim: &workflow.Trim{Track: workflow.Track{Motion: path, Start: 27, Width: 40}}},
	}
	// 25 frames at 6 fps. FFmpeg floors a 27% inset start to frame 6.
	for frame := range 25 {
		scene := cutAt(clips, float64(frame)/25)
		if frame < 6 {
			if len(scene.layers) != 1 {
				t.Fatal("early", frame)
			}
			continue
		}
		if len(scene.layers) != 2 {
			t.Fatal("missing", frame)
		}
		v := path.Curve.Value(float64(frame-6) / 18)
		if math.Abs(scene.layers[1].top-.6*v) > .000001 || math.Abs(scene.layers[1].left-.6*(1-v)) > .000001 {
			t.Fatal("wrong position", frame, scene.layers[1], v)
		}
	}
}
