package app

import (
	"fmt"
	"reflect"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// Estimates belong to the preview, never to an approved routine or a
// journal entry. Execution still verifies the referenced files on disk.
func cachePreview(c *ui.Context, p paint, predicted []bool) {
	if len(predicted) == 0 {
		return
	}
	hits := 0
	for _, reuse := range predicted {
		if reuse {
			hits++
		}
	}
	tr := func(s string) string { return locale.T(c, s) }
	assets.Enter(c, ui.Row(c)).Gap(10).Wrap().AlignItems(ui.Center).Padding(8, 11).Background(p.subtle).Radius(8).Children(func() {
		assets.Inline(c, iconHistory).TextColor(p.brand)
		ui.Text(c, fmt.Sprintf("%s  %d", tr("预计复用"), hits)).FontSize(13).FontWeight(600).TextColor(p.brand)
		ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
			for _, reuse := range predicted {
				col := p.lineStrong
				if reuse {
					col = p.brand
				}
				assets.Feedback(c, ui.Box(c)).Width(9).Height(7).Background(col).Radius(3)
			}
		})
		ui.Text(c, fmt.Sprintf("%s  %d", tr("重新计算"), len(predicted)-hits)).FontSize(13).TextColor(p.ink2)
		ui.Spacer(c)
		ui.Text(c, tr("执行时会再次核验缓存。")).FontSize(12).TextColor(p.ink2)
	})
}

func cacheMark(c *ui.Context, p paint, estimated bool, count int) {
	label := locale.T(c, "已复用")
	tone := p.green
	if estimated {
		label = locale.T(c, "预计复用")
		tone = p.brand
	}
	if count > 0 {
		label += fmt.Sprintf(" · %d", count)
	}
	assets.Change(c, ui.Row(c), count).Gap(4).AlignItems(ui.Center).Padding(3, 6).Radius(6).Background(tone.Alpha(.09)).Tooltip(label).Children(func() {
		assets.Inline(c, iconHistory).TextColor(tone)
		ui.Text(c, label).SingleLine().FontWeight(550).FontSize(12).TextColor(tone)
	})
}

// The inspector already compiles a candidate for the preview button. Reuse
// it for the graph, hashing steps only when an input, audience or completed
// run changes. A card's estimate never serves as an execution receipt.
type canvasForecast struct {
	scope                   runScope
	audience, image, aspect string
	steps                   []workflow.Step
	runs                    [24]string
	hit                     [cutNode + 1]bool
}

func (m *Model) updateForecast(c *ui.Context, r workflow.Routine, scope runScope, err error) {
	d := &m.director
	var runs [24]string
	found := false
	if err == nil && r.CacheScope != "" {
		for i, task := range d.Tasks[:min(len(d.Tasks), len(runs))] {
			if task.State == workflow.Finished && task.CacheScope == r.CacheScope {
				runs[i] = task.ID
				found = true
			}
		}
	}
	old := d.forecast
	if !found {
		if old != nil {
			d.forecast = nil
			c.After(0)
		}
		return
	}
	if old != nil && old.scope == scope && old.audience == r.CacheScope && old.image == r.Image && old.aspect == r.Aspect && old.runs == runs && reflect.DeepEqual(old.steps, r.Steps) {
		return
	}
	next := &canvasForecast{scope: scope, audience: r.CacheScope, image: r.Image, aspect: r.Aspect, steps: r.Steps, runs: runs}
	for i, hit := range m.cacheEstimate(r) {
		next.hit[scope.slots[i]] = hit
	}
	d.forecast = next
	if old == nil || old.hit != next.hit {
		c.After(0)
	}
}
