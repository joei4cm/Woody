package app

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workspace"
)

func notebookTitle(n *notebook, tag string) string {
	if len(n.turns) > 0 {
		return limited(n.turns[0].question, 44)
	}
	if n.draft != "" {
		return limited(n.draft, 44)
	}
	return locale.Text(tag, "新会话")
}

func (m *Model) researchPage(c *ui.Context, p paint) {
	r := &m.research
	if r.current == nil {
		m.newNotebook()
	}
	n := r.current
	w, h := c.Size()
	a := m.panels()
	left := a.Left.Extent(min(218, w*.205), 156, w*.28)
	right := a.Secondary.Extent(min(252, w*.236), 208, w*.34)
	personal := len(m.projects) == 0 && len(n.refs) == 0
	if personal {
		right = 0
	}
	pad := assets.ReadingInset(w-left-right, min(23, w*.02))
	ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {

		m.notebooks(c, p, n, left)
		insetPanel(ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch), p, left).Children(func() {
			assets.Change(c, ui.Column(c).Grow(1).Basis(0).Background(p.canvas).Clip(), n).Children(func() {
				panelHeader(c, p, func() {
					ui.Text(c, notebookTitle(n, c.Locale())).SingleLine().FontWeight(500).FontSize(14).Basis(0).Grow(1)
					if len(n.turns) > 0 {
						if len(n.turns) >= 3 && n.cancel == nil && n.outline.Button(c, false) {
							n.find.open = false
						}
						n.find.toggle(c, p, !m.overlayOpen() && pressedOnce(c, ui.Cmd, ui.KeyF))
					}
					if left == 0 && glyph(c, p, iconDM, locale.T(c, "显示会话列表"), locale.T(c, "显示会话列表"), false, false, true) {
						m.toggleBar(true)
					}
					if left == 0 && glyph(c, p, iconHistory, locale.T(c, "本机会话"), locale.T(c, "本机会话"), false, false, true) {
						m.openNotes()
					}
					if personal {
						if glyph(c, p, iconRepo, locale.T(c, "导入项目"), locale.T(c, "登记只读参考项目"), false, m.ws == nil, true) {
							a.Secondary.Hidden = false
							m.pickReferenceProject(n)
						}
						return
					}
					if right == 0 && glyph(c, p, iconRepo, locale.T(c, "显示项目资料"), locale.T(c, "显示项目资料"), false, false, true) {
						a.Secondary.Hidden = false
						m.saveLayout()
					}
					m.actionButton(c, p, locale.T(c, "转项目任务"), iconBranch, false, n.cancel != nil || !m.canSwitchRepo() || len(n.turns) == 0 && strings.TrimSpace(n.draft) == "", func() {
						r.task = projectTransfer{text: n.draft}
						if r.task.text == "" && len(n.turns) > 0 {
							r.task.text = n.turns[len(n.turns)-1].question
						}
						r.handoff = true
					})
				})

				if n.find.open || n.cancel != nil || n.reading.Jump > 0 || len(n.turns) < 3 {
					n.outline = assets.Outline{}
				}
				if n.outline.Open {
					rows := make([]assets.OutlineRow, len(n.turns))
					for i, t := range n.turns {
						rows[i] = assets.OutlineRow{Question: t.question, Answer: t.answer, Speaker: t.name, Media: t.files != "", Start: i*2 + 1, End: i*2 + 2}
					}
					n.outline.View(c, rows, &n.reading, pad, false)
					return
				}
				m.researchMessages(c, p, n, pad, w-left-right-2*pad)
				if n.scroll.MaxY-n.scroll.Y >= 48 {
					ui.Row(c).Center().Children(func() {
						m.actionButton(c, p, locale.T(c, "回到最新"), iconDown, false, false, func() { n.reveal = true; n.find.open = false })
					})
				}
				m.researchComposer(c, p, n, pad, w-left-right, h)
			})
			m.referenceList(c, p, n, right)
		})
	})
}

