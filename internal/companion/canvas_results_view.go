package companion

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

var resultIcon = assets.Icon("inbox")

func (m *Model) resultButton(c *ui.Context, h *host, id int) {
	_, entry, ok := h.resultEntry(id)
	if glyph(c, resultIcon, locale.T(c, "节点结果"), ok && entry.Hit, !ok) {
		m.inspectResult(h, id)
	}
}

func resultSize(bytes int64) string {
	if bytes >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(bytes)/(1<<30))
	}
	return studioSize(int(max(0, bytes)))
}

func resultStatus(c *ui.Context, e link.NodeCache) {
	tr := func(k string) string { return locale.T(c, k) }
	t := c.Theme()
	icon, tone, status := historyIcon, t.TextMuted, tr("失效原因")
	if e.Hit {
		icon, tone, status = reviewKeep, t.Accent, tr("可复用")
	} else if e.Reason == "暂无结果" {
		status = tr(e.Reason)
	}
	summary := ui.Column(c).Padding(11, 12).Radius(11).Gap(6).Background(tone.Alpha(.065))
	assets.Change(c, summary, status+e.Reason).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			assets.Symbol(c, icon).TextColor(tone)
			ui.Text(c, status).FontWeight(600).FontSize(assets.LabelSize(c, 14)).TextColor(tone).Grow(1).Basis(0)
			if e.Hit && e.Shared {
				ui.Text(c, tr("跨分支复用")).FontSize(12).TextColor(tone).Shrink(1).MaxLines(2)
			}
		})
		if !e.Hit && e.Reason != "暂无结果" {
			ui.Text(c, tr(e.Reason)).LineHeight(1.35).FontSize(assets.LabelSize(c, 14))
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr("缓存占用")).FontSize(13).TextColor(t.TextMuted).Grow(1).Basis(0)
			ui.Text(c, resultSize(e.Bytes)).FontFeatures("tnum").FontSize(13).FontWeight(550)
		})
		if e.Hit {
			if e.LastReason != "" {
				muted(c, tr("上次重算")+" · "+tr(e.LastReason))
			}
			ui.Text(c, tr("执行时会再次核验缓存。")).FontSize(12).TextColor(t.TextMuted)
		}
	})
}

