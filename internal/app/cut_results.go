package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// Results stay local to the inspector. Opening an earlier result never
// modifies the graph or makes it the next run's input.
type nodeResults struct {
	baseline      assets.Take
	pinned        link.Output
	pinNode       int
	node          int
	epoch         uint64
	project, room string
	graph         workflow.Canvas
	refs          map[int]workflow.Reference
	entry         link.NodeCache
	steps         []workflow.Step
	selected      int
	preview       *resultPreview
	expanded      bool
	notice        string
}

type resultPreview struct {
	frames        assets.Reel
	player        assets.ReelPlayer
	cancel        context.CancelFunc
	text, problem string
	image         ui.ImageSource
}

func (x *nodeResults) clearPreview() {
	if x.preview != nil && x.preview.cancel != nil {
		x.preview.cancel()
	}
	x.preview = nil
	x.expanded = false
}

func (d *personalDirector) closeNodeResults() {
	if x := d.transfer.results; x != nil {
		x.clearPreview()
		d.transfer.results = nil
	}
}

func (m *Model) resultsButton(c *ui.Context, p paint) {
	d := &m.director
	label := locale.T(c, "节点结果")
	b := assets.Control(c).Label(label).Tooltip(label).MaxWidth(184).Shrink(1).Height(27).Padding(0, 6).Gap(5).AlignItems(ui.Center).Radius(7).Disabled(d.transfer.device != nil)
	fg := assets.Selection(c, b, b, d.transfer.results != nil)
	b.Children(func() {
		assets.PressIcon(c, b, iconInbox).TextColor(fg)
		ui.Text(c, label).FontSize(12).SingleLine().Shrink(1).TextColor(fg)
	})
	if b.Clicked() && d.transfer.device == nil {
		if d.transfer.results != nil {
			d.closeNodeResults()
			return
		}
		d.transfer = canvasTransfer{results: &nodeResults{}}
		if d.live != nil {
			d.live.discussion.open = false
		}
	}
}

// Query the in-memory index only when the draft (including unsent edits),
// grant, project or selected stable node changes. Never read files on paint.
func (m *Model) refreshResults(x *nodeResults, force bool) {
	d := &m.director
	var room string
	if d.live != nil {
		room = d.live.room
	}
	graph, refs, _ := m.desktopCanvas()
	id := d.canvasIDs[d.selected]
	same := x.node == id && x.project == m.repoPath && x.room == room
	if same && !force && x.epoch == d.cacheEpoch && workflow.EqualContent(x.graph, graph) && maps.Equal(x.refs, refs) {
		return
	}
	if x.baseline.Image != nil {
		a, _ := m.desktopNodeCache(x.pinNode)
		if x.project != m.repoPath || x.room != room || !slices.Contains(a.Results, x.pinned) || !workflow.EqualContent(x.graph, graph) {
			x.baseline = assets.Take{}
		}
	}
	if !same || force {
		x.notice = ""
	}
	entry, steps := m.desktopNodeCache(id)
	x.node, x.project, x.room, x.epoch, x.graph, x.refs = id, m.repoPath, room, d.cacheEpoch, graph, refs
	old := x.entry
	x.entry, x.steps = entry, steps
	if same && x.selected < len(entry.Results) && x.selected < len(old.Results) && old.Results[x.selected] == entry.Results[x.selected] {
		if force {
			m.openNodeResult(x, x.selected, false)
		}
		return
	}
	m.openNodeResult(x, 0, false)
}

func readNodeResult(ctx context.Context, dir *os.Root, step workflow.Step, out link.Output) (string, ui.ImageSource, error) {
	if step.Digest != out.Digest || !out.Valid() {
		return "", nil, workflow.ErrOutput
	}
	switch out.Format {
	case "md", "ics":
		data, err := workflow.Read(dir, step.Output)
		if err != nil || len(data) != out.Size || fmt.Sprintf("%x", sha256.Sum256(data)) != step.Digest || !utf8.Valid(data) {
			return "", nil, workflow.ErrOutput
		}
		return string(data), nil, nil
	case "png", "mp4":
		data, err := workflow.Preview(ctx, dir, step)
		if err != nil {
			return "", nil, err
		}
		img, err := ui.DecodeBitmap(data)
		return "", img, err
	default:
		return "", nil, workflow.ErrOutput
	}
}

