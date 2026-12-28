package workflow

import (
	"os/exec"
	"strings"
	"testing"
)

func TestTimelineTrimGraph(t *testing.T) {
	base := canvasSample()
	l, r := base.Clone(), base.Clone()
	clip := l.Nodes[2].ID
	cut := Trim{Head: 200, Tail: 120}
	l.Node(clip).Trim = cut
	if EqualContent(base, l) {
		t.Fatal("ignored trim")
	}
	r.Nodes[4].Inputs[0], r.Nodes[4].Inputs[1] = r.Nodes[4].Inputs[1], r.Nodes[4].Inputs[0]
	merged, conflicts := MergeCanvas(base, l, r)
	if len(conflicts) > 0 || merged.Node(clip).Trim != cut || merged.Nodes[4].Inputs[1] != clip {
		t.Fatal("reorder + trim", merged, conflicts)
	}
	r.Node(clip).Trim = Trim{Tail: 400}
	if _, conflicts = MergeCanvas(base, l, r); len(conflicts) != 1 || conflicts[0] != clip {
		t.Fatal("conflicting trims must not overwrite", conflicts)
	}
	raw, err := merged.Fragment(merged.Nodes[4].ID)
	if err != nil {
		t.Fatal(err)
	}
	var restored Canvas
	if err := restored.InsertFragment(raw); err != nil || restored.Nodes[2].Trim != cut {
		t.Fatal("restore", err)
	}
	routine, _, err := restored.Compile()
	if err != nil || routine.Steps[2].Trim != cut {
		t.Fatal("compile", err)
	}
	if CanvasFromRoutine(routine).Nodes[2].Trim != cut {
		t.Fatal("draft")
	}
	routine.BindCache("project", []int{10, 20, 30, 40, 50})
	for i := range routine.Steps {
		s := &routine.Steps[i]
		s.CacheKey = routine.stepKey(i)
		s.Digest = digest([]byte(s.Tool))
		if s.CacheKey == "" {
			t.Fatal("key", i)
		}
	}
	routine.Steps[2].Trim = Trim{}
	if routine.stepKey(2) != routine.Steps[2].CacheKey || routine.stepKey(4) == routine.Steps[4].CacheKey {
		t.Fatal("trim should invalidate the cut alone")
	}
	for _, invalid := range []Trim{{Head: -1}, {Tail: 901}, {Head: 500, Tail: 401}} {
		restored.Nodes[2].Trim = invalid
		if restored.ValidDraft() {
			t.Fatal("invalid trim", invalid)
		}
	}
	restored.Nodes[2].Trim = Trim{}
	restored.Nodes[0].Trim = cut
	if restored.ValidDraft() {
		t.Fatal("non-video trim")
	}
}

func TestTimelineTrimExport(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe")
	}
	enc, err := exec.Command("ffmpeg", "-encoders").Output()
	if err != nil || !strings.Contains(string(enc), "libx264 ") {
		t.Skip("FFmpeg with libx264")
	}
	dir := versionRoot(t, t.TempDir())
	name := filename(".mp4")
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=6", "-frames:v", "14", "-threads", "1", "-c:v", "libx264", name)
	cmd.Dir = dir.Name()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	data, err := Read(dir, name)
	if err != nil {
		t.Fatal(err)
	}
	clip := Step{Output: name, Digest: digest(data), Model: "svd.safetensors"}
	pair := []Step{clip, clip}
	pair[0].Trim = Trim{Head: 500}
	pair[1].Trim = Trim{Head: 214, Tail: 286}
	var movie Step
	out, err := movie.assemble(t.Context(), dir, pair)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := sourceFrames(t.Context(), dir.Name(), out)
	if err != nil || frames != 14 {
		t.Fatal("expected 7 + 7 frames", frames, err)
	}
}
