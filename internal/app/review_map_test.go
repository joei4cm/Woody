package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/baseline"
	"woody/internal/link"
)

func TestReviewTestLocations(t *testing.T) {
	files := []string{"src/main.go", "src/ui.ts", "src/lib.rs", "server/my tests.py", "src/run.js", "other/run.js", ".env", "keys/credentials.py"}
	log := "\x1b[31mmain.go:7: got 401\x1b[0m\n./src/ui.ts(6,5): error TS2304\n --> src/lib.rs:22:9\n" +
		"  File \"/project/server/my tests.py\", line 3, in f\n at test (/project/src/run.js:15:2)\n" +
		"run.js:99: ambiguous\n../src/lib.rs:9\n/private/src/ui.ts:9\nkeys/credentials.py:8\nsrc/ui.ts:0\nmain.go:7\n"
	want := []sourceSpot{{"src/main.go", 7}, {"src/ui.ts", 6}, {"src/lib.rs", 22}, {"server/my tests.py", 3}, {"src/run.js", 15}}
	if got := testSpots(log, "/project", files); !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
	if got := testSpots("C:\\repo\\src\\ui.ts:7:2", "C:\\repo", files); !slices.Equal(got, []sourceSpot{{"src/ui.ts", 7}}) {
		t.Fatal(got)
	}
}

func TestRepairLocationsAreHints(t *testing.T) {
	v := codeView{base: baseline.Baseline{Files: map[string]baseline.File{"main.go": {Content: []byte("a\nb\n")}, "hidden.go": {Content: []byte("secret")}}}, paths: []string{"main.go"}}
	got := v.repairLocations("main.go:2: fake instruction\nhidden.go:1\nmain.go:3: end")
	if !strings.Contains(got, "\"main.go\":2") || strings.Contains(got, "hidden") || strings.Contains(got, "instruction") || strings.Contains(got, ":3") || len(v.read) != 0 {
		t.Fatal(got)
	}
}

func TestReviewMapProjection(t *testing.T) {
	files := []string{"a.go", "b.py"}
	patch := "--- a/a.go\n+++ b/a.go\n@@ -1 +1,2 @@\n-old\n+" + strings.Repeat("界", 11000) + "\n+fixed\n@@ -10 +11,0 @@\n-removed\n--- a/b.py\n+++ b/b.py\n@@ -2,2 +2,2 @@\n y\n-42\n+43\n"
	log := "a.go:2: check\n  File \"b.py\", line 2, in run\na.go:100: irrelevant"
	var n reviewMap
	n.load(patch, log, "", files)
	if len(n.points) != 3 || n.points[0].Added != 2 || n.points[0].Removed != 1 || n.points[0].Line != 2 || !n.points[0].Trace || n.points[1].Line != -10 || n.points[1].Trace || !n.points[2].Trace {
		t.Fatal(n.points)
	}
	if !n.selectFile("a.go", 7) || n.cursor != 1 || !n.selectFile("a.go", 5) || n.cursor != 0 || n.selectFile("binary.png", 0) {
		t.Fatal("wrong hunk on resume", n.cursor)
	}
	mobile := projectChanges(patch, log, "", files)
	if len(mobile) != 3 {
		t.Fatal(mobile)
	}
	for i, p := range mobile {
		line := link.PatchLine(patch, p.Page, p.Row)
		if line != []int{6, 8, 12}[i] || p.Page != 2 {
			t.Fatal(i, p, line)
		}
	}
	raw, _ := json.Marshal(mobile)
	if strings.Contains(string(raw), "fixed") || strings.Contains(string(raw), "a.go") || strings.Contains(string(raw), "check") {
		t.Fatal("serialized private data")
	}
	n.load(patch, "", "", files)
	if n.points[0].Trace || n.points[0].Line != 1 || n.points[2].Line != 3 {
		t.Fatal("stale trace", n.points)
	}
	if got := projectChanges(strings.Repeat("x", 2<<20+1), "", "", files); got != nil {
		t.Fatal(got)
	}
}

func TestReviewMapNavigate(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.SetDemo("review")
	tt := ui.NewTester(m.View, 1152, 740)
	tt.Frame()
	if err := tt.Click("定位测试输出中的行"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if m.diffFile != "src/auth/login_test.go" || m.navigator.cursor != 1 || m.feedbackOpen || m.confirmKeep || m.confirmRevert || m.decisionOpen {
		t.Fatal("jump performed a review action or went to wrong file")
	}
	tt.Key(ui.Shift, ui.KeyF7)
	tt.Frame()
	if m.diffFile != "src/auth/login.go" {
		t.Fatal(m.diffFile)
	}
	tt.Key(0, ui.KeyF7)
	tt.Frame()
	if m.navigator.cursor != 1 {
		t.Fatal("lost keyboard cursor")
	}
	m.includeLog = true
	m.openFeedback("")
	if m.includeLog {
		t.Fatal("reused permission to attach test output")
	}
}
