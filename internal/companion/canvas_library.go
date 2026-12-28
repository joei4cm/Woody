package companion

import (
	"errors"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"woody/internal/link"
	"woody/internal/redact"
	"woody/internal/resume"
	"woody/internal/workflow"
)

func (m *Model) componentStore(h *host) *resume.Store {
	if m.path == "" || m.credentials.vault == nil || !link.Trusted(h.client.Expires) {
		return nil
	}
	store, _ := h.client.LocalStore(filepath.Join(filepath.Dir(m.path), "components"))
	return store
}
func (m *Model) toggleShelf(h *host) {
	store := m.componentStore(h)
	if store == nil {
		h.shelf.Toggle(nil)
		return
	}
	h.shelf.Toggle(func() (workflow.ComponentLibrary, error) {
		var l workflow.ComponentLibrary
		err := store.Load(&l)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		return l, err
	})
}
func (e *canvasEditor) components(c *ui.Context, h *host, m *Model) {
	if v := h.view.Work.Studio; fullAccess(h) && v != nil && v.MaterialSupport && h.studio.album.Tabs(c, true) {
		m.materialPanel(c, h, e, v)
		return
	}
	var save func(workflow.ComponentLibrary) error
	if store := m.componentStore(h); store != nil {
		save = func(l workflow.ComponentLibrary) error { return store.Save(l) }
	}
	var copyNode func() (string, error)
	if e.graph.Node(e.graph.Selected) != nil {
		copyNode = func() (string, error) { return e.graph.Fragment(e.graph.Selected) }
	}
	h.shelf.Panel(c, true, copyNode, func(raw string) bool {
		if redact.Environment().String(raw) != raw || e.graph.InsertFragment(raw) != nil {
			return false
		}
		e.inspect(e.graph.Selected)
		return true
	}, save)
	if !h.shelf.Open {
		e.page = ""
	}
}
