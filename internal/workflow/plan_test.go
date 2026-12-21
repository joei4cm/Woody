package workflow

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPlanBoundary(t *testing.T) {
	for _, raw := range []string{
		`{"steps":[{"tool":"shell","text":"date"}]}`, `{"steps":[{"tool":"md","text":"ok","path":"x"}]}`,
		`{"steps":[{"tool":"shot","text":"x"}],"trigger":"daily"}`,
		`{"steps":[{"tool":"ics","text":"2027-02-29 12:00-12:12 Invalid"}]}`,
		`{"steps":[{"tool":"md","text":"x"}]} {}`,
	} {
		if _, err := ParsePlan(raw); err == nil {
			t.Fatal(raw)
		}
	}
	p, err := ParsePlan(`{"steps":[{"tool":"md","text":"story"},{"tool":"shot","text":"a"},{"tool":"shot","text":"b"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Compile("../bad.safetensors", "", false); err == nil {
		t.Fatal("path")
	}
	r, err := p.Compile("base.safetensors", "svd.safetensors", true)
	if err != nil || len(r.Steps) != 6 || !slices.Equal(r.Steps[2].Inputs, []int{1}) || !slices.Equal(r.Steps[4].Inputs, []int{3}) || !slices.Equal(r.Steps[5].Inputs, []int{2, 4}) {
		t.Fatal(r, err)
	}
	r.ID, r.State, r.Trigger, r.Created, r.Due = rand.Text(), Waiting, "now", time.Now(), time.Now()
	j := Journal{Tasks: []Routine{r}}
	if !j.valid() {
		t.Fatal("valid plan rejected")
	}
	r.Steps[4].Inputs[0] = 1
	if j.valid() {
		t.Fatal("journal accepted rewire")
	}
}

type receiptMedia struct {
	posts   int
	offline bool
}

func (e *receiptMedia) Submit(context.Context, string, string, []byte) (Job, error) {
	e.posts++
	return Job{ID: "local-job"}, nil
}
func (e *receiptMedia) Result(_ context.Context, j Job) ([]byte, error) {
	if e.offline || j.ID != "local-job" {
		return nil, ErrLocal
	}
	return []byte("frame"), nil
}

func TestPlanResume(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	p := Proposal{[]Idea{{"md", "note"}, {"shot", "forest"}}}
	r, err := p.Compile("base.safetensors", "", false)
	if err != nil {
		t.Fatal(err)
	}
	r.ID, r.State, r.Trigger, r.Created, r.Due = rand.Text(), Running, "now", time.Now(), time.Now()
	engine := &receiptMedia{offline: true}
	save := func(s Routine) error { return (Journal{Tasks: []Routine{s}}).Save(dir) }
	if err := Run(t.Context(), dir, &r, engine, save); !errors.Is(err, ErrLocal) {
		t.Fatal(err)
	}
	j, err := LoadJournal(dir)
	if err != nil || len(j.Tasks) != 1 || j.Tasks[0].Steps[1].Pending == nil {
		t.Fatal(j, err)
	}
	resumed := j.Tasks[0]
	engine.offline = false
	if err := Run(t.Context(), dir, &resumed, engine, save); err != nil || resumed.Cursor() != 2 || engine.posts != 1 || resumed.Steps[0].Output != r.Steps[0].Output {
		t.Fatal(engine, resumed, err)
	}
	if err := dir.WriteFile(journalFile, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadJournal(dir); !errors.Is(err, ErrStore) {
		t.Fatal("invalid store", err)
	}
}

func TestPlanDaily(t *testing.T) {
	now := time.Date(2027, 6, 8, 14, 0, 0, 0, time.Local)
	r := Routine{Trigger: "daily", Due: now.AddDate(0, 0, -4).Add(-time.Hour), State: Waiting, Steps: []Step{{Output: "first"}, {}}}
	r.Begin()
	if r.Steps[0].Output == "" {
		t.Fatal("lost progress")
	}
	r.Steps[1].Output = "second"
	r.Finish(now)
	if r.IsDue(now) || r.Due.Day() != 9 || r.Due.Hour() != 13 || r.Runs != 1 {
		t.Fatal(r)
	}
	r.Begin()
	if r.Cursor() != 0 {
		t.Fatal("skipped next day")
	}
}

func TestPlanAssembly(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("no ffprobe")
	}
	enc, err := exec.Command("ffmpeg", "-encoders").Output()
	if err != nil || !strings.Contains(string(enc), "libx264 ") {
		t.Skip("no FFmpeg with libx264")
	}
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	var steps []Step
	for _, color := range []string{"blue", "red"} {
		name := filename(".mp4")
		cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c="+color+":size=160x90:rate=6", "-frames:v", "14", "-c:v", "libx264", "-pix_fmt", "yuv420p", name)
		cmd.Dir = dir.Name()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s %v", out, err)
		}
		b, err := Read(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		steps = append(steps, Step{Output: name, Digest: digest(b)})
	}
	var dest Step
	name, err := dest.assemble(t.Context(), dir, steps)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Preview(t.Context(), dir, steps[0]); err != nil {
		t.Fatal(err)
	}
	bad := steps[0]
	bad.Digest = ""
	if _, err := Preview(t.Context(), dir, bad); !errors.Is(err, ErrOutput) {
		t.Fatal(err)
	}
	path := filepath.Join(dir.Name(), name)
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-show_entries", "stream=nb_frames", "-of", "csv=p=0", path).Output()
	if err != nil || strings.TrimSpace(string(out)) != "28" {
		t.Fatal(string(out), err)
	}
	frames, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-vf", "scale=1:1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-").Output()
	if err != nil || len(frames) != 84 || frames[6*3+2] < 200 || frames[20*3] < 200 {
		t.Fatal("wrong sequence", frames, err)
	}
	// Mix an SVD take with a wider, faster Wan clip. The second clip
	// must not fade to black after the old hardcoded 14 frames.
	wan := filename(".mp4")
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=red:size=832x480:rate=16", "-frames:v", "33", "-c:v", "libx264", "-pix_fmt", "yuv420p", wan)
	cmd.Dir = dir.Name()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v", out, err)
	}
	data, err := Read(dir, wan)
	if err != nil {
		t.Fatal(err)
	}
	steps[1] = Step{Model: wanI2V, Output: wan, Digest: digest(data)}
	movie, err := dest.assemble(t.Context(), dir, steps)
	if err != nil {
		t.Fatal(err)
	}
	frames, err = exec.Command("ffmpeg", "-v", "error", "-i", filepath.Join(dir.Name(), movie), "-vf", "scale=1:1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-").Output()
	if err != nil || len(frames) < 69*3 || len(frames) > 71*3 || frames[60*3] < 200 {
		t.Fatal("mixed frame rate", len(frames), err)
	}
	steps[0].Digest = "wrong"
	if _, err = dest.assemble(t.Context(), dir, steps); !errors.Is(err, ErrOutput) {
		t.Fatal("content changed", err)
	}
}
