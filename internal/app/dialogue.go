package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/locale"
)

var iconDuplicate = assets.Icon("duplicate")

func (m *Model) currentModelButton(c *ui.Context, p paint, box ui.Element, inline, dismiss bool) {
	cfg, cli, err := m.resolvedChat()
	if m.selectedID == "" || cli == "fake" {
		return
	}
	id := cfg.ModelID
	if cli != "" {
		id = cfg.CLIModel
		if id == "" {
			id = cli
		}
	}
	if id == "" {
		id = locale.T(c, "配置接入")
	}
	read := m.thread().mode != executeMode
	if !read && cfg.ID == "" {
		ui.Text(c, id).TextColor(p.ink2).FontSize(12)
		return
	}
	hint := locale.T(c, "编辑成员接入")
	if read {
		hint = locale.T(c, "切换私聊模型")
	}
	brand, effort := cfg.ProviderID, cfg.Route.Reasoning
	if cli != "" {
		brand, effort = cli, cfg.Effort
	}
	if err != nil {
		id = locale.T(c, "接入已变更，请重新选择")
	}
	id = assets.ModelName(id)
	if effort != "" {
		id += " · " + assets.ChoiceName(c, assets.Efforts, effort)
	}
	d := m.picker
	open := d != nil && d.open && !d.editor && d.owner == m.thread()
	var menu ui.MenuParts
	var b ui.Element
	if read {
		menu = ui.MenuBase(c, &open)
		b = assets.Feedback(c, menu.Trigger)
	} else {
		b = assets.Control(c)
	}
	tip := hint + " · " + brand + " / " + id
	pct := ""
	if read && err == nil {
		window := m.chatWindow(cfg, cli)
		tip += "\n" + assets.WindowHint(c, window)
		pct = assets.WindowPercent(window)
		if cfg.Route.Window > 0 {
			pct = assets.CompactWindow(cfg.Route.Window)
		}
	}
	b.Shrink(1).Label(hint).Tooltip(tip).Padding(0, 6).Height(26).Radius(6).AlignItems(ui.Center).Gap(6).Disabled(m.waiting != nil)
	assets.Selection(c, b, b, open)
	b.Children(func() {
		assets.ProviderMark(c, brand, cli != "", 20)
		fg := p.ink2
		if read && m.thread().source != "" {
			fg = p.brand
		}
		w, _ := c.Size()
		left, _ := m.paneWidths(w)
		if !inline || w-left >= 600 {
			ui.Text(c, id).SingleLine().Shrink(1).MaxWidth(min(154, max(72, w-left-530))).FontSize(12).TextColor(fg)
		}
		if pct != "" && w-left >= 770 {
			ui.Text(c, pct).FontSize(11).TextColor(p.ink2).SingleLine()
		}
		angle := float32(0)
		if open {
			angle = 180
		}
		assets.Inline(c, iconDown).TextColor(p.ink2).Rotate(b.Animate("open", angle, assets.ChangeTime))
	})
	if !read && b.Clicked() && cfg.ID != "" {
		m.loadEdit(cfg.ID)
		m.page = pageProvider
		m.settingsTab = 1
		m.palPane = true
	}
	if !read || !open || m.waiting != nil || dismiss && !b.PressedInside() {
		if d != nil && !d.editor {
			d.open = false
		}
		return
	}
	if d == nil || !d.open || d.owner != m.thread() {
		m.pickSource(false)
		d = m.picker
	}
	if !inline {
		box = b
	}
	m.chatModelMenu(c, p, d, box, menu)
	if !open {
		d.open = false
	}
}

func (m *Model) dialogue(c *ui.Context, p paint, st core.State, pad, h float32) {
	t := m.thread()
	point := &m.sharing.chatPoint
	if t.find.open || m.historyOpen || m.waiting != nil || point.Jump > 0 || len(t.turns) < 3 {
		t.outline = assets.Outline{}
	}
	if t.outline.Open {
		rows := make([]assets.OutlineRow, len(t.turns))
		name := m.selectedTitle()
		for i, v := range t.turns {
			rows[i] = assets.OutlineRow{Question: v.Question, Answer: v.Answer, Speaker: name, Media: v.Files != "", Start: i*2 + 1, End: i*2 + 2}
		}
		t.outline.View(c, rows, point, pad, false)
		return
	}
	if point.Jump > 0 {
		t.older = max(t.older, len(t.turns)-(point.Jump+1)/2+1-6)
		t.showLatest, t.follow = false, false
	}
	t.find.bar(c, p, len(t.turns), func(i int) (string, string) { return t.turns[i].Question, t.turns[i].Answer })
	if t.find.jump > 0 {
		t.older = max(t.older, len(t.turns)-t.find.jump+1-6)
	}
	if t.showLatest || !t.find.open && t.follow && t.scroll.MaxY-t.scroll.Y < 44 {
		t.scroll.Y = math.MaxFloat32
	}
	t.follow, t.showLatest = false, false
	viewport := ui.Scroll(c).TrackScroll(&t.scroll).Grow(1)

	point.Begin(viewport)
	viewport.Children(func() {
		stack := ui.Column(c).Padding(14, pad, 8, pad).Gap(10)
		if h < 700 {
			stack.Padding(10, pad, 4, pad).Gap(9)
		}
		stack.Children(func() {
			start := max(0, len(t.turns)-6-t.older)
			if start > 0 {
				ui.Row(c).Center().Children(func() {
					m.actionButton(c, p, fmt.Sprintf(locale.T(c, "更早的对话 · %d"), start), iconHistory, false, false, func() { t.older += 6 })
				})
			}
			for i := start; i < len(t.turns); i++ {
				item := t.turns[i]
				if m.historyOpen && !strings.Contains(strings.ToLower(item.Question+" "+item.Answer), strings.ToLower(strings.TrimSpace(m.query))) {
					continue
				}
				latest := i == len(t.turns)-1 && m.waiting == nil
				msg := post{ID: m.selectedID, Name: m.selectedTitle(), Text: item.Answer}
				if item.Plan {
					msg.Phase = "plan"
				}
				if latest {
					msg.Usage = t.usage
				}
				question := m.question(c, p, nil, post{Text: item.Question, Phase: msg.Phase}, false)
				t.find.reveal(c, question, i, false)
				point.Observe(c, question, i*2+1)
				answer := m.answer(c, p, nil, msg, latest, item.Question, item.Files)
				t.find.reveal(c, answer, i, true)
				point.Observe(c, answer, i*2+2)
			}
			if t.pending != "" {
				m.question(c, p, nil, post{Text: t.pending}, false)
			}
			if m.waiting != nil {
				responding(c, p, m.selectedTitle()+locale.T(c, " 正在回答…"), t.stream)
			}
			m.composerNotices(c, p, st)
		})
	})
	if t.scroll.MaxY-t.scroll.Y >= 48 {
		ui.Row(c).Center().Children(func() {
			m.actionButton(c, p, locale.T(c, "回到最新"), iconDown, false, false, func() { t.showLatest = true; t.find.open = false })
		})
	}
	ui.Column(c).Padding(4, pad, 12, pad).Gap(5).Children(func() {
		ui.Scroll(c).MaxHeight(min(215, h*.3)).Children(func() { ui.Column(c).Gap(6).Children(func() { m.composeContext(c, p) }) })
		m.editor(c, p, 80, true)
	})
}

func (m *Model) modelInComposer(c *ui.Context) bool {
	w, _ := c.Size()
	left, _ := m.paneWidths(w)
	return (m.thread().mode != executeMode || w-left >= 712) && !m.panels().Editor.Hidden
}
