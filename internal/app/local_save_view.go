package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/locale"
)

func (m *Model) openSaves(review bool) {
	m.saveControls = saveControls{reviewOpen: review}
	m.historyOpen = !review
	m.describeSave(review)
}
func (m *Model) describeSave(review bool) {
	t := m.thread()
	if review && !t.savedReview || !review && !t.savedChat {
		return
	}
	s, err := m.readSave(review)
	if err != nil {
		m.problem = err.Error()
		return
	}
	when := s.Saved.Local().Format("2006-01-02 15:04")
	if review {
		r := s.Review
		m.message = fmt.Sprintf("%s · %s · 第 %d 轮\n%s", when, r.Branch, len(r.Rounds), r.Rounds[len(r.Rounds)-1].Task.Description)
	} else {
		c := s.Conversation
		title := c.Draft
		if title == "" && len(c.Turns) > 0 {
			title = c.Turns[len(c.Turns)-1].Question
		}
		m.message = fmt.Sprintf("本机存档 · %s · %d 轮   %s", when, len(c.Turns), title)
	}
}
func (m *Model) saveDialog(c *ui.Context, p paint, review bool) {
	open := &m.historyOpen
	if review {
		open = &m.reviewOpen
	}
	if !*open {
		return
	}
	t := m.thread()
	ui.DialogBase(c, open, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(back, panel, p, 616)
		title := locale.T(c, "对话记录 · ") + m.selectedTitle()
		saved := t.savedChat
		storing := review && m.sessionState() == core.StateReviewing
		if review {
			saved = t.savedReview
			title = locale.T(c, "本机审查存档")
			if storing {
				title = locale.T(c, "保存审查进度")
			}
		}
		ui.Text(c, title).Bold().FontSize(18).SingleLine()
		if !review {
			m.historyList(c, p, t)
		}
		if m.message != "" {
			ui.Column(c).Padding(12).Radius(10).Background(p.subtle).Children(func() {
				ui.Text(c, m.message).FontSize(13).TextColor(p.ink2).MaxLines(2)
			})
		}
		hint := locale.T(c, "仅在本机明文保存当前成员的对话、草稿与方案，不保存引用附件。恢复后，最近 6 轮会随下次请求发送。")
		if storing {
			hint = locale.T(c, "在本机明文保存任务描述与各轮改动文件的旧内容。可能包含敏感代码。变更后请重新保存。")
		}
		if review && !storing {
			hint = locale.T(c, "仅在分支、提交和工作区均匹配时恢复。草稿将替换为任务描述。恢复不会写入仓库，测试需重新运行。")
		}
		ui.Text(c, hint).FontSize(13).TextColor(p.ink2)
		if m.problem != "" {
			ui.Text(c, locale.T(c, m.problem)).FontSize(13).TextColor(p.red).MaxLines(3)
		}
		if m.pending != "" {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				msg := map[string]string{
					"覆盖存档": locale.T(c, "此成员的上一份存档会被替换。"),
					"恢复对话": locale.T(c, "将替换窗口中的对话、草稿、方案与引用。"),
					"恢复审查": locale.T(c, "将替换当前草稿，移除方案和引用。"),
					"删除存档": locale.T(c, "只删除本机存档，当前窗口内容保留。"),
					"清空对话": locale.T(c, "移除本窗口中的对话、方案与引用，保留草稿。"),
				}[m.pending]
				ui.Text(c, msg).FontSize(12).TextColor(p.amber).Grow(1)
				m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { m.pending = "" })
				m.actionButton(c, p, locale.Confirm(c, m.pending), nil, true, false, func() { m.saveAction(review, m.pending) })
			})
			return
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			busy := m.waiting != nil || m.opening
			if !review {
				m.actionButton(c, p, locale.T(c, "清空对话"), nil, false, busy || t.input == nil && len(t.turns) == 0 && t.proposal == "" && len(t.attachments) == 0, func() { m.pending = "清空对话" })
			}
			if saved {
				m.actionButton(c, p, locale.T(c, "删除存档"), nil, false, busy, func() { m.pending = "删除存档" })
			}
			ui.Box(c).Grow(1)
			m.actionButton(c, p, locale.T(c, "关闭"), nil, false, false, func() { *open = false })
			if saved && !storing {
				label := "恢复对话"
				if review {
					label = "恢复审查"
				}
				m.actionButton(c, p, locale.T(c, label), nil, review, busy, func() {
					if t.input != nil || m.draft != "" || !review && len(t.turns) != 0 || len(t.attachments) != 0 || t.proposal != "" {
						m.pending = label
						return
					}
					m.saveAction(review, label)
				})
			}
			if !review || storing {
				label := "保存会话"
				if review {
					label = "保存进度"
				}
				if saved {
					label = "覆盖存档"
				}
				empty := !review && len(t.turns) == 0 && m.draft == "" && t.proposal == ""
				m.actionButton(c, p, locale.T(c, label), nil, true, busy || empty, func() {
					if saved {
						m.pending = label
						return
					}
					m.saveAction(review, label)
				})
			}
		})
	})
}