func (m *Model) notebooks(c *ui.Context, p paint, n *notebook, left float32) {
	r := &m.research
	w, _ := c.Size()
	if left > 0 {
		ui.Column(c).Width(left).Children(func() {
			ui.Column(c).Padding(6, 10, 0, 10).Gap(5).Children(func() {
				b := assets.Control(c).Height(34).AlignSelf(ui.Start).AlignItems(ui.Center).Gap(9).Padding(0, 10).Label(locale.T(c, "新建会话")).Radius(7)
				if b.Hovered() {
					b.Background(p.active)
				}
				b.Children(func() {
					assets.Symbol(c, iconComposeNote).TextColor(p.ink)
					ui.Text(c, locale.T(c, "新建会话")).FontWeight(500).FontSize(13)
				})
				if b.Clicked() {
					m.newNotebook()
				}
				search := ui.Row(c).Height(32).AlignItems(ui.Center).Gap(8).Padding(0, 9).Radius(7).Background(p.canvas).Border(1, p.line)
				if search.FocusWithin() {
					search.Border(1, p.brand)
				}
				search.Children(func() {
					assets.Symbol(c, iconSearch).TextColor(p.ink3)
					ui.TextInputBase(c, &r.query).Label(locale.T(c, "搜索会话")).Placeholder(locale.T(c, "搜索会话")).Grow(1).Basis(0).FontSize(13)
					if r.query != "" && glyph(c, p, iconClose, locale.T(c, "清除搜索"), locale.T(c, "清除搜索"), false, false, true) {
						r.query = ""
					}
				})
				ui.Text(c, locale.T(c, "最近会话")).FontSize(12).TextColor(p.ink3).Padding(14, 9, 3, 9)
			})
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Gap(2).Padding(8).Children(func() {
					matched := 0
					for i, item := range r.sessions {
						title := notebookTitle(item, c.Locale())
						if !matchesNotebook(item, r.query) {
							continue
						}
						matched++
						b := assets.Control(c).Key(item).Label(fmt.Sprintf(locale.T(c, "会话 %d"), i+1)).Tooltip(title).Height(34).Radius(7).AlignItems(ui.Center).Padding(0, 9).Gap(7)
						if n == item {
							b.Background(p.ink.Alpha(.065))
						} else if b.Hovered() {
							b.Background(p.hover)
						}
						b.Children(func() {
							assets.Symbol(c, iconDM).TextColor(p.ink2)
							ui.Text(c, title).SingleLine().FontSize(13).Basis(0).Grow(1)
							if item.cancel != nil {
								statusDot(c, p.brand)
							}
						})
						if b.Clicked() {
							r.current = item
						}
					}
					if matched == 0 {
						ui.Text(c, locale.T(c, "没有匹配的会话")).Padding(8).TextColor(p.ink3).FontSize(12)
					}
				})
			})
			ui.Box(c).Height(1).Background(p.line).Margin(0, 14)
			bar := assets.Control(c).Height(42).Margin(6, 8).Padding(0, 10).Gap(8).Label(locale.T(c, "本机会话")).AlignItems(ui.Center).Radius(8)
			if bar.Hovered() {
				bar.Background(p.active)
			}
			bar.Children(func() {
				assets.PressIcon(c, bar, iconHistory).TextColor(p.brand)
				ui.Text(c, locale.T(c, "本机会话")).SingleLine().Grow(1).Basis(0).FontSize(13)
				assets.Inline(c, iconForward).TextColor(p.ink3)
			})
			if bar.Clicked() {
				m.openNotes()
			}
			m.panels().Left.Grip(c, locale.T(c, "会话列表"), true, 1, left, 156, w*.28, m.saveLayout)
		})
	}

}

