package assets

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestLauncherMarks(t *testing.T) {
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	type config struct {
		Icon    string
		Android struct{ AdaptiveIcon struct{ Foreground string } }
	}
	load := func(dir string) (config, []byte) {
		t.Helper()
		var c config
		if err := json.Unmarshal(read(filepath.Join(dir, "mygo.json")), &c); err != nil {
			t.Fatal(err)
		}
		return c, read(filepath.Join(dir, c.Icon))
	}
	decode := func(data []byte, size int) image.Image {
		t.Helper()
		im, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if im.Bounds() != image.Rect(0, 0, size, size) {
			t.Fatalf("unexpected icon bounds %v", im.Bounds())
		}
		if _, _, _, alpha := im.At(size/2, size/2).RGBA(); alpha == 0 {
			t.Fatal("empty center")
		}
		return im
	}
	root := filepath.Join("..", "..", "..")
	client, pony := load(root)
	_, sheriff := load(filepath.Join(root, "cmd", "woody-ui"))
	if bytes.Equal(pony, sheriff) {
		t.Fatal("Bullseye and Woody share a launcher icon")
	}
	decode(pony, 1024)
	decode(sheriff, 1024)
	decode(TrayIcon, 96)

	// Android masks may crop anything outside the central 66 dp of 108 dp.
	const size = 1024
	fg := decode(read(filepath.Join(root, client.Android.AdaptiveIcon.Foreground)), size)
	const radius = size * 33.0 / 108
	for y := range size {
		for x := range size {
			dx, dy := float64(x)+.5-size/2, float64(y)+.5-size/2
			if dx*dx+dy*dy <= radius*radius {
				continue
			}
			if _, _, _, alpha := fg.At(x, y).RGBA(); alpha > 0 {
				t.Fatalf("adaptive icon clipped at %d,%d", x, y)
			}
		}
	}
}
