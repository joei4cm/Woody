package app

import (
	"bytes"
	"errors"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

var sceneCue = workflow.Cue{Name: "雾谷", Description: "远山层叠，苍绿松林，清晨柔和的散射光"}

func cueImage(t *testing.T, m *Model) (workflow.Reference, link.Output) {
	t.Helper()
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	scene := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#eff5eb")).Children(func() { ui.Image(c, assets.Scenes[0].Art).Fill().Fit(ui.Cover) })
	}, 900, 510)
	var buf bytes.Buffer
	if err = png.Encode(&buf, scene.Image()); err != nil {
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
	if err = m.publishMaterial(materialEntry(ref.Name, raw)); err != nil {
		t.Fatal(err)
	}
	return ref, m.materialLibrary().entries[0].Output
}
func TestReferenceCardGrants(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	peer := trustedPair(t, m, true)
	viewer := grantWork(t, m, false)
	m.mu.Lock()
	_, o := cueImage(t, m)
	m.mu.Unlock()
	r := link.ReferenceCard{ID: o.ID, Scene: true, Card: sceneCue}
	op := link.Operation{Mode: "material-card", Target: o.ID, Reference: &r}
	cmd := studioCommand(t, phone, op)
	if err := viewer.Send(t.Context(), cmd); !errors.Is(err, link.ErrAccess) {
		t.Fatal("viewer", err)
	}
	if err := phone.Send(t.Context(), cmd); err != nil {
		t.Fatal("phone", err)
	}
	v := fetchWork(t, peer).Work.Studio
	if !v.ReferenceSupport || len(v.References) != 1 || v.References[0].Card != sceneCue || !v.References[0].Valid() {
		t.Fatal(v.References)
	}
	original := v.References[0]
	if err := peer.Send(t.Context(), studioCommand(t, peer, op)); err == nil {
		t.Fatal("silently overwritten")
	}
	m.CloseSharing()
	next := NewModel(filepath.Join(filepath.Dir(m.appearancePath), "providers.json"))
	t.Cleanup(next.CloseSharing)
	a := next.materialLibrary()
	if got := a.references(); len(got) != 1 || got[0] != original {
		t.Fatal("lost on restart", got)
	}
	if next.editReference(original, true) != nil || next.editReference(r, false) != nil || next.editReference(original, true) == nil {
		t.Fatal("stale revoke")
	}
	bad := r
	bad.Scene = false
	bad.Card.Description = "sk-secret123456789"
	if next.editReference(bad, false) == nil {
		t.Fatal("secret allowed")
	}
	if next.unpublishMaterial(o.ID) != nil || len(a.references()) != 0 || next.editReference(r, false) == nil {
		t.Fatal("revoked reference revived")
	}
}
func TestReferenceCardDesktop(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	ref, o := cueImage(t, m)
	m.openCreative("")
	m.creative.mode = directorMode
	m.creative.models = []string{"sdxl.safetensors"}
	d := &m.director
	d.trigger = "now"
	d.addNode("shot", "岩壁上的足迹，薄雾渐散。")
	d.addNode("shot", "")
	d.proposal.Steps[1].Text = "镜头越过树梢，鸟群飞向山谷。"
	d.sample[0].Continuity.Scene = sceneCue
	m.setCanvasModel(m.creative.models[0])
	d.selectNode(0)
	tt := ui.NewTester(m.View, 1320, 920)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	tap := func(k string) {
		t.Helper()
		if err := tt.Click(k); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
	}
	frame()
	tap("场景卡")
	tap("参考资产")
	tap("PNG · " + o.ID[:4])
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !d.album.Pending })
	frame()
	tap("保存卡片")
	tap("确认")
	if len(m.materialLibrary().references()) != 1 {
		t.Fatal(tt.Texts())
	}
	tap("取消")
	d.selectNode(1)
	frame()
	tap("场景卡")
	tap("参考资产")
	tap("雾谷 · " + o.ID[:4])
	testui.Capture(t, tt, "reference-desktop")
	tap("应用参考图")
	r, err := m.compileRoutine(time.Now())
	if err != nil || len(r.Steps) != 2 || r.Steps[1].Reference != ref || r.Steps[1].Sampling.Continuity.Scene != sceneCue || !r.Steps[1].Sampling.UsesFrame() || r.Steps[0].Reference.Valid() {
		t.Fatal("missing bound card", err, tt.Texts())
	}
	api, err := r.Steps[1].Sampling.API(r.Image, r.Steps[1].Text, "")
	if err != nil || !strings.Contains(string(api), "VAEEncode") || !strings.Contains(string(api), sceneCue.Description) {
		t.Fatal("missing image input", err)
	}
	tap("场景卡")
	tap("参考资产")
	tap("雾谷 · " + o.ID[:4])
	tap("撤销共享卡片")
	tap("确认")
	if len(m.materialLibrary().references()) != 0 || d.sample[1].reference != ref {
		t.Fatal("bad withdrawal")
	}

	d.sample[1].Denoise = .75
	if d.undoReference(true) {
		t.Fatal("overwrote a newer brush edit")
	}
	d.sample[1].Denoise = .55
	tap("取消")
	tap("撤销编辑 · 应用参考图")
	if d.sample[1].UsesFrame() || d.sample[1].Continuity.Scene.Name != "" || d.sample[1].reference.Valid() {
		t.Fatal("undo failed")
	}
}
