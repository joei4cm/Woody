package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (m *Model) roomView(c *ui.Context, p paint) {
	wg, _ := m.activeWorkgroup()
	r := m.groupRoom()
	people := m.speakers()
	busy := m.waiting != nil
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconDM).FontSize(18).TextColor(p.brand)
		ui.Text(c, wg.Name).Bold().Grow(1).SingleLine()
		pill(c, fmt.Sprintf("%d/%d 可发言", len(people), len(wg.MemberAgentIDs)), p.brand, p.active, p.active)
		if glyph(c, p, iconSearch, "搜索群聊", "搜索群聊", r.search, false, true) {
			r.search = !r.search
			r.query = ""
			r.reveal = true
		}
		label := "开启本机保存"
		if r.saved {
			label = "本机保存中"
		}
		if glyph(c, p, iconArchive, label, label, r.saved, busy || !r.saved && r.storageErr != "", true) {
			if r.saved {
				r.confirmPause = true
			} else {
				r.saved = true
				r.persist()
			}
		}
		if glyph(c, p, iconTrash, "清空", "清空群聊", false, busy, true) {
			r.confirmClear = true
		}
		ui.Box(c).Width(1).Height(16).Background(p.line)
		if glyph(c, p, iconRelay, "自动接力", "用群聊草稿创建自动接力", false, busy, true) {
			m.roomTask(r.draft)
			if !m.flow.editing && m.teamError == "" {
				m.autoRoute()
			}
		}
		if glyph(c, p, iconPlan, "任务工作台", "返回任务工作台", false, busy, true) {
			m.inRoom = false
		}
	})
	w, _ := c.Size()
	left, _ := m.paneWidths(w)
	pad := max(float32(16), (w-left-800)/2)
	if r.confirmPause || r.confirmClear || r.search || r.query != "" {
		ui.Row(c).Padding(10, pad).Gap(8).AlignItems(ui.Center).Children(func() {
			if r.confirmPause {
				ui.Text(c, "停止保存并移除本机副本？窗口内保留。").Grow(1).FontSize(12)
				m.actionButton(c, p, "取消", nil, false, false, func() { r.confirmPause = false })
				m.actionButton(c, p, "停止保存", nil, false, busy, r.pause)
				return
			}
			if r.confirmClear {
				ui.Text(c, "清空群聊及本机记录？").Grow(1).TextColor(p.red)
				m.actionButton(c, p, "取消", nil, false, false, func() { r.confirmClear = false })
				m.actionButton(c, p, "确认清空", nil, false, busy, r.clear)
				return
			}
			singleInput(c, &r.query, m.currentDensity(), p).Grow(1).Placeholder("搜索群消息或成员")
			if glyph(c, p, iconClose, "清除搜索", "收起搜索", false, false, true) {
				r.query = ""
				r.search = false
				r.reveal = true
			}
		})
	}
	// mygo updates TrackScroll after View returns. Inspect it only here,
	// never on the goroutine receiving model output.
	if r.reveal || r.follow && r.scroll.MaxY-r.scroll.Y < 32 {
		r.scroll.Y = math.MaxFloat32
	}
	r.reveal, r.follow = false, false
	ui.Scroll(c).TrackScroll(&r.scroll).Grow(1).Children(func() {
		ui.Column(c).Padding(8, pad, 12, pad).Gap(12).Children(func() {
			shown := 0
			for idx, msg := range r.posts {
				if !strings.Contains(strings.ToLower(msg.Name+" "+msg.Text+" "+msg.Quote), strings.ToLower(strings.TrimSpace(r.query))) {
					continue
				}
				shown++
				m.roomPost(c, p, r, msg, idx == len(r.posts)-1 || r.query != "")
			}
			if shown == 0 {
				if r.query != "" {
					ui.Text(c, "没有匹配的消息").TextColor(p.ink2)
				} else {
					ui.Column(c).Gap(10).Padding(20).Radius(14).Background(p.subtle).Children(func() {
						ui.Text(c, "把问题交给工作组").Bold().FontSize(19)
						ui.Text(c, "自由讨论依次发言，头脑风暴先独立提案再汇总。输入 @名字 可以点名。").FontSize(14).TextColor(p.ink2)
						m.actionButton(c, p, "起草一次方案评审", iconPrompt, false, busy || r.draft != "", func() {
							r.draft = "请从实现成本和回归风险两方面评审这个方案。列出分歧、验证办法和可独立验收的任务。\n方案内容："
						})
					})
				}
			}
			if busy {
				ui.Text(c, r.active+"  正在发言…").FontSize(13).TextColor(p.brand)
				if r.stream != "" {
					ui.Text(c, r.stream).FontSize(14)
				}
			}

		})
	})

	ui.Column(c).Padding(8, pad, 12, pad).Gap(7).Children(func() {
		for _, v := range []string{r.storageErr, r.notice} {
			if v != "" {
				ui.Text(c, v).FontSize(12).TextColor(p.amber)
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
						b := ui.ButtonBase(c).Label(s.name).Tooltip(s.name).Height(30).Gap(6).Padding(0, 8).AlignItems(ui.Center).Radius(15).Disabled(busy)
						col := p.ink2
						if on || b.Hovered() {
							b.Background(p.active)
							col = p.brand
						}
						b.Children(func() {
							m.avatarBadge(c, p, s.cfg.AvatarID, s.id, 20, avatarInitial(s.name), col)
							ui.Text(c, limited(s.name, 14)).TextColor(col).FontSize(12).SingleLine()
							if on {
								ui.Icon(c, iconKeep).FontSize(12).TextColor(col)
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
		queue, err := r.schedule(people)
		box := ui.Column(c).Padding(12, 14, 10, 14).Gap(6).Radius(16).Background(p.elevated).Border(1, p.control).Shadow(0, 3, 12, 0, ui.RGBA(15, 35, 60, .05))
		if box.FocusWithin() {
			box.Border(1, p.brand)
		}
		box.Children(func() {
			if r.quote != "" {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(3).Radius(2).Height(18).Background(p.brand)
					ui.Text(c, r.quote).SingleLine().Grow(1).TextColor(p.ink2).FontSize(12)
					if glyph(c, p, iconClose, "取消引用", "取消引用", false, false, true) {
						r.quote = ""
					}
				})
			}
			area := ui.TextAreaBase(c, &r.draft).Height(56).Label("群聊消息").FontSize(15).Placeholder("问问工作组，或用 @ 点名…")
			if r.focus {
				area.Focus()
				r.focus = false
			}
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Row(c).Gap(2).Padding(3).Radius(10).Background(p.subtle).Children(func() {
					for _, mode := range []struct {
						id, label string
						ic        *ui.SVG
					}{{"", "自由讨论", iconGroup}, {"ideas", "头脑风暴", iconPrompt}, {"host", "主持人", iconAgentWoody}, {"target", "指定发言", iconDM}} {
						b := ui.ButtonBase(c).Height(28).Radius(7).Padding(0, 8).Gap(5).Center().Label(mode.label).Tooltip(mode.label).Disabled(busy)
						active := r.mode == mode.id
						col := p.ink2
						if active {
							col = p.brand
							b.Background(p.elevated).Shadow(0, 1, 4, 0, ui.RGBA(0, 0, 0, .08))
						} else if b.Hovered() {
							b.Background(p.hover)
						}
						b.Children(func() {
							ui.Icon(c, mode.ic).FontSize(16).TextColor(col)
							if active {
								ui.Text(c, mode.label).FontSize(12).Bold().TextColor(col)
							}
						})
						if b.Clicked() {
							r.mode = mode.id
							clear(r.targets)
							r.notice = ""
						}
					}
				})
				ui.Box(c).Grow(1)
				if busy {
					m.actionButton(c, p, "停止本轮", iconStop, false, false, m.waiting)
				} else {
					if err == nil {
						ui.Text(c, fmt.Sprintf("%d 次请求", len(queue))).FontSize(12).TextColor(p.ink2)
					}
					canSend := err == nil && strings.TrimSpace(r.draft) != "" && !m.overlayOpen()
					b := ui.ButtonBase(c).Size(34, 34).Radius(11).Center().Label("发送").Tooltip("发送 · Ctrl Enter").Disabled(!canSend).Background(p.primaryBg)
					b.Children(func() { ui.Icon(c, iconSend).FontSize(18).TextColor(p.onPrimary) })
					if canSend && (b.Clicked() || c.Shortcut(ui.Cmd, ui.KeyEnter)) {
						m.sendRoom()
					}
				}
			})
		})
		hint := "群聊只读，后续发言人可见群历史 · 调用可能计费"
		if r.mode == "ideas" && err == nil {
			hint = fmt.Sprintf("%d 人独立提案 · %s 汇总 · 只读，调用可能计费", len(queue)-1, limited(queue[0].name, 14))
		}
		if err != nil {
			hint = err.Error()
		}
		ui.Text(c, hint).TextColor(p.ink2).FontSize(11.5)
	})
}

