package companion

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

var filesChanged = assets.Icon("diff")

type changeNavigation struct {
	read               map[string]bool
	split              bool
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
	if r == nil || r.Stale || r.Partial || r.PatchID == "" || !w.SupportsPositions {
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
		n.index = changeAt(points, p.Page, p.Line)
		h.file, h.hunk = "", ""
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

// Use the selected hunk within its file. If the host cannot address a
// hunk, require an explicit choice rather than widening to the whole file.
func (h *host) selectChange(r *link.Review) {
	h.file, h.hunk = r.Files[0], ""
	at := h.changes.index
	if at < 0 || at >= len(r.Changes) {
		return
	}
	pt := r.Changes[at]
	if pt.File < 0 || pt.File >= len(r.Files) {
		return
	}
	h.file = r.Files[pt.File]
	n := 0
	for _, other := range r.Changes[:at] {
		if other.File == pt.File {
			n++
		}
	}
	if n < len(r.Hunks[h.file]) {
		h.hunk = strconv.Itoa(n)
	}
}

func partialPreview(c *ui.Context, r *link.Review, o *link.Operation) {
	label := locale.T(c, "整个文件")
	if o.Hunk >= 0 && o.Hunk < len(r.Hunks[o.Target]) {
		label = r.Hunks[o.Target][o.Hunk]
	}
	ui.Text(c, label).Bold().FontSize(13)
	active, idx := false, -1
	var preview []string
	for line := range strings.SplitSeq(r.Diff, "\n") {
		if strings.HasPrefix(line, "--- a/") {
			active = line == "--- a/"+o.Target
			idx = -1
			continue
		}
		if !active {
			continue
		}
		if strings.HasPrefix(line, "@@ ") {
			idx++
		}
		if idx >= 0 && (o.Hunk < 0 || o.Hunk == idx) && (strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-")) {
			preview = append(preview, line)
			if len(preview) == 6 {
				break
			}
		}
	}
	if len(preview) > 0 {
		ui.Text(c, strings.Join(preview, "\n")).FontSize(12).MaxLines(6)
	}
}

// A finding may precede the selected test line in the same hunk.
func changeAt(points []link.ChangePoint, page, row int) int {
	at := 0
	for i, pt := range points {
		from, line := pt.StartPage, pt.StartRow
		if from == 0 {
			from, line = pt.Page, pt.Row
		}
		if from < page || from == page && line <= row {
			at = i
		}
	}
	return at
}