func (m *Model) researchMessages(c *ui.Context, p paint, n *notebook, pad, width float32) {
	r := &m.research
	n.find.bar(c, p, len(n.turns), func(i int) (string, string) { return n.turns[i].question, n.turns[i].answer })
	if n.reading.Jump == 0 && (n.reveal || !n.find.open && n.follow && n.scroll.MaxY-n.scroll.Y < 48) {
		n.scroll.Y = math.MaxFloat32
	}
	n.follow, n.reveal = false, false
	viewport := ui.Scroll(c).Key(n).Grow(1).TrackScroll(&n.scroll)
	n.reading.Begin(viewport)
	viewport.Children(func() {
		ui.Column(c).Gap(14).Padding(16, pad).Children(func() {
			if len(n.turns) == 0 && len(n.refs) == 0 {
				if n.input != nil && n.input.problem == "" && n.input.name != "" {
					m.referencePreview(c, p, n.input, width)
				} else {
					m.welcome(c, p, n, width)
				}
			} else if len(n.turns) == 0 {
				ui.Column(c).Gap(9).Padding(22, 0).Children(func() {
					ui.Text(c, locale.T(c, "想了解哪些项目？")).Bold().FontSize(21)
					ui.Text(c, locale.T(c, "从项目资料中引用文件，或直接和成员讨论需求。")).TextColor(p.ink2).FontSize(14).LineHeight(1.5)
					for _, q := range []string{locale.T(c, "对照两边的接口，哪些字段不兼容？"), locale.T(c, "梳理调用链，列出各项目需要补的测试。")} {
						b := assets.Control(c).Height(34).Gap(7).AlignItems(ui.Center)
						b.Children(func() {
							assets.Symbol(c, iconForward).TextColor(p.ink3)
							ui.Text(c, q).SingleLine().Shrink(1).FontSize(13).TextColor(p.brand)
						})
						if b.Clicked() {
							m.insertNote(n, q)
						}
					}
				})
			}
			for i, t := range n.turns {
				ui.Column(c).Gap(6).Children(func() {
					question := ui.Row(c).AlignItems(ui.Center).Gap(8)
					n.find.reveal(c, question, i, false)
					n.reading.Observe(c, question, i*2+1)
					question.Children(func() {
						ui.Box(c).Grow(1)
						if glyph(c, p, iconComposeNote, locale.T(c, "重新编辑"), locale.T(c, "将问题放回输入框"), false, n.cancel != nil || n.draft != "", question.Hovered() || question.FocusWithin()) {
							n.draft = t.question
							n.focus = true
						}
						p.fonts.Prompt(c, t.question, "", 86)
					})
					if t.sources != "" {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Tooltip(t.sources).Children(func() {
							ui.Spacer(c)
							assets.Inline(c, iconClipFile).TextColor(p.ink3)
							ui.Text(c, fmt.Sprintf(locale.T(c, "%d 份引用"), 1+strings.Count(t.sources, "  ·  "))).FontSize(12).TextColor(p.ink3)
						})
					}
				})
				answer := ui.Row(c).Gap(9).AlignItems(ui.Start)
				n.find.reveal(c, answer, i, true)
				n.reading.Observe(c, answer, i*2+2)
				answer.Children(func() {
					cfg, _ := m.binding(t.member)
					m.avatarBadge(c, p, cfg.AvatarID, t.member, 23, avatarInitial(t.name), p.brand)
					response := ui.Column(c).Basis(0).Grow(1).Gap(6)
					response.Children(func() {
						if t.answer == "" {
							responding(c, p, t.name+" · "+locale.T(c, "正在回复…"), n.stream)
							return
						}
						last := i == len(n.turns)-1
						actions := func() {
							show := last || response.Hovered() || response.FocusWithin()
							ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
								if last && n.canRegenerate() && glyph(c, p, iconRetry, locale.T(c, "重新生成"), locale.T(c, "重新生成"), false, false, show) {
									m.askNotebook(n, true)
								}
								if glyph(c, p, iconQuote, locale.T(c, "引用"), locale.T(c, "引用到输入框"), false, false, show) {
									m.insertNote(n, "「"+limited(t.name+" · "+t.answer, 600)+"」")
								}
								if glyph(c, p, iconDuplicate, locale.T(c, "复制回答"), locale.T(c, "复制回答"), false, false, show) {
									c.WriteClipboard(t.answer)
								}
								if t.files == "" && glyph(c, p, iconPalette, locale.T(c, "生成图片"), locale.T(c, "生成图片"), false, m.creative.cancel != nil, show) {
									m.routeCreative(t.answer, false)
								}
								if glyph(c, p, iconFlow, locale.T(c, "转到工作流"), locale.T(c, "转到工作流"), false, false, show) {
									m.openCreative(t.answer)
								}
								if len(m.projects) > 0 && glyph(c, p, iconBranch, locale.T(c, "从回答起草"), locale.T(c, "核对后转为项目任务"), false, !m.canSwitchRepo() || n.cancel != nil, show) {
									r.task = projectTransfer{text: t.answer}
									r.handoff = true
								}
								if last && n.usage != "" {
									ui.Text(c, assets.UsageLabel(c, n.usage)).FontSize(11).TextColor(p.ink2).SingleLine().Shrink(1)
								}
							})
						}
						expanded := false
						ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, t.name).FontWeight(600).FontSize(14).Shrink(1).SingleLine()
							if last {
								expanded = assets.SummaryToggle(c, n.summary, false)
							} else if !mediaPlaceholder(t.answer, t.files) {
								actions()
							}
						})
						assets.SummaryBody(c, n.summary, expanded)
						if mediaPlaceholder(t.answer, t.files) {
							m.mediaCards(c, p, t.files)
							if last && n.usage != "" {
								ui.Text(c, assets.UsageLabel(c, n.usage)).FontSize(11).TextColor(p.ink2)
							}
							return
						}
						p.fonts.Answer(c, t.answer, false)
						m.mediaCards(c, p, t.files)
						if last {
							actions()
						}
					})
				})
			}
		})
	})

}

