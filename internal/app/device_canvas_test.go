package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func sendGraph(t *testing.T, c link.Client, base string, g workflow.Canvas) error {
	t.Helper()
	cmd := studioCommand(t, c, link.Operation{Mode: "canvas-save", Canvas: &link.CanvasSlot{Version: base, Graph: g}})
	return c.Send(t.Context(), cmd)
}

func TestCanvasRoundTrip(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	tablet := trustedPair(t, m, true)
	read := grantWork(t, m, false)
	var g workflow.Canvas
	g.Starter(2, "晨光掠过松林")
	g.Image = "sdxl.safetensors"
	g.Nodes[1].Text = "镜头沿着河流推进，驶向大海。"
	g.Nodes[0].Sampling = workflow.Sampling{Steps: 25, CFG: 5, Seed: 21}
	g.Nodes[1].X = 15
	g.Nodes[1].Y = 220
	g.Selected = g.Nodes[1].ID
	g.SetModel(g.Nodes[2].ID, "svd_xt.safetensors")
	g.SetModel(g.Nodes[3].ID, "svd_xt.safetensors")
	if !g.ValidDraft() {
		t.Fatal(g)
	}
	if err := sendGraph(t, phone, "", g); err != nil {
		t.Fatal(err)
	}
	phoneView := fetchWork(t, phone).Work.Studio
	slot := phoneView.Canvas
	if slot.Version == "" || !reflect.DeepEqual(g, slot.Graph) || len(phoneView.CanvasPeers) != 1 {
		t.Fatal("graph changed", slot)
	}
	if err := sendGraph(t, phone, "", g); err == nil {
		t.Fatal("stale write")
	}
	if other := fetchWork(t, tablet).Work.Studio; other.Canvas.Version != "" || other.Incoming != nil {
		t.Fatal("draft leak")
	}
	cmd := studioCommand(t, phone, link.Operation{Mode: "canvas-run", Target: slot.Version})
	if err := read.Send(t.Context(), cmd); err == nil {
		t.Fatal("read-only grant")
	}
	if err := phone.Send(t.Context(), cmd); err == nil {
		t.Fatal("unscanned model")
	}
	m.mu.Lock()
	m.openCreative("")
	m.creative.mode = directorMode
	m.creative.models = []string{"sdxl.safetensors", "svd_xt.safetensors"}
	m.creative.scanned = true
	dev := m.sharing.host.Devices()[0]
	s := m.studioFor(dev)
	err := m.takeCanvas(s)
	out, _, copyErr := m.desktopCanvas()
	m.mu.Unlock()
	if err != nil || copyErr != nil || !reflect.DeepEqual(out, g) {
		t.Fatalf("desktop round trip: %v %v %+v", err, copyErr, out)
	}
	tt := ui.NewTester(m.View, 1280, 800)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	clickSave(t, tt, "跨设备接续")
	tt.Frame()
	testui.Capture(t, tt, "canvas-desktop")
	m.mu.Lock()
	local, refs, _ := m.desktopCanvas()
	x := canvasTransfer{device: dev, version: slot.Version, local: local, frames: refs}
	m.mu.Unlock()
	g.Nodes[0].Text = "new edit"
	if err := sendGraph(t, phone, slot.Version, g); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	m.transferCanvas(x)
	m.mu.Unlock()
	again := fetchWork(t, phone).Work.Studio.Canvas
	if again.Graph.Nodes[0].Text != "new edit" {
		t.Fatal("desktop overwrote concurrent edit")
	}
	if err := phone.Send(t.Context(), studioCommand(t, phone, link.Operation{Mode: "canvas-share", Target: again.Version, Peer: phoneView.CanvasPeers[0].ID})); err != nil {
		t.Fatal(err)
	}
	inbox := fetchWork(t, tablet).Work.Studio.Incoming
	if inbox == nil || !reflect.DeepEqual(inbox.Graph, g) {
		t.Fatal("missing pending copy")
	}
	next := reopenPool(t, m)
	if v := fetchWork(t, phone).Work.Studio.Canvas; !reflect.DeepEqual(v, again) {
		t.Fatal("lost draft")
	}
	if v := fetchWork(t, tablet).Work.Studio; v.Incoming == nil || v.Incoming.ID != inbox.ID || v.Canvas.Version != "" {
		t.Fatal("restart accepted or lost the offer")
	}
	op := link.Operation{Mode: "canvas-accept", Target: inbox.ID}
	if err := tablet.Send(t.Context(), studioCommand(t, tablet, op)); err != nil {
		t.Fatal(err)
	}
	if err := tablet.Send(t.Context(), studioCommand(t, tablet, op)); err == nil {
		t.Fatal("replay")
	}
	if v := fetchWork(t, tablet).Work.Studio; v.Incoming != nil || !reflect.DeepEqual(v.Canvas.Graph, g) || v.Canvas.Submitted || v.Canvas.Version == again.Version {
		t.Fatal("not a separate copy")
	}
	next.mu.Lock()
	defer next.mu.Unlock()
	if len(next.director.Tasks) != 0 {
		t.Fatal("copy ran a job")
	}
}

