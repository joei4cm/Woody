package workflow

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

const cuePlan = `{"steps":[{"tool":"shot","text":"looks up"},{"tool":"shot","text":"opens door"}],"clips":[{"frame":1,"motion":"track toward door"}],"characters":[{"name":"Ari","description":"dark curls and a yellow coat","shots":[1,2],"clips":[1]}],"scenes":[{"name":"Pier","description":"dawn, side light","shots":[1]}]}`

type cueMedia struct {
	receiptMedia
	prompts []string
}

func (e *cueMedia) SubmitSample(_ context.Context, model, prompt string, _ []byte, s Sampling, _ string) (Job, error) {
	e.prompts = append(e.prompts, prompt)
	return Job{ID: "local-job", Video: VideoProfile(model).Name != ""}, nil
}
func (e *cueMedia) Result(ctx context.Context, j Job) ([]byte, error) {
	if j.Video {
		return []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00isommp42\x00\x00\x00\x09mdatX\x00\x00\x00\x09moovY"), nil
	}
	return e.receiptMedia.Result(ctx, j)
}
func TestContinuityPlan(t *testing.T) {
	g, err := Storyboard(cuePlan, []string{"sdxl.safetensors", "wan2.1_i2v_480p_14b_fp16.safetensors"})
	if err != nil || len(g.Nodes) != 3 {
		t.Fatal(err, g)
	}
	r, _, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}
	const want = "Ari · dark curls and a yellow coat\nPier · dawn, side light\nlooks up"
	v := r.Steps[0].Sampling.Continuity
	if v.Prompt("looks up") != want || v.Prompt(want) != want || len(g.Cards(false)) != 1 {
		t.Fatal(v)
	}
	payload, err := r.Steps[0].Sampling.API(r.Image, r.Steps[0].Text, r.Aspect)
	if err != nil || strings.Count(string(payload), "yellow coat") != 1 {
		t.Fatal("API", err, string(payload))
	}
	raw, err := r.Template()
	if err != nil {
		t.Fatal(err)
	}
	round, err := ParseTemplate(raw)
	if err != nil || round.Steps[0].Sampling.Continuity != v || round.Steps[0].Text != "looks up" {
		t.Fatal("nonroundtrip", err)
	}
	fragment, err := g.Fragment(g.Nodes[1].ID)
	if err != nil || strings.Contains(fragment, "Pier") || !strings.Contains(fragment, "yellow coat") {
		t.Fatal("wrong export scope", err)
	}
	dir := versionRoot(t, t.TempDir())
	e := &cueMedia{}
	r.State = Running
	if err = Run(t.Context(), dir, &r, e, func(Routine) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if len(e.prompts) != 3 || e.prompts[0] != want || strings.Contains(e.prompts[1], "Pier") || !strings.Contains(e.prompts[2], "yellow coat") || r.Steps[0].Text != "looks up" {
		t.Fatal(e.prompts)
	}
	g.SetModel(g.Nodes[0].ID, Soul)
	g.SetModel(g.Nodes[2].ID, SeedanceFrame)
	if g.Nodes[0].Sampling.Continuity != v || g.Nodes[2].Sampling.Continuity.Character != v.Character {
		t.Fatal("cloud lost cues")
	}
	g.SetModel(g.Nodes[2].ID, "svd_xt_1_1.safetensors")
	if !g.ValidDraft() || g.Nodes[2].Sampling.Continuity != (Continuity{}) {
		t.Fatal("SVD received inactive text")
	}
}
func TestContinuityEditing(t *testing.T) {
	g, err := Storyboard(cuePlan, []string{"sdxl.safetensors", SeedanceFrame})
	if err != nil {
		t.Fatal(err)
	}
	id := g.Nodes[0].ID
	before := g.Nodes[0].Sampling.Continuity
	mine, other := g.Clone(), g.Clone()
	changed := Cue{"Ari", "dark curls and a blue coat"}
	if mine.ApplyCue(false, map[int]Cue{id: before.Character}, changed) != nil || other.ApplyCue(true, map[int]Cue{id: before.Scene}, Cue{"Harbor", "dusk"}) != nil {
		t.Fatal("edit")
	}
	merged, conflicts := MergeCanvas(g, mine, other)
	if len(conflicts) != 0 || merged.Node(id).Sampling.Continuity != (Continuity{changed, Cue{"Harbor", "dusk"}}) {
		t.Fatal("independent edits", conflicts)
	}
	saved := merged.Clone()
	if merged.ApplyCue(false, map[int]Cue{id: before.Character, g.Nodes[1].ID: before.Character}, changed) == nil || !reflect.DeepEqual(saved, merged) {
		t.Fatal("stale edit was not rejected")
	}
	if other.ApplyCue(false, map[int]Cue{id: before.Character}, Cue{"Ari", "silver coat"}) != nil {
		t.Fatal("second edit")
	}
	if _, bad := MergeCanvas(g, mine, other); len(bad) != 1 || bad[0] != id {
		t.Fatal("silent overwrite", bad)
	}
	a, _, _ := g.Compile()
	b, _, _ := mine.Compile()
	a.BindCache("local", []int{1, 2, 3})
	b.BindCache("local", []int{1, 2, 3})
	if a.stepKey(0) == b.stepKey(0) || a.stepKey(1) != b.stepKey(1) {
		t.Fatal("scope invalidation")
	}
	if describeCache(a, 0).Prompt == describeCache(b, 0).Prompt {
		t.Fatal("missing invalidation reason")
	}
}
func TestContinuityBoundaries(t *testing.T) {
	for _, raw := range []string{
		strings.Replace(cuePlan, "[1,2]", "[1,1]", 1),
		strings.Replace(cuePlan, "[1,2]", "[1,3]", 1),
		strings.Replace(cuePlan, "[1,2]", "[0]", 1),
		strings.Replace(cuePlan, "Ari", strings.Repeat("c", 37), 1),
		strings.Replace(cuePlan, "yellow coat", strings.Repeat("x", 1025), 1),
		strings.Replace(cuePlan, "looks up", strings.Repeat("y", 8180), 1),
		strings.Replace(cuePlan, `"shot"`, `"md"`, 1),
		strings.Replace(cuePlan, `"name":"Ari"`, `"upload":true,"name":"Ari"`, 1),
	} {
		if _, err := Storyboard(raw, nil); err == nil {
			t.Fatal("bad cue accepted", raw[:60])
		}
	}
	if g, err := Storyboard(cuePlan, nil); err != nil || !g.ValidDraft() {
		t.Fatal("cannot author without model", err)
	}
}
