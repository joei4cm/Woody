package app

import (
	"bytes"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func desktopSound(t *testing.T, m *Model, tt *ui.Tester, phone link.Client, dir *os.Root) {
	t.Helper()
	// Use a synthetic, non-musical test signal and exercise the actual host
	// decoder, pairing, waveform and revocation without playing a test tone.
	pcm := make([]float32, 8000*4)
	for i := range pcm {
		pcm[i] = float32(math.Sin(float64(i)*.11) * math.Pow(math.Sin(float64(i)*.001), 2) * .5)
	}
	var b bytes.Buffer
	if err := audio.NewSound(8000, 1, pcm).WriteWAV(&b); err != nil {
		t.Fatal(err)
	}
	name, data, err := workflow.ImportMedia(dir, "audio/wav", b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	err = m.publishMaterial(materialEntry(name, data))
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	v := fetchWork(t, phone).Work.Studio
	if !v.AudioPreview || len(v.Materials) != 1 {
		t.Fatal("missing audio grant")
	}
	wav := v.Materials[0]
	w := workflow.AudioWindow{Length: workflow.PreviewRate / 2, In: 200, Out: 100}
	raw, err := phone.FetchAudio(t.Context(), wav, w)
	if err != nil || !w.ValidPacket(raw) || len(raw) != 2*w.Length+4 {
		t.Fatal("invalid preview", err, len(raw))
	}
	m.mu.Lock()
	m.director.Clips[0].Trim.Track.Voice = workflow.Voice{ID: wav.ID, Gain: 76, Start: 10, In: 5, Out: 10}
	m.mu.Unlock()
	tt.Frame()
	tt.Frame()
	waitFor(t, func() bool { tt.Frame(); return !strings.Contains(strings.Join(tt.Texts(), " "), "正在准备音轨") })
	if strings.Contains(strings.Join(tt.Texts(), " "), "部分音轨不可用") {
		t.Fatal("no decoded waveform", tt.Texts())
	}
	testui.Capture(t, tt, "sound-desktop")
	clickSave(t, tt, "静音", "取消静音")
	m.mu.Lock()
	err = m.unpublishMaterial(wav.ID)
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if packet, err := phone.FetchAudio(t.Context(), wav, w); err == nil || packet != nil {
		t.Fatal("revoked audio")
	}
	waitFor(t, func() bool {
		tt.Frame()
		return strings.Contains(strings.Join(tt.Texts(), " "), "部分音轨不可用")
	})
	m.mu.Lock()
	m.director.Clips[0].Trim.Track.Voice = workflow.Voice{}
	m.mu.Unlock()
	tt.Frame()
	tt.Frame()
}
