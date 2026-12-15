package app

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/workspace"
)

func notebookTitle(n *notebook) string {
	if len(n.turns) > 0 {
		return limited(n.turns[0].question, 44)
	}
	if n.draft != "" {
		return limited(n.draft, 44)
	}
	return "新会话"
}

func (m *Model) researchPage(c *ui.Context, p paint) {
	r := &m.research
	if r.current == nil {
		m.newNotebook()
	}
	n := r.current
	w, h := c.Size()
	a := m.panels()
	left := a.Left.Extent(202, 156, w*.28)
	right := a.Secondary.Extent(252, 208, w*.34)
	pad := assets.ReadingInset(w-left-right, 16)
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {

		m.notebooks(c, p, n, left)
		ui.Column(c).Grow(1).Basis(0).Background(p.canvas).Clip().Children(func() {
			m.subHeader(c, p, false, func() {
				ui.Text(c, notebookTitle(n)).SingleLine().Bold().FontSize(13).Basis(0).Grow(1)
				if left == 0 && glyph(c, p, iconDM, "显示会话列表", "显示会话列表", false, false, true) {
					m.toggleBar(true)
				}
				if right == 0 && glyph(c, p, iconRepo, "显示项目资料", "显示项目资料", false, false, true) {
					a.Secondary.Hidden = false
					m.saveLayout()
				}
				m.actionButton(c, p, "转项目任务", iconBranch, false, n.cancel != nil || !m.canSwitchRepo() || len(n.turns) == 0 && strings.TrimSpace(n.draft) == "", func() {
					r.task = projectTransfer{text: n.draft}
					if r.task.text == "" && len(n.turns) > 0 {
						r.task.text = n.turns[len(n.turns)-1].question
					}
					r.handoff = true
				})
			})

			m.researchMessages(c, p, n, pad)
			m.researchComposer(c, p, n, pad, w-left-right, h)
		})
		m.referenceList(c, p, n, right)
	})
}

func (m *Model) notebooks(c *ui.Context, p paint, n *notebook, left float32) {
	r := &m.research
	w, _ := c.Size()
	if left > 0 {
		ui.Column(c).Width(left).Children(func() {
			m.subHeader(c, p, false, func() {
				ui.Text(c, "会话").Bold().Grow(1)
				if glyph(c, p, iconPlus, "新建会话", "新建会话", false, false, true) {
					m.newNotebook()
				}
			})
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Gap(2).Padding(8).Children(func() {
					for i, item := range r.sessions {
						title := notebookTitle(item)
						b := ui.ButtonBase(c).Key(item).Label(fmt.Sprintf("会话 %d", i+1)).Tooltip(title).Height(38).Radius(7).AlignItems(ui.Center).Padding(0, 9).Gap(7)
						if n == item {
							b.Background(p.active)
						} else if b.Hovered() {
							b.Background(p.hover)
						}
						b.Children(func() {
							ui.Icon(c, iconDM).FontSize(14).TextColor(p.ink2)
							ui.Text(c, title).SingleLine().FontSize(13).Basis(0).Grow(1)
							if item.cancel != nil {
								statusDot(c, p.brand)
							}
						})
						if b.Clicked() {
							r.current = item
						}
					}
				})
			})
			ui.Text(c, "仅在当前窗口保留").FontSize(12).TextColor(p.ink3).Padding(12)
			m.panels().Left.Grip(c, "会话列表", true, 1, left, 156, w*.28, m.saveLayout)
		})
	}

}

