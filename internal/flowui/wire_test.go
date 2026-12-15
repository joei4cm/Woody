package flowui

import "testing"

func TestWireSpeed(t *testing.T) {
	points := [][2]float32{{0, 0}, {1, 0}, {1, 0}, {1, 8}, {0, 8}}
	for i, want := range [][2]float32{{0, 0}, {1, 1.5}, {1, 4}, {1, 6.5}, {0, 8}} {
		if got := along(points, float32(i)/4); got != want {
			t.Errorf("quarter %d: got %v, want %v", i, got, want)
		}
	}
}
