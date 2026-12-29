package assets

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

// DraftRoom belongs to a single conversation. Its temporary expansion does
// not overwrite a manually resized pane. Shrinking the keyboard viewport
// must never strand the send button below the keyboard.
type DraftRoom struct{ Expanded bool }

func (d *DraftRoom) Height(text string, normal, limit float32) (float32, bool) {
	if text == "" {
		d.Expanded = false
	}
	if limit <= normal+24 {
		return normal, false
	}
	if d.Expanded {
		return limit, true
	}
	return normal, len(text) >= 240 || strings.Count(text, "\n") >= 3
}

// Reserve a gutter at the trailing edge instead of covering the last
// characters of each line. Keep the original text editor mounted.
func (d *DraftRoom) Toggle(c *ui.Context, area ui.Element, touch bool) {
	label, icon := locale.T(c, "展开草稿"), enlargeCanvas
	if d.Expanded {
		label, icon = locale.T(c, "收起草稿"), restoreCanvas
	}
	side, top := float32(28), float32(8)
	if touch {
		side, top = 48, 3
	}
	area.MarginEnd(side)
	b := Control(c).Absolute().Top(top).End(5).Size(side, side).Center().Label(label).Tooltip(label)
	b.Children(func() {
		face := Feedback(c, ui.Box(c).Size(24, 24).Radius(7).Center())
		tone := Selection(c, b, face, d.Expanded)
		face.Children(func() { PressIcon(c, b, icon).TextColor(tone) })
	})
	if b.Clicked() {
		d.Expanded = !d.Expanded
		area.Focus()
		c.After(0)
	}
}
