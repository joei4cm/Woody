package assets

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestActionFace(t *testing.T) {
	// Compare equal-size labels to catch a background accidentally painted
	// above the text. Accessibility bounds alone would miss this regression.
	for _, scene := range Scenes {
		for _, dark := range []bool{false, true} {
			for _, primary := range []bool{false, true} {
				label := "I"
				muted := false
				clicks := 0
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetTheme(Theme(scene.Tokens(dark), dark, c.Preferences(), 4))
					ui.Column(c).Fill().Center().Background(c.Theme().Surface).Children(func() {
						if (Typefaces{}).TouchAction(c, label, nil, primary, muted).Clicked() {
							clicks++
						}
					})
				}, 132, 80)
				tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
				tt.Frame()
				first := bytes.Clone(tt.Image().Pix)
				label = "W"
				tt.Frame()
				button, ok := tt.AccessByRole(ui.RoleButton, label)
				if !ok || button.Bounds.H != 48 || button.Bounds.W != 48 || bytes.Equal(first, tt.Image().Pix) {
					t.Fatalf("%s dark=%t primary=%t missing label or incorrect bounds %+v", scene.ID, dark, primary, button.Bounds)
				}
				for _, y := range []float32{button.Bounds.Y + 2, button.Bounds.Y + 46} {
					tt.Press(66, y)
					tt.Frame()
					tt.Release(66, y)
					tt.Frame()
				}
				if clicks != 2 {
					t.Fatalf("only %d taps reached the control", clicks)
				}
				muted = true
				tt.Frame()
				tt.ClickAt(66, 40)
				tt.Frame()
				if clicks != 2 {
					t.Fatal("disabled action fired")
				}
			}
		}
	}
}

func TestTouchActionHeight(t *testing.T) {
	label := "Save"
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Center().Background(c.Theme().Surface).Children(func() {
			(Typefaces{}).TouchAction(c, label, nil, true, false)
		})
	}, 160, 160)
	// With shadows off, the center column should contain 28 painted pixels.
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceTransparency: true})
	tt.Frame()
	im := tt.Image()
	bg := im.At(80, 0)
	for y := 0; y < 160; y++ {
		if (im.At(80, y) != bg) != (y >= 66 && y < 94) {
			t.Fatalf("unexpected button edge at y=%d", y)
		}
	}
	label = "Änderungen übernehmen"
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.6})
	tt.Frame()
	b, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok || b.Bounds.H <= 48 || b.Bounds.W > 160 || b.Bounds.X < 0 || b.Bounds.Y < 0 {
		t.Fatalf("expected long label to wrap and grow: %+v", b.Bounds)
	}
}

func TestActionPress(t *testing.T) {
	for _, pref := range []ui.Preferences{{}, {ReduceMotion: true}, {HighContrast: true}, {ReduceTransparency: true}} {
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(Theme(Scenes[0].Tokens(false), false, c.Preferences(), 4))
			ui.Column(c).Fill().Center().Children(func() {
				(Typefaces{}).TouchAction(c, "Save", nil, true, false)
			})
		}, 144, 80)
		tt.SetPreferences(pref)
		tt.Frame()
		tt.Move(72, 40)
		tt.Advance(time.Second)
		tt.Frame()
		before, _ := tt.AccessByRole(ui.RoleButton, "Save")
		idle := bytes.Clone(tt.Image().Pix)
		tt.Press(72, 40)
		tt.Frame()
		after, _ := tt.AccessByRole(ui.RoleButton, "Save")
		if before.Bounds != after.Bounds || bytes.Equal(idle, tt.Image().Pix) {
			t.Fatalf("expected immediate feedback at stable bounds for %+v", pref)
		}
		tt.Release(72, 40)
		tt.Frame()
	}
}