func (m *Model) researchMessages(c *ui.Context, p paint, n *notebook, pad float32) {
	r := &m.research
	if n.follow {
		n.scroll.Y = math.MaxFloat32
		n.follow = false
	}
	ui.Scroll(c).Key(n).Grow(1).TrackScroll(&n.scroll).Children(func() {
		ui.Column(c).Gap(16).Padding(20, pad).Children(func() {
			if len(n.turns) == 0 {
				ui.Column(c).Gap(9).Padding(22, 0).Children(func() {
					ui.Text(c, "一起看看这几个项目").Bold().FontSize(21)
					ui.Text(c, "从项目资料里预览文件，引用后就能对照提问。也可以先聊需求，再选择一个项目落实。").TextColor(p.ink2).FontSize(14).LineHeight(1.5)
					for _, q := range []string{"对照两边的接口，哪些字段不兼容？", "梳理调用链，列出各项目需要补的测试。"} {
						b := ui.ButtonBase(c).Height(34).Gap(7).AlignItems(ui.Center)
						b.Children(func() {
							ui.Icon(c, iconPrompt).FontSize(15).TextColor(p.ink3)
							ui.Text(c, q).SingleLine().Shrink(1).FontSize(13).TextColor(p.brand)
						})
						if b.Clicked() {
							if n.draft != "" {
								n.draft += "\n"
							}
							n.draft += q
						}
					}
				})
			}
			for i, t := range n.turns {
				ui.Row(c).Children(func() { ui.Box(c).Grow(1); assets.Prompt(c, t.question, "", 86) })
				if t.sources != "" {
					ui.Text(c, t.sources).SingleLine().Tooltip(t.sources).FontSize(12).TextAlign(ui.End).TextColor(p.ink3)
				}
				ui.Row(c).Gap(9).AlignItems(ui.Start).Children(func() {
					cfg, _ := m.binding(t.member)
					m.avatarBadge(c, p, cfg.AvatarID, t.member, 23, avatarInitial(t.name), p.brand)
					ui.Column(c).Basis(0).Grow(1).Gap(6).Children(func() {
						ui.Text(c, t.name).Bold().FontSize(13)
						if t.answer == "" {
							responding(c, p, "正在分析…", n.stream)
							return
						}
						assets.Answer(c, t.answer, false)
						if i == len(n.turns)-1 {
							ui.Row(c).Gap(3).Children(func() {
								if glyph(c, p, iconDuplicate, "复制回答", "复制回答", false, false, true) {
									c.WriteClipboard(t.answer)
								}
								if glyph(c, p, iconBranch, "从回答起草", "核对后转为项目任务", false, !m.canSwitchRepo(), true) {
									r.task = projectTransfer{text: t.answer}
									r.handoff = true
								}
							})
						}
					})
				})
			}
		})
	})

}

func (m *Model) researchComposer(c *ui.Context, p paint, n *notebook, pad, w, h float32) {
	ui.Column(c).Padding(4, pad, 14, pad).Gap(6).Children(func() {
		if n.problem != "" {
			ui.Text(c, n.problem).TextColor(p.red).FontSize(12)
		}
		if !m.showEditor(c, p) {
			if n.cancel != nil {
				m.actionButton(c, p, "停止分析", iconStop, false, false, n.cancel)
			}
			return
		}
		height := m.editorSize(c, 48+assets.DraftHeight(c, n.draft, w-2*pad-30, 14, h*.21))
		assets.Composer(c).Height(height).Children(func() {
			ui.TextAreaBase(c, &n.draft).Label("会话草稿").Grow(1).FontSize(14).Padding(3, 4).Placeholder("询问成员，或对照引用的项目资料…")
			ui.Row(c).Height(30).AlignItems(ui.Center).Gap(6).Children(func() {
				var members []option
				add := func(id string) {
					if s, ok := m.readSpeaker(id); ok {
						members = append(members, option{id, fmt.Sprintf("%d  %s", len(members)+1, s.name)})
					}
				}
				if m.fixture {
					add("fake")
				}
				for _, a := range m.own {
					add("provider:" + a.ID)
				}
				for _, a := range m.agents {
					add(a.ID)
				}
				_, ready := m.readSpeaker(n.member)
				if !ready && len(members) > 0 && len(n.turns) == 0 {
					n.member = members[0].key
					ready = true
				}
				if len(members) == 0 {
					m.actionButton(c, p, "配置成员", iconSettings, false, false, func() { m.page = pageProvider })
				} else {
					ui.Row(c).Basis(0).Grow(1).MaxWidth(195).Children(func() {
						key := n.member
						if !ready {
							key = "选择成员"
						}
						choose(c, key, members, func(id string) { n.member = id })
					})
				}
				ui.Box(c).Grow(1)
				ui.Text(c, fmt.Sprintf("只读 · %d 份引用", len(n.refs))).SingleLine().FontSize(12).TextColor(p.ink2)
				if n.cancel != nil {
					m.actionButton(c, p, "停止分析", iconStop, false, false, n.cancel)
				} else {
					disabled := !ready || strings.TrimSpace(n.draft) == "" || m.overlayOpen()
					if assets.Send(c, iconSend, "发送问题", "发送问题 · Ctrl Enter", disabled, 30) || !disabled && c.Shortcut(ui.Cmd, ui.KeyEnter) {
						m.askResearch(n)
					}
				}
			})
			m.editorGrip(c, height)
		})
	})

}