// Preview errors can also be caused by missing decoders, timeouts or a
// transient I/O problem. Only a confirmed absence or changed digest may
// evict an entry. Re-read on failure only, outside the model lock.
func nodeResultInvalidation(dir *os.Root, step workflow.Step) string {
	if _, err := dir.Lstat(step.Output); errors.Is(err, os.ErrNotExist) {
		return "missing"
	}
	if data, err := workflow.Read(dir, step.Output); err == nil && fmt.Sprintf("%x", sha256.Sum256(data)) != step.Digest {
		return "changed"
	}
	return ""
}

func (m *Model) openNodeResult(x *nodeResults, index int, expand bool) {
	x.clearPreview()
	x.selected = index
	if index >= len(x.steps) || index >= len(x.entry.Results) {
		return
	}
	const stale = "结果已过期，请刷新。"
	preview := &resultPreview{}
	x.preview = preview
	dir, err := m.outputRoot(false)
	if err != nil {
		preview.problem = stale
		return
	}
	x.expanded = expand
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	preview.cancel = cancel
	step, out := x.steps[index], x.entry.Results[index]
	go func() {
		defer cancel()
		var text string
		var img ui.ImageSource
		var frames assets.Reel
		var err error
		if out.Format == "mp4" && out.Valid() && step.Digest == out.Digest {
			var data []byte
			data, err = workflow.MotionPreview(ctx, dir, step)
			if err == nil {
				frames, err = assets.DecodeReel(data)
				if err == nil {
					img = frames[0]
				}
			}
		}
		if img == nil && ctx.Err() == nil {
			text, img, err = readNodeResult(ctx, dir, step, out)
		}
		var invalid string
		if err != nil && !errors.Is(err, workflow.ErrEditor) && ctx.Err() == nil {
			invalid = nodeResultInvalidation(dir, step)
		}
		dir.Close()
		m.mu.Lock()
		defer m.mu.Unlock()
		d := &m.director
		if d.transfer.results != x || x.preview != preview {
			return
		}
		preview.cancel = nil
		// Requests can finish after a remote edit, revocation or change
		// of selection. Reauthorize before publishing any decoded content.
		entry, steps := m.desktopNodeCache(x.node)
		if ctx.Err() != nil || m.repoPath != x.project || d.canvasIDs[d.selected] != x.node || index >= len(entry.Results) || entry.Results[index] != out || index >= len(steps) || steps[index].Output != step.Output {
			preview.problem = stale
		} else if errors.Is(err, workflow.ErrEditor) {
			preview.problem = "请检查 FFmpeg 和 FFprobe"
		} else if err != nil {
			preview.problem = stale
			if invalid != "" && d.cache.Invalidate(step.Output, invalid) {
				m.saveNodeCache()
				x.notice = stale
			}
		} else {
			preview.text, preview.image, preview.frames = text, img, frames
		}
		m.poke()
	}()
}

func nodeResultBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1<<20 {
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
}