func (m *Model) researchComposer(c *ui.Context, p paint, n *notebook, pad, w, h float32) {
	bottom := float32(14)
	if m.page == pageDM {
		bottom = 0
	}
	ui.Column(c).Padding(4, pad, bottom, pad).Gap(6).Children(func() {
		if n.problem != "" {
			ui.Text(c, locale.T(c, n.problem)).TextColor(p.red).FontSize(12)
		}
		if !m.showEditor(c, p) {
			if n.cancel != nil {
				m.actionButton(c, p, locale.T(c, "停止分析"), iconStop, false, false, n.cancel)
			}
			return
		}
		if n.inspect && n.cancel == nil {
			m.noteContext(c, p, n, h)
		}
		var members []option
		add := func(id string) {
			if s, ok := m.readSpeaker(id); ok {
				members = append(members, option{id, s.name})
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
			if n.member != "" {
				n.selectSpeaker(members[0].key)
			} else {
				n.member = members[0].key
			}
			ready = true
		}

		showSetup := n.setup || !n.hideSetup && h >= 590 && len(n.turns) == 0 && n.input == nil && len(n.refs) == 0
		if len(members) == 0 && showSetup {
			m.firstConnection(c, p, n)
		}
		var offer assets.PromptOffer
		m.mediaBar(c, p, n, &n.input)
		if l := len(n.turns); n.input == nil && l > 0 && n.cancel == nil && n.problem == "" && n.draft == "" && !n.inspect && len(n.refs) == 0 && !n.isolated && h >= 460 {
			last := n.turns[l-1]
			if !m.overlayOpen() {
				offer = n.next.Show(c, last.question, last.answer, l, assets.PromptContext{Image: hasImage(last.files)}, &m.habits)
			}
		}

		height := m.editorSize(c, 48+assets.DraftHeight(c, n.draft, w-2*pad-30, assets.ReadingSize(c, 14), h*.21))
		composer := assets.Composer(c.Key("notebook-composer")).Height(height)
		if paths := composer.DroppedFiles(); len(paths) == 1 && !m.overlayOpen() {
			m.stageMedia(n, &n.input, "", paths[0])
		}
		composer.Children(func() {
			hint := locale.T(c, "写下想法，或粘贴材料…")
			if len(n.refs) > 0 {
				hint = locale.T(c, "询问成员，或对照引用的项目资料…")
			}
			field := ui.TextAreaBase(c, &n.draft).Label(locale.T(c, "会话草稿")).Grow(1).FontSize(assets.ReadingSize(c, 14)).Padding(3, 4).Placeholder(hint)
			offer.Bind(field, &n.draft)
			if n.focus {
				field.Focus()
				n.focus = false
			}
			ui.Row(c).Height(30).AlignItems(ui.Center).Gap(6).Children(func() {
				m.notebookAttachments(c, p, n)
				if len(members) == 0 {
					if !showSetup {
						m.actionButton(c, p, locale.T(c, "配置成员"), iconSettings, true, false, func() { n.setup, n.hideSetup = true, false })
					}
				} else {
					picker := assets.Control(c).Disabled(n.cancel != nil).Label(locale.T(c, "选择会话成员")).Height(29).Radius(6).Padding(0, 4).AlignItems(ui.Center).Gap(6).Shrink(1)
					if picker.Hovered() {
						picker.Background(p.hover)
					}
					picker.Children(func() {
						name := locale.T(c, "选择成员")
						if speaker, ok := m.readSpeaker(n.member); ok {
							name = speaker.name
							cfg, _ := m.binding(n.member)
							m.avatarBadge(c, p, cfg.AvatarID, n.member, 19, avatarInitial(name), p.brand)
						}
						ui.Text(c, name).SingleLine().Shrink(1).FontSize(13)
						assets.Inline(c, iconDown).TextColor(p.ink2)
					})
					picker.PopoverMenuButton(func(menu *ui.Menu) {
						for i, item := range members {
							if menu.Item(fmt.Sprintf("%d  %s", i+1, item.label)).Radio(item.key == n.member).Chosen() {
								n.selectSpeaker(item.key)
							}
						}
					})
				}
				ui.Box(c).Grow(1)
				if len(n.turns)+len(n.refs) > 0 {
					history, refs := n.context()
					name := fmt.Sprintf(locale.T(c, "%d 轮 · %d 份引用"), len(history), len(refs))
					if n.isolated {
						name = locale.T(c, "仅本条消息")
					}
					control := assets.Control(c).Label(locale.T(c, "发送范围")).Tooltip(name).Height(28).Gap(5).Padding(0, 7).AlignItems(ui.Center).Radius(6).Shrink(1).Disabled(n.cancel != nil)
					if n.inspect || n.isolated || control.Hovered() {
						control.Background(p.active)
					}
					control.Children(func() {
						assets.Inline(c, iconTune).TextColor(p.brand)
						ui.Text(c, name).SingleLine().Shrink(1).FontSize(12).TextColor(p.brand)
					})
					if control.Clicked() {
						n.inspect = !n.inspect
					}
				} else {
					ui.Text(c, locale.T(c, "只读")).SingleLine().Shrink(1).FontSize(12).TextColor(p.ink2)
				}
				if n.cancel != nil {
					m.actionButton(c, p, locale.T(c, "停止分析"), iconStop, false, false, n.cancel)
				} else {
					disabled := !ready || !m.mediaReady(n, n.input) || strings.TrimSpace(n.draft) == "" || m.overlayOpen()
					if assets.Send(c, iconSend, locale.T(c, "发送问题"), locale.T(c, "发送问题 · Ctrl Enter"), disabled, 30) || !disabled && pressedOnce(c, ui.Cmd, ui.KeyEnter) {
						m.askResearch(n)
						if n.cancel != nil {
							m.page = pageResearch
						}
					}
				}
			})
			m.editorGrip(c, height)
		})
	})
}

// Keep the question in its original notebook. The sample never enters
// the history sent to the selected agent.
func (m *Model) firstConnection(c *ui.Context, p paint, n *notebook) {
	assets.Enter(c, ui.Column(c)).Gap(8).Radius(10).Padding(10, 12).Background(p.subtle).Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locale.T(c, "可以先写草稿。发送前请选择可用成员。")).Grow(1).Basis(0).FontSize(13).TextColor(p.ink2)
			m.actionButton(c, p, locale.T(c, "演示"), iconPlay, false, false, func() { n.sample = !n.sample })
			if glyph(c, p, iconClose, locale.T(c, "收起"), locale.T(c, "收起"), false, false, true) {
				n.setup, n.hideSetup = false, true
			}
		})
		m.connectionChoices(c, p)
		if n.sample {
			assets.Enter(c, ui.Column(c)).Gap(5).Padding(10).Radius(8).Background(p.canvas).Children(func() {
				ui.Text(c, locale.T(c, "演示只读阶段 · 未调用模型")).FontSize(12).TextColor(p.brand)
				ui.Text(c, locale.T(c, "演示 · 示例模块的加法实现位于 add.go。")).FontSize(13)
				ui.Text(c, locale.T(c, "演示方案 · 在 add.go 添加 Sub，在 add_test.go 补充 TestSub，然后运行项目测试。")).FontSize(13)
			})
		}
	})
}

