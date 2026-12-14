package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
)

var iconDuplicate = strokeIcon(`<rect x="8" y="8" width="12" height="13" rx="2"/><path d="M15 5V4a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v10a2 2 0 0 0 2 2"/>`)

func (m *Model) currentModelButton(c *ui.Context, p paint) {
	cfg, cli := m.chatModel()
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
		id = "配置接入"
	}
	read := m.thread().mode != executeMode
	if !read && cfg.ID == "" {
		ui.Text(c, id).TextColor(p.ink2).FontSize(12)
		return
	}
	hint := "编辑成员接入"
	if read {
		hint = "切换私聊模型"
	}
	b := ui.ButtonBase(c).Label(hint).Tooltip(hint+" · "+id).Padding(0, 10).Height(30).Radius(9).AlignItems(ui.Center).Gap(6).Disabled(m.waiting != nil).Background(p.subtle)
	if b.Hovered() {
		b.Background(p.active)
	}
	b.Children(func() {
		ui.Text(c, limited(id, 24)).SingleLine().FontSize(12).TextColor(p.brand)
		ui.Icon(c, iconDown).FontSize(13).TextColor(p.brand)
	})
	if b.Clicked() {
		if read && !m.selectedBlocked() {
			m.pickSource(false)
		} else if cfg.ID != "" {
			m.loadEdit(cfg.ID)
			m.page = pageProvider
			m.settingsTab = 1
			m.palPane = true
		}
	}
}

func (m *Model) dialogue(c *ui.Context, p paint, st core.State, pad, h float32) {
	t := m.thread()
	if t.showLatest || t.follow && t.scroll.MaxY-t.scroll.Y < 44 {
		t.scroll.Y = math.MaxFloat32
	}
	t.follow, t.showLatest = false, false
	ui.Scroll(c).TrackScroll(&t.scroll).Grow(1).Children(func() {
		stack := ui.Column(c).Padding(18, pad, 10, pad).Gap(14)
		if h < 700 {
			stack.Padding(10, pad, 4, pad).Gap(9)
		}
		stack.Children(func() {
			start := max(0, len(t.turns)-6-t.older)
			if start > 0 {
				ui.Row(c).Center().Children(func() {
					m.actionButton(c, p, fmt.Sprintf("更早的对话 · %d", start), iconHistory, false, false, func() { t.older += 6 })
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
				m.question(c, p, nil, post{Text: item.Question, Phase: msg.Phase}, false)
				m.answer(c, p, nil, msg, latest, item.Question)
			}
			if t.pending != "" {
				m.question(c, p, nil, post{Text: t.pending}, false)
			}
			if m.waiting != nil {
				responding(c, p, m.selectedTitle()+" 正在回答…", t.stream)
			}
			m.composerNotices(c, p, st)
		})
	})
	ui.Column(c).Padding(8, pad, 14, pad).Gap(7).Children(func() {
		ui.Scroll(c).MaxHeight(min(215, h*.3)).Children(func() { ui.Column(c).Gap(6).Children(func() { m.modeRow(c, p) }) })
		m.editor(c, p, min(136, max(114, h*.17)))
	})
}
