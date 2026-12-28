package workflow

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func TestTracksSync(t *testing.T) {
	g := canvasSample()
	m := Track{Width: 35, Corner: 2, Start: 5, Gain: 62, Voice: Voice{ID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", Gain: 80, In: 5, Out: 10}}
	g.Nodes[3].Trim.Track = m
	r, _, err := g.Compile()
	if err != nil || r.Steps[3].Trim.Track != m || CanvasFromRoutine(r).Nodes[3].Trim.Track != m {
		t.Fatal(err)
	}
	if r.AudioReady(func(string) bool { return false }) {
		t.Fatal("missing grant")
	}
	text, err := r.Template()
	if err != nil || strings.Contains(text, m.Voice.ID) {
		t.Fatal("grant in template", err)
	}
	copy, err := ParseTemplate(text)
	if err != nil || copy.Steps[3].Trim.Track.Width != 35 || copy.Steps[3].Trim.Track.Voice.ID != "" {
		t.Fatal("template", err)
	}
	before := g.Clone()
	g.Nodes[2].Trim.Track.Width = 30
	if _, _, err := g.Compile(); err == nil {
		t.Fatal("missing main")
	}
	for _, invalid := range []Track{{Start: 5}, {Width: -1}, {Width: 110}, {Voice: Voice{ID: "../private.wav"}}, {Voice: Voice{ID: m.Voice.ID, In: 50, Out: 50}}, {Gain: 101}} {
		g.Nodes[2].Trim.Track = invalid
		if g.ValidDraft() {
			t.Fatal(invalid)
		}
	}
	a, b := before.Clone(), before.Clone()
	b.Nodes[3].Trim.Track.Gain = 83
	a.Nodes[2].Trim.Track.Gain = 41
	result, conflicts := MergeCanvas(before, a, b)
	if len(conflicts) > 0 || result.Nodes[3].Trim.Track.Gain != 83 || result.Nodes[2].Trim.Track.Gain != 41 || reflect.DeepEqual(before, result) {
		t.Fatal("sync", conflicts)
	}
	r.BindCache("scope", []int{1, 2, 3, 4, 5})
	for i := range r.Steps {
		r.Steps[i].CacheKey = r.stepKey(i)
		r.Steps[i].Digest = digest([]byte("test"))
	}
	r.Steps[3].Trim.Track.Voice.Gain = 91
	if r.stepKey(3) != r.Steps[3].CacheKey || r.stepKey(4) == r.Steps[4].CacheKey {
		t.Fatal("wrong cache impact")
	}
}

func TestTracksExport(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe")
	}
	if b, err := exec.Command("ffmpeg", "-encoders").Output(); err != nil || !bytes.Contains(b, []byte("libx264 ")) {
		t.Skip("ffmpeg with x264")
	}
	dir := versionRoot(t, t.TempDir())
	run := func(args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "ffmpeg", append([]string{"-v", "error", "-threads", "1"}, args...)...)
		cmd.Dir = dir.Name()
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(err, string(data))
		}
		return data
	}
	shot := func(color string, hz string) Step {
		name := filename(".mp4")
		input := []string{"-f", "lavfi", "-i", "color=" + color + ":size=160x90:rate=6:duration=2"}
		if hz != "" {
			input = append(input, "-f", "lavfi", "-i", "sine=frequency="+hz+":duration=2", "-c:a", "aac")
		}
		run(append(input, "-c:v", "libx264", "-threads", "1", name)...)
		raw, err := Read(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		return Step{Idea: Idea{Tool: "video"}, Model: "svd.safetensors", Output: name, Digest: digest(raw)}
	}
	primary, overlay := shot("red", "330"), shot("blue", "")
	name := filename(".wav")
	run("-f", "lavfi", "-i", "sine=frequency=770:duration=2", "-c:a", "pcm_s16le", name)
	b, err := os.ReadFile(dir.Name() + "/" + name)
	if err != nil {
		t.Fatal(err)
	}
	const id = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	primary.Trim.Track.Gain = 80
	overlay.Trim.Track = Track{Width: 50, Start: 50, Voice: Voice{ID: id, Gain: 50, Start: 50, Out: 30}}
	files := []Step{primary, overlay}
	var output Step
	if _, err := output.assemble(t.Context(), dir, files); !errors.Is(err, ErrAudioTrack) {
		t.Fatal("ungranted", err)
	}
	ctx := WithAudio(t.Context(), func(key string) (string, string) {
		if key != id {
			t.Fatal(key)
		}
		return name, digest(b)
	})
	got, err := output.assemble(ctx, dir, files)
	if err != nil {
		t.Fatal(err)
	}
	if count, err := sourceFrames(ctx, dir.Name(), got); err != nil || count != 12 {
		t.Fatal(count, err)
	}
	for _, check := range []struct {
		time string
		x    int
		blue bool
	}{{"0.4", 40, false}, {"1.6", 40, true}, {"1.6", 880, false}} {
		filter := "crop=2:2:40:40"
		if check.x > 100 {
			filter = "crop=2:2:880:40"
		}
		raw := run("-ss", check.time, "-i", got, "-vf", filter, "-threads", "1", "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "rgb24", "-")
		if len(raw) < 3 || raw[2] > raw[0] != check.blue {
			t.Fatal(check, raw)
		}
	}
	pcm := run("-i", got, "-map", "0:a:0", "-ac", "1", "-ar", "8000", "-f", "s16le", "-")
	if len(pcm) < 32000 {
		t.Fatal("short audio", len(pcm))
	}
	level := func(offset int, hz float64) float64 {
		var x, y float64
		for i := range 3200 {
			a := 2 * math.Pi * hz * float64(i) / 8000
			sample := float64(int16(binary.LittleEndian.Uint16(pcm[(offset+i)*2:])))
			x += sample * math.Cos(a)
			y += sample * math.Sin(a)
		}
		return math.Hypot(x, y) / 3200
	}
	if level(2400, 330) < 450 || level(2400, 770) > 45 || level(10400, 770) < 300 || level(10400, 330) < 450 {
		t.Fatal("incorrect mix", level(2400, 330), level(2400, 770), level(10400, 770), level(10400, 330))
	}
	// The primary cuts this overlay in half. Check every frame against the
	// editor's position, including a decreasing X leg and the final frame.
	motion := Motion{Enabled: true, From: InsetPoint{100, 0}, Via: InsetPoint{0, 0}, At: 40, To: InsetPoint{50, 100}}
	files[1].Trim.Track.Motion = motion
	moved, err := output.assemble(ctx, dir, files)
	if err != nil {
		t.Fatal("motion", err)
	}
	pixels := run("-i", moved, "-vf", "scale=128:72", "-threads", "1", "-f", "rawvideo", "-pix_fmt", "rgb24", "-")
	const frameBytes = 128 * 72 * 3
	if len(pixels) != 12*frameBytes {
		t.Fatal("duration", len(pixels))
	}
	for f := 0; f < 6; f++ {
		x, y := files[1].Trim.Track.Position(float64(f) / 5)
		data := pixels[(f+6)*frameBytes : (f+7)*frameBytes]
		var n, sx, sy float64
		for i := 0; i < len(data); i += 3 {
			if data[i+2] > data[i] {
				n++
				sx += float64(i / 3 % 128)
				sy += float64(i / 3 / 128)
			}
		}
		if n < 2000 || math.Abs(sx/n-(32+64*x)) > 1.3 || math.Abs(sy/n-(18+36*y)) > 1.3 {
			t.Fatalf("frame %d: blue at %.1f %.1f, expected %.1f %.1f", f, sx/n, sy/n, 32+64*x, 18+36*y)
		}
	}
	files[1].Trim.Track.Gain = 50
	if _, err := output.assemble(ctx, dir, files); !errors.Is(err, ErrAudioTrack) {
		t.Fatal("silent source", err)
	}
}
