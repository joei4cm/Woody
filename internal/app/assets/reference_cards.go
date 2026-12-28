package assets

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/redact"
	"woody/internal/workflow"
)

// CueLibrary only receives the public album. No private inbox or filenames.
type CueLibrary struct {
	Items []link.Output
	Cards []link.ReferenceCard
	Album *MaterialPanel
	Busy  bool
	Load  func(link.Output)
	Edit  func(link.ReferenceCard, bool) bool
}

type cueShelf struct {
	open    bool
	chosen  link.Output
	pinned  link.ReferenceCard
	confirm string
	before  workflow.Canvas
}

func (e *CueEdit) Reference(id int) (link.Output, bool) {
	_, ok := e.targets[id]
	return e.chosen, ok && e.open && e.chosen.ID != ""
}

func (e *CueEdit) canUseImage(g *workflow.Canvas) bool {
	if g.Image == "" || workflow.IsCloud(g.Image) || !workflow.IsImage(g.Image) || e.before.Image != g.Image {
		return false
	}
	for id := range e.targets {
		n, prev := g.Node(id), e.before.Node(id)
		if n == nil || prev == nil || n.Tool != "shot" || n.Frame != prev.Frame || n.Sampling.Mark() != prev.Sampling.Mark() || n.Sampling.Control != prev.Sampling.Control {
			return false
		}
		if n.Sampling.Compact {
			return false
		}
	}
	return true
}

// Standard ComfyUI image-to-image: a full editable mask sends the reference
// through VAEEncode. Preserve LoRA and ControlNet, never substitute a masked
// reference or an existing source without an explicit replacement action.
func (e *CueEdit) applyImage(g *workflow.Canvas, lib CueLibrary) bool {
	if !e.pinned.Valid() || e.chosen.ID != e.pinned.ID || e.chosen.Format != "png" || e.scene != e.pinned.Scene ||
		!slices.Contains(lib.Cards, e.pinned) || !slices.Contains(lib.Items, e.chosen) ||
		lib.Album == nil || lib.Album.Selected != e.chosen || lib.Album.Picture == nil || !e.canUseImage(g) {
		return false
	}
	next := g.Clone()
	if next.ApplyCue(e.scene, e.targets, e.pinned.Card) != nil {
		return false
	}
	for id := range e.targets {
		n := next.Node(id)
		n.Frame = e.chosen.ID
		n.Sampling.Mask = ""
		n.Sampling.InvertMask()
		n.Sampling.Denoise = .55
	}
	if !next.ValidDraft() {
		return false
	}
	*g = next
	return true
}

