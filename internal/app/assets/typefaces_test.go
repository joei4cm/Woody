package assets

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypeStacksAndTracking(t *testing.T) {
	var normal Typefaces
	compact, relaxed := Typefaces{Tracking: 1}, Typefaces{Tracking: 2}
	if normal.Mono() != FontMono || normal.Sans() != FontUI {
		t.Fatal("default stack changed")
	}
	for _, label := range []string{"Brainstorm", "Revisión"} {
		if compact.Spacing(label) != 0 || normal.Spacing(label) <= 0 || relaxed.Spacing(label) <= normal.Spacing(label) {
			t.Errorf("tracking %s", label)
		}
	}
	for _, label := range []string{"会話", "프로젝트", "تأكيد", "Open 项目"} {
		if relaxed.Spacing(label) != 0 {
			t.Errorf("tracking changed script %s", label)
		}
	}
	f := Typefaces{Latin: "Inter", Code: "JetBrains Mono", CJK: "苹方"}
	if !strings.HasPrefix(f.Sans(), "Inter, Lato, 苹方, ") || !strings.HasPrefix(f.Mono(), "JetBrains Mono, IBM Plex Mono, 苹方, ") || strings.Count(f.Mono(), "JetBrains Mono") != 1 {
		t.Fatal(f.Sans(), f.Mono())
	}
}

func TestTypeCacheVerification(t *testing.T) {
	data := []byte("example")
	face := optionalFont{digest: fmt.Sprintf("%x", sha256.Sum256(data))}
	if b, e := face.verified(bytes.NewReader(data)); e != nil || !bytes.Equal(b, data) {
		t.Fatal(e)
	}
	if _, e := face.verified(strings.NewReader("modified")); e == nil {
		t.Fatal("accepted modified font")
	}
	big := make([]byte, maxFontSize+1)
	face.digest = fmt.Sprintf("%x", sha256.Sum256(big))
	if _, e := face.verified(bytes.NewReader(big)); e == nil {
		t.Fatal("accepted oversized font")
	}

	path := filepath.Join(t.TempDir(), "appearance.json")
	var p TypePicker
	p.Load(path)
	if e := writeFontFile(p.file(optionalFonts[0]), data); e != nil {
		t.Fatal(e)
	}
	p.Active = Typefaces{Latin: "Unavailable Woody Test Face", Code: "Inter", CJK: "Inter", Tracking: 66}
	p.save()
	if p.notice != "" {
		t.Fatal(p.notice)
	}
	p.Load(path)
	if p.Active != (Typefaces{}) || p.result != nil {
		t.Fatalf("did not fall back offline: %+v", p.Active)
	}
}
