package app

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/testui"
	"woody/internal/workflow"
)

type posterFrames map[string][]byte

func (posterFrames) Submit(_ context.Context, _, prompt string, frame []byte) (workflow.Job, error) {
	if len(frame) > 0 {
		return workflow.Job{ID: string(frame), Video: true}, nil
	}
	return workflow.Job{ID: prompt}, nil
}
func (p posterFrames) SubmitSample(ctx context.Context, model, prompt string, b []byte, _ workflow.Sampling, _ string) (workflow.Job, error) {
	return p.Submit(ctx, model, prompt, b)
}
func (p posterFrames) Result(_ context.Context, j workflow.Job) ([]byte, error) { return p[j.ID], nil }

func TestDesktopPosters(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	g := workflow.Canvas{Image: "sdxl.safetensors"}
	media := posterFrames{}
	enc, _ := exec.Command("ffmpeg", "-encoders").Output()
	_, probeErr := exec.LookPath("ffprobe")
	video := probeErr == nil && bytes.Contains(enc, []byte("libx264"))
	for i, text := range []string{"穿过松林的晨光", "帆船驶向薄雾中的远山"} {
		id := g.Add("shot")
		g.Node(id).Text = text
		scene := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(ui.Hex("#eff5eb")).Children(func() { ui.Image(c, assets.Scenes[i].Art).Fill().Fit(ui.Cover) })
		}, 480, 270)
		var buf bytes.Buffer
		if err := png.Encode(&buf, scene.Image()); err != nil {
			t.Fatal(err)
		}
		media[text] = buf.Bytes()
		if video {
			g.SetModel(g.Add("video"), "svd_xt.safetensors")
			name := filepath.Join(t.TempDir(), "clip.mp4")
			cmd := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-loop", "1", "-framerate", "6", "-f", "image2pipe", "-i", "pipe:0", "-frames:v", "25", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", name)
			cmd.Stdin = bytes.NewReader(buf.Bytes())
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			movie, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			media[buf.String()] = movie
		}
	}
	if video {
		g.Add("join")
	}
	q := liveFixture(t, m, g, 1)
	r, _, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	m.loadNodeCache()
	bindDeviceCache(&r, g, m.canvasScope(q.ID, ""))
	r.CacheOwner = m.boardOwner(q.ID)
	dir, err := m.outputRoot(true)
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	r.State, r.Created = workflow.Running, time.Now()
	if err := workflow.Run(t.Context(), dir, &r, media, func(workflow.Routine) error { return nil }); err != nil {
		t.Fatal(err)
	}
	r.State = workflow.Finished
	m.mu.Lock()
	saved := m.director.cache.Record(dir, r)
	m.bumpCache()
	m.openCreative("")
	m.creative.mode = directorMode
	m.creative.model[0] = g.Image
	m.creative.models = []string{g.Image, "svd_xt.safetensors"}
	m.creative.scanned = true
	err = m.switchBoard(q.ID, "")
	m.director.selectNode(0)
	m.mu.Unlock()
	if !saved || err != nil {
		t.Fatal("unable to open board", err)
	}
	entry := pullLive(t, phone, q).NodeCache[g.Nodes[0].ID]
	if entry.Hit || !entry.PreviousMatch {
		t.Fatal("unknown model revisions must be visible but never reusable", entry)
	}
	data, err := phone.FetchPoster(t.Context(), entry.Results[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workflow.DecodePoster(data); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(m.View, 1320, 920)
	tt.SetLocale("zh-Hans")
	tt.SetWindowActive(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	// Decode one visible card at a time. CI may be running several
	// FFmpeg integrations, so wait for actual publication, not a frame count.
	waitFor(t, func() bool {
		tt.Frame()
		m.mu.Lock()
		defer m.mu.Unlock()
		for i, n := range g.Nodes {
			if m.director.posters.Picture(n.ID, r.Steps[i].Digest) == nil {
				return false
			}
		}
		return true
	})
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "poster-desktop")
	clickSave(t, tt, "画布导航")
	tile, ok := tt.Access("点按定位，拖动平移")
	if !ok {
		t.Fatal("map unavailable")
	}
	previousSelection := m.director.selected
	// Two shots alone form a vertical stack. With video, the composite
	// sits at the right of the third column, between the two rows.
	tapX, tapY := tile.Bounds.X+tile.Bounds.W/2, tile.Bounds.Y+tile.Bounds.H-20
	want := ui.Point{Y: -(cardH + rowGap) / 2}
	if video {
		tapX, tapY = tile.Bounds.X+tile.Bounds.W-20, tile.Bounds.Y+tile.Bounds.H/2
		want = ui.Point{X: -(cardW + colGap)}
	}
	tt.Press(tapX, tapY)
	tt.Release(tapX, tapY)
	for range 4 {
		tt.Frame()
	}
	if m.director.selected != previousSelection || m.director.pan != want || !m.director.manualView {
		t.Fatalf("map navigation pan=%v want=%v selected=%d want=%d manual=%v", m.director.pan, want, m.director.selected, previousSelection, m.director.manualView)
	}
	testui.Capture(t, tt, "map-desktop")
	pan, zoom := m.director.pan, m.director.zoom
	clickSave(t, tt, "专注画布")
	tt.Frame()
	if !m.creative.canvasFocus || tt.HasText("组件库") || !m.director.mapOpen {
		t.Fatal("focus lost navigator")
	}
	testui.Capture(t, tt, "focus-desktop")
	clickSave(t, tt, "退出专注画布")
	tt.Frame()
	if m.creative.canvasFocus || m.director.pan != pan || m.director.zoom != zoom || m.director.selected != previousSelection {
		t.Fatal("view or selection lost")
	}
	clickSave(t, tt, "画布导航", "适应画布")

	if video {
		m.mu.Lock()
		m.director.selectNode(cutNode)
		m.director.Clips[1].Trim.Track = workflow.Track{Width: 36, Corner: 3}
		m.mu.Unlock()
		tt.Frame()
		tt.Frame()
		clickSave(t, tt, "静音预演")
		waitFor(t, func() bool {
			tt.Frame()
			return !strings.Contains(strings.Join(tt.Texts(), " "), "抽帧中")
		})
		if strings.Contains(strings.Join(tt.Texts(), " "), "缺少片段") {
			t.Fatal(tt.Texts())
		}
		clickSave(t, tt, "播放预览")
		tt.Advance(225 * time.Millisecond)
		tt.Frame()
		testui.Capture(t, tt, "playback-desktop")
		clickSave(t, tt, "暂停预览")
		desktopSound(t, m, tt, phone, dir)
		clickSave(t, tt, "静音预演")
		m.mu.Lock()
		m.director.Clips[1].Trim = workflow.Trim{}
		m.mu.Unlock()
		tt.Frame()
		tt.Frame()
		tt.SetSize(1350, 1120)
		tt.Frame()
		tt.Frame()
		clickSave(t, tt, "时间轴 · 04", "左推", "定位到转场")
		waitFor(t, func() bool {
			tt.Frame()
			return !strings.Contains(strings.Join(tt.Texts(), " "), "抽帧中")
		})
		if strings.Contains(strings.Join(tt.Texts(), " "), "缺少片段") {
			t.Fatal("outdated clip", tt.Texts())
		}
		testui.Capture(t, tt, "transition-desktop")
		clickSave(t, tt, "静音预演", "硬切")
		m.mu.Lock()
		clear := m.director.Clips[1].Trim.Track.Transition == (workflow.Transition{})
		m.mu.Unlock()
		if !clear {
			t.Fatal("transition not cleared")
		}
	}
	testui.Capture(t, tt, "returned-desktop")
	clickSave(t, tt, "节点结果 · 01")
	x := nodeResultsReady(t, m, tt)
	if x.node != g.Nodes[0].ID || x.preview.problem != "" {
		t.Fatal("wrong node or unavailable picture")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.director.proposal.Steps[0].Text = "edited input"
	m.preparePosters(false)
	remaining := m.director.posters.files
	if remaining[g.Nodes[0].ID].Digest != "" || remaining[g.Nodes[1].ID].Digest == "" || video && (remaining[g.Nodes[3].ID].Digest == "" || len(remaining) != 2) {
		t.Fatal("failed to invalidate changed node")
	}
}