func (m *Model) roomPost(c *ui.Context, p paint, r *room, msg post, latest bool) {
	mine := msg.ID == ""
	bg, fg := p.subtle, p.ink
	if mine {
		bg = p.active
	}
	if msg.Failed {
		fg = p.red
	}
	row := ui.Row(c).Gap(10).AlignItems(ui.Start)
	row.Children(func() {
		if mine {
			ui.Box(c).Width(62)
		} else {
			a, _ := m.binding(msg.ID)
			m.avatarBadge(c, p, a.AvatarID, msg.ID, 32, avatarInitial(msg.Name), p.brand)
		}
		ui.Column(c).Gap(3).Grow(1).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				if !mine {
					ui.Text(c, msg.Name).Bold().FontSize(13).SingleLine()
					if msg.Phase == "idea" {
						pill(c, "提案", p.brand, p.active, p.active)
					}
					if msg.Phase == "synthesis" {
						pill(c, "汇总", p.green, p.greenBg, p.greenBg)
					}
					ui.Text(c, msg.At.Local().Format("15:04")).FontSize(11).TextColor(p.ink3)
					ui.Box(c).Grow(1)
				}
				if !msg.Failed {
					m.messageActions(c, p, r, msg, latest || row.Hovered() || row.FocusWithin())
				}
				if mine {
					ui.Box(c).Grow(1)
					ui.Text(c, msg.At.Local().Format("15:04")).FontSize(11).TextColor(p.ink3)
					ui.Text(c, "我").Bold().FontSize(13)
				}
			})
			bubble := ui.Column(c).Gap(6).Padding(12, 15).Radius(13).Background(bg)
			bubble.Children(func() {
				if msg.Quote != "" {
					ui.Text(c, "↳ "+msg.Quote).FontSize(12).TextColor(p.ink2).SingleLine()
				}
				ui.Text(c, msg.Text).FontSize(14.5).TextColor(fg)
				if msg.Phase == "synthesis" && !msg.Failed && strings.Contains(msg.Text, "任务 · ") {
					ui.Row(c).Children(func() {
						m.actionButton(c, p, "核对分工", iconFlow, false, !m.canSwitchRepo(), func() { m.roomTask(msg.Text) })
					})
				}
				if msg.Usage != "" {
					ui.Text(c, msg.Usage).FontSize(11).TextColor(p.ink3)
				}
			})
		})
		if !mine {
			ui.Box(c).Width(24)
		}
	})
}
