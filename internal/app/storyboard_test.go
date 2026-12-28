package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/provider"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestStoryboardDevice(t *testing.T) {
	requests := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		requests <- string(b)
		io.WriteString(w, `{"content":[{"text":"{\"steps\":[{\"tool\":\"shot\",\"text\":\"light\"}],\"clips\":[{\"frame\":1,\"motion\":\"push\"}]}"}]}`)
	}))
	defer server.Close()
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "example")
	m := workspaceModel(t)
	t.Cleanup(m.CloseSharing)
	m.own = []provider.ConfiguredAgent{{ID: "writer", ModelID: "abc"}}
	m.SelectAgent("provider:writer")
	m.director.Memory = []string{"private memory"}
	m.cloud.client = m.cloud.client.WithHiggsfield("test-only")
	c := trustedPair(t, m, true)
	other := trustedPair(t, m, true)
	v := fetchWork(t, c).Work.Studio
	op := link.Operation{Mode: "storyboard", Node: "brief", Text: "a story of sunrise", Target: "stale"}
	if c.Send(t.Context(), studioCommand(t, c, op)) == nil {
		t.Fatal("accepted stale planner")
	}
	op.Target = v.Planner
	if err := c.Send(t.Context(), studioCommand(t, c, op)); err != nil {
		t.Fatal(err, v.Planner)
	}
	waitFor(t, func() bool { v = fetchWork(t, c).Work.Studio; return v.Active == "" })
	if v.Story == nil || v.Story.Version != op.Node || v.Story.Graph.Nodes[1].Model != workflow.SeedanceFrame || len(v.Canvas.Graph.Nodes) != 0 || len(v.Plans) > 0 || fetchWork(t, other).Work.Studio.Story != nil {
		t.Fatal("cross-device leakage or unsolicited execution", v.Problem, v.Story)
	}
	op.Mode = "story-dismiss"
	op.Text = ""
	op.Node = "stale"
	if c.Send(t.Context(), studioCommand(t, c, op)) == nil {
		t.Fatal("stale discard")
	}
	op.Node = "brief"
	if c.Send(t.Context(), studioCommand(t, c, op)) != nil || fetchWork(t, c).Work.Studio.Story != nil {
		t.Fatal("did not discard")
	}
	select {
	case text := <-requests:
		if !strings.Contains(text, op.Text) || strings.Contains(text, "private memory") || strings.Contains(text, "test-only") {
			t.Fatal("incorrect scope")
		}
	default:
		t.Fatal("no request")
	}
}
func TestDesktopSweep(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("")
	m.creative.mode = directorMode
	d := &m.director
	m.cloud.client = m.cloud.client.WithHiggsfield("test-only")
	g, err := workflow.Storyboard(`{"steps":[{"tool":"shot","text":"海雾渐散，白色灯塔迎来第一缕日光。"}],"clips":[{"frame":1,"motion":"镜头缓缓靠近灯塔，海鸟掠过镜头。"}]}`, m.canvasModels(nil))
	if err != nil {
		t.Fatal(err)
	}
	m.restoreCanvas(g, nil)
	d.selectNode(firstClip)
	tt := ui.NewTester(m.View, 1280, 840)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	tap := func(k string) {
		t.Helper()
		if err := tt.Click(k); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
	}
	tap("批量试验")
	testui.Capture(t, tt, "sweep-desktop")
	tap("应用到画布")
	r, err := m.compileRoutine(time.Now())
	if err != nil || len(r.Steps) != 5 || r.Steps[4].Sampling.Seconds != 8 || len(d.Tasks) != 0 {
		t.Fatal(d.problem, err, r)
	}
}