func TestCanvasExecutionReceipt(t *testing.T) {
	for _, trusted := range []bool{true, false} {
		m := workspaceModel(t)
		var c link.Client
		if trusted {
			c = trustedPair(t, m, true)
		} else {
			c = grantWork(t, m, true)
		}
		var g workflow.Canvas
		g.Add("md")
		g.Nodes[0].Text = "A private brief"
		if err := sendGraph(t, c, "", g); err != nil {
			t.Fatal(err)
		}
		v := fetchWork(t, c).Work.Studio
		op := link.Operation{Mode: "canvas-run", Target: v.Canvas.Version}
		cmd := studioCommand(t, c, op)
		if err := c.Send(t.Context(), cmd); err != nil {
			t.Fatal(err)
		}
		if err := c.Send(t.Context(), cmd); err == nil {
			t.Fatal("replayed ticket")
		}
		finishedPlan(t, m)
		if err := c.Send(t.Context(), studioCommand(t, c, op)); err == nil {
			t.Fatal("replayed version")
		}
		v = fetchWork(t, c).Work.Studio
		var content bytes.Buffer
		if !v.Canvas.Submitted || len(v.Items) != 1 || c.FetchOutput(t.Context(), v.Items[0], &content, nil) != nil || content.String() != g.Nodes[0].Text {
			t.Fatal("delivery failed", v)
		}
	}
}

func TestCanvasBoundaries(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	var g workflow.Canvas
	for range 6 {
		g.Add("md")
	}
	for i := range g.Nodes {
		g.Nodes[i].Text = strings.Repeat("word ", 1400)
	}
	if err := sendGraph(t, phone, "", g); err != nil {
		t.Fatal("large graph", err)
	}
	v := fetchWork(t, phone).Work.Studio.Canvas
	if !reflect.DeepEqual(v.Graph, g) {
		t.Fatal("truncated")
	}
	t.Setenv("WOODY_TEST_API_KEY", "secret-test-value-123456")
	g.Nodes[0].Text = "leaked secret-test-value-123456"
	if err := sendGraph(t, phone, v.Version, g); err == nil {
		t.Fatal("accepted credential")
	}
	g.Nodes[0].Text = "safe"
	g.Nodes[0].Tool = "shot"
	g.Nodes[0].Frame = strings.Repeat("B", 26)
	if err := sendGraph(t, phone, v.Version, g); err == nil {
		t.Fatal("unknown image")
	}
	b, _ := json.Marshal(fetchWork(t, phone).Work.Studio.Canvas)
	if bytes.Contains(b, []byte("secret-test-value")) {
		t.Fatal("credential projected")
	}
}

func TestCanvasImageHandoff(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	pad := trustedPair(t, m, true)
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 128, 128))); err != nil {
		t.Fatal(err)
	}
	ref, err := workflow.ImportReference(dir, buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := ref.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	dev := m.sharing.host.Devices()[0]
	m.openCreative("")
	m.creative.model[0] = "sdxl.safetensors"
	d := &m.director
	d.addNode("shot", "晨光")
	d.sample[0].reference = ref
	local, frames, err := m.desktopCanvas()
	if err == nil {
		m.transferCanvas(canvasTransfer{device: dev, local: local, frames: frames})
	}
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.creative.cancel == nil })
	v := fetchWork(t, phone).Work.Studio
	if len(v.Items) != 1 || len(v.Canvas.Graph.Nodes) != 1 || v.Canvas.Graph.Nodes[0].Frame != v.Items[0].ID {
		t.Fatal("image was not shared")
	}
	data, _ := json.Marshal(v)
	if bytes.Contains(data, []byte(ref.Name)) {
		t.Fatal("host file name escaped")
	}
	if err := phone.Send(t.Context(), studioCommand(t, phone, link.Operation{Mode: "canvas-share", Target: v.Canvas.Version, Peer: v.CanvasPeers[0].ID})); err != nil {
		t.Fatal(err)
	}
	other := fetchWork(t, pad).Work.Studio
	if len(other.Items) != 0 || other.Incoming == nil || other.Incoming.Graph.Nodes[0].Frame == v.Items[0].ID {
		t.Fatal("pending copy leaked image access")
	}
	var got bytes.Buffer
	if pad.FetchOutput(t.Context(), v.Items[0], &got, nil) == nil {
		t.Fatal("sender grant visible before acceptance")
	}
	if err := pad.Send(t.Context(), studioCommand(t, pad, link.Operation{Mode: "canvas-accept", Target: other.Incoming.ID})); err != nil {
		t.Fatal(err)
	}
	next := fetchWork(t, pad).Work.Studio
	if len(next.Items) != 1 || next.Items[0].ID == v.Items[0].ID || next.Canvas.Graph.Nodes[0].Frame != next.Items[0].ID {
		t.Fatal("image was not remapped")
	}
	got.Reset()
	if err := pad.FetchOutput(t.Context(), next.Items[0], &got, nil); err != nil || !bytes.Equal(got.Bytes(), raw) {
		t.Fatal("image contents changed", err)
	}
}