func (m *Model) nodeResultsPage(c *ui.Context, h *host) {
	s := &h.studio
	r := s.results
	if !r.pin.valid(h) {
		r.pin = resultPin{}
	}
	key, entry, ok := h.resultEntry(r.scope.node)
	if !ok || key != r.scope || r.selected.ID != "" && !slices.Contains(entry.Results, r.selected) {
		r.expire(s)
	}
	tr := func(k string) string { return locale.T(c, k) }
	e := &s.activeCanvas().editor
	idx := e.index(r.scope.node)
	w, height := viewport(c)
	wide := w-m.sideWidth(w) >= 670
	ui.Row(c).AlignItems(ui.Center).Padding(0, 6).Gap(3).Children(func() {
		if glyph(c, back, tr("返回"), false, false) {
			s.canvasBack()
			c.After(time.Millisecond)
			return
		}
		ui.Column(c).Basis(0).Grow(1).Children(func() {
			ui.Text(c, tr("节点结果")).FontSize(16).FontWeight(600).SingleLine()
			if idx >= 0 && !r.expired {
				caption := fmt.Sprintf("%02d / %02d  ·  %s", idx+1, len(e.graph.Nodes), editorTitle(c, r.scope.tool))
				ui.Text(c, caption).FontFeatures("tnum").FontSize(12).TextColor(c.Theme().TextMuted).SingleLine()
			}
		})
		if r.expanded {
			if r.pin.take.Image != nil && m.action(c, tr("取消对照"), xmark, false, false) {
				r.pin = resultPin{}
			}
			m.resultSave(c, h, r, r.selected)
			return
		}
		for _, delta := range []int{-1, 1} {
			icon, label := back, tr("上一步")
			if delta > 0 {
				icon, label = nextIcon, tr("下一步")
			}
			j := idx + delta
			if glyph(c, icon, label, false, r.expired || j < 0 || j >= len(e.graph.Nodes)) {
				m.inspectResult(h, e.graph.Nodes[j].ID)
				c.After(time.Millisecond)
				return
			}
		}
	})
	line(c)
	if s.results != r {
		return
	}
	if r.expired {
		ui.Column(c).Grow(1).Center().Padding(14).Gap(8).Children(func() {
			assets.Feature(c, resultIcon).TextColor(c.Theme().TextMuted)
			muted(c, tr("结果已过期，请刷新。"))
			if m.action(c, tr("刷新"), reload, false, !fullAccess(h)) {
				h.next = time.Time{}
				if l := s.activeLive(); l != nil {
					l.cancelRead()
					l.next = time.Time{}
				}
				if ok && key.room == r.scope.room {
					m.inspectResult(h, key.node)
				} else {
					s.closeResults()
				}
				c.After(time.Millisecond)
			}
		})
		return
	}
	body := ui.Column(c).Basis(0).Grow(1)
	assets.Change(c, body, r.scope).Children(func() {
		if r.expanded {
			section(c, "output-full/"+r.selected.ID, func() { m.resultStage(c, h, r, true, height) })
			return
		}
		list := func() {
			section(c, fmt.Sprintf("node-outputs/%s/%d", key.room, key.node), func() {
				resultStatus(c, entry)
				if r.pin.take.Image != nil && !r.expanded {
					if m.action(c, fmt.Sprintf("A · %02d   %s", r.pin.take.Node, tr("取消对照")), xmark, false, false) {
						r.pin = resultPin{}
					}
				}
				history := false
				for i, item := range entry.Results {
					if !item.Valid() {
						continue
					}
					current := i == 0 && entry.Hit
					if current {
						title(c, tr("当前结果"))
					} else if !history {
						title(c, tr("历史结果"))
						history = true
					}
					m.resultRow(c, h, r, item, wide)
					if !wide && r.selected == item {
						m.resultStage(c, h, r, false, height)
					}
				}
				if len(entry.Results) == 0 && entry.Reason != "暂无结果" {
					muted(c, tr("暂无结果"))
				}
			})
		}
		if !wide {
			list()
			return
		}
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(322).Children(list)
			ui.Box(c).Width(1).Background(c.Theme().Border)
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				if r.selected.ID == "" {
					ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
						assets.Feature(c, resultIcon).TextColor(c.Theme().TextMuted)
						muted(c, tr("预览"))
					})
					return
				}
				assets.Change(c, ui.Column(c).Basis(0).Grow(1), r.selected.Digest).Children(func() {
					section(c, "output-side/"+r.selected.ID, func() {
						title(c, resultPreviewLabel(c, r.selected)+"  ·  "+strings.ToUpper(r.selected.Format))
						m.resultStage(c, h, r, true, height-44)
					})
				})
			})
		})
	})
}

func (m *Model) resultSave(c *ui.Context, h *host, r *nodeInspector, item link.Output) {
	tr := func(k string) string { return locale.T(c, k) }
	dl := h.studio.transfer
	if dl != nil && dl.id == item.ID {
		if glyph(c, xmark, tr("取消"), false, false) {
			h.studio.stopDownload()
		}
		return
	}
	if glyph(c, reviewSave, tr("下载"), false, dl != nil) {
		m.chooseResult(h, r, item, false)
	}
}

func resultPreviewLabel(c *ui.Context, item link.Output) string {
	if item.Format == "mp4" {
		return locale.T(c, "分镜预览")
	}
	return locale.T(c, "预览")
}

func (m *Model) resultRow(c *ui.Context, h *host, r *nodeInspector, item link.Output, wide bool) {
	t := c.Theme()
	selected := r.selected == item
	bg := t.Background
	if selected {
		bg = t.Accent.Alpha(.065)
	}
	when := item.Created.Local().Format("01-02 15:04:05")
	label := resultPreviewLabel(c, item) + " · " + when
	if !previewableResult(item) {
		label = locale.T(c, "下载") + " · " + when
	}
	ui.Row(c).Key("result/" + item.ID).Gap(3).AlignItems(ui.Center).Radius(10).Background(bg).Children(func() {
		b := assets.Control(c).MinHeight(58).Padding(6, 9).Gap(8).AlignItems(ui.Center).Label(label).Basis(0).Grow(1).Disabled(h.studio.transfer != nil)
		b.Children(func() {
			tag(c, strings.ToUpper(item.Format), t.Accent)
			ui.Column(c).Gap(3).Basis(0).Grow(1).Children(func() {
				ui.Text(c, when).FontSize(14).FontFeatures("tnum").FontWeight(550).SingleLine()
				ui.Text(c, studioSize(item.Size)+" · "+item.ID[:6]).FontSize(12).TextColor(t.TextMuted).SingleLine()
			})
			if previewableResult(item) {
				assets.Inline(c, previewIcon).TextColor(t.TextMuted)
			}
		})
		if b.Clicked() && h.studio.transfer == nil {
			preview := previewableResult(item)
			if !selected || !preview || r.picture == nil && r.text == "" {
				m.chooseResult(h, r, item, preview)
			}
			if preview && !wide {
				r.expanded = true
			}
		}
		m.resultSave(c, h, r, item)
	})
}

