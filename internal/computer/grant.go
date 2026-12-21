package computer

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"strings"
)

// Targets are pinned by the operator on the original, locally reviewed
// screenshot. A model may reference them but cannot add or move them.
type Target struct{ X, Y int }
type Grant struct {
	targets  []Target
	original image.Image
	seen     map[string]bool
}

func Scope(f Frame, targets []Target) (*Grant, error) {
	if f.Stamp == "" || len(targets) > 6 {
		return nil, ErrAction
	}
	seen := make(map[Target]bool)
	for _, p := range targets {
		if seen[p] {
			return nil, ErrAction
		}
		seen[p] = true
		if p.X < 0 || p.Y < 0 || p.X >= f.Width || p.Y >= f.Height {
			return nil, ErrAction
		}
	}
	img, err := jpeg.Decode(bytes.NewReader(f.JPEG))
	if err != nil || img.Bounds() != image.Rect(0, 0, f.Width, f.Height) {
		return nil, ErrAction
	}
	return &Grant{append([]Target(nil), targets...), img, map[string]bool{f.Stamp: true}}, nil
}

func (g *Grant) Advance(next Frame) bool {
	if next.Stamp == "" || g.seen[next.Stamp] || g.original.Bounds() != image.Rect(0, 0, next.Width, next.Height) {
		return false
	}
	g.seen[next.Stamp] = true
	return true
}

func (g *Grant) Points() string {
	var b strings.Builder
	for _, p := range g.targets {
		fmt.Fprintf(&b, " (%d,%d)", p.X, p.Y)
	}
	if b.Len() == 0 {
		return " none"
	}
	return b.String()
}

// Consume grants only for exact coordinates whose local surroundings
// have not changed. A full-frame stamp is also checked by Native.Apply.
func (g *Grant) Consume(a Action, f Frame) bool {
	if !a.valid(f) || !g.seen[f.Stamp] {
		return false
	}
	if a.Kind == "up" || a.Kind == "down" {
		return true
	}
	if a.Kind != "click" {
		return false
	}
	for i, p := range g.targets {
		if p.X != *a.X || p.Y != *a.Y {
			continue
		}
		img, err := jpeg.Decode(bytes.NewReader(f.JPEG))
		if err != nil || img.Bounds() != g.original.Bounds() {
			return false
		}
		rect := image.Rect(p.X-64, p.Y-24, p.X+65, p.Y+25).Intersect(img.Bounds())
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			for x := rect.Min.X; x < rect.Max.X; x++ {
				if img.At(x, y) != g.original.At(x, y) {
					return false
				}
			}
		}
		g.targets = append(g.targets[:i], g.targets[i+1:]...)
		return true
	}
	return false
}
