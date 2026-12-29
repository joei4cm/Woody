package assets

import (
	"context"
	"math"
	"testing"
	"time"
	"woody/internal/workflow"
)

func TestMonitorTimeAndConsent(t *testing.T) {
	clips := []TimelineClip{{ID: 4, Model: "svd_xt.safetensors", Trim: &workflow.Trim{Head: 200, Tail: 200}},
		{ID: 3, Model: "svd_xt.safetensors", Trim: &workflow.Trim{Track: workflow.Track{Start: 35, Width: 20}}},
		{ID: 7, Model: "svd_xt.safetensors", Trim: &workflow.Trim{}}}
	if clipStart(clips, 0) != 0 || clipStart(clips, 1) != .35 || math.Abs(clipStart(clips, 2)-.375) > 1e-6 {
		t.Fatal("wrong trim or inset boundary")
	}
	clips[0].Model = ""
	if clipStart(clips, 2) != .5 || clockText(59.999) != "01:00.00" {
		t.Fatal("unknown duration or timecode rollover")
	}
	player := cutPlayer{playing: true}
	player.seek(1.01)
	if player.pos != 1 || player.playing {
		t.Fatal("scrub failed to stop")
	}
	var s reviewState
	entered, stopped := make(chan bool), make(chan bool)
	s.start(ReviewPair{Key: "first", Load: func(ctx context.Context, i int) ([]byte, error) {
		close(entered)
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	}})
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("decoder not started")
	}
	s.close()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("decoder survived revocation")
	}
	if s.pending != nil || s.frames[0] != nil || s.key != "" {
		t.Fatal("retained frames")
	}
}
