package companion

import (
	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
)

var filesChanged = assets.Icon("diff")

type changeNavigation struct {
	citation           string
	revealFeedback     bool
	stamp              string
	round              bool
	index              int
	logOpen, filesOpen bool
}

// Keep navigation outside the task scroll area. This matters when the
// next test location is on a different page of a large patch.
func (h *host) changeBar(c *ui.Context) {
	w := h.view.Work
	r := w.Review
	if r == nil || r.Partial || r.PatchID == "" || !w.SupportsPositions {
		h.changes.citation = ""
		return
	}
	if w.Conflict || w.Permission != nil {
		return
	}
	n := &h.changes
	if r.Round <= 1 {
		h.round = false
	}
	if n.stamp != r.PatchID || n.round != h.round {
		*n = changeNavigation{stamp: r.PatchID, round: h.round}
	}
	points := r.Changes
	if h.round {
		points = r.RoundChanges
	}
	if len(points) == 0 {
		return
	}
	// An incoming position is authoritative. Never let a stale page or
	// another round retarget a local jump.
	if p := h.jumpPatch; p != nil && p.Matches(w) && p.RoundOnly == h.round {
		n.index = 0
		for i, pt := range points {
			if pt.Page < p.Page || pt.Page == p.Page && pt.Row <= p.Line {
				n.index = i
			}
		}
	}
	n.index = min(n.index, len(points)-1)
	var cite func(string)
	// A manually paged diff or a failed fetch can leave the selected
	// location on a different page. Recenter before allowing a quote.
	samePage := h.patchStamp == r.PatchID && h.patchRound == h.round && h.patchPage == points[n.index].Page
	if fullAccess(h) && h.view.Tests != "running" {
		cite = func(ref string) { n.citation = ref; n.revealFeedback = true }
	}
	next := assets.ChangeMap(c, r.Files, points, n.index, assets.ChangeControls{
		Touch: true, Busy: h.diffView.loading || h.pending != nil,
		Cite: cite, OffPage: !samePage,
	})
	if next < 0 {
		return
	}
	pt := points[next]
	target := link.Position{Kind: "diff", Target: w.CurrentTask, Stamp: r.PatchID, RoundOnly: h.round, Page: pt.Page, Line: pt.Row}
	if !target.Matches(w) {
		return
	}
	h.jumpPatch = &target
	n.index = next
	h.file, h.hunk = "", ""
}

func reviewDisclosure(c *ui.Context, icon *ui.SVG, label string, open *bool) {
	t := c.Theme()
	b := assets.Control(c).MinHeight(48).Padding(0, 10).AlignItems(ui.Center).Gap(8).Radius(8).Background(t.Surface).Label(label)
	b.Children(func() {
		assets.Inline(c, icon).TextColor(t.TextMuted)
		ui.Text(c, label).Grow(1).FontSize(13)
		angle := float32(0)
		if *open {
			angle = 90
		}
		if !c.Preferences().ReduceMotion {
			angle = b.Animate("open", angle, assets.ChangeTime)
		}
		assets.Inline(c, nextIcon).TextColor(t.TextMuted).Rotate(angle)
	})
	if b.Clicked() {
		*open = !*open
	}
}
