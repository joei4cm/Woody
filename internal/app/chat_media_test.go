package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/runner"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func testMedia(t *testing.T) chatMedia {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 480, 270))
	for y := range 270 {
		for x := range 480 {
			img.SetRGBA(x, y, color.RGBA{uint8(38 + x/4), uint8(90 + y/2), 160, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	var a chatMedia
	a.accept([]runner.Media{{MIME: "image/jpeg", Data: b.Bytes()}}, 0)
	return a
}

func TestChatMedia(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.page = pageResearch
	m.newNotebook()
	n := m.research.current
	a := testMedia(t)
	text := a.store(t.Context(), m, "")
	files := a.publish(m, nil)
	a.discard()
	if text != "ACP · PNG" || !workflow.MediaName(files) {
		t.Fatal("image-only response missing", text, files)
	}
	n.turns = []exchange{{name: "Mika", question: "生成一张渐变色卡", answer: text, files: files}}
	tt := ui.NewTester(m.View, 1100, 800)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		img, _ := m.thumbnail(files)
		return img != nil
	})
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "woody-inline-media")
	clickSave(t, tt, "预览")
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.previews.viewer.full != nil
	})
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "图生视频")
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.creative.cancel == nil
	})
	if !m.creative.open || m.creative.mode != videoMode || m.creative.picture == nil {
		t.Fatal("image did not reach the canvas")
	}
	cancelled := testMedia(t)
	if cancelled.store(t.Context(), m, "caption") != "caption" {
		t.Fatal("caption lost")
	}
	cancelled.discard()
	m.loadOutputs()
	if len(m.creative.files) != 1 || m.creative.files[0] != files {
		t.Fatal("aborted media retained")
	}
}

func TestChatMediaGrant(t *testing.T) {
	m := workspaceModel(t)
	client := grantWork(t, m, true)
	other := grantWork(t, m, true)
	a := testMedia(t)
	text := a.store(t.Context(), m, "Here")
	m.mu.Lock()
	d := m.sharing.host.Devices()[0]
	files := a.publish(m, d)
	m.thread().turns = []turn{{Question: "image", Answer: text, Files: files}}
	m.mu.Unlock()
	a.discard()
	v := fetchWork(t, client).Work
	second := fetchWork(t, other).Work
	if len(v.Studio.Items) != 1 || len(v.Messages) != 2 || v.Messages[1].Media != v.Studio.Items[0].ID {
		t.Fatal("missing chat delivery", v.Messages, v.Studio)
	}
	if len(second.Studio.Items) != 0 || second.Messages[1].Media != "" {
		t.Fatal("unrelated grant saw delivery")
	}
	raw, _ := json.Marshal(v.Messages)
	if strings.Contains(string(raw), files) {
		t.Fatal("exposed host filename")
	}
	item := v.Studio.Items[0]
	m.mu.Lock()
	input := m.grantedInput(d, item.ID)
	foreign := m.grantedInput(m.sharing.host.Devices()[1], item.ID)
	m.mu.Unlock()
	if input == nil || input.name != files || input.digest != item.Digest || foreign != nil {
		t.Fatal("invalid or cross-grant input")
	}
	var out bytes.Buffer
	if err := client.FetchOutput(t.Context(), item, &out, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(&out); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	m.creative.deleting = files
	m.removeOutput(files)
	m.mu.Unlock()
	if err := client.FetchOutput(t.Context(), item, &out, nil); !errors.Is(err, link.ErrConflict) {
		t.Fatal("delivery remained readable", err)
	}
}
