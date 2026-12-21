package workflow

import (
	"bytes"
	"encoding/hex"
	"os"
	"testing"
)

func TestMediaAdmission(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	wave, _ := hex.DecodeString("524946462600000057415645666d74201000000001000100401f0000803e00000200100064617461020000000000")
	video := []byte("\x00\x00\x00\x0cftypisom\x00\x00\x00\x09moovx\x00\x00\x00\x09mdaty")
	for mime, b := range map[string][]byte{"audio/wav": wave, "video/mp4": video} {
		name, stored, err := ImportMedia(dir, mime, b)
		if err != nil || !MediaName(name) || !bytes.Equal(stored, b) {
			t.Fatal(mime, err)
		}
		for _, bad := range [][]byte{b[:len(b)-1], nil, []byte("<svg/>")} {
			if _, _, err := ImportMedia(dir, mime, bad); err == nil {
				t.Fatal("accepted truncated or invalid", mime)
			}
		}
	}
	for _, mime := range []string{"image/webp", "image/jpeg", "image/png", "image/svg+xml", "text/html"} {
		if _, _, err := ImportMedia(dir, mime, wave); err == nil {
			t.Fatal("accepted wrong content", mime)
		}
	}
	if MediaName("../Woody-20261222-070000-ABCDEF234567.png") || MediaName("Woody-20261222-070000-ABCDEF234567.md") {
		t.Fatal("unsafe media reference")
	}
	if names, err := Recent(dir); err != nil || len(names) != 2 {
		t.Fatal(names, err)
	}
}
