package assets

import (
	"context"
	"math"
	"testing"
	"time"

	"woody/internal/workflow"
)

func TestPlaybackComposition(t *testing.T) {
	// Two equally long trimmed shots. The overlay starts half way through
	// the second one and reaches its end point without speeding up the video.
	cuts := []TimelineClip{
		{ID: 5, Model: "svd_xt.safetensors", Trim: &workflow.Trim{Head: 200, Tail: 200}},
		{ID: 8, Model: "svd_xt.safetensors", Trim: &workflow.Trim{Track: workflow.Track{Start: 75, Width: 40, Motion: workflow.Motion{Enabled: true, To: workflow.InsetPoint{X: 100, Y: 100}}}}},
		{ID: 1, Model: "svd_xt.safetensors", Trim: &workflow.Trim{Head: 200, Tail: 200}},
	}
	if x := cutAt(cuts, 0); x.estimated || len(x.layers) != 1 || x.layers[0].id != 5 || x.layers[0].frame != 6 {
		t.Fatal("trimmed in", x)
	}
	if x := cutAt(cuts, .5); len(x.layers) != 1 || x.layers[0].id != 1 || x.layers[0].frame != 6 {
		t.Fatal("cut boundary", x)
	}
	if x := cutAt(cuts, .875); len(x.layers) != 2 || x.layers[1].id != 8 || math.Abs(x.layers[1].left-.3) > .001 {
		t.Fatal("late inset", x)
	}
	if x := cutAt(cuts, 1); len(x.layers) != 2 || x.layers[1].frame > 9 || x.layers[1].top < .5999 {
		t.Fatal("inset end", x)
	}
	cuts[0], cuts[2] = cuts[2], cuts[0]
	if x := cutAt(cuts, .1); x.layers[0].id != 1 {
		t.Fatal("reorder", x)
	}
	cuts[0].Model = ""
	if !cutAt(cuts, .1).estimated {
		t.Fatal("invented duration")
	}
}
func TestPlaybackCancellation(t *testing.T) {
	p := cutPlayer{playing: true, open: true}
	entered := make(chan bool)
	done := make(chan bool)
	p.update([]CutSource{{Digest: "ok", Load: func(ctx context.Context) ([]byte, error) {
		close(entered)
		<-ctx.Done()
		close(done)
		return nil, ctx.Err()
	}}}, true)
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("load not started")
	}
	p.update(nil, false)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("reader not cancelled")
	}
	if p.request != nil || p.playing || len(p.reels) != 0 {
		t.Fatal("kept old clip")
	}
	p.reels = map[string]Reel{"old": make(Reel, 30)}
	p.update([]CutSource{{}}, true)
	if len(p.reels) != 0 {
		t.Fatal("revoked frames retained")
	}
}
