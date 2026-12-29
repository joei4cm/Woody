package assets

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

// The caller supplies current, grant-scoped handles on every paint. Loading
// starts only on an explicit click. Do not retain graph or device pointers.
type ReviewPair struct {
	Key  string
	Load func(context.Context, int) ([]byte, error)
}
type reviewState struct {
	key     string
	cancel  context.CancelFunc
	pending chan [2]Reel
	frames  [2]Reel
	split   float64
	player  ReelPlayer
	failed  bool
}

func (s *reviewState) close() {
	if s.cancel != nil {
		s.cancel()
	}
	*s = reviewState{}
}
func (s *reviewState) start(src ReviewPair) {
	s.close()
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	results := make(chan [2]Reel, 1)
	s.key, s.cancel, s.pending, s.split = src.Key, cancel, results, .5
	s.player.pos = 14
	go func() {
		defer cancel()
		var pair [2]Reel
		// Serialize both requests. Each host has a single preview decoder.
		for i := range pair {
			if ctx.Err() != nil {
				break
			}
			data, err := src.Load(ctx, i)
			if err != nil || ctx.Err() != nil {
				break
			}
			frames, err := DecodeReel(data)
			if err != nil {
				break
			}
			pair[i] = frames
		}
		results <- pair
	}()
}
func (s *reviewState) poll() {
	select {
	case pair := <-s.pending:
		s.pending = nil
		s.failed = len(pair[0]) != 30 || len(pair[1]) != 30
		if !s.failed {
			s.frames = pair
		}
	default:
	}
}

var dividerIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v18 M7 9l-3 3 3 3 M17 9l3 3-3 3"/></svg>`))

func (s *reviewState) compare(c *ui.Context, touch bool) {
	tr := func(k string) string { return locale.T(c, k) }
	if s.pending != nil {
		s.poll()
	}
	if s.pending != nil {
		ui.Row(c).Height(48).Gap(8).AlignItems(ui.Center).Children(func() {
			Activity(c, c.Theme().Accent)
			ui.Text(c, tr("抽帧中")).FontSize(12).TextColor(c.Theme().TextMuted)
		})
		c.After(60 * time.Millisecond)
		return
	}
	if s.failed {
		ui.Text(c, tr("无法对比，请检查素材和连接")).FontSize(12).TextColor(c.Theme().TextMuted)
		return
	}
	field := Control(c).Label(tr("拖动分隔线对比")).Tooltip(tr("拖动分隔线对比")).Background(monitorBase).Radius(9).Clip()
	w := max(1, field.Bounds().W)
	h := max(float32(100), min(float32(460), w*9/16))
	field.Height(h)
	if w <= 1 {
		c.After(time.Millisecond)
		return
	}
	px, _, over := field.PointerPosition()
	_, _, down := field.Dragged()
	if down || over && field.Clicked() {
		s.split = min(1, max(0, float64(px/w)))
	}
	split := float32(s.split) * w
	// Clip a full-size B image, keeping both subjects registered even at
	// the extreme ends. Both reels advance by normalized sample position.
	field.Children(func() {
		a, b := s.player.At(s.frames[0], nil), s.player.At(s.frames[1], nil)
		ui.Image(c, a).Fill().Fit(ui.Contain)
		ui.Box(c).Absolute().Top(0).Left(split).Size(w-split, h).Clip().Children(func() {
			ui.Box(c).Absolute().Top(0).Left(-split).Size(w, h).Background(monitorBase).Children(func() { ui.Image(c, b).Fill().Fit(ui.Contain) })
		})
		for i, name := range []string{"A", "B"} {
			if i == 0 && split < 36 || i == 1 && w-split < 36 {
				continue
			}
			badge := ui.Box(c).Absolute().Top(9).Size(25, 22).Center().Radius(6).Background(monitorBase.Alpha(.84))
			if i == 0 {
				badge.Left(9)
			} else {
				badge.Right(9)
			}
			badge.Children(func() { ui.Text(c, name).FontSize(12).FontWeight(650).TextColor(monitorInk) })
		}
		ui.Box(c).Absolute().Left(split-1).Top(0).Size(2, h).Background(monitorInk)
		ui.Box(c).Absolute().Left(max(0, min(w-28, split-14))).Top(h/2-14).Size(28, 28).Radius(14).Background(monitorInk).Center().Shadow(0, 1, 5, 0, monitorBase.Alpha(.26)).Children(func() { Symbol(c, dividerIcon).TextColor(monitorBase) })
	})
	before := s.player.pos
	s.player.Controls(c, touch)
	if before != s.player.pos {
		c.After(time.Millisecond)
	}
}
