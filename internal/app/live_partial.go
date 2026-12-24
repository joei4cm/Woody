package app

import (
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"slices"
)

// A full run keeps its existing version ID. Branches need distinct, stable
// 26-character journal keys, including across reconnects and retries.
func partialTaskID(id, version string, node int) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "live-partial/%s/%s/%d", id, version, node))
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:16])
}

// Both desktop and remote admissions hold m.mu from preview revalidation
// through journal commit. Node zero denotes the independent whole-board run.
func (m *Model) partialSubmitted(id, version string, node int) bool {
	r := m.liveByID(id)
	if r == nil || r.Version != version {
		return false
	}
	if node == 0 {
		return r.Submitted
	}
	return slices.Contains(r.Runs, node)
}

func (m *Model) markPartialSubmitted(id, version string, node int, submitted bool) error {
	if node == 0 {
		return m.markLiveSubmitted(id, version, submitted)
	}
	r := m.liveByID(id)
	if r == nil || r.Version != version || r.Graph.Node(node) == nil {
		return changed
	}
	i := slices.Index(r.Runs, node)
	if (i >= 0) == submitted {
		return changed
	}
	// Leave the visible guard untouched if persistence fails, including
	// when undoing the reservation after a failed journal write.
	next := *r
	next.Runs = slices.Clone(r.Runs)
	if submitted {
		next.Runs = append(next.Runs, node)
	} else {
		next.Runs = slices.Delete(next.Runs, i, i+1)
	}
	return m.saveLive(next)
}
