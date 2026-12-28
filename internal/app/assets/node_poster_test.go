package assets

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestPosterAuthorization(t *testing.T) {
	var p NodePosters
	ctx, old := p.Start(42, "original")
	if _, other := p.Start(43, "other"); other != nil {
		t.Fatal("parallel decoders")
	}
	p.Limit(map[int]string{42: "new"})
	if ctx.Err() == nil {
		t.Fatal("revocation did not cancel")
	}
	_, req := p.Start(42, "new")
	img := new(ui.Bitmap)
	p.Finish(old, img, true)
	if p.Picture(42, "original") != nil {
		t.Fatal("late completion populated revoked image")
	}
	p.Finish(req, img, true)
	if p.Picture(42, "new") != img {
		t.Fatal("fresh image discarded")
	}
	p.Limit(nil)
	if p.Picture(42, "new") != nil {
		t.Fatal("image survived loss of grant")
	}
}