func (m *Model) nodeResultInspector(c *ui.Context, p paint, x *nodeResults, split bool) {
	tr := func(s string) string { return locale.T(c, s) }
	d := &m.director
	n := d.nodes(m.canvasModel())[d.selected]
	m.refreshResults(x, false)
	ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
		assets.Symbol(c, planTools[n.kind].icon).TextColor(n.tone(p))
		ui.Text(c, fmt.Sprintf("%02d  %s", n.index, tr(n.title))).FontSize(14).FontWeight(600).Grow(1).Basis(0).SingleLine()
		if glyph(c, p, iconRetry, tr("刷新"), tr("刷新"), false, false, true) {
			m.refreshResults(x, true)
		}
	})
	body := func() {
		entry := x.entry
		failed := x.preview != nil && x.preview.problem != ""
		tone := p.ink2
		label := tr(entry.Reason)
		switch {
		case failed:
			label = tr(x.preview.problem)
			tone = p.amber
		case entry.Hit:
			tone = p.green
			if entry.Shared {
				label = tr("跨分支复用")
			}
		case entry.Reason != "暂无结果":
			tone = p.amber
			label = tr("失效原因") + " · " + label
		}
		assets.Enter(c, ui.Column(c)).Padding(10, 11).Gap(6).Radius(9).Background(p.subtle).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				assets.Inline(c, iconHistory).TextColor(tone)
				ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(tone).Grow(1).Basis(0)
				ui.Text(c, tr("缓存占用")+"  "+nodeResultBytes(entry.Bytes)).FontSize(12).TextColor(p.ink2).MaxWidth(132)
			})
			if x.notice != "" && !failed {
				ui.Text(c, tr(x.notice)).FontSize(12).TextColor(p.amber)
			}
			if entry.LastReason != "" {
				ui.Text(c, tr("上次重算")+" · "+tr(entry.LastReason)).FontSize(12).TextColor(p.ink2)
			}
			if entry.Hit && !failed {
				ui.Text(c, tr("执行时会再次核验缓存。")).FontSize(12).TextColor(p.ink2)
			}
		})
		if x.baseline.Image != nil {
			m.actionButton(c, p, fmt.Sprintf("A · %02d   %s", x.baseline.Node, tr("取消对照")), iconClose, false, false, func() { x.baseline = assets.Take{} })
		}
		if x.preview == nil {
			return
		}
		out := entry.Results[x.selected]
		title := tr("历史结果")
		if x.selected == 0 && entry.Hit {
			title = tr("当前结果")
		}
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, title+"  /  "+strings.ToUpper(out.Format)).FontSize(13).FontWeight(600).Grow(1).Basis(0)
			if glyph(c, p, iconExpand, tr("查看结果"), tr("查看结果"), false, failed || x.preview.cancel != nil, true) {
				x.expanded = true
			}
		})
		if !failed {
			if x.preview.image != nil && x.selected < len(x.steps) {
				m.offerMaterial(c, p, x.steps[x.selected].Output, out.Digest)
				if x.preview == nil {
					return
				}
			}
			if x.preview.image != nil && x.baseline.Image == nil {
				m.actionButton(c, p, tr("设为对照"), iconPanels, false, false, func() {
					x.pinned, x.pinNode = out, x.node
					x.baseline = assets.Take{Frames: x.preview.frames, Image: x.preview.image, Node: n.index, Created: out.Created}
				})
			}
			if n.kind == "shot" && x.preview.image != nil && out.Format == "png" && !workflow.IsCloud(x.graph.Image) && d.canDuplicate(d.selected) && x.selected < len(x.steps) {
				ref := workflow.Reference{Name: x.steps[x.selected].Output, Digest: out.Digest}
				m.actionButton(c, p, tr("重绘副本"), iconPalette, false, !ref.Valid(), func() {
					d.duplicate(d.selected)
					f := &d.sample[d.selected]
					f.reference, f.refPreview = ref, x.preview.image
					f.Mask, f.Denoise = "", 0
					d.paintMask, d.reveal = true, true
					d.closeNodeResults()
				})
				if x.preview == nil {
					return
				}
			}
			x.resultBody(c, p, false)
		}
		for i, item := range entry.Results {
			name := fmt.Sprintf("%s · %02d", tr("历史结果"), i+1)
			b := assets.Control(c).Label(name).Tooltip(item.Created.Local().Format("2006-01-02 15:04:05")).Height(34).Radius(7).Gap(7).Padding(0, 8).AlignItems(ui.Center)
			fg := assets.Selection(c, b, b, i == x.selected)
			b.Children(func() {
				ui.Text(c, fmt.Sprintf("%02d", i+1)).FontSize(11).FontWeight(600).TextColor(fg)
				ui.Text(c, item.Created.Local().Format("01-02  15:04:05")).FontFeatures("tnum").FontSize(12).Grow(1).Basis(0).TextColor(fg).SingleLine()
				ui.Text(c, nodeResultBytes(int64(item.Size))).FontSize(12).TextColor(fg)
				if i == x.selected {
					assets.Inline(c, iconCheck).TextColor(fg)
				}
			})
			if b.Clicked() {
				x.notice = ""
				m.openNodeResult(x, i, false)
			}
		}
	}
	if split {
		ui.Scroll(c.Key(x.node)).Grow(1).Basis(0).Gap(8).Children(body)
	} else {
		ui.Column(c.Key(x.node)).Gap(8).Children(body)
	}
	if x.expanded {
		w, h := c.Size()
		ui.DialogBase(c, &x.expanded, func(bg, panel ui.Element) {
			bg.Background(ui.RGBA(8, 16, 22, .55))
			assets.Enter(c, panel).Width(min(990, w-40)).Height(min(790, h-40)).Radius(12).Clip().Background(p.canvas).Padding(14).Gap(9)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				out := x.entry.Results[x.selected]
				ui.Text(c, tr("查看结果")+"  /  "+strings.ToUpper(out.Format)+"   ·   "+out.Created.Local().Format("2006-01-02 15:04:05")).FontSize(13).FontWeight(600).Grow(1).Basis(0)
				if glyph(c, p, iconClose, tr("关闭"), "Esc", false, false, true) {
					x.expanded = false
				}
			})
			x.resultBody(c, p, true)
		})
	}
}