func (m *Model) referenceList(c *ui.Context, p paint, n *notebook, right float32) {
	r := &m.research
	w, _ := c.Size()
	if right > 0 {
		ui.Column(c).Width(right).Children(func() {
			m.subHeader(c, p, false, func() {
				ui.Text(c, "项目资料").Bold().Grow(1)
				if glyph(c, p, iconPlus, "导入项目", "登记只读参考项目", false, m.ws == nil, true) {
					m.pickReferenceProject(n)
				}
			})
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Padding(12).Gap(8).Children(func() {
					sectionLabel(c, p, "已登记的项目")
					count := 0
					for _, proj := range m.projects {
						if proj.Kind != workspace.KindGitRepo {
							continue
						}
						count++
						b := ui.ButtonBase(c).Label("查看 "+proj.Name).Height(36).Padding(0, 6).Radius(6).AlignItems(ui.Center).Gap(7).Tooltip(proj.RootPath)
						if b.Hovered() {
							b.Background(p.hover)
						}
						b.Children(func() {
							ui.Icon(c, iconRepo).FontSize(15).TextColor(p.ink2)
							ui.Text(c, proj.Name).Grow(1).Basis(0).SingleLine().FontSize(13)
							ui.Icon(c, iconPlus).FontSize(14).TextColor(p.ink2)
						})
						if b.Clicked() {
							r.source = proj.ID
							r.path = "."
							m.previewExcerpt()
							r.browse = true
						}
					}
					if count == 0 {
						ui.Text(c, "点上方加号导入 Git 仓库。").TextColor(p.ink2).FontSize(13)
					}
					ui.Box(c).Height(1).Background(p.line)
					sectionLabel(c, p, fmt.Sprintf("随问题发送 · %d", len(n.refs)))
					remove := -1
					for i, x := range n.refs {
						ui.Row(c).Height(48).AlignItems(ui.Center).Gap(4).Children(func() {
							b := ui.ButtonBase(c).Label("预览 " + x.name + "/" + x.path).Basis(0).Grow(1)
							b.Children(func() {
								ui.Column(c).Gap(3).Shrink(1).Children(func() {
									ui.Text(c, x.name).FontSize(12).SingleLine().TextColor(p.brand)
									ui.Text(c, x.path).FontSize(13).SingleLine().Tooltip(x.path)
								})
							})
							if b.Clicked() {
								r.source = x.project
								r.path = x.path
								r.preview = &x
								r.problem = ""
								r.browse = true
							}
							if glyph(c, p, iconClose, "移除 "+x.name+"/"+x.path, "移除引用", false, false, true) {
								remove = i
							}
						})
					}
					if remove >= 0 {
						n.refs = append(n.refs[:remove], n.refs[remove+1:]...)
					}
					ui.Text(c, "预览仅在本机。引用快照会随每轮问题发送给所选成员，直至移除。最近六轮对话仍会保留。").FontSize(12).LineHeight(1.55).TextColor(p.ink2)
				})
			})
			m.panels().Secondary.Grip(c, "项目资料", true, -1, right, 208, w*.34, m.saveLayout)
		})
	}

}

