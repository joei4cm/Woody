package workflow

import (
	"bytes"
	"os/exec"
	"testing"
)

func TestPreviewAudio(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe")
	}
	if b, err := exec.Command("ffmpeg", "-encoders").Output(); err != nil || !bytes.Contains(b, []byte(" aac ")) {
		t.Skip("ffmpeg with AAC")
	}
	d := versionRoot(t, t.TempDir())
	name := filename(".mp4")
	cmd := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error", "-nostdin", "-f", "lavfi", "-i", "color=black:size=160x90:rate=6:duration=2", "-f", "lavfi", "-i", "sine=frequency=553:duration=2", "-c:v", "mpeg4", "-threads", "1", "-c:a", "aac", name)
	cmd.Dir = d.Name()
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	src, err := Read(d, name)
	if err != nil {
		t.Fatal(err)
	}
	file := Step{Output: name, Digest: digest(src)}
	w := AudioWindow{In: 250, Out: 250, Offset: PreviewRate / 4, Length: PreviewRate}
	b, err := PreviewAudio(t.Context(), d, file, w)
	if err != nil || !w.ValidPacket(b) || len(b) != 4+PreviewRate*3/2 || bytes.Equal(b[4:], make([]byte, len(b)-4)) {
		t.Fatal("incorrect trim or silence", len(b), err)
	}
	w.Length = PreviewSamples + 1
	if _, err := PreviewAudio(t.Context(), d, file, w); err == nil {
		t.Fatal("unbounded decode")
	}
	w.Length = PreviewRate
	file.Digest = digest([]byte("changed"))
	if b, err := PreviewAudio(t.Context(), d, file, w); err == nil || b != nil {
		t.Fatal("hash substitution")
	}
}
