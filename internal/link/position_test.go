package link

import (
	"strings"
	"testing"
)

func TestPositionPages(t *testing.T) {
	for _, n := range []int{pageBytes - 3, pageBytes - 2, pageBytes - 1, pageBytes, pageBytes*2 + 1} {
		patch := "start\n" + strings.Repeat("a", n-7) + "\n界面\n+more\n-end"
		for line := 1; line <= 5; line++ {
			page, row := PatchPoint(patch, line)
			if got := PatchLine(patch, page, row); got != line {
				t.Fatalf("size %d line %d -> (%d,%d) -> %d", n, line, page, row, got)
			}
		}
		if PatchLine(patch, 0, 1) != 0 || PatchLine(patch, 1, 999) != 0 || PatchLine(patch, 1, 0) != 0 || PatchLine(patch, 999, 1) != 0 {
			t.Fatal("invalid coordinates")
		}
	}
}

func TestPositionGuards(t *testing.T) {
	w := &Workbench{Member: "a", Group: "g", CurrentTask: "task", PlanID: "new", Permission: &ToolRequest{ID: "other"}, Review: &Review{PatchID: "new", Diff: "diff", Pages: 2}, Messages: []Message{{Anchor: "shown"}}, Tasks: []Task{{ID: "b"}}}
	for _, p := range []Position{
		{Kind: "task", Target: "b"}, {Kind: "board", Target: "a"},
		{Kind: "chat", Target: "room/g", Stamp: "shown"}, {Kind: "chat", Target: "dm/a", Stamp: "old"},
		{Kind: "tool", Target: "expired"}, {Kind: "plan", Target: "task", Stamp: "old"},
		{Kind: "diff", Target: "task", Stamp: "old", Page: 1, Line: 1}, {Kind: "diff", Target: "task", Stamp: "new", Page: 3, Line: 1},
		{Kind: "allowOnce", Target: "other"},
	} {
		if p.Matches(w) {
			t.Errorf("accepted %+v", p)
		}
	}
}
