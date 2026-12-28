package workflow

import (
	"fmt"
	"math"
)

// Trim removes thousandths of the original clip at the head and tail,
// independent of its position in a cut. Zero preserves old graphs and cache
// keys. Keep at least 10% so both handles stay usable on small screens.
type Trim struct {
	Head, Tail int
	Track      Track `json:",omitzero"`
}

func (t Trim) Valid() bool {
	return t.Track.Valid() && t.Head >= 0 && t.Head <= 900 && t.Tail >= 0 && t.Tail <= 900-t.Head
}

func (t Trim) String() string {
	return fmt.Sprintf("%g%% – %g%%", float64(t.Head)/10, float64(1000-t.Tail)/10) + t.Track.Summary()
}

// Bounds rounds each endpoint to the nearest frame. The end is exclusive.
func (t Trim) Bounds(count int) (int, int) {
	if count <= 0 || !t.Valid() {
		return 0, 0
	}
	lo := min(count-1, int(math.Round(float64(count)*float64(t.Head)/1000)))
	hi := max(lo+1, int(math.Round(float64(count)*float64(1000-t.Tail)/1000)))
	return lo, hi
}
