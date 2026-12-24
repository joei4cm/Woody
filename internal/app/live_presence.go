package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"woody/internal/link"
)

// Ephemeral presence is intentionally separate from the sealed document,
// its version and its execution guard. A device can focus one board at a time.
const desktopEditor = "desktop"
const liveFocusTTL = 10 * time.Second

type liveCursor struct {
	room   string
	seen   time.Time
	editor link.CanvasEditor
}

func (m *Model) clearLiveFocus(key, room string) {
	l := &m.sharing.live
	if c, ok := l.cursors[key]; ok && c.room == room {
		delete(l.cursors, key)
		if m.sharing.host != nil {
			m.sharing.host.CanvasChanged(room)
		}
	}
}

func (m *Model) trackLive(r *liveRoom, key string, node int, name string) {
	l := &m.sharing.live
	if key == "" || r == nil {
		return
	}
	old, has := l.cursors[key]
	if node == 0 || r.Graph.Node(node) == nil {
		if has && old.room == r.ID {
			m.clearLiveFocus(key, r.ID)
			m.poke()
		}
		return
	}
	if has && old.room != r.ID {
		m.clearLiveFocus(key, old.room)
		has = false
	}
	if l.cursors == nil {
		l.cursors = map[string]liveCursor{}
	}
	// Stable within the session. Prefer different colors for nearby editors.
	color := 0
	if key != desktopEditor {
		if has {
			color = old.editor.Color
		} else {
			sum := sha256.Sum256([]byte(key))
			color = 1 + int(sum[0])%5
			used := [6]bool{}
			for _, c := range l.cursors {
				if c.room == r.ID {
					used[c.editor.Color] = true
				}
			}
			for range 5 {
				if !used[color] {
					break
				}
				color = 1 + color%5
			}
		}
	}
	now := time.Now()
	next := liveCursor{room: r.ID, seen: now, editor: link.CanvasEditor{Node: node, Name: name, Color: color}}
	l.cursors[key] = next
	if !has || old.editor != next.editor || now.Sub(old.seen) >= liveFocusTTL {
		m.sharing.host.CanvasChanged(r.ID)
		if key != desktopEditor {
			m.poke()
		}
	}
}

func (m *Model) desktopFocus(id string, node int) {
	if node == 0 {
		m.clearLiveFocus(desktopEditor, id)
		return
	}
	m.trackLive(m.liveByID(id), desktopEditor, node, "Woody")
}
func (m *Model) liveEditors(id string) []link.CanvasEditor {
	r := m.liveByID(id)
	if r == nil {
		return nil
	}
	editors, _ := m.focusView(r, desktopEditor)
	return editors
}
func (m *Model) focusView(r *liveRoom, self string) ([]link.CanvasEditor, string) {
	var editors []link.CanvasEditor
	for key, c := range m.sharing.live.cursors {
		if c.room != r.ID {
			continue
		}
		if time.Since(c.seen) >= liveFocusTTL || (key != desktopEditor && !r.allows(key)) || r.Graph.Node(c.editor.Node) == nil {
			m.clearLiveFocus(key, r.ID)
			continue
		}
		if key != self {
			editors = append(editors, c.editor)
		}
	}
	if len(editors) == 0 {
		return nil, ""
	}
	slices.SortFunc(editors, func(a, b link.CanvasEditor) int {
		if a.Name == b.Name {
			return a.Color - b.Color
		}
		return strings.Compare(a.Name, b.Name)
	})
	hash := sha256.New()
	for _, e := range editors {
		fmt.Fprintf(hash, "%d/%d/%q\n", e.Node, e.Color, e.Name)
	}
	return editors, hex.EncodeToString(hash.Sum(nil)[:10])
}
