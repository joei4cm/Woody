package workflow

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestPoster(t *testing.T) {
	d := versionRoot(t, t.TempDir())
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 200, 400))); err != nil {
		t.Fatal(err)
	}
	s := Step{Output: filename(".png"), Digest: digest(buf.Bytes())}
	if err := d.WriteFile(s.Output, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := Poster(t.Context(), d, s)
	if err != nil {
		t.Fatal(err)
	}
	img, err := DecodePoster(data)
	if err != nil || img.Bounds().Dx() != 72 || img.Bounds().Dy() != 144 {
		t.Fatal("expected scaled portrait", err)
	}
	s.Digest = digest([]byte("other"))
	if _, err := Poster(t.Context(), d, s); err != ErrOutput {
		t.Fatal("hash substitution")
	}
	buf.Reset()
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 257, 144)), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodePoster(buf.Bytes()); err != ErrOutput {
		t.Fatal("oversize reply")
	}
}
