package companion

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

var splitIcon = assets.Icon("panels")

// Only annotate lines whose path and hunk can be resolved on this page.
// A later page may start in the middle of UTF-8 source without a header.
func (m *Model) reviewPatch(c *ui.Context, h *host, src string) {
	r := h.view.Work.Review
	fonts := m.typePicker.Active
	if r.Partial || !fullAccess(h) || h.patchPage != 1 || strings.Count(src, "\n") >= 256 {
		fonts.PatchAt(c, src, &h.patchPoint)
		return
	}
	lines := assets.PatchLines(strings.Split(strings.TrimSuffix(src, "\n"), "\n"))
	files := make([]string, len(lines))
	file := ""
	for i, row := range lines {
		if row.Kind == 'f' && strings.HasPrefix(row.Text, "+++ b/") {
			file = strings.TrimPrefix(row.Text, "+++ b/")
			if !slices.Contains(r.Files, file) {
				file = ""
			}
		}
		files[i] = file
	}
	cite := func(i int) {
		row := lines[i]
		n := row.New
		if n == 0 {
			n = -row.Old
		}
		if n == 0 || files[i] == "" || h.busy || h.view.Tests == "running" {
			return
		}
		points := r.Changes
		if h.round {
			points = r.RoundChanges
		}
		h.changes.index = changeAt(points, h.patchPage, i+1)
		h.file, h.hunk = "", ""
		h.changes.citation = assets.FindingLocation(c, link.Finding{File: files[i], Line: n})
		h.changes.revealFeedback = true
	}
	width, _ := viewport(c)
	if width >= 760 && h.changes.split {
		for _, pair := range assets.PairRows(lines) {
			b := ui.Column(c)
			hit := pair.Index()
			if pair.Old >= 0 && h.patchPoint.Jump == pair.Old+1 {
				hit = pair.Old
			}
			h.patchPoint.Observe(c, b, hit+1)
			b.Children(func() { fonts.SplitRow(c, lines, pair, nil, true, cite) })
		}
		return
	}
	for i, row := range lines {
		bg, fg := row.Colors(c.Theme())
		changed := (row.Kind == '+' || row.Kind == '-') && files[i] != "" && (row.New > 0 || row.Old > 0)
		var cell ui.Element
		if changed {
			cell = assets.Control(c).Label(locale.T(c, "代码引用") + " · " + assets.FindingLocation(c, link.Finding{File: files[i], Line: row.New - row.Old})).MinHeight(48).AlignItems(ui.Center).Disabled(h.view.Tests == "running")
			if cell.Clicked() {
				cite(i)
			}
		} else {
			cell = ui.Row(c)
		}
		cell.Direction(ui.LeftToRight).Padding(1, 9).Gap(5).Background(bg)
		h.patchPoint.Observe(c, cell, i+1)
		cell.Children(func() {
			var text ui.Element
			if spans := assets.InlinePatch(lines, i, true, c.Theme()); len(spans) > 0 {
				text = ui.RichText(c, spans...)
			} else {
				text = ui.Text(c, row.Text)
			}
			fonts.Monospace(text.Grow(1).Basis(0).TextColor(fg)).FontSize(fonts.CodeSize(c, 13)).LineHeight(1.55).TabSize(4)
			if changed {
				assets.Inline(c, quote).TextColor(c.Theme().TextMuted)
			}
		})
	}
}

func (h *host) fileReview(c *ui.Context, r *link.Review) {
	n := &h.changes
	if n.read == nil {
		n.read = map[string]bool{}
	}
	count := 0
	for _, f := range r.Files {
		if n.read[f] {
			count++
		}
	}
	width, _ := viewport(c)
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Children(func() {
			reviewDisclosure(c, filesChanged, fmt.Sprintf("%s · %s %d/%d", locale.T(c, "文件变更"), locale.T(c, "已读"), count, len(r.Files)), &n.filesOpen)
		})
		if width >= 760 && r.Pages <= 1 && r.RoundPages <= 1 && strings.Count(r.Diff, "\n") < 256 && strings.Count(r.RoundDiff, "\n") < 256 {
			if glyph(c, splitIcon, locale.T(c, "并排差异"), n.split, false) {
				n.split = !n.split
			}
		}
	})
	if !n.filesOpen {
		return
	}
	assets.StepTrack(c, count, len(r.Files), false)
	points := r.Changes
	if h.round {
		points = r.RoundChanges
	}
	for i, file := range r.Files {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			read := n.read[file]
			ui.Checkbox(c, &read, file)
			n.read[file] = read
			ui.Box(c).Grow(1)
			for k, p := range points {
				if p.File != i {
					continue
				}
				if glyph(c, nextIcon, file, false, h.diffView.loading) {
					target := link.Position{Kind: "diff", Stamp: r.PatchID, Target: h.view.Work.CurrentTask, Page: p.Page, Line: p.Row, RoundOnly: h.round}
					if target.Matches(h.view.Work) {
						h.jumpPatch = &target
						n.index = k
						n.filesOpen = false
						h.file, h.hunk = "", ""
					}
				}
				break
			}
		})
	}
}
