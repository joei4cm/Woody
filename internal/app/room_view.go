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
		m.actionButton(c, p, "任务工作台", iconPlan, false, busy, func() { m.inRoom = false })
	})
	w, _ := c.Size()
	left, _ := m.paneWidths(w)
	pad := max(float32(16), (w-left-800)/2)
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
		if r.query != "" {
			m.dispatchChip(c, p, "清除搜索", false, func() { r.query = ""; r.reveal = true })
		}
		if r.saved {
			m.actionButton(c, p, "本机保存中", nil, false, busy, func() { r.confirmPause = true })
		} else {
			m.actionButton(c, p, "开启本机保存", nil, false, r.storageErr != "", func() { r.saved = true; r.persist() })
		}
		m.actionButton(c, p, "清空", nil, false, busy, func() { r.confirmClear = true })
	})
	// mygo updates TrackScroll after View returns. Inspect it only here,
	// never on the goroutine receiving model output.
	if r.reveal || r.follow && r.scroll.MaxY-r.scroll.Y < 32 {
		r.scroll.Y = math.MaxFloat32
	}
	r.reveal, r.follow = false, false
	ui.Scroll(c).TrackScroll(&r.scroll).Grow(1).Children(func() {
		ui.Column(c).Padding(8, pad, 12, pad).Gap(12).Children(func() {
			shown := 0
			for _, msg := range r.posts {
				if !strings.Contains(strings.ToLower(msg.Name+" "+msg.Text+" "+msg.Quote), strings.ToLower(strings.TrimSpace(r.query))) {
					continue
				}
				shown++
				m.roomPost(c, p, r, msg, busy)
			}
			if shown == 0 {
				if r.query != "" {
					ui.Text(c, "没有匹配的消息").TextColor(p.ink2)
				} else {
					ui.Column(c).Gap(10).Padding(20).Radius(14).Background(p.subtle).Children(func() {
						ui.Text(c, "把问题交给工作组").Bold().FontSize(19)
						ui.Text(c, "自由讨论时，成员依次回应。主持模式多一轮总结。选择指定发言，或输入 @名字，邀请成员回答。").FontSize(14).TextColor(p.ink2)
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
	ui.Column(c).Padding(12, pad, 16, pad).Gap(8).BorderWidth(1, 0, 0, 0).Border(1, p.line).Children(func() {
		if r.storageErr != "" {
			ui.Text(c, r.storageErr).TextColor(p.red).FontSize(12)
		}
		if r.notice != "" {
			ui.Text(c, r.notice).TextColor(p.amber).FontSize(12)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			for _, mode := range []struct{ id, label string }{{"", "自由讨论"}, {"host", "主持人"}, {"target", "指定发言"}} {
				m.dispatchChip(c, p, mode.label, r.mode == mode.id, func() {
					if !busy {
						r.mode = mode.id
						clear(r.targets)
						r.notice = ""
					}
				})
			}
			ui.Box(c).Grow(1)
			if !busy {
				if q, e := r.schedule(people); e == nil {
					ui.Text(c, fmt.Sprintf("%d 次请求 · 可能计费", len(q))).FontSize(12).TextColor(p.ink2)
				}
			}
		})
		ui.Scroll(c).MaxHeight(66).Children(func() {
			ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
				if r.mode == "host" {
					ui.Text(c, "主持").FontSize(12).TextColor(p.ink2)
				} else {
					m.dispatchChip(c, p, "@全体", r.mode == "", func() {
						if !busy {
							r.mode = ""
							clear(r.targets)
						}
					})
				}
				for i, s := range people {
					active := r.targets[s.id]
					label := "@" + s.name
					if r.mode == "host" {
						active = r.host == s.id || r.host == "" && i == 0
						label = s.name
					}
					m.dispatchChip(c, p, limited(label, 14), active, func() {
						if busy {
							return
						}
						r.notice = ""
						if r.mode == "host" {
							r.host = s.id
							return
						}
						r.mode = "target"
						r.targets[s.id] = !r.targets[s.id]
					})
				}
			})
		})
		if r.quote != "" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "回复  "+r.quote).SingleLine().Grow(1).TextColor(p.brand).FontSize(12)
				m.dispatchChip(c, p, "取消引用", false, func() { r.quote = "" })
			})
		}
		ui.TextArea(c, &r.draft).Height(68).Placeholder("输入讨论内容，@ 仅指定本轮发言人…")
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			label := "群历史对后续发言人可见 · 不含私聊 · 只读"
			_, err := r.schedule(people)
			if err != nil {
				label = err.Error()
			}
			ui.Text(c, label).Grow(1).TextColor(p.ink2).FontSize(11.5)
			if busy {
				m.actionButton(c, p, "停止本轮", iconStop, false, false, m.waiting)
			} else {
				canSend := err == nil && strings.TrimSpace(r.draft) != "" && !m.overlayOpen()
				m.actionButton(c, p, "发送", iconSend, true, !canSend, m.sendRoom)
				if canSend && c.Shortcut(ui.Cmd, ui.KeyEnter) {
					m.sendRoom()
				}
			}
		})
	})
}

func (m *Model) roomPost(c *ui.Context, p paint, r *room, msg post, busy bool) {
	bg, fg := p.subtle, p.ink
	if msg.ID == "" {
		bg = p.active
	}
	if msg.Failed {
		fg = p.red
	}
	ui.Column(c).Gap(6).Padding(12, 14).Radius(12).Background(bg).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if msg.ID != "" {
				a, _ := m.binding(msg.ID)
				m.avatarBadge(c, p, a.AvatarID, msg.ID, 24, avatarInitial(msg.Name), p.brand)
			}
			ui.Text(c, msg.Name).Bold().FontSize(13).SingleLine()
			ui.Text(c, msg.At.Local().Format("01-02 15:04")).FontSize(11).TextColor(p.ink2).Grow(1).SingleLine()
			if !msg.Failed {
				m.dispatchChip(c, p, "引用", false, func() {
					if !busy {
						r.quote = limited(msg.Name+" · "+msg.Text, 600)
					}
				})
				m.dispatchChip(c, p, "转为任务", false, func() {
					if !busy {
						m.roomTask(msg.Text)
					}
				})
			}
		})
		if msg.Quote != "" {
			ui.Text(c, "↳ "+msg.Quote).FontSize(12).TextColor(p.ink2).SingleLine()
		}
		ui.Text(c, msg.Text).FontSize(14).TextColor(fg)
		if msg.Usage != "" {
			ui.Text(c, msg.Usage).FontSize(11).TextColor(p.ink2)
		}
	})
}