func (m *Model) referenceList(c *ui.Context, p paint, n *notebook, right float32) {
	r := &m.research
	w, _ := c.Size()
	if right > 0 {
		ui.Box(c).Width(1).Background(p.line)
		ui.Column(c).Width(right).Background(p.chrome.Mix(p.canvas, .68)).Children(func() {
			panelHeader(c, p, func() {
				ui.Text(c, locale.T(c, "项目资料")).FontSize(14).FontWeight(500).Grow(1)
				if glyph(c, p, iconPlus, locale.T(c, "导入项目"), locale.T(c, "登记只读参考项目"), false, m.ws == nil, true) {
					m.pickReferenceProject(n)
				}
			})
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Column(c).Padding(16, 12).Gap(4).Children(func() {
					ui.Text(c, locale.T(c, "项目")).Padding(0, 6).FontSize(12).TextColor(p.ink3)
					count := 0
					for _, proj := range m.projects {
						if proj.Kind != workspace.KindGitRepo {
							continue
						}
						count++
						b := assets.Control(c).Label(locale.T(c, "查看 ")+proj.Name).Height(36).Padding(0, 6).Radius(6).AlignItems(ui.Center).Gap(7).Tooltip(proj.RootPath)
						if b.Hovered() {
							b.Background(p.hover)
						}
						b.Children(func() {
							assets.Symbol(c, iconRepo).TextColor(assets.Tint(c, proj.Name))
							ui.Text(c, proj.Name).Grow(1).Basis(0).SingleLine().FontSize(13)
							assets.Inline(c, iconForward).TextColor(p.ink3)
						})
						if b.Clicked() {
							r.source = proj.ID
							r.path = "."
							m.previewExcerpt()
							r.browse = true
						}
					}
					if count == 0 {
						ui.Text(c, locale.T(c, "点上方加号导入 Git 仓库。")).TextColor(p.ink2).FontSize(13)
					}
					ui.Box(c).Height(1).Background(p.line).Margin(11, 5)
					_, outgoingRefs := n.context()
					ui.Text(c, fmt.Sprintf(locale.T(c, "随问题发送  ·  %d"), len(outgoingRefs))).Padding(0, 6).FontSize(12).TextColor(p.ink3)
					remove := -1
					for i, x := range n.refs {
						ui.Row(c).Height(48).AlignItems(ui.Center).Gap(4).Children(func() {
							b := assets.Control(c).Label(locale.T(c, "预览 ") + x.name + "/" + x.path).Basis(0).Grow(1)
							b.Children(func() {
								ui.Row(c).PaddingLeft(5).Gap(9).AlignItems(ui.Center).Grow(1).Tooltip(x.name + "/" + x.path).Children(func() {
									icon := iconSource
									if x.directory {
										icon = iconRepo
									}
									assets.Symbol(c, icon).TextColor(assets.Tint(c, x.name))
									ui.Column(c).Gap(2).Basis(0).Grow(1).Children(func() {
										ui.Text(c, filepath.Base(x.path)).FontSize(13).SingleLine()
										ui.Text(c, x.name).FontSize(12).SingleLine().TextColor(p.ink3)
									})
								})
							})
							if b.Clicked() {
								r.source = x.project
								r.path = x.path
								r.preview = &x
								r.problem = ""
								r.browse = true
							}
							if glyph(c, p, iconClose, locale.T(c, "移除 ")+x.name+"/"+x.path, locale.T(c, "移除引用"), false, false, true) {
								remove = i
							}
						})
					}
					if remove >= 0 {
						n.refs = append(n.refs[:remove], n.refs[remove+1:]...)
					}
					ui.Text(c, locale.T(c, "仅在本机预览，引用后随每轮发送。")).Padding(10, 6).Tooltip(locale.T(c, "引用快照会随每轮问题发送给所选成员，直至移除。最近六轮对话仍会保留。")).FontSize(12).LineHeight(1.5).TextColor(p.ink3)
				})
			})
			m.panels().Secondary.Grip(c, locale.T(c, "项目资料"), true, -1, right, 208, w*.34, m.saveLayout)
		})
	}

}