func (x *nodeResults) resultBody(c *ui.Context, p paint, full bool) {
	a := x.preview
	if a == nil {
		return
	}
	img, base := a.image, x.baseline
	compare := base.Image != nil && img != nil && x.pinned != x.entry.Results[x.selected]
	playing := full && (a.frames != nil || compare && base.Frames != nil)
	if playing {
		a.player.Controls(c, false)
		img = a.player.At(a.frames, img)
		base.Image = a.player.At(base.Frames, base.Image)
	} else if !x.expanded {
		a.player.Stop()
	}
	if compare {
		w, h := c.Size()
		num := slices.IndexFunc(x.graph.Nodes, func(n workflow.CanvasNode) bool { return n.ID == x.node }) + 1
		size := float32(334)
		if full {
			size = min(700, max(180, h-124))
		}
		if playing {
			size -= 44
		}
		assets.CompareTakes(c, base, assets.Take{Node: num, Image: img, Created: x.entry.Results[x.selected].Created}, full && w >= 720, size)
		return
	}
	panel := ui.Column(c).Radius(9).Background(p.subtle).Clip()
	if full {
		panel.Grow(1).Basis(0)
	} else if a.image != nil || a.cancel != nil {
		panel.Height(164)
	}
	assets.Change(c, panel, x.selected).Children(func() {
		switch {
		case a.cancel != nil:
			ui.Box(c).Grow(1).Center().Children(func() { assets.Activity(c, p.brand) })
		case a.problem != "":
			ui.Text(c, locale.T(c, a.problem)).TextColor(p.ink2).FontSize(13).Padding(12)
		case a.image != nil:
			ui.Image(c, img).Fill().Fit(ui.Contain)
		case full:
			ui.Scroll(c).Grow(1).Padding(20).Children(func() { p.fonts.Answer(c, a.text, false) })
		default:
			ui.Column(c).Padding(12).MaxHeight(185).Clip().Children(func() { p.fonts.Answer(c, limited(a.text, 500), false) })
		}
	})
}