func (m *Model) researchDialogs(c *ui.Context, p paint) {
	r := &m.research
	if r.current == nil {
		return
	}
	_, h := c.Size()
	ui.DialogBase(c, &r.browse, func(bg, panel ui.Element) {
		styleToolPanel(bg, panel, p, 640)
		proj, _ := m.researchProject(r.source)
		ui.Text(c, proj.Name+" · 本机预览").FontSize(17).Bold().SingleLine().Tooltip(proj.RootPath)
		ui.Row(c).Gap(6).Children(func() {
			if glyph(c, p, iconRevert, "上一级", "返回上一级", false, r.path == "." || r.path == "", true) {
				r.path = filepath.Dir(r.path)
				m.previewExcerpt()
			}
			if singleInput(c, &r.path, m.currentDensity(), p).Grow(1).Placeholder("输入项目内相对路径").Changed() {
				r.preview = nil
			}
			m.actionButton(c, p, "预览", iconRepo, false, false, m.previewExcerpt)
		})
		if r.problem != "" {
			ui.Text(c, r.problem).FontSize(13).TextColor(p.red)
		}
		ui.Scroll(c).Height(h * .43).Key(r.preview).Children(func() {
			if x := r.preview; x != nil {
				if x.directory {
					ui.Column(c).Gap(2).Children(func() {
						for _, name := range strings.Split(x.body, "\n") {
							if name == "" || name == "…" {
								continue
							}
							b := ui.ButtonBase(c).Label(name).Height(32).Padding(0, 8).Radius(5).AlignItems(ui.Center)
							if b.Hovered() {
								b.Background(p.hover)
							}
							b.Children(func() { ui.Text(c, name).FontSize(13).SingleLine().Grow(1) })
							if b.Clicked() {
								r.path = filepath.Join(x.path, name)
								m.previewExcerpt()
							}
						}
					})
				} else {
					ui.Text(c, x.body).Font(fontMono).FontSize(13).Selectable()
				}
			}
		})
		ui.Text(c, "只引用预览内容。目录最多列出 200 项，文本文件上限 16 KiB。请先核对敏感信息。").FontSize(12).TextColor(p.ink2)
		ui.Row(c).Gap(8).Children(func() {
			ui.Box(c).Grow(1)
			m.actionButton(c, p, "取消", nil, false, false, func() { r.browse = false })
			m.actionButton(c, p, "引用到会话", iconPlus, true, r.preview == nil, func() {
				if r.preview != nil {
					r.current.addRef(*r.preview)
					r.browse = false
				}
			})
		})
	})
	ui.DialogBase(c, &r.handoff, func(bg, panel ui.Element) {
		styleToolPanel(bg, panel, p, 568)
		ui.Text(c, "转项目任务").Bold().FontSize(17)
		opts := []option{}
		for _, pr := range m.projects {
			if pr.Kind == workspace.KindGitRepo {
				opts = append(opts, option{pr.ID, fmt.Sprintf("%d  %s", len(opts)+1, pr.Name)})
			}
		}
		key := r.task.id
		if key == "" {
			key = "选择唯一的目标项目"
		}
		ui.Row(c).Children(func() { choose(c, key, opts, func(id string) { r.task.id = id }) })
		pr, ok := m.researchProject(r.task.id)
		if ok {
			ui.Text(c, pr.RootPath).Font(fontMono).FontSize(12).TextColor(p.ink2).Selectable()
		}
		ui.TextArea(c, &r.task.text).Label("任务草稿").Height(h * .29)
		ui.Text(c, "只将上方文字追加到目标项目的个人草稿。原有草稿和项目内引用会保留。切换仓库会断开当前设备共享。请核对后再发送。").FontSize(13).TextColor(p.ink2)
		ui.Row(c).Gap(8).Children(func() {
			ui.Box(c).Grow(1)
			m.actionButton(c, p, "取消", nil, false, false, func() { r.handoff = false })
			m.actionButton(c, p, "打开项目并追加", iconBranch, true, !ok || !m.canSwitchRepo() || strings.TrimSpace(r.task.text) == "", m.transferDraft)
		})
	})
}
