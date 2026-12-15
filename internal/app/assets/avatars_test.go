package assets

import (
	"strings"
	"testing"
)

// The bundled Winkfold pack must stay clean and renderable: every manifest
// id parses, no SVG carries a filter/style tag or an external reference,
// and the manifest count matches what is embedded.
func TestAvatarBundleCleanAndParseable(t *testing.T) {
	ids := AvatarIDs()
	if len(ids) != 30 {
		t.Fatalf("expected 30 bundled avatars, got %d", len(ids))
	}
	for _, id := range ids {
		meta, ok := AvatarMeta(id)
		if !ok {
			t.Fatalf("meta missing for %s", id)
		}
		if meta.Pack == "" || meta.Slug == "" || meta.DefaultBg == "" {
			t.Fatalf("incomplete meta for %s: %+v", id, meta)
		}
		if meta.ID != id {
			t.Fatalf("meta id mismatch for %s", id)
		}
		if _, ok := AvatarSVG(id); !ok {
			t.Fatalf("avatar %s failed to parse", id)
		}
		raw, err := avatarFS.ReadFile("avatars/winkfold/svg/" + meta.Pack + "/" + meta.Slug + ".svg")
		if err != nil {
			t.Fatalf("read %s: %v", id, err)
		}
		s := string(raw)
		for _, bad := range []string{"<filter", "feGaussian", "feColorMatrix", "<style", "http://www.w3.org/1999/xlink"} {
			if strings.Contains(s, bad) {
				t.Fatalf("avatar %s contains %s; the pack must stay filter-free and offline", id, bad)
			}
		}
	}
}

func TestAvatarUnknownIDFallsBack(t *testing.T) {
	if _, ok := AvatarSVG("no-such-pack/no-such-slug"); ok {
		t.Fatal("unknown avatar id must not parse")
	}
	if _, ok := AvatarSVG("../../etc/passwd"); ok {
		t.Fatal("path-shaped avatar id must not resolve")
	}
}

// AutoAvatarID is a stable hash pick: same seed, same piece; different
// seeds spread across the pack.
func TestAutoAvatarIDStable(t *testing.T) {
	ids := AvatarIDs()
	first := AutoAvatarID("a1b2c3d4e5f60718")
	for i := 0; i < 20; i++ {
		if got := AutoAvatarID("a1b2c3d4e5f60718"); got != first {
			t.Fatalf("auto avatar not stable: %s then %s", first, got)
		}
	}
	seen := map[string]bool{}
	for _, seed := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "claude", "codex", "reviewer"} {
		pick := AutoAvatarID(seed)
		if _, ok := AvatarMeta(pick); !ok {
			t.Fatalf("auto pick %s not in pack", pick)
		}
		seen[pick] = true
	}
	if len(seen) < 2 {
		t.Fatal("auto picks collapsed onto one avatar; hash is broken")
	}
	_ = ids
}

func TestMemberAvatarAcrossViews(t *testing.T) {
	for _, id := range []string{"dev", "qa", "architect"} {
		if AutoAvatarID("provider:"+id) != AutoAvatarID(id) {
			t.Fatalf("sidebar and chat disagree on %q", id)
		}
	}
}
