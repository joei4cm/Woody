package workflow

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestTransitionState(t *testing.T) {
	t1 := Transition{Style: PushLeft, Tenths: 7}
	if !t1.valid(0) || t1.Frames(20, 6) != 4 || t1.Frames(2, 24) != 1 || t1.Frames(1, 24) != 0 || t1.valid(36) {
		t.Fatal("timing")
	}
	for _, invalid := range []Transition{{"", 5}, {DipBlack, 0}, {Dissolve, 21}, {"fade;movie=local", 5}} {
		if invalid.valid(0) {
			t.Fatal(invalid)
		}
	}
	g := canvasSample()
	g.Nodes[3].Trim.Track.Transition = t1
	raw, _ := json.Marshal(g)
	var loaded Canvas
	if err := json.Unmarshal(raw, &loaded); err != nil || !EqualRenderInputs(g, loaded) {
		t.Fatal("roundtrip", err)
	}
	local, remote := g.Clone(), g.Clone()
	local.Nodes[3].Trim.Track.Transition.Style = Dissolve
	remote.Nodes[3].Trim.Head = 25
	remote.Nodes[3].Trim.Track.Transition.Tenths = 12
	remote.Nodes[3].Trim.Track.Gain = 65
	result, conflicts := MergeCanvas(g, local, remote)
	if len(conflicts) > 0 || result.Nodes[3].Trim.Track.Gain != 65 || result.Nodes[3].Trim.Track.Transition.Style != Dissolve || result.Nodes[3].Trim.Head != 25 || result.Nodes[3].Trim.Track.Transition.Tenths != 12 || EqualRenderInputs(g, result) {
		t.Fatal(result, conflicts)
	}
	remote.Nodes[3].Trim.Track.Transition.Style = DipBlack
	if _, conflicts := MergeCanvas(g, local, remote); len(conflicts) != 1 {
		t.Fatal("incompatible transitions", conflicts)
	}
	r, _, err := g.Compile()
	if err != nil || !strings.Contains(r.Steps[3].Trim.String(), "push-left 0.7 s") {
		t.Fatal("summary", err)
	}
	text, err := r.Template()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := ParseTemplate(text)
	if err != nil || restored.Steps[3].Trim.Track.Transition != t1 {
		t.Fatal("template", err)
	}
	r.BindCache("scope", []int{1, 2, 3, 4, 5})
	for i := range r.Steps {
		r.Steps[i].CacheKey = r.stepKey(i)
		r.Steps[i].Digest = digest([]byte("test"))
	}
	r.Steps[3].Trim.Track.Transition.Tenths++
	if r.stepKey(3) != r.Steps[3].CacheKey || r.stepKey(4) == r.Steps[4].CacheKey {
		t.Fatal("should only invalidate assembly")
	}
}

func TestTransitionExport(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe")
	}
	if enc, err := exec.Command("ffmpeg", "-encoders").Output(); err != nil || !bytes.Contains(enc, []byte("libx264 ")) {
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
	var files []Step
	for i, color := range []string{"red", "lime", "blue", "yellow"} {
		name := filename(".mp4")
		args := []string{"-f", "lavfi", "-i", "color=" + color + ":size=160x90:rate=6:duration=2"}
		tr := Track{Transition: Transition{[]string{Dissolve, Dissolve, DipBlack, PushLeft}[i], 10}}
		if i == 3 {
			args = append(args, "-f", "lavfi", "-i", "sine=frequency=660:duration=2", "-c:a", "aac")
			tr.Gain = 85
		}
		run(append(args, "-c:v", "libx264", "-threads", "1", name)...)
		raw, err := Read(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, Step{Idea: Idea{Tool: "video"}, Model: "svd.safetensors", Output: name, Digest: digest(raw), Trim: Trim{Track: tr}})
	}
	var final Step
	got, err := final.assemble(t.Context(), dir, files)
	if err != nil {
		t.Fatal(err)
	}
	final.Output = got
	if q := Assess(t.Context(), dir, final); q.Samples == 0 || !q.Audio || q.DriftMS < 0 || q.DriftMS > 25 || q.Millis != 8000 {
		t.Fatal("audio/video boundaries", q)
	}
	pixels := run("-i", got, "-vf", "scale=64:36", "-threads", "1", "-f", "rawvideo", "-pix_fmt", "rgb24", "-")
	const frameBytes = 64 * 36 * 3
	if len(pixels) != 48*frameBytes {
		t.Fatalf("expected 48 frames, got %d", len(pixels)/frameBytes)
	}
	sample := func(f, x int) []byte { start := f*frameBytes + (64*16+x)*3; return pixels[start : start+3] }

	if a, b := sample(0, 32), sample(8, 32); a[0] > 20 || b[0] < 220 {
		t.Error("first shot should start from black")
	}
	if x := sample(15, 32); x[0] < 90 || x[1] < 90 || x[2] > 30 {
		t.Error("dissolve", x)
	}
	if x := sample(27, 32); x[0] > 30 || x[1] > 30 || x[2] > 30 {
		t.Error("dip", x)
	}
	if a, b := sample(39, 15), sample(39, 49); a[2] < 220 || b[0] < 220 || b[1] < 220 {
		t.Error("slide", a, b)
	}
	pcm := run("-i", got, "-map", "0:a:0", "-ac", "1", "-ar", "8000", "-f", "s16le", "-")
	if len(pcm) < 128000 || bytes.Count(pcm[80000:88000], []byte{0}) < 7900 || bytes.Count(pcm[100000:108000], []byte{0}) > 6000 {
		t.Fatal("shifted audio", len(pcm))
	}

	// A two-frame shot clamped to one transition frame still needs to
	// contribute its own final image. The inset is not a transition source.
	files[0].Trim = Trim{}
	files[1].Trim.Tail = 833
	files[2].Trim = Trim{Track: Track{Width: 25, Start: 55, Corner: 3}}
	got, err = final.assemble(t.Context(), dir, files)
	if err != nil {
		t.Fatal(err)
	}
	pixels = run("-i", got, "-vf", "scale=64:36", "-threads", "1", "-f", "rawvideo", "-pix_fmt", "rgb24", "-")
	if len(pixels) != 26*frameBytes {
		t.Fatalf("expected 26 frames, got %d", len(pixels)/frameBytes)
	}
	if a, b := sample(13, 32), sample(14, 32); a[1] < 220 || b[1] < 220 || b[2] > 35 {
		t.Fatal("wrong held frame", a, b)
	}
}