// Originals are verified by digest. MP4 previews use the authorized host
// storyboard endpoint, not a silent download of the video.
func (m *Model) resultStage(c *ui.Context, h *host, r *nodeInspector, full bool, height float32) {
	tr := func(k string) string { return locale.T(c, k) }
	item := r.selected
	if dl := h.studio.transfer; dl != nil && dl.id == item.ID {
		ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			assets.Activity(c, c.Theme().Accent)
			if dl.storyboard {
				muted(c, tr("分镜预览"))
			} else {
				muted(c, fmt.Sprintf("%d%%", dl.percent))
			}
		})
		return
	}
	if r.note != "" {
		muted(c, tr(r.note))
	}
	if r.picture != nil {
		idx := h.studio.activeCanvas().editor.index(r.scope.node) + 1
		img, base := r.picture, r.pin.take
		if r.expanded && (r.frames != nil || r.pin.output != item && base.Frames != nil) {
			r.player.Controls(c, true)
			img = r.player.At(r.frames, img)
			base.Image = r.player.At(base.Frames, base.Image)
			height -= 56
		} else {
			r.player.Stop()
		}
		if !r.expanded {
			m.materialOffer(c, h, item)
		}
		if ref := r.reusableFrame(h); ref.ID != "" && !r.expanded && m.action(c, tr("重绘副本"), palette, false, false) {
			if r.paintCopy(h, ref) {
				return
			}
		}
		if r.pin.take.Image == nil {
			if m.action(c, tr("设为对照"), nodes, false, false) {
				r.pin = resultPin{scope: r.scope, output: item, take: assets.Take{Frames: r.frames, Image: r.picture, Node: idx, Created: item.Created}}
			}
		} else {
			if r.pin.output != item {
				w, _ := viewport(c)
				assets.CompareTakes(c, base, assets.Take{Image: img, Node: idx, Created: item.Created}, full && (w-m.sideWidth(w) >= 1000 || r.expanded && w-m.sideWidth(w) >= 680), max(300, min(650, height-210)))
				if !r.expanded && m.button(c, tr("展开"), false, false) {
					r.expanded = true
				}
				return
			}
		}
		size := max(float32(144), height-214)
		if r.expanded && r.pin.take.Image == nil {
			size = max(144, size-62)
		}
		if !full {
			size = min(258, height*.29)
		}
		panel := ui.Box(c).Height(size).Background(c.Theme().Background).Radius(11).Clip()
		assets.Enter(c, panel).Children(func() {
			ui.Image(c, img).Fill().Fit(ui.Contain)
			if !r.expanded {
				ui.Box(c).Absolute().Right(4).Bottom(4).Background(c.Theme().Surface).Radius(10).Children(func() {
					if glyph(c, planeIn, tr("展开"), false, false) {
						r.expanded = true
					}
				})
			}
		})
		return
	}
	if r.text != "" {
		if !full {
			ui.Text(c, r.text).FontSize(14).LineHeight(1.4).MaxLines(5)
			if m.button(c, tr("展开"), false, false) {
				r.expanded = true
			}
		} else if item.Format == "md" {
			m.typePicker.Active.Answer(c, r.text, false)
		} else {
			ui.Text(c, r.text).FontSize(14).Selectable().LineHeight(1.4)
		}
		return
	}
	if !previewableResult(item) {
		if full && m.action(c, tr("下载"), reviewSave, true, false) {
			m.chooseResult(h, r, item, false)
		}
		return
	}
	if m.action(c, resultPreviewLabel(c, item), previewIcon, false, false) {
		m.chooseResult(h, r, item, true)
	}
}
