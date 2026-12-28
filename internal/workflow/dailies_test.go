package workflow

import (
	"bytes"
	"context"
	"crypto/rand"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"
)

func TestTrialGuard(t *testing.T) {
	g := canvasSample()
	g.Aspect = ""
	r, _, _ := g.Compile()
	r.BindCache("bound", []int{1, 2, 3, 4, 5})
	source := r
	if r.TrialTarget() != 3 || r.StartTrial(4, false) == nil || r.StartTrial(3, true) != nil || r.StartTrial(3, true) == nil {
		t.Fatal(r.Trial)
	}
	if len(source.Steps) != 5 || r.Steps[4].Sampling.Seed == r.Steps[2].Sampling.Seed || r.Steps[4].CacheNode != 3 || r.TrialPair(3) || !r.validTrial() {
		t.Fatal("alternate corrupted approved nodes or seed")
	}
	r.Trial.B = 100
	if r.validTrial() {
		t.Fatal("corrupt trial")
	}
	source.Steps[2].Model = SeedanceFrame
	if source.TrialTarget() != 0 {
		t.Fatal("paid take")
	}
	q := measure(Quality{Checked: true}, make([]byte, 96*54*24))
	if q.Risk() == 0 || q.Black != 100 || q.Still != 100 {
		t.Fatal(q)
	}
}

func TestTrialRenderAndRecovery(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip(bin)
		}
	}
	if enc, err := exec.Command("ffmpeg", "-encoders").Output(); err != nil || !bytes.Contains(enc, []byte("libx264 ")) {
		t.Skip("ffmpeg with x264")
	}
	dir := versionRoot(t, t.TempDir())
	clip := func(filter, name string) []byte {
		cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", filter+":s=160x96:r=24:d=1", "-threads", "1", "-c:v", "mpeg4", name)
		cmd.Dir = dir.Name()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		raw, err := os.ReadFile(dir.Name() + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	black, action := clip("color=c=black", "a.mp4"), clip("testsrc2=size=160x96", "b.mp4")
	g := canvasSample()
	g.Aspect = ""
	r, _, _ := g.Compile()
	r.State, r.Due, r.Created, r.ID, r.Trigger = Running, time.Now(), time.Now(), rand.Text(), "now"
	source := r
	if err := r.StartTrial(3, true); err != nil {
		t.Fatal(err)
	}
	for i := range r.Steps[:5] {
		raw, ext := action, ".mp4"
		if i < 2 {
			raw, ext = []byte{1}, ".png"
		} else if i == 2 {
			raw = black
		}
		s := &r.Steps[i]
		var err error
		s.Output, err = s.publish(dir, ext, raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	judgeCalls := 0
	ctx := WithJudge(t.Context(), func(_ context.Context, q [2]Quality) string {
		judgeCalls++
		if q[0].Black != 100 || q[1].Risk() != 0 {
			t.Fatal(q)
		}
		return "B"
	})
	save := func(v Routine) error { return (Journal{Tasks: []Routine{v}}).Save(dir) }
	if err := Run(ctx, dir, &r, nil, save); err != nil {
		t.Fatal(err, r.Trial)
	}
	if judgeCalls != 1 || r.Trial.Pick != 5 || !r.Trial.Used || !slices.Equal(r.Steps[5].Inputs, []int{4, 3}) || source.Steps[4].Inputs[0] != 2 {
		t.Fatal(r.Trial)
	}
	j, err := LoadJournal(dir)
	if err != nil || j.Tasks[0].Trial != r.Trial {
		t.Fatal(err)
	}
	r.InspectFinal(ctx, dir)
	if r.Quality.Samples < 20 || r.Quality.Risk() != 0 || r.Quality.Millis < 1800 {
		t.Fatal(r.Quality)
	}
	resume := j.Tasks[0]
	resume.Trial.Pick, resume.Trial.Used = 0, false
	resume.Steps[5].Inputs[0] = 2
	if resume.chooseTake(ctx, dir, func() error { return nil }) != nil || judgeCalls != 1 || resume.Trial.Pick != 5 || resume.Trial.Used {
		t.Fatal("repeated review", resume.Trial)
	}
	resume.Trial.Pick = 0
	resume.Steps[2].Digest = ""
	if resume.chooseTake(ctx, dir, func() error { return nil }) != nil || resume.Trial.Pick != 3 {
		t.Fatal("missing evidence")
	}
}
