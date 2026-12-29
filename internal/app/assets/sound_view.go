package assets

import (
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"math"
	"woody/internal/locale"
)

var speaker = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 9h4l5-5v16l-5-5H3z M16 9q3 3 0 6 M19 5q6 7 0 14"/></svg>`))
var mutedSpeaker = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 9h4l5-5v16l-5-5H3z M16 9l6 6 M22 9l-6 6"/></svg>`))

func (s *soundMix) control(c *ui.Context, h float32) {
	label, icon := "静音", speaker
	if s.muted {
		label, icon = "取消静音", mutedSpeaker
	}
	title := locale.T(c, label)
	b := Control(c).Size(h, h).Center().Label(title).Tooltip(title).Radius(7)
	fg := monitorInk
	if s.muted {
		fg = monitorDim
	}
	if b.Hovered() || b.Pressed() {
		b.Background(monitorSoft)
	}
	b.Children(func() { PressIcon(c, b, icon).TextColor(fg) })
	if b.Clicked() {
		s.muted = !s.muted
		s.reset()
	}
}
func (s *soundMix) waveform(c *ui.Context, pos float64) {
	if s.muted {
		return
	}

	var msg string
	switch {
	case s.output != nil && audio.Err() != nil:
		msg = "音频输出不可用"
	case !s.active.covers(min(s.total-1, int(pos*float64(s.total)))):
		msg = "正在准备音轨"
	case s.active.partial:
		msg = "部分音轨不可用"
	}
	if msg != "" {
		ui.Text(c, locale.T(c, msg)).FontSize(12).SingleLine().TextColor(monitorDim)
		return
	}
	block, total := s.active, s.total
	ui.Box(c).Height(18).Radius(4).Background(monitorMint.Alpha(.05)).Draw(func(p *ui.Painter, r ui.Rect) {
		bars := max(1, int(r.W/3))
		scale := r.W / float32(total)
		for i := 0; i < bars; i++ {
			lo, hi := max(block.start, i*total/bars), min(block.end(), (i+1)*total/bars)
			if lo >= hi {
				continue
			}
			var peak float64
			for j := lo; j < hi; j += max(1, (hi-lo)/80) {
				peak = max(peak, math.Abs(float64(block.samples[j-block.start])))
			}
			h := max(float32(1), float32(math.Sqrt(peak))*r.H)
			color := monitorMint.Alpha(.42)
			if float64(lo) < pos*float64(total) {
				color = monitorMint
			}
			p.Fill(ui.Rect{X: r.X + float32(lo)*scale, Y: r.Y + (r.H-h)/2, W: 2, H: h}, color, 1)
		}
	})
}
