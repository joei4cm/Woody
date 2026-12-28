package assets

import (
	"context"
	"encoding/binary"
	"testing"
	"time"

	"woody/internal/workflow"
)

func TestSoundMix(t *testing.T) {
	tr := workflow.Trim{Head: 200, Tail: 200, Track: workflow.Track{Gain: 75, Voice: workflow.Voice{ID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", Gain: 50, In: 20, Out: 15, Start: 50}}}
	clips := []TimelineClip{{ID: 1, Model: "svd_xt.safetensors", Trim: &tr}}
	total := int(cutAt(clips, .5).seconds * mixRate)
	preview := &TimelinePreview{Sound: func(_ int, v string) SoundSource {
		return SoundSource{Key: "allowed/" + v, Load: func(_ context.Context, w workflow.AudioWindow) ([]byte, error) {
			if w.In != 200 || v != "" && w.Out != 150 || v == "" && w.Out != 200 {
				t.Fatal("trim", w)
			}
			b := make([]byte, 4+w.Length*2)
			copy(b, "WPCM")
			for i := 4; i < len(b); i += 2 {
				binary.LittleEndian.PutUint16(b[i:], 16384)
			}
			return b, nil
		}}
	}}
	lanes := soundPlan(clips, preview, total)
	b := mixSound(t.Context(), lanes, 0, total)
	if b.partial || b.samples[0] != .375 || b.samples[total/2-1] != .375 || b.samples[total/2] != .625 {
		t.Fatal("gain or timing")
	}
	lanes[0].source = ""
	if !mixSound(t.Context(), lanes, 0, total).partial {
		t.Fatal("revoked source")
	}
}
func TestSoundClockAndSuspend(t *testing.T) {
	var session SoundSession
	tr := workflow.Trim{Track: workflow.Track{Gain: 50}}
	clips := []TimelineClip{{ID: 1, Model: "svd_xt.safetensors", Trim: &tr}}
	frame := cutAt(clips, 0)
	// The native player renders silence only. It keeps a virtual clock even
	// on build agents with no physical device.
	preview := &TimelinePreview{Session: &session, Sound: func(_ int, _ string) SoundSource {
		return SoundSource{Key: "clip", Load: func(_ context.Context, w workflow.AudioWindow) ([]byte, error) { return []byte("WPCM"), nil }}
	}}
	var s soundMix
	defer s.reset()
	for deadline := time.Now().Add(3 * time.Second); s.output == nil && time.Now().Before(deadline); {
		s.prepare(preview, clips, frame, .5, true, true, true)
		time.Sleep(time.Millisecond)
	}
	if s.output == nil || s.position(0) < .49 {
		t.Fatal("seek did not position native clock")
	}
	old := s.output
	s.prepare(preview, clips, frame, .5, true, false, true)
	if s.output != nil || old.Playing() {
		t.Fatal("continued playing during pause")
	}
	s.prepare(preview, clips, frame, .2, true, true, true)
	if s.output == nil || s.position(0) > .3 {
		t.Fatal("restart at new offset")
	}
	session.Stop()
	for deadline := time.Now().Add(time.Second); s.output.Playing() && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	if s.output.Playing() {
		t.Fatal("audio survived suspend")
	}
	s.prepare(preview, clips, frame, .2, false, true, true)
	if s.output != nil || s.active.samples != nil || s.pending != nil {
		t.Fatal("background buffers")
	}
}

func TestSoundStreamWindows(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d := &mixStream{ctx: ctx, next: make(chan soundBlock, 1), current: soundBlock{samples: []float32{.1, .2, .3}}, start: 1, index: 1, total: 7}
	d.next <- soundBlock{start: 3, samples: []float32{.4, .5}}
	var buf [4]float32
	if n, err := d.Read(buf[:]); err != nil || n != 2 || buf[0] != .2 {
		t.Fatal(n, err, buf)
	}
	if n, err := d.Read(buf[:]); err != nil || n != 2 || buf[0] != .4 {
		t.Fatal(n, err, buf)
	}
	cancel()
	if n, err := d.Read(buf[:]); err == nil || n != 0 {
		t.Fatal("read after cancel")
	}
}
