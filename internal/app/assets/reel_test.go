package assets

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestReelBoundaries(t *testing.T) {
	atlas := image.NewRGBA(image.Rect(0, 0, 1920, 900))
	draw.Draw(atlas, image.Rect(1600, 720, 1920, 900), image.NewUniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := jpeg.Encode(&data, atlas, nil); err != nil {
		t.Fatal(err)
	}
	frames, err := DecodeReel(data.Bytes())
	if err != nil || len(frames) != 30 {
		t.Fatal(err)
	}
	if _, err := DecodeReel(data.Bytes()[:50]); err == nil {
		t.Fatal("truncated atlas")
	}
	tt := ui.NewTester(func(c *ui.Context) { ui.Image(c, frames[29]).Fill() }, 320, 180)
	tt.Frame()
	r, g, _, _ := tt.Image().At(20, 10).RGBA()
	if r < 50000 || g > 10000 {
		t.Fatal("wrong crop", r, g)
	}
}
