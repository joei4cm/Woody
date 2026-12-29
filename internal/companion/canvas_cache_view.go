package companion

import (
	"context"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// Count by stable ID within the submitted graph, never by position in the
// full board. A sibling's cache entry is irrelevant to a partial run.
func cachedSteps(g workflow.Canvas, cached []int) int {
	count := 0
	for _, n := range g.Nodes {
		if slices.Contains(cached, n.ID) {
			count++
		}
	}
	return count
}

func cacheEstimate(c *ui.Context, g workflow.Canvas, cached []int) {
	if len(g.Nodes) == 0 {
		return
	}
	t := c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	hits := cachedSteps(g, cached)
	band := ui.Column(c).Gap(8).Radius(10).Padding(10, 12).Background(t.Accent.Alpha(.055))
	assets.Change(c, band, hits).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Wrap().Children(func() {
			ui.Text(c, fmt.Sprintf("%s · %d", tr("预计复用"), hits)).TextColor(t.Accent).FontWeight(600).FontSize(14)
			ui.Text(c, fmt.Sprintf("%s · %d", tr("重新计算"), len(g.Nodes)-hits)).FontSize(13).TextColor(t.TextMuted)
		})
		ui.Row(c).Height(5).Gap(3).Children(func() {
			for _, n := range g.Nodes {
				tone := t.Border
				if slices.Contains(cached, n.ID) {
					tone = t.Accent
				}
				assets.Feedback(c, ui.Box(c).Basis(0).Grow(1).Height(5).Radius(3)).Background(tone)
			}
		})
		ui.Text(c, tr("执行时会再次核验缓存。")).FontSize(12).TextColor(t.TextMuted)
	})
}

// Finished launches disappear from the active queue. Keep the actual reuse
// count visible, including when every step completed before the first poll.
func (m *Model) recentCanvasRuns(c *ui.Context, h *host, runs []link.Launch) {
	tr := func(k string) string { return locale.T(c, k) }
	t := c.Theme()
	shown := 0
	for _, r := range runs {
		if shown >= 3 {
			break
		}
		if r.State != workflow.Finished || r.Steps < 1 || r.Steps > 2*workflow.MaxIdeas+1 || r.CacheHits < 0 || r.CacheHits > r.Steps {
			continue
		}
		if shown == 0 {
			title(c, tr("最近任务"))
		}
		shown++
		row := ui.Row(c).Key("completed/"+r.ID).Padding(10, 11).Gap(10).AlignItems(ui.Center).Background(t.Background).Radius(10)
		assets.Enter(c, row).Children(func() {
			assets.Symbol(c, reviewKeep).TextColor(t.Accent)
			ui.Column(c).Basis(0).Grow(1).Gap(4).Children(func() {
				name := r.Title
				if name == "" {
					name = tr("创作画布")
				}
				ui.Text(c, name).FontSize(14).FontWeight(550).MaxLines(2)
				ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
					ui.Text(c, tr("已完成")+" · "+r.Created.Local().Format("01-02 15:04")).FontSize(12).TextColor(t.TextMuted)
					ui.Text(c, fmt.Sprintf("%s · %d / %d", tr("已复用"), r.CacheHits, r.Steps)).FontSize(13).FontFeatures("tnum").FontWeight(550).TextColor(t.Accent)
				})
			})
		})
		assets.QualityPanel(c, r.Trial, r.Quality, m.reviewPair(h, r), true)
	}
}

// Match both handles against this grant's current inbox. Never fall back to
// a media download, a node-cache handle or another device's delivery.
func (m *Model) reviewPair(h *host, r link.Launch) assets.ReviewPair {
	lookup := func(i int) link.Output {
		if m.suspended || m.selected != h || !fullAccess(h) || h.panel != "studio" || h.view.Work.Studio == nil {
			return link.Output{}
		}
		v := h.view.Work.Studio
		if !v.PairPreview || !slices.Contains(v.RecentRuns, r) {
			return link.Output{}
		}
		for _, item := range v.Items {
			if item.ID == r.Takes[i] && item.Format == "mp4" && item.Valid() {
				return item
			}
		}
		return link.Output{}
	}
	if r.Trial.Pick == 0 || r.Takes[0] == "" || r.Takes[1] == "" {
		return assets.ReviewPair{}
	}
	pair := [2]link.Output{lookup(0), lookup(1)}
	if pair[0].ID == "" || pair[1].ID == "" {
		return assets.ReviewPair{}
	}
	return assets.ReviewPair{Key: fmt.Sprintf("%p/%s/%s/%s/%s/%s", h, r.ID, pair[0].ID, pair[0].Digest, pair[1].ID, pair[1].Digest), Load: func(ctx context.Context, i int) ([]byte, error) {
		m.mu.Lock()
		current := lookup(i)
		client := h.client
		m.mu.Unlock()
		if current != pair[i] || ctx.Err() != nil {
			return nil, link.ErrAccess
		}
		return client.FetchPreview(ctx, current, true)
	}}
}