func (m *Model) saveAction(review bool, label string) {
	m.problem, m.pending = "", ""
	var err error
	switch label {
	case "清空对话":
		t := m.thread()
		t.turns, t.proposal, t.attachments, t.input = nil, "", nil, nil
		t.usage, t.reply, t.pending = "", "", ""
		t.sample = contextSample{}
		t.lastReply, t.repeatable, t.replySummary, t.find = turn{}, false, "", transcriptFind{}
		t.older, t.showLatest = 0, true
		m.historyOpen = false
	case "删除存档":
		err = m.deleteSave(review)
		if err == nil {
			m.message = ""
			if review && m.sessionState() != core.StateReviewing {
				m.reviewOpen = false
			}
		}
	case "恢复对话", "恢复审查":
		err = m.restoreSave(review)
		if err == nil {
			m.historyOpen, m.reviewOpen = false, false
		}
	case "保存会话", "保存进度", "覆盖存档":
		err = m.writeSave(review)
		if err == nil {
			m.describeSave(review)
		}
	}
	if err != nil {
		m.problem = err.Error()
	}
}

func (m *Model) historyList(c *ui.Context, p paint, t *thread) {
	if len(t.turns) == 0 {
		return
	}
	singleInput(c, &m.query, m.currentDensity(), p).Placeholder(locale.T(c, "搜索当前会话中的提问和回答"))
	q := strings.ToLower(strings.TrimSpace(m.query))
	ui.Scroll(c).MaxHeight(236).Children(func() {
		ui.Column(c).Gap(12).Children(func() {
			found := false
			for i := len(t.turns) - 1; i >= 0; i-- {
				item := t.turns[i]
				if q != "" && !strings.Contains(strings.ToLower(item.Question+"\n"+item.Answer), q) {
					continue
				}
				found = true
				card := ui.Column(c).Gap(6).Padding(12).Radius(12).Background(p.subtle)
				card.Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Text(c, item.Question).Bold().TextColor(p.brand).SingleLine().Grow(1)
						m.messageActions(c, p, nil, post{ID: m.selectedID, Name: m.selectedTitle(), Text: item.Answer}, card.Hovered() || card.FocusWithin() || i == len(t.turns)-1)
						if cfg, cli := m.selection(); (cli != "" || cfg.Route.Edit) && item.Plan && glyph(c, p, iconPlay, locale.T(c, "使用此方案"), locale.T(c, "使用此方案"), false, m.waiting != nil, true) {
							m.useTurn(item)
						}
					})
					ui.Text(c, item.Answer)
				})
			}
			if !found {
				ui.Text(c, locale.T(c, "没有匹配的对话")).TextColor(p.ink2)
			}
		})
	})
}
