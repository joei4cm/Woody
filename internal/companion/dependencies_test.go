package companion

import (
	"slices"
	"testing"
	"woody/internal/deps"
	"woody/internal/link"
)

func TestTouchDependency(t *testing.T) {
	h := &host{parts: []link.Part{{Kind: "复核", Member: "qa"}, {Kind: "实现", Node: "host-A", Backup: "B"}, {Kind: "实现", After: []int{1}, Member: "dev"}}}
	s, ok := partGraph(h.parts).First()
	if !ok || s.Reason != deps.Coverage {
		t.Fatal(s)
	}
	linkParts(h, s)
	if h.parts[h.node].Member != "qa" || h.parts[0].Node != "host-A" || h.parts[0].Backup != "B" || !slices.Equal(h.parts[2].After, []int{0}) {
		t.Fatal(h.parts)
	}
}
