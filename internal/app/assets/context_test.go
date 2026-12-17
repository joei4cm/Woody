package assets

import (
	"testing"
	"woody/internal/link"
)

func TestWindowPercent(t *testing.T) {
	for _, tc := range []struct {
		used, size int
		reported   bool
		want       string
	}{
		{6000, 0, true, ""}, {0, 1000, false, ""}, {0, 1000, true, "0%"}, {1, 1000, true, "<1%"}, {999, 1000, true, ">99%"}, {1200, 1000, true, "100%"}, {17920, 65536, true, "27%"},
	} {
		w := link.ContextUsage{Used: tc.used, Size: tc.size, Reported: tc.reported}
		if got := WindowPercent(w); got != tc.want {
			t.Fatal(w, got)
		}
	}
}
