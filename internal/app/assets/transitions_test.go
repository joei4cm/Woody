package assets

import (
	"math"
	"testing"

	"woody/internal/workflow"
)

func TestTransitionScrub(t *testing.T) {
	clips := []TimelineClip{
		{ID: 1, Number: 1, Model: "svd_xt.safetensors", Trim: &workflow.Trim{Head: 200, Tail: 200}},
		{ID: 2, Number: 2, Model: "svd_xt.safetensors", Trim: &workflow.Trim{Track: workflow.Track{Width: 35}}},
		{ID: 3, Number: 3, Model: "svd_xt.safetensors", Trim: &workflow.Trim{Head: 200, Tail: 200}},
	}
	tr := &clips[2].Trim.Track.Transition
	*tr = workflow.Transition{Style: workflow.Dissolve, Tenths: 10}
	f := cutAt(clips, .6)
	if f.seconds != 5 || f.current != 3 || len(f.layers) != 3 || f.layers[0].id != 1 || f.layers[0].frame != 23 || f.layers[1].opacity != .5 || f.layers[2].id != 2 {
		t.Fatal("blend", f)
	}
	tr.Style = workflow.PushLeft
	if f := cutAt(clips, .6); math.Abs(f.layers[0].left+.5) > .01 || math.Abs(f.layers[1].left-.5) > .01 {
		t.Fatal("push", f)
	}
	tr.Style = workflow.DipBlack
	if f := cutAt(clips, .6); f.layers[0].opacity > 0 || f.layers[1].opacity > 0 {
		t.Fatal("dip", f)
	}
	if f := cutAt(clips, .7); len(f.layers) != 2 || f.layers[0].id != 3 || f.layers[0].opacity != 1 {
		t.Fatal("end", f)
	}
	clips[0], clips[2] = clips[2], clips[0]
	if f := cutAt(clips, 0); len(f.layers) != 2 || f.layers[0].id != 3 || f.layers[0].opacity != 0 {
		t.Fatal("reorder", f)
	}
}
