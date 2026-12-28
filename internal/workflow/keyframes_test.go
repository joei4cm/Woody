package workflow

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestKeyframeSync(t *testing.T) {
	g := canvasSample()
	m := Motion{Enabled: true, From: InsetPoint{10, 20}, To: InsetPoint{90, 80}}
	tr := Track{Width: 30, Motion: m}
	if x, y := tr.Position(.5); x < .499 || x > .501 || y < .499 || y > .501 {
		t.Fatal(x, y)
	}
	if x, y := tr.Position(.25); x >= .30 || y >= .35 {
		t.Fatal("expected easing", x, y)
	}
	if x, y := (Track{Width: 30, Corner: 3}).Position(0); x != 1 || y != 1 {
		t.Fatal(x, y)
	}
	for _, invalid := range []Track{
		{Motion: m}, {Width: 30, Motion: Motion{At: 50}},
		{Width: 30, Motion: Motion{Enabled: true, At: 99}},
		{Width: 30, Motion: Motion{Enabled: true, Via: InsetPoint{10, 10}}},
		{Width: 30, Motion: Motion{Enabled: true, To: InsetPoint{0, 101}}},
		{Width: 30, Motion: Motion{Enabled: true, From: InsetPoint{-1, 0}}},
	} {
		if invalid.Valid() {
			t.Fatal(invalid)
		}
	}
	g.Nodes[3].Trim.Track = tr
	raw, _ := json.Marshal(g)
	var clone Canvas
	if err := json.Unmarshal(raw, &clone); err != nil || !EqualRenderInputs(clone, g) {
		t.Fatal(err)
	}
	a, b := g.Clone(), g.Clone()
	a.Nodes[3].Trim.Track.Motion.From.X = 33
	b.Nodes[3].Trim.Track.Motion.To.Y = 55
	result, conflicts := MergeCanvas(g, a, b)
	if len(conflicts) != 0 || result.Nodes[3].Trim.Track.Motion.From.X != 33 || result.Nodes[3].Trim.Track.Motion.To.Y != 55 || EqualRenderInputs(result, g) {
		t.Fatal(result, conflicts)
	}
	b.Nodes[3].Trim.Track.Motion.From.Y = 33
	if _, conflicts := MergeCanvas(g, a, b); len(conflicts) != 1 {
		t.Fatal(conflicts)
	}
	r, _, err := result.Compile()
	if err != nil || !strings.Contains(r.Steps[3].Trim.String(), "(33,20) → (90,55)") {
		t.Fatal("approval", err)
	}
	text, err := r.Template()
	if err != nil {
		t.Fatal(err)
	}
	other, err := ParseTemplate(text)
	if err != nil || other.Steps[3].Trim.Track != r.Steps[3].Trim.Track {
		t.Fatal(err)
	}
	r.BindCache("scope", []int{1, 2, 3, 4, 5})
	for i := range r.Steps {
		r.Steps[i].CacheKey = r.stepKey(i)
		r.Steps[i].Digest = digest([]byte("test"))
	}
	r.Steps[3].Trim.Track.Motion.To.X = 80
	if r.stepKey(3) != r.Steps[3].CacheKey || r.stepKey(4) == r.Steps[4].CacheKey {
		t.Fatal("wrong cache impact")
	}
}