func (m *Model) researchDialogs(c *ui.Context, p paint) {
	r := &m.research
	if r.current == nil {
		return
	}
	_, h := c.Size()
	m.noteDialog(c, p)
	ui.DialogBase(c, &r.browse, func(bg, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(bg, panel, p, 640)
		proj, _ := m.researchProject(r.source)
		ui.Text(c, proj.Name+locale.T(c, " · 本机预览")).FontSize(17).Bold().SingleLine().Tooltip(proj.RootPath)
		ui.Row(c).Gap(6).Children(func() {
			if glyph(c, p, iconBack, locale.T(c, "上一级"), locale.T(c, "返回上一级"), false, r.path == "." || r.path == "", true) {
				r.path = filepath.Dir(r.path)
				m.previewExcerpt()
			}
			if singleInput(c, &r.path, m.currentDensity(), p).Grow(1).Placeholder(locale.T(c, "输入项目内相对路径")).Changed() {
				r.preview = nil
			}
			m.actionButton(c, p, locale.T(c, "预览"), iconRepo, false, false, m.previewExcerpt)
		})
		if r.problem != "" {
			ui.Text(c, locale.T(c, r.problem)).FontSize(13).TextColor(p.red)
		}
		ui.Scroll(c).Height(h * .43).Key(r.preview).Children(func() {
			if x := r.preview; x != nil {
				if x.directory {
					ui.Column(c).Gap(2).Children(func() {
						for _, name := range strings.Split(x.body, "\n") {
							if name == "" || name == "…" {
								continue
							}
							b := assets.Control(c).Label(name).Height(32).Padding(0, 8).Radius(5).AlignItems(ui.Center)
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
					p.fonts.Preview(c, x.path, x.body)
				}
			}
		})
		ui.Text(c, locale.T(c, "只引用预览内容。目录最多列出 200 项，文本文件上限 16 KiB。请先核对敏感信息。")).FontSize(12).TextColor(p.ink2)
		ui.Row(c).Gap(8).Children(func() {
			ui.Box(c).Grow(1)
			m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { r.browse = false })
			m.actionButton(c, p, locale.T(c, "引用到会话"), iconPlus, true, r.preview == nil, func() {
				if r.preview != nil {
					r.current.addRef(*r.preview)
					r.browse = false
				}
			})
		})
	})
	ui.DialogBase(c, &r.handoff, func(bg, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(bg, panel, p, 568)
		ui.Text(c, locale.T(c, "转项目任务")).Bold().FontSize(17)
		opts := []option{}
		for _, pr := range m.projects {
			if pr.Kind == workspace.KindGitRepo {
				opts = append(opts, option{pr.ID, fmt.Sprintf("%d  %s", len(opts)+1, pr.Name)})
			}
		}
		pr, ok := m.researchProject(r.task.id)
		key := locale.T(c, "选择唯一的目标项目")
		if ok {
			key = pr.Name
		}
		ui.Row(c).Children(func() { choose(c, key, opts, func(id string) { r.task.id = id; r.task.appendTo = "" }) })
		label := locale.T(c, "新建任务草稿")
		hint := locale.T(c, "仅带入上方文字。原稿独立保留，不会自动发送。")
		if ok {
			ui.Text(c, m.agentDisplayName(m.selectedID)+"  ·  "+pr.RootPath).FontSize(12).TextColor(p.ink2).SingleLine().Tooltip(pr.RootPath)
			th := m.threads[threadKey(pr.RootPath, m.selectedID)]
			if th != nil && plainTarget(th) {
				previous := th.draft
				if pr.RootPath == m.repoPath {
					previous = m.draft
				}
				if previous != "" {
					appendOld := r.task.appendTo == previous
					if ui.Checkbox(c, &appendOld, locale.T(c, "打开项目并追加")).Changed() {
						r.task.appendTo = ""
						if appendOld {
							r.task.appendTo = previous
						}
					}
					if appendOld {
						label = locale.T(c, "打开项目并追加")
						hint = locale.T(c, "只将上方文字追加到目标项目的个人草稿。原有草稿和项目内引用会保留。切换仓库会断开当前设备共享。请核对后再发送。")
						ui.Text(c, previous).FontSize(13).MaxLines(3).TextColor(p.ink2).Tooltip(previous)
					}
				}
			}
		}
		ui.TextArea(c, &r.task.text).Label(locale.T(c, "任务草稿")).Height(min(158, h*.21))
		ui.Text(c, hint).FontSize(13).TextColor(p.ink2)
		ui.Row(c).Gap(8).Children(func() {
			ui.Box(c).Grow(1)
			m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { r.handoff = false })
			m.actionButton(c, p, label, iconBranch, true, !ok || !m.canSwitchRepo() || strings.TrimSpace(r.task.text) == "", m.transferDraft)
		})
	})
}

func matchesNotebook(n *notebook, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	contains := func(text string) bool { return strings.Contains(strings.ToLower(text), q) }
	if contains(notebookTitle(n, "")) || contains(n.draft) {
		return true
	}
	for _, t := range n.turns {
		if contains(t.question) || contains(t.answer) || contains(t.sources) {
			return true
		}
	}
	return false
}

// welcome offers editable starting points, never immediate model calls.
func (m *Model) welcome(c *ui.Context, p paint, n *notebook, width float32) {
	_, height := c.Size()
	cover := max(float32(90), min(148, height-556))
	ui.Column(c).Gap(12).Children(func() {
		ui.Column(c).Radius(16).Clip().Children(func() {
			assets.PanoramaActive(c, ui.Column(c).Height(cover).Padding(0, 24).Gap(9).Justify(ui.Center), m.appearance.landscape().ID, !m.modalOpen() && !m.commandOpen).Children(func() {
				ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
					size := float32(56)
					if width < 500 {
						size = 40
					}
					assets.BrandSeal(c, size, brandMark)
					ui.Column(c).Basis(0).Grow(1).Gap(4).Children(func() {
						ui.Text(c, "Woody").FontSize(14).FontWeight(600).TextColor(p.brand)
						ui.Text(c, locale.T(c, "今天想做点什么？")).FontSize(assets.LabelSize(c, max(17, min(24, width/21)))).FontWeight(600).LineHeight(1.25)
					})
				})
			})
		})
		if m.page == pageResearch {
			m.starters(c, p, n, width)
		}
		m.creativeStart(c, p, n)
	})
}

