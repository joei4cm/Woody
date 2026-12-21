package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
)

func (m *Model) roomView(c *ui.Context, p paint) {
	wg, _ := m.activeWorkgroup()
	r := m.groupRoom()
	people := m.speakers()
	busy := m.waiting != nil
	m.subHeader(c, p, false, func() {
		assets.Symbol(c, iconDM).TextColor(p.brand)
		ui.Text(c, wg.Name).Bold().Grow(1).SingleLine()
		pill(c, fmt.Sprintf(locale.T(c, "%d/%d 可发言"), len(people), len(wg.MemberAgentIDs)), p.brand, p.active, p.active)
		if len(r.posts) >= 4 && !busy && r.outline.Button(c, false) {
			r.search = false
			r.query = ""
		}
		if glyph(c, p, iconSearch, locale.T(c, "搜索群聊"), locale.T(c, "搜索群聊"), r.search, false, true) {
			r.search = !r.search
			r.query = ""
			r.reveal = true
		}
		label := locale.T(c, "开启本机保存")
		if r.saved {
			label = locale.T(c, "本机保存中")
		}
		if glyph(c, p, iconArchive, label, label, r.saved, busy || !r.saved && r.storageErr != "", true) {
			if r.saved {
				r.confirmPause = true
			} else {
				r.saved = true
				r.persist()
			}
		}
		if glyph(c, p, iconTrash, locale.T(c, "清空"), locale.T(c, "清空群聊"), false, busy, true) {
			r.confirmClear = true
		}
		ui.Box(c).Width(1).Height(16).Background(p.line)
		if glyph(c, p, iconRelay, locale.T(c, "自动接力"), locale.T(c, "用群聊草稿创建自动接力"), false, busy, true) {
			m.roomTask(r.draft)
			if !m.flow.editing && m.teamError == "" {
				m.autoRoute()
			}
		}
		if glyph(c, p, iconPlan, locale.T(c, "任务工作台"), locale.T(c, "返回任务工作台"), false, busy, true) {
			m.inRoom = false
		}
	})
	w, _ := c.Size()
	left, _ := m.paneWidths(w)
	pad := assets.ReadingInset(w-left, 16)
	if r.confirmPause || r.confirmClear || r.search || r.query != "" {
		ui.Row(c).Padding(10, pad).Gap(8).AlignItems(ui.Center).Children(func() {
			if r.confirmPause {
				ui.Text(c, locale.T(c, "停止保存并移除本机副本？窗口内保留。")).Grow(1).FontSize(12)
				m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { r.confirmPause = false })
				m.actionButton(c, p, locale.T(c, "停止保存"), nil, false, busy, r.pause)
				return
			}
			if r.confirmClear {
				ui.Text(c, locale.T(c, "清空群聊及本机记录？")).Grow(1).TextColor(p.red)
				m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { r.confirmClear = false })
				m.actionButton(c, p, locale.T(c, "确认清空"), nil, false, busy, r.clear)
				return
			}
			singleInput(c, &r.query, m.currentDensity(), p).Grow(1).Placeholder(locale.T(c, "搜索群消息或成员"))
			if glyph(c, p, iconClose, locale.T(c, "清除搜索"), locale.T(c, "收起搜索"), false, false, true) {
				r.query = ""
				r.search = false
				r.reveal = true
			}
		})
	}
	if r.confirmPause || r.confirmClear || r.search || busy || m.sharing.chatPoint.Jump > 0 || len(r.posts) < 4 {
		r.outline = assets.Outline{}
	}
	if r.outline.Open {
		rows := make([]assets.OutlineRow, len(r.posts))
		for i, v := range r.posts {
			row := assets.OutlineRow{Speaker: v.Name, Start: i + 1, End: i + 1}
			if v.ID == "" {
				row.Question = v.Text
			} else {
				row.Answer = v.Text
			}
			rows[i] = row
		}
		r.outline.View(c, rows, &m.sharing.chatPoint, pad, false)
		return
	}
	// mygo updates TrackScroll after View returns. Inspect it only here,
	// never on the goroutine receiving model output.
	if r.reveal || r.follow && r.scroll.MaxY-r.scroll.Y < 32 {
		r.scroll.Y = math.MaxFloat32
	}
	r.reveal, r.follow = false, false
	viewport := ui.Scroll(c).TrackScroll(&r.scroll).Grow(1)
	point := &m.sharing.chatPoint
	point.Begin(viewport)
	viewport.Children(func() {
		ui.Column(c).Padding(14, pad, 8, pad).Gap(11).Children(func() {
			shown := 0
			for idx, msg := range r.posts {
				if !strings.Contains(strings.ToLower(msg.Name+" "+msg.Text+" "+msg.Quote), strings.ToLower(strings.TrimSpace(r.query))) {
					continue
				}
				shown++
				latest := idx == len(r.posts)-1 && !busy || r.query != ""
				if msg.ID == "" {
					point.Observe(c, m.question(c, p, r, msg, latest), idx+1)
				} else {
					point.Observe(c, m.answer(c, p, r, msg, latest, "", ""), idx+1)
				}
			}
			if shown == 0 {
				if r.query != "" {
					ui.Text(c, locale.T(c, "没有匹配的消息")).TextColor(p.ink2)
				} else {
					ui.Column(c).Gap(10).Padding(20).Radius(14).Background(p.subtle).Children(func() {
						ui.Text(c, locale.T(c, "把问题交给工作组")).Bold().FontSize(19)
						ui.Text(c, locale.T(c, "自由讨论依次发言，头脑风暴先独立提案再汇总。输入 @名字 可以点名。")).FontSize(14).TextColor(p.ink2)
						m.actionButton(c, p, locale.T(c, "起草一次方案评审"), iconPrompt, false, busy || r.draft != "", func() {
							r.draft = locale.T(c, "请从实现成本和回归风险两方面评审这个方案。列出分歧、验证办法和可独立验收的任务。\n方案内容：")
						})
					})
				}
			}
			if busy {
				responding(c, p, r.active+locale.T(c, "  正在发言…"), r.stream)
			}

		})
	})

	if !m.showEditor(c, p) {
		return
	}
	ui.Column(c).Padding(4, pad, 9, pad).Gap(5).Children(func() {
		for _, v := range []string{r.storageErr, r.notice} {
			if v != "" {
				ui.Text(c, locale.T(c, v)).FontSize(12).TextColor(p.amber)
			}
		}
		if r.mode != "" {
			ui.Scroll(c).MaxHeight(64).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Wrap().Children(func() {
					for i, s := range people {
						on := r.targets[s.id]
						if r.mode == "host" {
							on = r.host == s.id || r.host == "" && i == 0
						}
						b := assets.Control(c).Label(s.name).Tooltip(s.name).Height(30).Gap(6).Padding(0, 8).AlignItems(ui.Center).Radius(15).Disabled(busy)
						col := p.ink2
						if on || b.Hovered() {
							b.Background(p.active)
							col = p.brand
						}
						b.Children(func() {
							m.avatarBadge(c, p, s.cfg.AvatarID, s.id, 20, avatarInitial(s.name), col)
							ui.Text(c, limited(s.name, 14)).TextColor(col).FontSize(12).SingleLine()
							if on {
								assets.Inline(c, iconReady).TextColor(col)
							}
						})
						if b.Clicked() {
							r.notice = ""
							if r.mode == "host" {
								r.host = s.id
							} else {
								r.targets[s.id] = !r.targets[s.id]
							}
						}
					}
				})
			})
		}
		if r.mode == "ideas" && r.pendingBrief != "" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locale.T(c, "已保留原草稿，发送前可追加本项目的目标和验收标准。")).FontSize(12).TextColor(p.ink2).Basis(0).Grow(1).Tooltip(r.pendingBrief)
				m.actionButton(c, p, locale.T(c, "追加项目简报"), iconPlus, false, busy, r.appendBrief)
				if glyph(c, p, iconClose, locale.T(c, "关闭"), locale.T(c, "关闭"), false, false, true) {
					r.pendingBrief = ""
				}
			})
		}
		var offer assets.PromptOffer
		if l := len(r.posts); l > 0 && !busy && r.quote == "" && r.draft == "" && r.pendingBrief == "" {
			last := r.posts[l-1]
			if last.ID != "" && !last.Failed {
				if !m.overlayOpen() {
					offer = r.next.Show(c, "", last.Text, l, assets.PromptContext{Team: true}, &m.habits)
				}
			}
		}
		queue, err := r.schedule(people)
		box := assets.Composer(c.Key("group-composer"))
		box.Children(func() {
			if r.quote != "" {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(3).Radius(2).Height(18).Background(p.brand)
					ui.Text(c, r.quote).SingleLine().Grow(1).TextColor(p.ink2).FontSize(12)
					if glyph(c, p, iconClose, locale.T(c, "取消引用"), locale.T(c, "取消引用"), false, false, true) {
						r.quote = ""
					}
				})
			}
			height := m.editorSize(c, 48+assets.DraftHeight(c, r.draft, w-left-2*pad-30, assets.ReadingSize(c, 14), 90))
			area := ui.TextAreaBase(c, &r.draft).Height(height-48).Padding(3, 4).Label(locale.T(c, "群聊消息")).FontSize(assets.ReadingSize(c, 14)).Placeholder(locale.T(c, "问问工作组，或用 @ 点名…"))
			offer.Bind(area, &r.draft)
			if r.focus {
				area.Focus()
				r.focus = false
			}
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Row(c).Gap(2).Children(func() {
					for _, mode := range []struct {
						id, label string
						ic        *ui.SVG
					}{{"", locale.T(c, "自由讨论"), iconGroup}, {"ideas", locale.T(c, "头脑风暴"), iconPrompt}, {"host", locale.T(c, "主持人"), iconAgentWoody}, {"target", locale.T(c, "指定发言"), iconDM}} {
						b := assets.Control(c).Height(24).Radius(6).Padding(0, 7).Gap(5).Center().Label(mode.label).Tooltip(mode.label).Disabled(busy)
						active := r.mode == mode.id
						col := assets.Selection(c, b, b, active)
						b.Children(func() {
							assets.PressIcon(c, b, mode.ic).TextColor(col)
							if active {
								ui.Text(c, mode.label).FontSize(12).Bold().TextColor(col)
							}
						})
						if b.Clicked() {
							if mode.id != r.mode {
								r.pendingBrief = ""
							}
							r.mode = mode.id
							clear(r.targets)
							r.notice = ""
						}
					}
				})
				ui.Box(c).Grow(1)
				if busy {
					m.actionButton(c, p, locale.T(c, "停止本轮"), iconStop, false, false, m.waiting)
				} else {
					if err == nil {
						ui.Text(c, fmt.Sprintf(locale.T(c, "%d 次请求"), len(queue))).FontSize(12).TextColor(p.ink2)
					}
					canSend := err == nil && strings.TrimSpace(r.draft) != "" && !m.overlayOpen()
					clicked := assets.Send(c, iconSend, locale.T(c, "发送"), locale.T(c, "发送 · Ctrl Enter"), !canSend, 30)
					if canSend && (clicked || pressedOnce(c, ui.Cmd, ui.KeyEnter)) {
						m.sendRoom()
					}
				}
			})
			m.editorGrip(c, height)
		})
		hint := locale.T(c, "群聊只读，后续发言人可见群历史 · 调用可能计费")
		if r.mode == "ideas" && err == nil {
			hint = fmt.Sprintf(locale.T(c, "%d 人独立提案 · %s 汇总 · 只读，调用可能计费"), len(queue)-1, limited(queue[0].name, 14))
		}
		if err != nil {
			hint = locale.T(c, err.Error())
		}
		ui.Text(c, hint).TextColor(p.ink2).FontSize(11.5)
	})
}
