package workflow

import (
	"bytes"
	"encoding/hex"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func versionRoot(t *testing.T, path string) *os.Root {
	t.Helper()
	dir, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dir.Close() })
	return dir
}

func versionPNG(t *testing.T, dir *os.Root) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	name, err := ImportInput(dir, buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func TestVersionsPersistAndBranch(t *testing.T) {
	path := t.TempDir()
	dir := versionRoot(t, path)
	first, second := versionPNG(t, dir), versionPNG(t, dir)
	third, fork := versionPNG(t, dir), versionPNG(t, dir)
	for _, pair := range [][2]string{{second, first}, {third, second}, {fork, first}} {
		if err := RecordParent(dir, pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	for _, pair := range [][2]string{{first, first}, {first, third}, {third, fork}, {first, "../" + second}, {filename(".png"), first}} {
		if err := RecordParent(dir, pair[0], pair[1]); err == nil {
			t.Fatal("accepted invalid parent record", pair)
		}
	}
	dir = versionRoot(t, path)
	if names, err := Recent(dir); err != nil || len(names) != 4 {
		t.Fatal(names, err)
	}
	check := func(want ...string) {
		t.Helper()
		got, err := Versions(dir, want[len(want)-1])
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("Versions = %v, %v, want %v", got, err, want)
		}
	}
	check(first)
	check(first, second, third)
	check(first, fork)
	if err := Remove(dir, second); err != nil {
		t.Fatal(err)
	}
	check(third)
	if _, err := Versions(dir, second); err == nil {
		t.Fatal("missing output")
	}
}

func TestVersionsRejectUnsafeMetadata(t *testing.T) {
	dir := versionRoot(t, t.TempDir())
	first, second := versionPNG(t, dir), versionPNG(t, dir)
	if err := RecordParent(dir, second, first); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(versionDir, first+".parent")
	for _, value := range []string{second, "../" + second, string(make([]byte, 129))} {
		if err := dir.WriteFile(record, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Versions(dir, second); err == nil {
			t.Fatal("accepted corrupt record")
		}
	}
}

func TestMediaLibraryRejectsSymlinks(t *testing.T) {
	dir := versionRoot(t, t.TempDir())
	first, second := versionPNG(t, dir), versionPNG(t, dir)
	link := filename(".png")
	if err := dir.Symlink(first, link); err != nil {
		t.Skip(err)
	}
	if _, _, err := Input(dir, link); err == nil {
		t.Fatal("accepted linked input")
	}
	if err := RecordParent(dir, second, link); err == nil {
		t.Fatal("accepted linked source")
	}
	if err := dir.Symlink(".", versionDir); err != nil {
		t.Fatal(err)
	}
	if err := RecordParent(dir, second, first); err == nil {
		t.Fatal("accepted linked directory")
	}
}

func TestImportAndRevalidateInput(t *testing.T) {
	dir := versionRoot(t, t.TempDir())
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	name, err := ImportInput(dir, photo.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	mime, data, err := Input(dir, name)
	if err != nil || mime != "image/png" || filepath.Ext(name) != ".png" {
		t.Fatal(name, mime, err)
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	wave, _ := hex.DecodeString("524946462600000057415645666d74201000000001000100401f0000803e00000200100064617461020000000000")
	audio, err := ImportInput(dir, wave)
	if err != nil {
		t.Fatal(err)
	}
	if mime, b, err := Input(dir, audio); err != nil || mime != "audio/wav" || !bytes.Equal(b, wave) {
		t.Fatal(mime, err)
	}
	for _, bad := range [][]byte{nil, []byte("<svg/>"), wave[:len(wave)-1], photo.Bytes()[:10], data[:len(data)-1]} {
		if _, err := ImportInput(dir, bad); err == nil {
			t.Fatal("invalid import")
		}
	}
	for _, bad := range [][]byte{wave, photo.Bytes(), data[:len(data)-1], make([]byte, maxInputBytes+1)} {
		if err := dir.WriteFile(name, bad, 0600); err != nil {
			t.Fatal(err)
		}
		if _, b, err := Input(dir, name); err == nil || b != nil {
			t.Fatal("accepted changed PNG")
		}
	}
	if err := dir.WriteFile(audio, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, b, err := Input(dir, audio); err == nil || b != nil {
		t.Fatal("accepted changed WAV")
	}
}
