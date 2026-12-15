package assets

import (
	"embed"
	"encoding/json"
	"hash/fnv"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Bundled Winkfold avatars — the v5.2 sample manifest: five packs,
// six pieces each (30 total). MIT; the upstream LICENSE and NOTICE live in
// avatars/winkfold. The art is static (no filter elements, no style
// tags, no external references), so it renders offline through ui.Image.
// An unknown or broken id falls back to the deterministic initial-letter
// avatar; nothing is fetched remotely.

//go:embed avatars/winkfold/manifest.json
var avatarManifestJSON []byte

//go:embed avatars/winkfold/svg/*/*.svg
var avatarFS embed.FS

type avatarMeta struct {
	ID        string `json:"id"`
	Pack      string `json:"pack"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	DefaultBg string `json:"defaultBg"`
}

var (
	avatarList = func() []avatarMeta {
		var list []avatarMeta
		if err := json.Unmarshal(avatarManifestJSON, &list); err != nil {
			return nil
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].Pack != list[j].Pack {
				return list[i].Pack < list[j].Pack
			}
			return list[i].Slug < list[j].Slug
		})
		return list
	}()
	avatarIndex = func() map[string]avatarMeta {
		m := map[string]avatarMeta{}
		for _, a := range avatarList {
			m[a.ID] = a
		}
		return m
	}()

	avatarMu    sync.Mutex
	avatarCache = map[string]*ui.SVG{}
)

// AvatarIDs lists the bundled avatar ids in stable pack/slug order.
func AvatarIDs() []string {
	out := make([]string, 0, len(avatarList))
	for _, a := range avatarList {
		out = append(out, a.ID)
	}
	return out
}

// AvatarPacks lists the distinct Winkfold pack names in manifest order.
func AvatarPacks() []string {
	var out []string
	seen := map[string]struct{}{}
	for _, a := range avatarList {
		if _, dup := seen[a.Pack]; dup {
			continue
		}
		seen[a.Pack] = struct{}{}
		out = append(out, a.Pack)
	}
	return out
}

// AvatarMeta looks up one avatar id.
func AvatarMeta(id string) (avatarMeta, bool) {
	a, ok := avatarIndex[id]
	return a, ok
}

// AvatarSVG parses one avatar lazily and caches it. ok=false marks an
// unknown id or broken art; the caller draws the fallback instead.
func AvatarSVG(id string) (*ui.SVG, bool) {
	avatarMu.Lock()
	defer avatarMu.Unlock()
	if svg, ok := avatarCache[id]; ok {
		return svg, svg != nil
	}
	meta, known := avatarIndex[id]
	if !known {
		avatarCache[id] = nil
		return nil, false
	}
	raw, err := avatarFS.ReadFile("avatars/winkfold/svg/" + meta.Pack + "/" + meta.Slug + ".svg")
	if err != nil {
		avatarCache[id] = nil
		return nil, false
	}
	svg, err := ui.ParseSVG(raw)
	if err != nil {
		avatarCache[id] = nil
		return nil, false
	}
	avatarCache[id] = svg
	return svg, true
}

// AutoAvatarID picks a stable avatar for a seed (an agent id). The same
// seed always lands on the same piece; there is no randomness.
func AutoAvatarID(seed string) string {
	if len(avatarList) == 0 {
		return ""
	}
	// Workbench and room IDs prefix the raw member ID used by settings.
	seed = strings.TrimPrefix(seed, "provider:")
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	return avatarList[int(h.Sum32())%len(avatarList)].ID
}