func (m *Model) starters(c *ui.Context, p paint, n *notebook, width float32) {
	var items ui.Element
	if width < 560 {
		items = ui.Column(c).Gap(6)
	} else {
		items = ui.Row(c).Gap(10)
	}
	items.Children(func() {
		for _, item := range []struct {
			title string
			icon  *ui.SVG
		}{
			{locale.T(c, "安排今天的优先级"), iconPlan},
			{locale.T(c, "整理会议笔记"), iconComposeNote},
			{locale.T(c, "拆解项目需求"), iconFlow},
		} {
			b := assets.Control(c).Label(item.title).Tooltip(item.title).Height(42).Gap(9).Padding(0, 10).Radius(10).Background(p.canvas.Mix(p.brand, .025)).AlignItems(ui.Center)
			if width >= 560 {
				b.Grow(1).Basis(0)
			}
			if b.Hovered() || b.FocusWithin() {
				b.Background(p.active).Border(1, p.brand.Alpha(.4))
			}
			b.Children(func() {
				ui.Box(c).Size(26, 26).Radius(7).Center().Background(p.brand.Alpha(.085)).Children(func() { assets.PressIcon(c, b, item.icon).TextColor(p.brand) })
				ui.Text(c, item.title).SingleLine().FontSize(13).Grow(1).Basis(0)
				assets.Inline(c, iconForward).TextColor(p.ink3)
			})
			if b.Clicked() {
				m.insertNote(n, item.title)
			}
		}
	})
}

func (m *Model) insertNote(n *notebook, text string) {
	if n.draft != "" && !strings.HasSuffix(n.draft, "\n") {
		n.draft += "\n"
	}
	n.draft += text + "\n"
	m.panels().Editor.Hidden = false
	n.focus = true
}
