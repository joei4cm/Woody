package app

import (
	"github.com/egoist/mygo/ui"
	"woody/internal/workflow"
)

func (m *Model) loadComponents() (workflow.ComponentLibrary, error) {
	dir, err := m.directorRoot()
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return workflow.ReadLibrary(dir)
}
func (m *Model) currentFragment() (string, error) {
	g, refs, err := m.desktopCanvas()
	if err != nil {
		return "", err
	}
	for i, ref := range refs {
		g.Nodes[i].Frame = liveFrameID("local", ref)
	}
	raw, err := g.Fragment(g.Selected)
	if err != nil || scrub(raw) != raw {
		return "", workflow.ErrPlan
	}
	return raw, nil
}
func (m *Model) componentShelf(c *ui.Context) {
	d := &m.director
	if !m.materialLibrary().blocked && d.album.Tabs(c, false) {
		m.materialPanel(c)
		return
	}
	var copyNode func() (string, error)
	if d.nodeCount() > 0 && !d.draft {
		copyNode = m.currentFragment
	}
	d.shelf.Panel(c, false, copyNode, func(raw string) bool {
		if scrub(raw) != raw {
			return false
		}
		m.extendCanvas(func(g *workflow.Canvas) error { return g.InsertFragment(raw) })
		return d.problem == ""
	}, func(l workflow.ComponentLibrary) error {
		root, err := m.directorRoot()
		if err != nil {
			return err
		}
		defer root.Close()
		return l.Save(root)
	})
}
