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

var inspectIcon = assets.Icon("scan")

func (m *Model) inspectionSheet(c *ui.Context, h *host) {
	w := h.view.Work
	if w == nil || w.Review == nil || !w.Review.CanInspect || w.Loop != nil && w.Loop.Active || h.tab != task || h.pending != nil || !fullAccess(h) {
		h.reviewerOpen = false
		return
	}
	if !h.reviewerOpen {
		h.chooseForReport = ""
		return
	}
	r := w.Review
	ui.DialogBase(c, &h.reviewerOpen, func(bg, panel ui.Element) {
		if bg.OverlayShortcut(0, ui.KeyBack) {
			h.reviewerOpen = false
			return
		}
		width, height := dialogArea(c, bg)
		bg.Background(ui.RGBA(8, 20, 24, .36))
		if width < 620 {
			bg.Justify(ui.End)
		}
		assets.Enter(c, panel.Width(min(540, width-12)).MaxHeight(height-16).Padding(12).Radius(16).Gap(8).Background(c.Theme().Background))
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			assets.Symbol(c, inspectIcon).TextColor(c.Theme().Accent)
			ui.Text(c, locale.T(c, "独立复核")).Bold().Grow(1)
			if glyph(c, xmark, locale.T(c, "关闭"), false, false) {
				h.reviewerOpen = false
			}
		})
		ui.Scroll(c).Shrink(1).MaxHeight(max(70, height-108)).Children(func() {
			ui.Column(c).Gap(8).Children(func() {
				if report := r.Inspection; report != nil && report.RetryID != "" && report.RetryID != h.chooseForReport {
					ui.Column(c).Gap(7).Padding(10).Radius(10).Background(c.Theme().Surface).Children(func() {
						assets.ReaderTracks(c, report)
						ui.Row(c).Gap(6).Children(func() {
							ui.Column(c).Basis(0).Grow(1).Children(func() {
								if m.button(c, locale.T(c, "选择成员"), false, h.busy) {
									h.chooseForReport = report.RetryID
								}
							})
							ui.Column(c).Basis(0).Grow(1).Children(func() {
								if m.button(c, locale.T(c, "重试失败批次"), true, h.busy || h.view.Tests == "running") {
									h.confirm(link.Operation{Kind: "retryInspection", Target: report.RetryID})
									h.reviewerOpen = false
								}
							})
						})
					})
				} else if r.Inspection != nil && r.Inspection.Running {
					if m.button(c, locale.T(c, "停止复核"), false, h.busy) {
						h.confirm(link.Operation{Kind: "stopInspection"})
						h.reviewerOpen = false
					}
				} else if len(r.Reviewers) == 0 {
					muted(c, locale.T(c, "请配置另一位可只读复核的成员。"))
				} else {
					if !slices.Contains(r.Reviewers, h.reviewer) {
						h.reviewer = r.Reviewers[0]
					}
					var names []string
					for i, id := range r.Reviewers {
						name := id
						for _, a := range w.Members {
							if a.ID == id {
								name = a.Name + " · " + a.Model
								break
							}
						}
						names = append(names, fmt.Sprintf("%d · %s", i+1, name))
					}
					pick(c, &h.reviewer, r.Reviewers, names, locale.T(c, "选择成员"))
					var extra []string
					if h.secondReviewer == h.reviewer || !slices.Contains(r.Reviewers, h.secondReviewer) {
						h.secondReviewer = ""
					}
					if len(r.Reviewers) > 1 {
						options := []string{""}
						labels := []string{locale.T(c, "第二位审查成员（可选）")}
						for i, id := range r.Reviewers {
							if id != h.reviewer {
								options = append(options, id)
								labels = append(labels, names[i])
							}
						}
						pick(c, &h.secondReviewer, options, labels, labels[0])
						if h.secondReviewer != "" {
							extra = []string{h.secondReviewer}
						}
					}
					ui.Row(c).Gap(8).Children(func() {
						action := func(label, kind string, primary bool) {
							ui.Column(c).Grow(1).Basis(0).Children(func() {
								if m.button(c, locale.T(c, label), primary, h.busy || h.view.Tests == "running") {
									h.confirm(link.Operation{Kind: kind, Target: h.reviewer, Members: extra, Mode: locale.Tag(c.Locale())})
									h.reviewerOpen = false
								}
							})
						}
						action("复核差异与风险", "inspectReview", true)
						if r.CanLoop {
							action("自动返修", "reviewLoop", false)
						}
					})
				}
				assets.IssueHistory(c, w.Loop, true)
				report := r.Inspection
				if report == nil {
					report = r.History
				}
				if report != nil && report.Historical {
					muted(c, locale.T(c, "历史报告"))
				}
				assets.Findings(c, report, true, func(f link.Finding) {
					target := link.Position{Kind: "diff", Stamp: r.PatchID, Target: w.CurrentTask, Page: f.Page, Line: f.PageRow}
					if target.Matches(w) {
						h.round = false
						h.jumpPatch = &target
						h.file, h.hunk = "", ""
						h.reviewerOpen = false
					}
				}, func(f link.Finding) {
					h.feedback = strings.TrimSpace(h.feedback + "\n" + assets.FindingDraft(c, f))
					h.changes.revealFeedback = true
					h.reviewerOpen = false
				})
			})
		})
	})
}
