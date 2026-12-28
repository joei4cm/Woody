package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestMaterialPublication(t *testing.T) {
	m := workspaceModel(t)
	first := trustedPair(t, m, true)
	peer := trustedPair(t, m, true)
	reader := grantWork(t, m, false)
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	name := "Woody-20261222-070000-ABCDEF234567.mp4"
	data := bytes.Repeat([]byte{12}, link.OutputBlock+17)
	if err = dir.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	s := m.studioFor(m.sharing.host.Devices()[0])
	err = s.add(name, describeStudio(data), "")
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	current := fetchWork(t, first).Work.Studio
	if !current.MaterialSupport || len(current.Items) != 1 || len(fetchWork(t, peer).Work.Studio.Materials) != 0 {
		t.Fatal("inbox is not a publication", current)
	}
	private := current.Items[0]
	op := link.Operation{Mode: "material-share", Target: private.ID}
	if err = peer.Send(t.Context(), studioCommand(t, peer, op)); err == nil {
		t.Fatal("shared another grant's item", err)
	}
	if err = first.Send(t.Context(), studioCommand(t, first, op)); err != nil {
		t.Fatal(err)
	}
	other := fetchWork(t, peer).Work.Studio
	b, _ := json.Marshal(other)
	if len(other.Materials) != 1 || len(other.Items) != 0 || bytes.Contains(b, []byte(private.ID)) || bytes.Contains(b, []byte(name)) {
		t.Fatal("private handle or filename disclosed", string(b))
	}
	shared := other.Materials[0]
	var buf bytes.Buffer
	if err = reader.FetchOutput(t.Context(), shared, &buf, nil); !errors.Is(err, link.ErrAccess) {
		t.Fatal("read-only leak", err)
	}
	m.CloseSharing()
	next := NewModel(filepath.Join(filepath.Dir(m.appearancePath), "providers.json"))
	t.Cleanup(next.CloseSharing)
	if err = next.StartHost(t.Context()); err != nil {
		t.Fatal(err)
	}
	if view := fetchWork(t, peer).Work.Studio; len(view.Materials) != 1 || view.Materials[0] != shared {
		t.Fatal("missing persistent handles", view)
	}
	if err = peer.FetchOutput(t.Context(), shared, &buf, nil); err != nil || !bytes.Equal(buf.Bytes(), data) {
		t.Fatal(err)
	}
	buf.Reset()
	cmd := studioCommand(t, first, link.Operation{Mode: "material-remove", Target: shared.ID})
	err = peer.FetchOutput(t.Context(), shared, &buf, func(n int) {
		if n == link.OutputBlock {
			if e := first.Send(t.Context(), cmd); e != nil {
				t.Fatal(e)
			}
		}
	})
	if !errors.Is(err, link.ErrConflict) || buf.Len() != link.OutputBlock {
		t.Fatal("stale handle survived withdrawal", err, buf.Len())
	}
	if _, err = dir.Lstat(name); err != nil {
		t.Fatal("source removed", err)
	}
	if err = first.FetchOutput(t.Context(), private, &buf, nil); err != nil {
		t.Fatal("private handle lost", err)
	}
}
func TestMaterialDesktop(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	scene := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#eff5eb")).Children(func() { ui.Image(c, assets.Scenes[1].Art).Fill().Fit(ui.Cover) })
	}, 900, 510)
	var buf bytes.Buffer
	if err := png.Encode(&buf, scene.Image()); err != nil {
		t.Fatal(err)
	}
	pngFile, err := workflow.ImportReference(dir, buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := pngFile.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.publishMaterial(materialEntry("Woody-20261222-070000-ABCDEF234567.mp4", bytes.Repeat([]byte{21}, 1024104))); err != nil {
		t.Fatal(err)
	}
	if err = m.publishMaterial(materialEntry(pngFile.Name, raw)); err != nil {
		t.Fatal(err)
	}
	item := m.materialLibrary().entries[0].Output
	if err = m.publishMaterial(materialEntry(pngFile.Name, raw)); err == nil {
		t.Fatal("duplicate pin")
	}
	m.openCreative("")
	m.creative.mode = directorMode
	m.creative.scanned = true
	d := &m.director
	d.addNode("shot", "夜航 · 海面上的第一束光")
	d.addNode("video", "")
	d.Clips[0].Source = 0
	d.selectNode(0)
	tt := ui.NewTester(m.View, 1280, 840)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	tap := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
	}
	frame()
	tap("组件库")
	tap("共享素材")
	tap("PNG  ·  " + item.Created.Local().Format("01-02 15:04") + "  ·  " + item.ID[:4])
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !d.album.Pending })
	frame()
	testui.Capture(t, tt, "materials-desktop")
	tap("设为参考图")
	if !d.paintMask || d.sample[0].reference != pngFile || d.sample[0].refPreview == nil {
		t.Fatal("frame not set", d.album.Note, tt.Texts())
	}
	s := deviceStudio{album: m.materialLibrary()}
	if s.lookup(item.ID).Name != "" {
		t.Fatal("album leaked into private inbox")
	}
	if ref, ok := s.canvasReference(item.ID); !ok || ref != pngFile {
		t.Fatal("not reusable")
	}
	if m.unpublishMaterial(item.ID) != nil {
		t.Fatal("remove")
	}
	if _, ok := s.canvasReference(item.ID); ok {
		t.Fatal("stale material")
	}
	if validMaterials([]studioEntry{{Output: item, Name: strings.Repeat("../", 3) + pngFile.Name, Blocks: describeStudio(raw).blocks}}) {
		t.Fatal("path accepted")
	}
}
