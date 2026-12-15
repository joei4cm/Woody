package companion

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
)

func initial(c *ui.Context, s string) {
	t := c.Theme()
	r, _ := utf8.DecodeRuneInString(s)
	ui.Box(c).Size(34, 34).Radius(12).Center().Background(t.Accent.Alpha(.13)).Children(func() { ui.Text(c, strings.ToUpper(string(r))).FontSize(15).TextColor(t.Accent).Bold() })
}

func rowItem(c *ui.Context, name, detail string, active, disabled bool, member ...link.Member) bool {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(name).Radius(11).Padding(10).Gap(10).AlignItems(ui.Center).Disabled(disabled)
	if active {
		b.Background(t.SurfacePressed)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		if len(member) > 0 {
			avatar(c, member[0], 34)
		} else {
			initial(c, name)
		}
		ui.Column(c).Gap(4).Grow(1).Basis(0).Children(func() {
			ui.Text(c, name).FontSize(14).Bold().SingleLine()
			ui.Text(c, detail).FontSize(12).TextColor(t.TextMuted).SingleLine()
		})
	})
	return b.Clicked() && !disabled
}

func (m *Model) roster(c *ui.Context, h *host) {
	w := h.view.Work
	if h.panel == "roster" {
		if button(c, "返回会话", false, false) {
			h.panel = ""
		}
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(0, 6).Children(func() {
		ui.Icon(c, people).FontSize(17).TextColor(c.Theme().Accent)
		ui.Text(c, "工作组").FontSize(14).Bold().Grow(1)
		if glyph(c, add, "新建工作组", false, false) {
			h.goTo(collab)
			h.panel = "group"
		}
	})
	for _, g := range w.Groups {
		if rowItem(c, g.Name, fmt.Sprintf("%d 名成员", len(g.Members)), w.InRoom && w.Group == g.ID, h.busy || !w.Ready) {
			m.issue(h, link.Operation{Kind: "room", Target: g.ID})
		}
	}
	if len(w.Groups) == 0 {
		muted(c, "添加工作组以开启讨论")
	}
	line(c)
	ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(10, 6).Children(func() {
		ui.Icon(c, localIcon).FontSize(17).TextColor(c.Theme().Accent)
		ui.Text(c, "执行成员").FontSize(14).Bold()
	})
	for _, p := range w.Members {
		if p.Disabled {
			continue
		}
		info := p.Source
		if p.Model != "" {
			info += " · " + p.Model
		}
		if rowItem(c, p.Name, info, !w.InRoom && p.ID == w.Member, h.busy || !w.Ready, p) {
			m.issue(h, link.Operation{Kind: "select", Target: p.ID})
		}
	}
	if !w.Ready {
		muted(c, "当前任务结束后可切换会话")
	}
}

func memberPick(c *ui.Context, key *string, w *link.Workbench, filter func(link.Member) bool) {
	var ids, labels []string
	for _, p := range w.Members {
		if !filter(p) {
			continue
		}
		ids = append(ids, p.ID)
		labels = append(labels, fmt.Sprintf("%d  %s · %s", len(ids), p.Name, p.Source))
	}
	pick(c, key, ids, labels, "选择成员")
}

func (f *compose) toggleOptions(panel string) {
	if f.options != "" {
		f.options = ""
	} else {
		f.options = panel
	}
}

func (m *Model) chatPage(c *ui.Context, h *host, wide bool) {
	w, t, f := h.view.Work, c.Theme(), h.formFor()
	name := h.view.Agent
	if w.InRoom {
		for _, g := range w.Groups {
			if g.ID == w.Group {
				name = g.Name
			}
		}
	}
	if name == "" {
		name = "选择会话"
	}
	member := findMember(w, w.Member)
	if !w.InRoom && member.Name != "" {
		name = member.Name
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(3, 12).Children(func() {
		var switcher ui.Element
		if wide {
			switcher = ui.Row(c)
		} else {
			switcher = ui.ButtonBase(c).Label("切换会话")
		}
		switcher.Height(44).Grow(1).Basis(0).AlignItems(ui.Center).Gap(8)
		switcher.Children(func() {
			if w.InRoom {
				ui.Icon(c, people).FontSize(18).TextColor(t.Accent)
			} else {
				ui.Icon(c, dm).FontSize(18).TextColor(t.Accent)
			}
			ui.Text(c, name).SingleLine().Bold().FontSize(15).Shrink(1)
			if !wide {
				ui.Icon(c, down).FontSize(14).TextColor(t.TextMuted)
			}
		})
		if !wide && switcher.Clicked() {
			h.panel = "roster"
		}
		if !w.InRoom && f.mode != "branch" && f.mode != "aside" {
			model := member.Model
			if f.model != "" && f.mode != "execute" {
				model = f.model
			}
			if model == "" {
				model = member.Source
			}
			if model != "" && f.mode != "execute" && w.CanChat {
				box := ui.ButtonBase(c).Label("当前模型").Height(42).Center()
				box.Children(func() {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Padding(7, 10).Radius(9).Background(t.SurfaceHover).Children(func() {
						width, _ := c.Size()
						ui.Text(c, model).SingleLine().MaxWidth(min(165, width*.25)).FontSize(12).TextColor(t.Accent)
						ui.Icon(c, down).FontSize(12).TextColor(t.Accent)
					})
				})
				if box.Clicked() {
					f.toggleOptions("model")
				}
			}
		}
		if w.AsideQuestion != "" && glyph(c, asideIcon, "旁问结果", false, false) {
			h.panel = "aside"
		}
		if glyph(c, tune, "对话选项", f.options != "", false) {
			f.toggleOptions("all")
		}
	})
	if f.options != "" {
		section(c, "options/"+f.options, func() {
			all := f.options == "all"
			if all {
				title(c, "对话选项")
			}
			if all || f.options == "search" {
				field(c, "查找消息", &f.search)
			}
			if !w.InRoom {
				if w.CanChat && (all || f.options == "model") {
					field(c, "临时模型 · 提问和方案有效", &f.model)
					if !all {
						muted(c, "留空使用成员默认模型。执行任务时始终使用主机配置。")
					}
				}
				if all || f.options == "files" {
					muted(c, "文件引用 · 仓库相对路径，每行一个")
					ui.TextArea(c, &f.path).Height(90).Placeholder("internal/app/model.go")
				}
				if all {
					if button(c, "保存会话", false, h.busy || !w.Ready) {
						h.confirm(link.Operation{Kind: "save"})
					}
					if w.SavedChat && button(c, "恢复会话", false, h.busy || !w.Ready) {
						h.confirm(link.Operation{Kind: "restore"})
					}
				}
			} else if all {
				muted(c, "在消息中输入 @名字 可指定发言成员。主持模式会先开场再汇总。")
			}
			if button(c, "完成", true, false) {
				f.options = ""
			}
		})
		return
	}
	width, height := c.Size()
	// A rotated display or the soft keyboard changes the message viewport.
	// Follow the newest reply only if the reader was already at the bottom.
	if width != f.width || height != f.height {
		if f.scroll.MaxY-f.scroll.Y < 48 {
			f.scroll.Y = math.MaxFloat32
		}
		f.width, f.height = width, height
	}
	line(c)
	if f.search != "" {
		ui.Row(c).Padding(0, 12).Gap(6).AlignItems(ui.Center).Background(t.SurfaceHover).Children(func() {
			ui.Icon(c, historyIcon).TextColor(t.Accent).FontSize(16)
			ui.Text(c, f.search).FontSize(13).Grow(1).SingleLine()
			if glyph(c, xmark, "清除搜索", false, false) {
				f.search = ""
			}
		})
	}
	ui.Scroll(c).Key(f).TrackScroll(&f.scroll).Grow(1).Children(func() {
		ui.Column(c).Gap(9).Padding(9, 14).Children(func() {
			if w.Truncated {
				muted(c, "内容较多，仅显示部分记录")
			}
			if len(w.Messages) == 0 {
				m.landscapeBanner(c, "开始对话")
				card(c, func() {
					if w.InRoom {
						muted(c, "输入讨论主题，邀请组内成员独立思考，或请主持人汇总。")
					} else if !w.CanChat && !w.CanWrite {
						muted(c, "从会话列表选择可用成员，或在设置中配置成员。")
					} else {
						muted(c, "先讨论方案，或直接提出任务。写入文件前需要你确认执行计划。")
					}
				})
			}
			query := strings.ToLower(f.search)
			latest := -1
			var visible []int
			for i, msg := range w.Messages {
				if query != "" && !strings.Contains(strings.ToLower(msg.Text), query) {
					continue
				}
				visible = append(visible, i)
				if !msg.Mine {
					latest = i
				}
			}
			if len(visible) == 0 && query != "" {
				muted(c, "没有找到匹配的消息")
			}
			for _, i := range visible {
				m.message(c, h, f, w.Messages[i], i+1, i == latest && height >= 490)
			}
			if w.Usage != "" {
				muted(c, w.Usage)
			}
		})
	})
	if w.HasDraft {
		muted(c, "主机保留了未发送草稿，请先在主机处理。")
	}
	if w.Waiting {
		if button(c, "停止回复", false, h.busy) {
			m.issue(h, link.Operation{Kind: "stop"})
		}
		return
	}
	if !w.Ready {
		if button(c, "查看当前任务", true, false) {
			h.goTo(task)
		}
		return
	}
	ui.Column(c).Padding(4, 12, 8, 12).Gap(4).Background(t.Surface).Children(func() {
		special := f.mode == "aside" || f.mode == "branch"
		if special {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				muted(c, map[bool]string{true: "旁问", false: "分支任务"}[f.mode == "aside"])
				ui.Column(c).Grow(1).Basis(0).Children(func() {
					memberPick(c, &f.target, w, func(p link.Member) bool {
						if f.mode == "aside" {
							return p.Reader
						}
						return p.Writer
					})
				})
				if glyph(c, xmark, "退出独立模式", false, false) {
					f.resume()
				}
			})
		} else {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				strip := ui.Row(c).Gap(2).Padding(3).Radius(12).Background(t.SurfaceHover)
				if wide {
					strip.Width(225)
				} else {
					strip.Grow(1)
				}
				strip.Children(func() {
					modes := [][2]string{{"execute", "执行"}, {"ask", "提问"}, {"plan", "方案"}}
					if w.InRoom {
						modes = [][2]string{{"all", "讨论"}, {"host", "主持"}, {"ideas", "头脑风暴"}}
					}
					for _, x := range modes {
						b := ui.ButtonBase(c).Label(x[1]).Center().Gap(4).Radius(9).Height(36).Grow(1).Basis(0)
						col := t.TextMuted
						if f.mode == x[0] {
							col = t.Accent
							b.Background(t.Surface).Shadow(0, 1, 3, 0, ui.RGBA(15, 35, 60, .09))
						}
						b.Children(func() {
							if f.mode == x[0] && !w.InRoom {
								ui.Icon(c, map[string]*ui.SVG{"ask": dm, "execute": play, "plan": checks}[x[0]]).FontSize(14).TextColor(col)
							}
							ui.Text(c, x[1]).FontSize(13).SingleLine().TextColor(col).Bold()
						})
						if b.Clicked() {
							f.mode = x[0]
							f.target = ""
						}
					}
				})
				if wide {
					ui.Box(c).Grow(1)
				}
				if !w.InRoom && glyph(c, attach, "引用文件", f.path != "", false) {
					f.options = "files"
				}
				if glyph(c, historyIcon, "查找消息", f.search != "", false) {
					f.options = "search"
				}
			})
		}
		if f.quote != "" || f.attachment != "" || f.path != "" {
			description := strings.TrimSpace(f.quote + " " + f.path)
			if f.attachment != "" {
				description = "扩展资料 · " + description
			}
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, description).SingleLine().Grow(1).TextColor(t.Accent).FontSize(13)
				if glyph(c, xmark, "移除引用", false, false) {
					f.quote = ""
					f.path = ""
					f.attachment = ""
					if !special {
						f.target = ""
					}
				}
			})
		}
		placeholder := map[string]string{"ask": "向成员提问…", "execute": "描述目标和验收条件…", "plan": "想解决什么问题？", "aside": "仅围绕引用提问…", "branch": "编辑分支任务…"}[f.mode]
		if placeholder == "" {
			placeholder = "和团队讨论，@ 指定成员…"
		}
		box := ui.Column(c).Gap(2).Padding(7, 11).Radius(17).Border(1, ui.Hex(m.colors.Border.Control).Mix(t.Border, .45)).Background(ui.Hex(m.colors.Surface.Elevated)).Shadow(0, 3, 10, 0, ui.RGBA(15, 35, 60, .05))
		if box.FocusWithin() {
			box.Border(1, t.Accent)
		}
		box.Children(func() {
			area := ui.TextAreaBase(c, &f.text).Label("输入消息").Padding(3, 2).Height(48).FontSize(16).Placeholder(placeholder)
			if height < 600 {
				area.Height(36)
			}
			if height < 490 {
				box.Row().AlignItems(ui.Center)
				area.Grow(1).Basis(0)
			}
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				context := "私聊 · " + name
				if w.InRoom {
					context = "群聊 · " + name
				}
				if special {
					context = placeholder
				}
				if height >= 490 {
					ui.Text(c, context).Grow(1).SingleLine().FontSize(12).TextColor(t.TextMuted)
				}

				blocked := !w.InRoom && !special && ((f.mode == "execute" && !w.CanWrite) || (f.mode != "execute" && !w.CanChat))
				disabled := h.busy || blocked || (w.HasDraft && !special) || strings.TrimSpace(f.text) == "" || special && f.target == ""
				btn := ui.ButtonBase(c).Label("发送").Center().Gap(6).Height(40).Radius(11).Background(t.Accent).Padding(0, 15).Disabled(disabled)
				btn.Children(func() {
					ui.Text(c, "发送").Bold().FontSize(14).TextColor(t.AccentText)
					ui.Icon(c, send).FontSize(17).TextColor(t.AccentText)
				})
				if btn.Clicked() && !disabled {
					o := link.Operation{Kind: "send", Text: f.text, Mode: f.mode, Path: f.path, Quote: f.quote, Model: f.model, Target: f.attachment}
					if w.InRoom {
						o.Kind = "discuss"
						if f.target != "" {
							o.Members = []string{f.target}
							o.Mode = "target"
						}
					}
					if special {
						o.Kind = f.mode
						o.Target = f.target
					}
					m.issue(h, o)
				}
			})
		})
	})
}