func (e *CueEdit) shelf(c *ui.Context, h float32, g *workflow.Canvas, lib CueLibrary) (applied bool) {
	t := c.Theme()
	tr := func(key string) string { return locale.T(c, key) }
	btn := func(label string, on, disabled bool) bool {
		b := Control(c).Height(h).Padding(0, 9).MaxWidth(178).Radius(8).Label(label).Tooltip(label).Center().Disabled(disabled)
		fg := Selection(c, b, b, on)
		b.Children(func() { ui.Text(c, label).FontSize(13).FontWeight(550).TextColor(fg).SingleLine() })
		return !disabled && b.Clicked()
	}
	hint := func(label string) { ui.Text(c, tr(label)).TextColor(t.TextMuted).FontSize(12).LineHeight(1.4) }
	p := lib.Album
	p.Recheck(lib.Items)
	var pngs []link.Output
	for _, o := range lib.Items {
		if o.Valid() && o.Format == "png" {
			pngs = append(pngs, o)
		}
	}
	if len(pngs) == 0 {
		hint("尚无共享素材")
		hint("从节点结果或交付物添加 PNG 或 MP4")
		return
	}
	get := func(id string) link.ReferenceCard {
		for _, r := range lib.Cards {
			if r.ID == id && r.Scene == e.scene && r.Valid() {
				return r
			}
		}
		return link.ReferenceCard{}
	}
	if e.chosen.ID != "" && (!slices.Contains(pngs, e.chosen) || e.pinned != get(e.chosen.ID)) {
		e.chosen, e.pinned, e.confirm = link.Output{}, link.ReferenceCard{}, ""
		e.problem = "主机状态已更新，请重新核对"
	}
	ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tr("参考资产")).Grow(1).Basis(0).FontSize(13).FontWeight(550)
		ui.Text(c, fmt.Sprintf("%s × %d", tr("应用节点"), len(e.targets))).FontSize(12).TextColor(t.Accent)
	})
	ui.Row(c).Wrap().Gap(4).Children(func() {
		for _, o := range pngs {
			card := get(o.ID)
			name := card.Card.Name
			if name == "" {
				name = "PNG"
			}
			label := name + " · " + o.ID[:4]
			if btn(label, e.chosen == o, lib.Busy) {
				e.chosen, e.pinned, e.confirm, e.problem = o, card, "", ""
				if p.Selected != o || p.Picture == nil {
					lib.Load(o)
				}
			}
		}
	})
	if e.problem != "" {
		ui.Text(c, tr(e.problem)).FontSize(12).TextColor(t.Warning)
	}
	if e.chosen.ID == "" {
		hint("选择参考图")
		return
	}
	ready := p.Selected == e.chosen && p.Picture != nil
	Change(c, ui.Column(c).Gap(6), e.chosen.ID).Children(func() {
		ui.Box(c).Height(145).Radius(9).Background(t.Accent.Alpha(.06)).Center().Clip().Children(func() {
			if ready {
				ui.Image(c, p.Picture).Fill().Fit(ui.Contain)
			} else if p.Pending {
				Activity(c, t.Accent)
			} else if btn(tr("预览"), true, lib.Busy) {
				lib.Load(e.chosen)
			}
		})
		if p.Note != "" && p.Selected == e.chosen {
			hint(p.Note)
		}
		card := e.pinned.Card
		saved := card.Name != ""
		if !saved {
			card = workflow.Cue{Name: strings.TrimSpace(e.draft.Name), Description: strings.TrimSpace(e.draft.Description)}
		}
		if card.Name == "" || !(workflow.Continuity{Character: card}).Safe(redact.Environment().String) {
			hint("请先填写卡片名称和描述")
			return
		}
		ui.Text(c, card.Name).FontWeight(600).FontSize(15)
		ui.Text(c, card.Description).FontSize(13).LineHeight(1.4)
		if e.confirm != "" {
			switch e.confirm {
			case "保存卡片":
				hint("共享给所有完整权限设备，包括以后配对的设备。")
			case "撤销共享卡片":
				hint("已下载或用于共享画布的副本会保留。")
			case "替换参考图":
				hint("替换所选分镜的参考图和蒙版")
			}
			ui.Row(c).Gap(5).Wrap().Children(func() {
				if btn(tr("取消"), false, false) {
					e.confirm = ""
					return
				}
				if btn(tr("确认"), true, lib.Busy || (!ready && e.confirm != "撤销共享卡片")) {
					if e.confirm == "替换参考图" {
						applied = e.applyImage(g, lib)
						if !applied {
							e.problem = "主机状态已更新，请重新核对"
						}
					} else {
						entry := e.pinned
						if !saved {
							entry = link.ReferenceCard{ID: e.chosen.ID, Scene: e.scene, Card: card}
						}
						if lib.Edit(entry, saved) {
							e.chosen, e.pinned = link.Output{}, link.ReferenceCard{}
						} else {
							e.problem = "主机状态已更新，请重新核对"
						}
					}
					e.confirm = ""
				}
			})
			return
		}
		if !saved {
			if btn(tr("保存卡片"), true, !ready || lib.Busy) {
				e.confirm = "保存卡片"
			}
			return
		}
		can := e.canUseImage(g)
		if can {
			hint("图生图 · 全图重绘 55%")
		} else {
			hint("仅支持本地标准分镜")
		}
		ui.Row(c).Wrap().Gap(5).Children(func() {
			if btn(tr("应用参考图"), true, !can || !ready || lib.Busy) {
				for id, before := range e.targets {
					n := g.Node(id)
					if n.Frame != "" || n.Sampling.UsesFrame() || before.Name != "" && before != card {
						e.confirm = "替换参考图"
						return
					}
				}
				applied = e.applyImage(g, lib)
				if !applied {
					e.problem = "主机状态已更新，请重新核对"
				}
			}
			if btn(tr("仅用文字"), false, lib.Busy) {
				e.draft, e.open, e.problem = card, false, ""
			}
			if btn(tr("撤销共享卡片"), false, lib.Busy) {
				e.confirm = "撤销共享卡片"
			}
		})
	})
	return
}
