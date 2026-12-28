package assets

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
	"woody/internal/redact"
	"woody/internal/workflow"
)

var cueBack = Icon("back")
var cuePeople = Icon("group")
var cueScene = Icon("palette")
var cuePlus = Icon("plus")
var cueCheck = Icon("check")

func cueTitle(c *ui.Context, scene bool) (string, *ui.SVG) {
	if scene {
		return locale.T(c, "场景卡"), cueScene
	}
	return locale.T(c, "角色卡"), cuePeople
}

// CueButtons keeps both attached cards visible directly below a prompt.
func CueButtons(c *ui.Context, touch bool, cards workflow.Continuity, open func(scene bool)) {
	h := float32(30)
	if touch {
		h = 44
	}
	ui.Row(c).Gap(5).Children(func() {
		for _, scene := range []bool{false, true} {
			label, icon := cueTitle(c, scene)
			card := cards.Card(scene)
			b := Control(c).Grow(1).Basis(0).Height(h).AlignItems(ui.Center).Padding(0, 8).Gap(5).Radius(8).Label(label).Tooltip(strings.TrimSpace(label + "  " + card.Name))
			fg := Selection(c, b, b, card.Name != "")
			b.Children(func() {
				PressIcon(c, b, icon).TextColor(fg)
				title := label
				if card.Name != "" {
					title = card.Name
				}
				ui.Text(c, title).FontSize(13).Grow(1).Basis(0).SingleLine().TextColor(fg)
				if card.Name == "" {
					Inline(c, cuePlus).TextColor(fg)
				}
			})
			if b.Clicked() {
				open(scene)
			}
		}
	})
}

// CueEdit is local until Apply. Keep targets by stable ID so a collaborator
// moving nodes or changing another card cannot redirect a pending edit.
type CueEdit struct {
	cueShelf
	id      int
	scene   bool
	draft   workflow.Cue
	targets map[int]workflow.Cue
	problem string
}

func EditCue(g workflow.Canvas, scene bool) *CueEdit {
	n := g.Node(g.Selected)
	if n == nil || !n.AcceptsCards() {
		return nil
	}
	card := n.Sampling.Continuity.Card(scene)
	e := &CueEdit{id: g.Selected, scene: scene, draft: card, targets: map[int]workflow.Cue{g.Selected: card}}
	if card.Name != "" {
		for _, other := range g.Nodes {
			if other.Sampling.Continuity.Card(scene) == card {
				e.targets[other.ID] = card
			}
		}
	}
	return e
}

