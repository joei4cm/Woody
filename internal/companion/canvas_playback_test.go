package companion

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestPhonePlayback(t *testing.T) { phonePlayback(t, false) }
func TestPhoneSound(t *testing.T)    { phonePlayback(t, true) }
func phonePlayback(t *testing.T, sound bool) {
	m, h, v, _ := resultFixture()
	srv := resultServer(t, h, func(*link.Device, link.OutputRead) ([]byte, error) {
		t.Error("fetched original")
		return nil, link.ErrAccess
	})
	v.TrackSupport, v.KeyframeSupport = true, true
	var reads atomic.Int32
	strips := map[string][]byte{}
	s := &h.studio.canvas
	g := &s.editor.graph
	for i, n := range g.Nodes[2:4] {
		out := nodeArtifact(i+3, "mp4", []byte{byte(i)})
		v.NodeCache[n.ID] = link.NodeCache{Hit: true, Reason: "可复用", Results: []link.Output{out}}
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(ui.Hex("#eff5eb")).Children(func() { ui.Image(c, assets.Scenes[i].Art).Fill().Fit(ui.Cover) })
		}, 320, 180)
		src := tt.Image()
		sheet := image.NewRGBA(image.Rect(0, 0, 1920, 900))
		for j := range 30 {
			x, y := j%6*320, j/6*180
			draw.Draw(sheet, image.Rect(x, y, x+320, y+180), src, image.Point{}, draw.Src)
		}
		var b bytes.Buffer
		if err := jpeg.Encode(&b, sheet, nil); err != nil {
			t.Fatal(err)
		}
		strips[out.ID] = b.Bytes()
	}
	title, prefix := "静音预演", "playback"
	var audios atomic.Int32
	if sound {
		title, prefix = "音画预演", "sound"
		v.AudioPreview = true
		v.Materials = []link.Output{nodeArtifact(7, "wav", []byte("wav"))}
	}
	srv.PreviewNode = func(_ *link.Device, q link.OutputRead) (link.NodePreview, error) {
		if q.Audio != nil && sound && q.Audio.Valid() && !q.Motion && !q.Poster {
			if q.ID != v.Materials[0].ID && strips[q.ID] == nil {
				return link.NodePreview{}, link.ErrAccess
			}
			return link.NodePreview{Render: func(context.Context) ([]byte, error) {
				data := make([]byte, 4+2*q.Audio.Length)
				copy(data, "WPCM")
				for i := range q.Audio.Length {
					u := float64(i)
					binary.LittleEndian.PutUint16(data[4+i*2:], uint16(int16(12000*math.Sin(u/20)*math.Sin(u/1900)*math.Cos(u/1700))))
				}
				audios.Add(1)
				return data, nil
			}, Current: func() bool { return true }}, nil
		}
		if !q.Motion || q.Poster || strips[q.ID] == nil {
			return link.NodePreview{}, link.ErrAccess
		}
		return link.NodePreview{Render: func(context.Context) ([]byte, error) { reads.Add(1); return strips[q.ID], nil }, Current: func() bool { return true }}, nil
	}
	g.Nodes[2].Trim = workflow.Trim{Head: 120, Tail: 160}
	g.Nodes[3].Trim.Track = workflow.Track{Width: 34, Motion: workflow.Motion{Enabled: true, From: workflow.InsetPoint{X: 94, Y: 91}, To: workflow.InsetPoint{X: 6, Y: 3}}}
	if sound {
		g.Nodes[2].Trim.Track.Gain = 60
		g.Nodes[3].Trim.Track.Voice = workflow.Voice{ID: v.Materials[0].ID, Gain: 85, Start: 26, In: 10, Out: 10}
	}
	s.editor.inspect(g.Nodes[4].ID)
	tt := ui.NewTester(m.View, 390, 850)
	tt.SetLocale("zh-Hans")
	tt.SetWindowActive(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, Pointer: ui.PointerCoarse})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	tap := func(name string) {
		t.Helper()
		b, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || b.Disabled {
			t.Fatal(name, tt.Texts())
		}
		x, y := b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2
		tt.FingerDown(x, y)
		tt.FingerUp(x, y)
		frame()
	}
	frame()
	if reads.Load() != 0 {
		t.Fatal("fetched before opening")
	}
	tap(title)
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
		tt.Frame()
		if reads.Load() == 2 && !strings.Contains(strings.Join(tt.Texts(), " "), "抽帧中") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if reads.Load() != 2 || strings.Contains(strings.Join(tt.Texts(), " "), "缺少片段") {
		t.Fatal("missing sources", reads.Load(), tt.Texts())
	}
	waitSound := func() {
		t.Helper()
		for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
			frame()
			if !strings.Contains(strings.Join(tt.Texts(), " "), "正在准备音轨") {
				if strings.Contains(strings.Join(tt.Texts(), " "), "部分音轨不可用") {
					t.Fatal(tt.Texts())
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("audio timeout")
	}
	if sound {
		waitSound()
		if audios.Load() != 2 {
			t.Fatal("wrong sound requests", audios.Load())
		}
		slider, _ := tt.Access("播放头")
		p := slider.Bounds
		tt.FingerDown(p.X+p.W*.35, p.Y+10)
		tt.FingerUp(p.X+p.W*.35, p.Y+10)
		frame()
	} else {
		tap("播放预览")
		tt.Advance(time.Second / 5)
		frame()
		tap("暂停预览")
	}
	testui.Capture(t, tt, prefix+"-phone")
	tt.SetSize(1180, 850)
	frame()
	if _, ok := tt.Access("播放头"); !ok {
		// A new workspace shell may remount the inspector. Reopening is
		// explicit; never resume playback or fetch a video in the background.
		tap(title)
		for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
			tt.Frame()
			if !strings.Contains(strings.Join(tt.Texts(), " "), "抽帧中") {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	if sound {
		waitSound()
	}
	before := reads.Load()
	b, ok := tt.Access("播放头")
	if !ok {
		t.Fatal(tt.Texts())
	}
	x, y := b.Bounds.X+b.Bounds.W*.67, b.Bounds.Y+b.Bounds.H/2
	tt.FingerDown(x, y)
	tt.FingerUp(x, y)
	frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "关闭预演"); !ok {
		t.Fatal("expected wide review stage", tt.Texts())
	}
	testui.Capture(t, tt, prefix+"-tablet")
	if reads.Load() != before {
		t.Fatal("scrub refetched sources")
	}
	if !sound {
		tap("静音预演")
		v.TransitionSupport = true
		g.Nodes[3].Trim.Track = workflow.Track{}
		frame()
		tap("时间轴 · 04")
		tap("叠化")
		b, ok = tt.AccessByRole(ui.RoleSlider, "转场时长")
		if !ok {
			t.Fatal("missing duration", tt.Texts())
		}
		x, y = b.Bounds.X+b.Bounds.W*.72, b.Bounds.Y+b.Bounds.H/2
		tt.FingerDown(x, y)
		tt.FingerUp(x, y)
		frame()
		if tr := g.Nodes[3].Trim.Track.Transition; tr.Style != workflow.Dissolve || tr.Tenths < 12 {
			t.Fatal("touch duration", tr)
		}
		inspect := func() {
			t.Helper()
			tap("定位到转场")
			for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
				tt.Frame()
				if !strings.Contains(strings.Join(tt.Texts(), " "), "抽帧中") {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if text := strings.Join(tt.Texts(), " "); strings.Contains(text, "缺少片段") || strings.Contains(text, "抽帧中") || !strings.Contains(text, "播放预览") {
				t.Fatal(text)
			}
		}
		inspect()
		testui.Capture(t, tt, "transition-tablet")
		strip, ok := tt.Access("沿时间轴拖动")
		if !ok {
			t.Fatal("missing filmstrip")
		}
		x, y = strip.Bounds.X+strip.Bounds.W*.8, strip.Bounds.Y+20
		tt.FingerDown(x, y)
		tt.FingerUp(x, y)
		frame()
		if !strings.Contains(strings.Join(tt.Texts(), " "), "00:05.73") {
			t.Fatal("filmstrip seek", tt.Texts())
		}
		tap("关闭预演")
		if _, ok := tt.Access("沿时间轴拖动"); ok {
			t.Fatal("monitor did not close")
		}
		tt.SetSize(390, 900)
		frame()
		tap("时间轴 · 04")
		tap("左推")
		inspect()
		testui.Capture(t, tt, "transition-phone")
		tap("静音预演")
		tap("硬切")
		if g.Nodes[3].Trim.Track.Transition != (workflow.Transition{}) {
			t.Fatal("hard cut")
		}
	}
	g.Nodes[0].Text += " edit"
	if m.cutPreview(h, g).Source(g.Nodes[2].ID).Digest != "" {
		t.Fatal("obsolete shot remained visible")
	}
	h.view.Control = false
	if m.cutPreview(h, g).Source(g.Nodes[3].ID).Digest != "" {
		t.Fatal("revoked preview")
	}
}
