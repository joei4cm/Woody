package workflow

import (
	"bytes"
	"image/jpeg"
	"image/png"
	"os/exec"
	"testing"
)

func TestMotionPreview(t *testing.T) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg")
	}
	if _, err = exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe")
	}
	dir := versionRoot(t, t.TempDir())
	name := filename(".mp4")
	cmd := exec.Command(bin, "-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=180x320:rate=6", "-frames:v", "14", "-threads", "1", "-c:v", "mpeg4", name)
	cmd.Dir = dir.Name()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	b, err := Read(dir, name)
	if err != nil {
		t.Fatal(err)
	}
	s := Step{Output: name, Digest: digest(b)}
	data, err := Poster(t.Context(), dir, s)
	if err != nil {
		t.Fatal(err)
	}
	img, err := DecodePoster(data)
	if err != nil || img.Bounds().Dx() >= img.Bounds().Dy() {
		t.Fatal("expected motion still in portrait", err)
	}
	raw, err := MotionPreview(t.Context(), dir, s)
	if err != nil {
		t.Fatal(err)
	}
	im, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil || im.Bounds().Dx() != 1920 || im.Bounds().Dy() != 900 || len(raw) > 1500<<10 {
		t.Fatal(err, len(raw))
	}
	var different bool
	for y := 20; y < 150; y++ {
		if im.At(142, y) != im.At(1742, y+720) {
			different = true
		}
	}
	if !different {
		t.Fatal("identical start and end")
	}
	for _, i := range []int{0, 29} {
		b, err := SampleFrame(t.Context(), dir, s, i)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width != 180 || cfg.Height != 320 {
			t.Fatal(err, cfg)
		}
	}
	if _, err = SampleFrame(t.Context(), dir, s, 30); err != ErrOutput {
		t.Fatal("out-of-range sample")
	}
	s.Digest = ""
	if _, err := MotionPreview(t.Context(), dir, s); err != ErrOutput {
		t.Fatal(err)
	}
}
