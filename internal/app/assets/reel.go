package assets

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// Reel holds only the sampled pixels, never a local path or a decoder.
type Reel []ui.ImageSource

func DecodeReel(data []byte) (Reel, error) {
	if len(data) > 1500<<10 {
		return nil, workflow.ErrOutput
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 1920 || cfg.Height != 900 {
		return nil, workflow.ErrOutput
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, workflow.ErrOutput
	}
	sheet, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return nil, workflow.ErrOutput
	}
	frames := make(Reel, 30)
	for i := range frames {
		x, y := i%6*320, i/6*180
		frames[i] = ui.NewBitmap(sheet.SubImage(image.Rect(x, y, x+320, y+180)))
	}
	return frames, nil
}

// Both sides use one normalized playhead. Previews play once at 8 samples/s,
// irrespective of the original frame rate. No timers run while paused.
type ReelPlayer struct {
	pos  float64
	next time.Time
}

var reelPlay = Icon("play")

func (p *ReelPlayer) Stop() { p.next = time.Time{} }
func (p *ReelPlayer) At(frames Reel, fallback ui.ImageSource) ui.ImageSource {
	if len(frames) == 0 {
		return fallback
	}
	return frames[min(len(frames)-1, int(p.pos))]
}
func (p *ReelPlayer) Controls(c *ui.Context, touch bool) {
	const tick = time.Second / 8
	now := c.Now()
	if !c.WindowActive() {
		p.Stop()
	}
	if !p.next.IsZero() && !now.Before(p.next) {
		p.pos += 1 + float64((now.Sub(p.next))/tick)
		if p.pos >= 29 {
			p.pos = 29
			p.Stop()
		} else {
			p.next = now.Add(tick)
		}
	}
	h := float32(32)
	if touch {
		h = 44
	}
	t := c.Theme()
	row := ui.Row(c).Height(h).Gap(8).AlignItems(ui.Center)
	row.Children(func() {
		key := "播放预览"
		if !p.next.IsZero() {
			key = "暂停预览"
		}
		label := locale.T(c, key)
		b := Control(c).Size(h, h).Label(label).Tooltip(label).Radius(8).Center().Background(t.Accent.Alpha(.1))
		b.Children(func() {
			if p.next.IsZero() {
				PressIcon(c, b, reelPlay).TextColor(t.Accent)
				return
			}
			ui.Row(c).Gap(3).Children(func() {
				for range 2 {
					ui.Box(c).Size(3, 12).Radius(1).Background(t.Accent)
				}
			})
		})
		if b.Clicked() {
			if p.next.IsZero() {
				if p.pos >= 29 {
					p.pos = 0
				}
				p.next = now.Add(tick)
			} else {
				p.Stop()
			}
		}
		if row.Bounds().W >= 380 {
			ui.Text(c, locale.T(c, "分镜预览")).FontSize(12).TextColor(t.TextMuted).SingleLine().MaxWidth(152).Shrink(1)
		}
		ui.Column(c).Grow(1).Basis(0).Height(h).Justify(ui.Center).Children(func() {
			if ui.Slider(c, &p.pos, 0, 29).Step(1).Height(20).Label(locale.T(c, "分镜预览")).Changed() {
				p.Stop()
			}
		})
		ui.Text(c, fmt.Sprintf("%02d / 30", int(p.pos)+1)).SingleLine().FontSize(12).FontFeatures("tnum").TextColor(t.Text)
	})
	if !p.next.IsZero() {
		c.After(p.next.Sub(now))
	}
}
