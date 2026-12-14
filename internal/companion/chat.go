package companion

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"woody/internal/link"
)

func initial(c *ui.Context, s string) {
	t := c.Theme()
	r, _ := utf8.DecodeRuneInString(s)
	ui.Box(c).Size(34, 34).Radius(12).Center().Background(t.Accent.Alpha(.13)).Children(func() { ui.Text(c, strings.ToUpper(string(r))).FontSize(15).TextColor(t.Accent).Bold() })
}

func rowItem(c *ui.Context, name, detail string, active, disabled bool) bool {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(name).Radius(14).Padding(10).Gap(10).AlignItems(ui.Center).Disabled(disabled)
	if active {
		b.Background(t.Accent.Alpha(.1))
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		initial(c, name)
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
	muted(c, "工作组")
	for _, g := range w.Groups {
		if rowItem(c, g.Name, fmt.Sprintf("%d 名成员", len(g.Members)), w.InRoom && w.Group == g.ID, h.busy || !w.Ready) {
			m.issue(h, link.Operation{Kind: "room", Target: g.ID})
		}
	}
	if button(c, "＋ 新建工作组", false, false) {
		h.goTo(collab)
		h.panel = "group"
	}
	line(c)
	muted(c, "个人成员")
	for _, p := range w.Members {
		if p.Disabled {
			continue
		}
		info := p.Source
		if p.Model != "" {
			info += " · " + p.Model
		}
		if rowItem(c, p.Name, info, !w.InRoom && p.ID == w.Member, h.busy || !w.Ready) {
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
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(5, 12).Children(func() {
		if !wide {
			if glyph(c, people, "切换会话", false, false) {
				h.panel = "roster"
			}
		} else {
			initial(c, name)
		}
		ui.Text(c, name).SingleLine().Bold().FontSize(17).Grow(1)
		if w.AsideQuestion != "" && glyph(c, asideIcon, "旁问结果", false, false) {
			h.panel = "aside"
		}
		if glyph(c, tune, "对话选项", f.options, false) {
			f.options = !f.options
		}
	})
	if f.options {
		section(c, "options", func() {
			field(c, "查找消息", &f.search)
			if !w.InRoom {
				field(c, "临时模型 · 提问和方案有效", &f.model)
				muted(c, "文件引用 · 仓库相对路径，每行一个")
				ui.TextArea(c, &f.path).Height(76).Placeholder("internal/app/model.go")
				if button(c, "保存会话", false, h.busy || !w.Ready) {
					h.confirm(link.Operation{Kind: "save"})
				}
				if w.SavedChat && button(c, "恢复会话", false, h.busy || !w.Ready) {
					h.confirm(link.Operation{Kind: "restore"})
				}
			} else {
				muted(c, "在消息中输入 @名字 可指定发言成员。主持模式会先开场再汇总。")
			}
			if button(c, "完成", true, false) {
				f.options = false
			}
		})
		return
	}
	_, height := c.Size()
	line(c)
	ui.Scroll(c).Key(f).TrackScroll(&f.scroll).Grow(1).Children(func() {
		ui.Column(c).Gap(15).Padding(16).Children(func() {
			if w.Truncated {
				muted(c, "内容较多，仅显示部分记录")
			}
			if len(w.Messages) == 0 {
				card(c, func() {
					title(c, name)
					if w.InRoom {
						muted(c, "输入讨论主题，邀请组内成员独立思考，或请主持人汇总。")
					} else if !w.CanChat && !w.CanWrite {
						muted(c, "从会话列表选择可用成员，或在设置中配置成员。")
					} else {
						muted(c, "先讨论方案，或直接提出任务。写入文件前需要你确认执行计划。")
					}
				})
			}
			for _, msg := range w.Messages {
				if !strings.Contains(strings.ToLower(msg.Text), strings.ToLower(f.search)) {
					continue
				}
				m.message(c, h, f, msg)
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
	ui.Column(c).Padding(8, 12, 10, 12).Gap(5).Background(t.Surface).Children(func() {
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
		} else if height > 480 {
			ui.Row(c).Gap(4).Children(func() {
				modes := [][2]string{{"ask", "提问"}, {"plan", "方案"}, {"execute", "执行"}}
				if w.InRoom {
					modes = [][2]string{{"all", "讨论"}, {"host", "主持"}, {"ideas", "头脑风暴"}}
				}
				for _, x := range modes {
					if choice(c, x[1], f.mode == x[0]) {
						f.mode = x[0]
						f.target = ""
					}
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
		ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
			ui.TextArea(c, &f.text).Grow(1).Basis(0).Height(62).Radius(14).Placeholder(placeholder)
			blocked := !w.InRoom && !special && ((f.mode == "execute" && !w.CanWrite) || (f.mode != "execute" && !w.CanChat))
			if glyph(c, send, "发送", true, h.busy || blocked || (w.HasDraft && !special) || strings.TrimSpace(f.text) == "" || special && f.target == "") {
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
}

func (m *Model) message(c *ui.Context, h *host, f *compose, msg link.Message) {
	t := c.Theme()
	if msg.Mine {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Box(c).Width(28)
			ui.Box(c).Grow(1)
			ui.Column(c).Shrink(1).Gap(5).Padding(12, 15).Radius(17).Background(t.Accent.Alpha(.12)).Children(func() {
				if msg.Quote != "" {
					muted(c, msg.Quote)
				}
				ui.Text(c, msg.Text).LineHeight(1.4).FontSize(15).Selectable()
			})
		})
		return
	}
	ui.Column(c).Gap(6).Children(func() {
		ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			initial(c, msg.Name)
			ui.Text(c, msg.Name).Bold().FontSize(14)
			if msg.Proposal {
				tag(c, "方案", t.Accent)
			}
			if msg.Pending {
				muted(c, "正在回复…")
			}
		})
		if msg.Quote != "" {
			muted(c, msg.Quote)
		}
		if msg.Text != "" {
			markdown.View(c, msg.Text, &markdown.Options{WrapCode: true})
		}
		if msg.Pending {
			return
		}
		ui.Row(c).Gap(3).Children(func() {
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
}