func (e *CueEdit) Panel(c *ui.Context, touch bool, g *workflow.Canvas, watch func(ui.Element), lib CueLibrary) (closed, applied bool) {
	if e == nil || g == nil || g.Selected != e.id || g.Node(e.id) == nil {
		return true, false
	}
	t := c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	title, ic := cueTitle(c, e.scene)
	h := float32(30)
	if touch {
		h = 44
	}
	Enter(c, ui.Column(c)).Radius(10).Gap(8).Background(t.Surface).Border(1, t.Border).Padding(10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			Symbol(c, ic).TextColor(t.Accent)
			ui.Text(c, title).FontSize(15).FontWeight(600).Basis(0).Grow(1).SingleLine()
			if lib.Album != nil {
				key, icon := "参考资产", MaterialIcon
				if e.open {
					key, icon = "返回", cueBack
				}
				b := Control(c).Height(h).Label(tr(key)).Center().Gap(4).Radius(7).Padding(0, 7)
				fg := Selection(c, b, b, e.open)
				b.Children(func() { Inline(c, icon).TextColor(fg); ui.Text(c, tr(key)).FontSize(13).TextColor(fg) })
				if b.Clicked() {
					e.open = !e.open
					e.before = g.Clone()
					e.problem, e.confirm = "", ""
				}
			}
			b := Control(c).Height(h).Label(tr("取消")).Padding(0, 6).Center().Radius(7)
			fg := Selection(c, b, b, false)
			b.Children(func() { ui.Text(c, tr("取消")).FontSize(13).TextColor(fg) })
			if b.Clicked() {
				closed = true
			}
		})
		if e.open && lib.Album != nil {
			applied = e.shelf(c, h, g, lib)
			closed = closed || applied
			return
		}
		cards := g.Cards(e.scene)
		if len(cards) > 0 {
			ui.Row(c).Wrap().Gap(4).Children(func() {
				for i, v := range cards {
					b := Control(c.Key(i)).Label(v.Name).Tooltip(v.Description).Radius(8).Height(h).MaxWidth(145).Center().Padding(0, 9)
					fg := Selection(c, b, b, e.draft == v)
					b.Children(func() { ui.Text(c, v.Name).FontSize(13).TextColor(fg).SingleLine() })
					if b.Clicked() {
						e.draft = v
						e.problem = ""
					}
				}
			})
		}
		watch(ui.TextInput(c.Key("cue-name"), &e.draft.Name).Label(tr("显示名称")).Placeholder(tr("显示名称")).FontSize(14).Padding(0, 9).Height(h+2).Radius(8).Border(1, InputBorder(c)).Background(t.Background))
		hint := tr("外貌、服饰与标志物")
		if e.scene {
			hint = tr("地点、光线与色调")
		}
		watch(ui.TextAreaBase(c.Key("cue-description"), &e.draft.Description).Label(tr("描述")).Placeholder(hint).FontSize(14).LineHeight(1.4).Height(82).Padding(9).Radius(8).Border(1, InputBorder(c)).Background(t.Background))
		ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, tr("应用节点")).Grow(1).Basis(0).FontSize(13).FontWeight(550)
			ui.Text(c, fmt.Sprintf("× %d", len(e.targets))).FontSize(12).TextColor(t.Accent)
		})
		ui.Row(c).Gap(4).Wrap().Children(func() {
			for i, n := range g.Nodes {
				if !n.AcceptsCards() {
					continue
				}
				_, on := e.targets[n.ID]
				num := fmt.Sprintf("%02d", i+1)
				label := tr("应用节点") + " " + num
				b := Control(c.Key(n.ID)).Height(h).MinWidth(h).AlignItems(ui.Center).Padding(0, 6).Gap(4).Radius(8).Label(label).Tooltip(num + " · " + n.Text)
				fg := Selection(c, b, b, on)
				b.Children(func() {
					icon := cuePlus
					if on {
						icon = cueCheck
					}
					Inline(c, icon).TextColor(fg)
					ui.Text(c, num).FontSize(12).FontFeatures("tnum").TextColor(fg)
				})
				if b.Clicked() && n.ID != e.id {
					if on {
						delete(e.targets, n.ID)
					} else {
						e.targets[n.ID] = n.Sampling.Continuity.Card(e.scene)
					}
					e.problem = ""
				}
			}
		})
		card := workflow.Cue{Name: strings.TrimSpace(e.draft.Name), Description: strings.TrimSpace(e.draft.Description)}
		sample := g.Node(e.id).Sampling.Continuity
		sample.Set(e.scene, card)
		incomplete := card.Name == "" || card.Description == ""
		invalid := !incomplete && !sample.Safe(redact.Environment().String)
		if invalid {
			ui.Text(c, tr("请缩短内容并移除凭据")).FontSize(12).TextColor(t.Warning)
		} else if !incomplete {
			ui.Column(c).Gap(4).Padding(9).Background(t.Accent.Alpha(.06)).Radius(8).Children(func() {
				ui.Text(c, tr("提示词预览")).FontSize(12).FontWeight(550).TextColor(t.Accent)
				ui.Text(c, sample.Prompt(g.Node(e.id).Text)).FontSize(13).LineHeight(1.4).MaxLines(4)
			})
		}
		if e.problem != "" {
			ui.Text(c, tr(e.problem)).FontSize(12).TextColor(t.Warning)
		}
		save := func(v workflow.Cue) {
			if g.ApplyCue(e.scene, e.targets, v) != nil {
				e.problem = "请检查工作流"
				return
			}
			closed, applied = true, true
		}
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			if e.targets[e.id].Name != "" {
				label := tr("移除卡片")
				b := Control(c).Label(label).Tooltip(label).Center().Height(h+2).MinWidth(h).Radius(8).Padding(0, 8)
				fg := Selection(c, b, b, false)
				b.Children(func() { ui.Text(c, label).FontSize(13).TextColor(fg) })
				if b.Clicked() {
					save(workflow.Cue{})
				}
			}
			label := tr("应用到画布")
			disabled := invalid || incomplete
			b := Control(c).Label(label).Height(h + 2).Center().Radius(8).Basis(0).Grow(1).Disabled(disabled)
			b.Children(func() {
				fg := ActionFace(c, b, true, disabled, 1, 8)
				ui.Text(c, label).FontWeight(550).FontSize(13).TextColor(fg).SingleLine()
			})
			if !disabled && b.Clicked() {
				save(card)
			}
		})
	})
	return
}
