package computer

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
	"time"
)

func TestComputerBoundaries(t *testing.T) {
	f := Frame{Width: 10, Height: 15, Stamp: "stale", At: time.Now().Add(-3 * time.Minute)}
	for _, raw := range []string{
		`{"kind":"click","x":10,"y":1,"reason":"outside"}`,
		`{"kind":"down","x":1,"y":-1,"reason":"outside"}`,
		`{"kind":"click","reason":"missing"}`,
		`{"kind":"type","text":"ok\r","reason":"enter"}`,
		`{"kind":"type","text":"ok\t","reason":"tab"}`,
		`{"kind":"type","text":"abc","shell":"run","reason":"unknown"}`,
		`{"kind":"type","text":"abc","x":0,"reason":"extra"}`,
		`{"kind":"done","reason":"done"} {}`,
		`{"kind":"key","text":"Enter","reason":"submit"}`,
	} {
		if _, err := Parse(raw, f); err == nil {
			t.Error(raw)
		}
	}
	a, err := Parse(`{"kind":"click","x":0,"y":14,"reason":"select"}`, f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = (Native{}).Apply(t.Context(), f, a); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
}

func TestGrantBoundaries(t *testing.T) {
	f := Frame{Width: 128, Height: 64, Stamp: "one"}
	img := image.NewRGBA(image.Rect(0, 0, f.Width, f.Height))
	var b bytes.Buffer
	jpeg.Encode(&b, img, nil)
	f.JPEG = b.Bytes()
	g, err := Scope(f, []Target{{30, 20}, {70, 22}})
	if err != nil {
		t.Fatal(err)
	}
	click, _ := Parse(`{"kind":"click","x":30,"y":20,"reason":"target"}`, f)
	other, _ := Parse(`{"kind":"click","x":31,"y":20,"reason":"wrong"}`, f)
	if g.Consume(other, f) || !g.Consume(click, f) || g.Consume(click, f) {
		t.Fatal("target reused")
	}
	img.Set(70, 22, color.White)
	b.Reset()
	jpeg.Encode(&b, img, nil)
	f.JPEG = b.Bytes()
	f.Stamp = "two"
	click, _ = Parse(`{"kind":"click","x":70,"y":22,"reason":"changed"}`, f)
	if !g.Advance(f) || g.Consume(click, f) || g.Advance(f) {
		t.Fatal("stale grant")
	}
}
