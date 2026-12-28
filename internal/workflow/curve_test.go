package workflow

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"strings"
	"testing"
)

var entering = Easing{true, InsetPoint{64, 1}, InsetPoint{92, 55}}
var leaving = Easing{true, InsetPoint{15, 85}, InsetPoint{18, 99}}

func TestCurveAgreement(t *testing.T) {
	for _, e := range []Easing{{}, entering, leaving, {true, InsetPoint{100, 0}, InsetPoint{0, 100}}, {true, InsetPoint{0, 100}, InsetPoint{0, 100}}} {
		if e.Value(0) != 0 || e.Value(1) != 1 {
			t.Fatal("endpoints", e)
		}
		last := 0.
		for i := range 1001 {
			u := e.Value(float64(i) / 1000)
			if u < last || u > 1 || math.IsNaN(u) {
				t.Fatal("out of bounds", e, u, last)
			}
			last = u
		}
	}
	g := canvasSample()
	tr := Track{Width: 30, Motion: Motion{Enabled: true, From: InsetPoint{8, 9}, To: InsetPoint{80, 90}, Via: InsetPoint{34, 100}, At: 38}}
	g.Nodes[3].Trim.Track = tr
	a, b := g.Clone(), g.Clone()
	a.Nodes[3].Trim.Track.Motion.Curve = entering
	b.Nodes[3].Trim.Track.Motion.Tail = leaving
	b.Nodes[3].Trim.Track.Motion.Via.X = 46
	merged, conflicts := MergeCanvas(g, a, b)
	m := merged.Nodes[3].Trim.Track.Motion
	if len(conflicts) != 0 || m.Via.X != 46 || m.Curve != entering || m.Tail != leaving || EqualRenderInputs(merged, g) {
		t.Fatal("independent curves", m, conflicts)
	}
	b.Nodes[3].Trim.Track.Motion.Curve = leaving
	if _, conflicts := MergeCanvas(g, a, b); len(conflicts) != 1 {
		t.Fatal("lost conflict")
	}
	for _, invalid := range []Motion{{Curve: entering}, {Enabled: true, Tail: leaving}, {Enabled: true, Curve: Easing{P1: InsetPoint{1, 1}}}, {Enabled: true, Curve: Easing{Bezier: true, P1: InsetPoint{-2, 3}}}, {Enabled: true, Curve: Easing{Bezier: true, P2: InsetPoint{2, 101}}}} {
		if invalid.valid(30) {
			t.Fatal(invalid)
		}
	}
	raw, _ := json.Marshal(merged)
	var clone Canvas
	if json.Unmarshal(raw, &clone) != nil || !EqualRenderInputs(clone, merged) {
		t.Fatal("wire")
	}
	r, _, err := merged.Compile()
	if err != nil || !strings.Contains(r.Steps[3].Trim.String(), "B(64,1 · 92,55) / B(15,85 · 18,99)") {
		t.Fatal("approval", err)
	}
	template, err := r.Template()
	if err != nil {
		t.Fatal(err)
	}
	imported, err := ParseTemplate(template)
	if err != nil || imported.Steps[3].Trim.Track.Motion != m {
		t.Fatal("template", err)
	}
	r.BindCache("scope", []int{1, 2, 3, 4, 5})
	for i := range r.Steps {
		r.Steps[i].CacheKey = r.stepKey(i)
		r.Steps[i].Digest = digest([]byte("test"))
	}
	r.Steps[3].Trim.Track.Motion.Curve.P2.X--
	if r.stepKey(3) != r.Steps[3].CacheKey || r.stepKey(4) == r.Steps[4].CacheKey {
		t.Fatal("wrong curve cache impact")
	}
}

func TestCurveRender(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg")
	}
	const frames = 31
	for _, m := range []Motion{
		{Enabled: true, From: InsetPoint{100, 0}, Via: InsetPoint{1, 52}, At: 45, To: InsetPoint{78, 93}, Curve: entering, Tail: leaving},
		{Enabled: true, To: InsetPoint{100, 100}, Curve: Easing{true, InsetPoint{100, 0}, InsetPoint{0, 100}}},
	} {
		x := m.overlayAxis("W-w", m.From.X, m.Via.X, m.To.X, 0, frames, 15)
		y := m.overlayAxis("H-h", m.From.Y, m.Via.Y, m.To.Y, 0, frames, 15)
		graph := fmt.Sprintf("[0][1]overlay=x=%s:y=%s:eval=frame", x, y)
		var log bytes.Buffer
		cmd := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error", "-threads", "1", "-f", "lavfi", "-i", "color=black:size=320x180:rate=15:duration=3", "-f", "lavfi", "-i", "color=white:size=24x24:rate=15:duration=3", "-filter_complex_threads", "1", "-filter_complex", graph, "-frames:v", "31", "-pix_fmt", "gray", "-threads", "1", "-f", "rawvideo", "-")
		cmd.Stderr = &log
		data, err := cmd.Output()
		if err != nil || len(data) != frames*320*180 {
			t.Fatal(err, log.String())
		}
		for i := range frames {
			frame := data[i*320*180 : (i+1)*320*180]
			start := bytes.IndexFunc(frame, func(r rune) bool { return r > 128 })
			if start < 0 {
				t.Fatal("empty frame", i)
			}
			a, b := (Track{Width: 20, Motion: m}).Position(float64(i) / (frames - 1))
			if math.Abs(a*296-float64(start%320)) > 2.01 || math.Abs(b*156-float64(start/320)) > 2.01 {
				t.Fatalf("frame %d moved to %d,%d expected %.2f,%.2f", i, start%320, start/320, a*296, b*156)
			}
		}
	}
}
