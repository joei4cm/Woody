package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/workflow"
)

func TestCreativeRoutingRequiresReview(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	d := &m.creative
	d.installMediaLibrary(workflow.Library{Models: []string{"xl.safetensors", "svd.safetensors"}}, nil)
	m.routeCreative("silver pines", false)
	if !d.open || d.mode != imageMode || d.text != "silver pines" || d.cancel != nil || d.selected != "" {
		t.Fatal("image prompt should open for review without submitting")
	}
	m.routeCreative("sunset", false)
	if d.text != "silver pines" || d.incoming != "sunset" {
		t.Fatal("routing replaced an existing draft")
	}
	tt := ui.NewTester(m.View, 1100, 760)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	clickSave(t, tt, "切换草稿")
	if d.text != "sunset" || d.incoming != "silver pines" || d.cancel != nil {
		t.Fatal("switching prompts must preserve the previous draft")
	}
	m.routeCreative("", true)
	if d.mode != videoMode || d.frame != nil || d.cancel != nil || d.selected != "" {
		t.Fatal("animation should wait for a PNG and explicit generation")
	}
}

func TestCreativeRouteByCapability(t *testing.T) {
	const image = "xl.safetensors"
	const video = "svd_xt.safetensors"
	const textOnly = "wan2.1_t2v_1.3b_fp16.safetensors"
	lib := workflow.Library{Models: []string{image, video, textOnly, "flux.safetensors", "../bad.safetensors"}}
	d := creativeSpace{mode: imageMode}
	d.installMediaLibrary(lib, nil)
	if d.mediaModel(workflow.ModelsFor(d.models, false)) != image || d.model[0] != "" {
		t.Fatal("expected an inferred image choice independent of the director")
	}
	d.mode = videoMode
	d.chooseMedia(textOnly)
	d.chooseMedia(image)
	if d.mediaModel(workflow.ModelsFor(d.models, true)) != video || d.model[1] != "" {
		t.Fatal("frame animation accepted an incompatible model")
	}
	d.installMediaLibrary(lib, context.Canceled)
	if d.scanned || len(d.models) != 0 || d.mediaModel([]string{video}) != "" {
		t.Fatal("canceled scan exposed partial results")
	}
}

func TestCreativeAutoAndManualChoice(t *testing.T) {
	const base = "images/sd_xl_base_1.0.safetensors"
	const custom = "custom.safetensors"
	const svd = "svd.safetensors"
	lib := workflow.Library{Models: []string{custom, base, "svd_xt.safetensors", svd}}
	d := creativeSpace{mode: imageMode}
	d.installMediaLibrary(lib, nil)
	current := func() string { return d.mediaModel(workflow.ModelsFor(d.models, d.mode == videoMode)) }
	if current() != "" {
		t.Fatal("multiple candidates need a choice")
	}
	d.chooseMedia(autoMediaKey)
	if current() != base {
		t.Fatal("expected standard SDXL base")
	}
	d.chooseMedia(custom)
	d.installMediaLibrary(lib, nil)
	if current() != custom || d.model[0] != custom {
		t.Fatal("rescan lost manual choice")
	}
	d.chooseMedia(autoMediaKey)
	if current() != custom || d.model[0] != "" {
		t.Fatal("auto did not retain a compatible choice")
	}
	d.mode = videoMode
	d.chooseMedia(autoMediaKey)
	if current() != svd {
		t.Fatal("expected the shorter animation profile")
	}
	d.mode = imageMode
	if current() != custom {
		t.Fatal("video choice changed image routing")
	}
}

func TestCreativeRouteNoSilentReplacement(t *testing.T) {
	for _, manual := range []bool{false, true} {
		d := creativeSpace{mode: imageMode}
		d.installMediaLibrary(workflow.Library{Models: []string{"old.safetensors"}}, nil)
		if manual {
			d.chooseMedia("old.safetensors")
		}
		replacement := workflow.Library{Models: []string{"new.safetensors"}}
		d.installMediaLibrary(replacement, nil)
		d.installMediaLibrary(replacement, nil)
		if d.mediaModel(d.models) != "" || d.model[0] != "" {
			t.Fatal("missing choice silently replaced", manual)
		}
		d.chooseMedia(autoMediaKey)
		if d.mediaModel(d.models) != "new.safetensors" {
			t.Fatal("explicit reselection failed")
		}
	}
}
