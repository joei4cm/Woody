package workflow

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Preview audio is a bounded, mono derivative. It is never an input or a
// cache entry. Length and offset are samples relative to the trimmed source.
const PreviewRate = 24000
const PreviewSamples = PreviewRate * 20

type AudioWindow struct {
	In, Out        int // thousandths removed at each end
	Offset, Length int
}

func (w AudioWindow) Valid() bool {
	return w.In >= 0 && w.In < 1000 && w.Out >= 0 && w.Out < 1000-w.In && w.Offset >= 0 && w.Offset < 3600*PreviewRate && w.Length > 0 && w.Length <= PreviewSamples
}
func (w AudioWindow) ValidPacket(b []byte) bool {
	return w.Valid() && len(b) >= 4 && len(b) <= 4+2*w.Length && len(b)%2 == 0 && string(b[:4]) == "WPCM"
}
func PreviewAudio(ctx context.Context, dir *os.Root, step Step, w AudioWindow) ([]byte, error) {
	if !w.Valid() || ctx.Err() != nil {
		return nil, ErrAudioTrack
	}
	var data []byte
	var err error
	format, name := "mov", "take.mp4"
	switch filepath.Ext(step.Output) {
	case ".wav":
		format, name = "wav", "take.wav"
		_, data, err = Input(dir, step.Output)
	case ".mp4":
		data, err = Read(dir, step.Output)
		if !completeMP4(data) {
			return nil, ErrOutput
		}
	default:
		return nil, ErrAudioTrack
	}
	if err != nil || digest(data) != step.Digest {
		return nil, ErrOutput
	}
	bin, err := exec.LookPath("ffmpeg")
	if err != nil || !filepath.IsAbs(bin) {
		return nil, ErrEditor
	}
	tmp, err := os.MkdirTemp("", "woody-audio-")
	if err != nil {
		return nil, ErrStore
	}
	defer os.RemoveAll(tmp)
	if os.WriteFile(filepath.Join(tmp, name), data, 0600) != nil {
		return nil, ErrStore
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	var lo, hi float64
	if format == "wav" {
		d, err := voiceDuration(ctx, tmp, name)
		if err != nil {
			return nil, err
		}
		lo, hi = d*float64(w.In)/1000, d*float64(1000-w.Out)/1000
	} else {
		trim := Trim{Head: w.In, Tail: w.Out, Track: Track{Gain: 100}}
		if !trim.Valid() {
			return nil, ErrAudioTrack
		}
		c, err := probeClip(ctx, tmp, name, trim, 24)
		if err != nil {
			return nil, err
		}
		lo, hi = c.audioIn, c.audioOut
	}
	lo += float64(w.Offset) / PreviewRate
	n := min(w.Length, int(math.Round((hi-lo)*PreviewRate)))
	if n <= 0 {
		return []byte("WPCM"), nil
	}
	cmd := exec.CommandContext(ctx, bin, "-nostdin", "-v", "error", "-threads", "1", "-protocol_whitelist", "file", "-f", format, "-ss", fmt.Sprintf("%.8f", lo), "-i", name, "-map", "0:a:0", "-vn", "-t", fmt.Sprintf("%.8f", float64(n)/PreviewRate), "-ac", "1", "-ar", "24000", "-c:a", "pcm_s16le", "-f", "s16le", "-")
	cmd.Dir = tmp
	raw, err := cmd.Output()
	if err != nil || len(raw)%2 != 0 || len(raw) > 2*w.Length+8 {
		return nil, ErrAudioTrack
	}
	return append([]byte("WPCM"), raw[:min(len(raw), 2*n)]...), nil
}