func (m *Model) message(c *ui.Context, h *host, f *compose, msg link.Message, index int, showActions bool) {
	t := c.Theme()
	if msg.Mine {
		ui.Row(c).Children(func() {
			ui.Box(c).Grow(1)
			ui.Column(c).MaxWidthPercent(82).Gap(6).Padding(10, 15).Radius(18, 18, 5, 18).Gradient(t.Accent, t.Accent.Mix(t.AccentHover, .65), 18).Children(func() {
				assets.QuoteStrip(c, msg.Quote, t.AccentText)
				ui.Text(c, msg.Text).TextColor(t.AccentText).LineHeight(1.35).FontSize(15).Selectable()
			})
		})
		return
	}
	ui.Row(c).AlignItems(ui.Start).Gap(9).Children(func() {
		avatar(c, findMember(h.view.Work, msg.Member), 32)
		ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Height(32).Children(func() {
				ui.Text(c, msg.Name).FontSize(13).Bold().SingleLine().Shrink(1)
				if msg.Proposal {
					tag(c, "方案", t.Accent)
				}
				if msg.Phase == "idea" {
					tag(c, "提案", t.Accent)
				}
				if msg.Phase == "synthesis" {
					tag(c, "汇总", t.Success)
				}
				if msg.Pending {
					muted(c, "正在回复…")
				}
				if !showActions && !msg.Pending && glyph(c, more, "消息操作", false, false) {
					if f.expanded == index {
						f.expanded = 0
					} else {
						f.expanded = index
					}
				}
			})
			bubble := ui.Column(c).MaxWidthPercent(98).AlignSelf(ui.Start).Gap(7).Radius(5, 17, 17, 17).Padding(10, 14).Background(t.Surface.Mix(t.SurfaceHover, .55)).Border(1, t.Border)
			if msg.Failed {
				bubble.Background(t.Danger.Alpha(.08)).Border(1, t.Danger)
			}
			bubble.Children(func() {
				assets.QuoteStrip(c, msg.Quote, t.TextMuted)
				if msg.Text != "" {
					assets.Answer(c, msg.Text, msg.Pending)
				} else {
					muted(c, "…")
				}
			})
			if msg.Pending || (!showActions && index != f.expanded) {
				return
			}
			ui.Row(c).Gap(1).Children(func() {
				if glyph(c, copyIcon, "复制", false, false) {
					c.WriteClipboard(msg.Text)
				}
				if glyph(c, quote, "引用", false, false) {
					f.text += "「" + msg.Text + "」\n"
				}
				if glyph(c, reply, "回复", false, false) {
					f.resume()
					f.quote = msg.Name + " · " + msg.Text
					f.mode = "ask"
					if h.view.Work.InRoom {
						f.target = msg.Member
						f.mode = "all"
					}
				}
				if glyph(c, branch, "转为任务", false, false) {
					if h.view.Work.InRoom {
						h.goal = msg.Text
						h.goTo(collab)
					} else {
						f.separate("branch", msg.Member, msg.Text, "")
					}
				}
				if glyph(c, asideIcon, "旁问", false, false) {
					f.separate("aside", msg.Member, "", msg.Text)
				}
			})
		})

	})
}
