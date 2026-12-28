package assets

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// NodePosters holds at most one image per authorized node. Requesting an
// image is separate from drawing it. Only a visible card can start work and
// there is a single decoder per board. No playback loop runs on the canvas.
type NodePosters struct {
	items   map[int]posterItem
	pending *PosterLoad
}
type posterItem struct {
	digest  string
	picture *ui.Bitmap
}
type PosterLoad struct {
	id     int
	digest string
	cancel context.CancelFunc
}

// Limit can be called when authorization changes, even between UI frames.
// A stale decoder cannot repopulate a removed image.
func (s *NodePosters) Limit(current map[int]string) {
	for id, p := range s.items {
		if current[id] != p.digest {
			delete(s.items, id)
		}
	}
	if p := s.pending; p != nil && current[p.id] != p.digest {
		s.Pause()
	}
}
func (s *NodePosters) Pause() {
	if s.pending != nil {
		s.pending.cancel()
		s.pending = nil
	}
}
func (s *NodePosters) Picture(id int, digest string) *ui.Bitmap {
	if p, ok := s.items[id]; ok && p.digest == digest {
		return p.picture
	}
	return nil
}
func (s *NodePosters) Start(id int, digest string) (context.Context, *PosterLoad) {
	if digest == "" || s.pending != nil || s.items[id].digest == digest {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	s.pending = &PosterLoad{id: id, digest: digest, cancel: cancel}
	return ctx, s.pending
}
func (s *NodePosters) Finish(load *PosterLoad, img *ui.Bitmap, current bool) {
	if load == nil || s.pending != load {
		return
	}
	s.Pause()
	if !current {
		return
	}
	if s.items == nil {
		s.items = map[int]posterItem{}
	}
	// Remember failed reads for this revision, avoiding decoder retry loops.
	s.items[load.id] = posterItem{load.digest, img}
}
func PosterBitmap(data []byte) *ui.Bitmap {
	img, err := workflow.DecodePoster(data)
	if err != nil {
		return nil
	}
	return ui.NewBitmap(img)
}

var posterOpen = Icon("show")
var posterPlay = Icon("play")

// Keep the card as the gesture surface. Only the trailing control opens
// the inspector; in overview or wire mode the entire card remains a target.
func NodePoster(c *ui.Context, img *ui.Bitmap, num int, name string, video, touch, canOpen bool, w, h float32) bool {
	size, inset := float32(28), float32(9)
	if touch {
		size, inset = 44, 21
	}
	compact := w < 116 || h < 68
	clicked := false
	layer := ui.Box(c).Absolute().Left(2).Top(2).Right(2).Bottom(2).Radius(7).Clip().Background(ui.Hex("#182725"))
	Enter(c, layer).Children(func() {
		fit := ui.Cover
		// Preserve the full composition of square, vertical and panoramic shots.
		if x, y := img.Size(); x*3 < y*5 || x > y*2 {
			fit = ui.Contain
		}
		ui.Image(c, img).Fill().Fit(fit)
		numText := fmt.Sprintf("%02d", num)
		title := numText
		if !compact {
			title += "  " + name
		}
		ink := ui.Hex("#ffffff")
		bg := ui.RGBA(7, 19, 22, .74)
		if c.Preferences().HighContrast || c.Preferences().ReduceTransparency {
			bg = ui.Hex("#081515")
		}
		badge := ui.Row(c).Absolute().Left(4).Top(4).AlignItems(ui.Center).Gap(3).Height(21).Padding(0, 6).Radius(6).Background(bg).MaxWidth(w - 14)
		badge.Children(func() {
			if video && w >= 66 && (compact || !canOpen) {
				Inline(c, posterPlay).TextColor(ink)
			}
			ui.Text(c, title).FontFeatures("tnum").FontSize(12).FontWeight(600).TextColor(ink).SingleLine().Shrink(1)
		})
		if !compact && canOpen {
			tip := locale.T(c, "节点结果") + " · " + numText
			b := Control(c).Label(tip).Tooltip(tip).Absolute().Right(inset).Bottom(0).Size(size, size).Center().Radius(7)
			b.Children(func() {
				edge := float32(24)
				if touch {
					edge = 30
				}
				ui.Box(c).Center().Size(edge, edge).Radius(edge / 2).Background(bg).Children(func() {
					ic := posterOpen
					if video {
						ic = posterPlay
					}
					PressIcon(c, b, ic).TextColor(ink)
				})
			})
			clicked = b.Clicked()
		}
	})
	return clicked
}
