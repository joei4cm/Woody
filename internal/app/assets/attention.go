package assets

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/locale"
)

var (
	prevTask    = Icon("back")
	nextTask    = Icon("forward")
	taskPending = Icon("inbox")
)

// Treat review findings as blockers while keeping the review available in deliveries.
func NeedsAttention(state string) bool {
	return state == "failed" || state == "blocked" || state == "review-findings"
}
func ReviewStage(state string) bool {
	return state == "reviewing" || state == "assembled" || state == "review-pending" || state == "review-findings"
}

// PendingTasks returns indices in stable priority order. No subtask double
// counting or reordering of the original project history.
func PendingTasks[T any](records []T, state func(T) string) []int {
	var urgent, review []int
	for i, r := range records {
		s := state(r)
		if NeedsAttention(s) {
			urgent = append(urgent, i)
		} else if ReviewStage(s) {
			review = append(review, i)
		}
	}
	return append(urgent, review...)
}

type PendingRecord struct {
	ID, Goal, State, Label, Owner, Refs string
}

// PendingFocus remembers an explicit choice by task ID while snapshots
// arrive. With no explicit choice always lead with the highest priority.
func PendingFocus(c *ui.Context, records []PendingRecord, choice *string, touch bool) (int, bool) {
	if len(records) == 0 {
		*choice = ""
		return -1, false
	}
	index := slices.IndexFunc(records, func(r PendingRecord) bool { return r.ID == *choice })
	if index < 0 {
		*choice = ""
		index = 0
	}
	t := c.Theme()
	hit := float32(28)
	if touch {
		hit = 48
	}
	if len(records) > 1 {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			Symbol(c, taskPending).TextColor(t.TextMuted)
			ui.Text(c, locale.T(c, "待处理")).FontSize(LabelSize(c, 14)).FontWeight(600).SingleLine().Basis(0).Grow(1)
			ui.Text(c, fmt.Sprintf("%d / %d", index+1, len(records))).FontFeatures("tnum").FontSize(12).TextColor(t.TextMuted)
			for j, key := range []string{"上一个待处理任务", "下一个待处理任务"} {
				name := locale.T(c, key)
				b := Control(c).Label(name).Tooltip(name).Size(hit, hit).Center().Radius(7)
				b.Children(func() {
					face := Feedback(c, ui.Box(c).Radius(7).Size(26, 26).Center())
					fg := Selection(c, b, face, false)
					face.Children(func() {
						icon := nextTask
						if (j == 0) != (c.Direction() == ui.RightToLeft) {
							icon = prevTask
						}
						PressIcon(c, b, icon).TextColor(fg)
					})
				})
				if b.Clicked() {
					*choice = records[(index+2*j-1+len(records))%len(records)].ID
				}
			}
		})
	}
	r := records[index]
	fg, icon := t.Warning, runInspect
	if r.State == "failed" || r.State == "blocked" {
		fg, icon = t.Danger, runError
	}
	if c.Preferences().HighContrast {
		fg = t.Text
	}
	frame := Change(c, ui.Column(c), r.ID)
	clicked := false
	frame.Children(func() {
		btn := Control(c).Key(r.ID).Label(r.Goal).Tooltip(r.Goal).Padding(10, 12).Gap(10).MinHeight(58).AlignItems(ui.Center).Radius(10)
		edge := fg.Alpha(.24)
		if c.Preferences().HighContrast {
			edge = fg
		}
		btn.Background(t.Background.Mix(fg, .035)).Border(1, edge)
		if btn.Hovered() || btn.FocusWithin() {
			btn.Background(t.Background.Mix(fg, .09))
		}
		Change(c, btn, r.State).Children(func() {
			ui.Box(c).Size(30, 30).Radius(9).Background(fg.Alpha(.10)).Center().Children(func() { PressIcon(c, btn, icon).TextColor(fg) })
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, r.Label).FontSize(12).FontWeight(600).TextColor(fg).SingleLine().MaxWidthPercent(55)
					meta := strings.TrimSpace(r.Owner + "  " + r.Refs)
					ui.Text(c, meta).TextColor(t.TextMuted).FontSize(12).Basis(0).Grow(1).SingleLine().Tooltip(meta)
				})
				ui.Text(c, r.Goal).FontSize(ReadingSize(c, 14)).FontWeight(550).MaxLines(2)
			})
			if !touch {
				ui.Text(c, locale.T(c, "任务详情")).FontSize(12).TextColor(t.TextMuted).MaxWidthPercent(22).SingleLine()
			}
			icon := nextTask
			if c.Direction() == ui.RightToLeft {
				icon = prevTask
			}
			Inline(c, icon).TextColor(t.TextMuted)
		})
		clicked = btn.Clicked()
	})
	return index, clicked
}

var recordClosed = Icon("archive")

func RecordMark(c *ui.Context, b ui.Element, state string, col ui.Color) {
	icon := runActivity
	switch {
	case state == "failed" || state == "blocked":
		icon = runError
	case ReviewStage(state):
		icon = runInspect
	case state == "kept" || state == "done":
		icon = runCheck
	case state == "running":
		icon = runCurrent
	case state == "reverted" || state == "cancelled":
		icon = recordClosed
	}
	ui.Box(c).Size(30, 30).Radius(9).Center().Background(col.Alpha(.09)).Children(func() { PressIcon(c, b, icon).TextColor(col) })
}
