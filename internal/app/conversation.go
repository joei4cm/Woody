package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/arena"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/locale"
)

func canCompose(st core.State) bool {
	switch st {
	case core.StateRepoOpen, core.StateTaskDraft, core.StateKept, core.StateReverted, core.StateFailed, core.StateCancelled:
		return true
	}
	return false
}

func (m *Model) composer(c *ui.Context, p paint) {
	st, task := m.sessionState(), m.session.Task()
	if m.demo != demoNone {
		st, task = m.demoTask()
	}
	trial := m.demo == demoNone && st == core.StatePlanned && m.arenaLocked()
	editable := canCompose(st) && !m.session.ConflictGate() && m.demo == demoNone
	m.subHeader(c, p, false, func() {
		assets.Symbol(c, iconDM).TextColor(p.brand)
		title := m.selectedTitle()
		if wg, ok := m.activeWorkgroup(); ok && m.dispatchWorkgroup {
			title = wg.Name
		}
		ui.Text(c, title).Bold().SingleLine().Grow(1)
		if trial {
			pill(c, locale.T(c, "工程试跑"), p.brand, p.subtle, p.subtle)
		} else if task != nil {
			statusPill(c, p, string(st))
		}
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(18, 16).Gap(12).Children(func() {
			if task != nil && st != core.StateTaskDraft {
				ui.Column(c).Padding(14).Radius(12).Background(p.subtle).Gap(7).Children(func() {
					sectionLabel(c, p, locale.T(c, "我的请求"))
					ui.Text(c, task.Description)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					assets.Symbol(c, iconAgentLocal).TextColor(p.brand)
					name := task.Author().Name
					if trial && m.sandbox.plan != nil {
						name = m.sandbox.plan.selected.cfg.Name()
					}
					ui.Text(c, name).FontSize(13).Bold().SingleLine().Grow(1)
					ui.Text(c, locale.T(c, "执行成员")).FontSize(11).TextColor(p.ink3)
				})
				phase := map[core.State]string{
					core.StatePlanning: locale.T(c, "正在整理执行步骤。"), core.StatePlanned: locale.T(c, "计划已就绪。请核对步骤，确认后开始执行。"), core.StateRunning: locale.T(c, "正在执行计划，可以随时取消。"), core.StateReviewing: locale.T(c, "执行结束。请检查文件差异和测试结果。"), core.StateCancelled: locale.T(c, "任务已停止。"), core.StateFailed: locale.T(c, "任务未完成，请查看恢复说明。"),
				}[st]
				if trial {
					s := m.sandbox
					switch {
					case s.cancel != nil:
						phase = locale.T(c, "检查中…")
					case s.run != nil && s.run.Record.State == "cancelled":
						phase = locale.T(c, "已取消")
					case s.run != nil && s.run.After == "":
						phase = locale.T(c, "检查失败")
					case s.run != nil:
						phase = locale.T(c, "通过率") + "  ·  " + s.run.Before + " → " + s.run.After
					default:
						phase = locale.T(c, "等待确认")
					}
				}
				if phase != "" {
					ui.Text(c, phase).TextColor(p.ink2).FontSize(13)
				}
			} else {
				ui.Text(c, locale.T(c, "准备派发任务")).FontSize(18).Bold()
				ui.Text(c, locale.T(c, "描述目标、涉及的文件和验收条件。")).FontSize(13).TextColor(p.ink2)
			}
			m.composerNotices(c, p, st)
			if m.chatBlocked() && editable {
				ui.Text(c, locale.T(c, "请先选择可用的执行成员。")).TextColor(p.amber).FontSize(12)
			}
			m.recentTasks(c, p, task)
		})
	})
	if editable {
		ui.Column(c).Padding(12).Children(func() { m.editor(c, p, 108, false) })
	} else {
		m.footer(c, p, func() {
			assets.Symbol(c, iconAgentLocal).TextColor(p.brand)
			ui.Text(c, m.dispatchTargetLabel(c)).FontSize(12).SingleLine().TextColor(p.ink2).Grow(1)
		})
	}
}

func (m *Model) recentTasks(c *ui.Context, p paint, task *core.Task) {
	shown := 0
	for _, t := range m.projectTasks() {
		if task != nil && task.ID == t.ID {
			continue
		}
		if shown == 0 {
			ui.Box(c).Height(1).Background(p.line)
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locale.T(c, "最近任务")).FontSize(14).Bold()
				ui.Box(c).Grow(1)
				b := assets.Control(c).Padding(2, 4)
				b.Children(func() { ui.Text(c, locale.T(c, "查看全部 →")).TextColor(p.brand).FontSize(12) })
				if b.Clicked() {
					m.showRecord("")
				}
			})
		}
		b := assets.Control(c).Gap(10).Height(40).Padding(0, 8).AlignItems(ui.Center).Radius(6).Tooltip(t.Description)
		if b.Hovered() {
			b.Background(p.hover)
		}
		b.Children(func() {
			if task == nil {
				assets.Symbol(c, iconPlan).TextColor(p.ink3)
			}
			ui.Text(c, t.Description).FontSize(13).SingleLine().Grow(1)
			if task == nil {
				ui.Text(c, m.ownerLabel(c, t)).Width(128).SingleLine().FontSize(12).TextColor(p.ink2)
				p.fonts.Monospace(ui.Text(c, shortDate(t.UpdatedAt)).Width(106)).FontSize(11).TextColor(p.ink3)
			}
			statusPill(c, p, t.Status)
		})
		if b.Clicked() {
			m.showRecord(t.ID)
		}
		shown++
		if shown == 4 {
			break
		}
	}
}

func (m *Model) showRecord(id string) {
	m.boardQuery, m.boardDetail, m.boardOpenOnly = "", id, false
	m.page = pageBoard
}

func (m *Model) dispatchRow(c *ui.Context, p paint) {
	ui.Row(c).Height(28).Gap(6).AlignItems(ui.Center).Children(func() {
		if m.thread().mode != executeMode {
			ui.Text(c, locale.T(c, "私聊 · ")+m.selectedTitle()).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
			return
		}
		if wg, ok := m.activeWorkgroup(); ok {
			m.dispatchChip(c, p, locale.T(c, "整组"), m.dispatchWorkgroup, func() { m.dispatchWorkgroup = true })
			m.dispatchChip(c, p, locale.T(c, "个人"), !m.dispatchWorkgroup, func() { m.dispatchWorkgroup = false })
			if m.dispatchWorkgroup {
				ui.Text(c, wg.Name+"  /  "+m.selectedTitle()).FontSize(13).TextColor(p.ink2).SingleLine().Grow(1)
				return
			}
		}
		name := m.selectedTitle()
		if m.usingLoan() {
			name = locale.T(c, "远端成员")
		}
		ui.Text(c, locale.T(c, "执行 · ")+name).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
	})
}

// Keep the prompt, recipient and shortcuts in one surface. During a run
// the editor gives way to the request summary and execution tools.
func (m *Model) readyView(c *ui.Context, p paint, st core.State) {
	w, h := c.Size()
	left, _ := m.paneWidths(w)
	pad := assets.ReadingInset(w-left, 16)
	m.subHeader(c, p, false, func() {
		assets.Symbol(c, iconDM).TextColor(p.brand)
		ui.Text(c, m.selectedTitle()).Bold().FontSize(13).SingleLine().Shrink(1)
		if !m.usingLoan() && !m.modelInComposer(c) {
			m.currentModelButton(c, p, ui.Element{}, false, false)
		}
		ui.Box(c).Grow(1)
		if t := m.thread(); len(t.turns) > 0 {
			if len(t.turns) >= 3 && m.waiting == nil && !m.historyOpen && t.outline.Button(c, false) {
				t.find.open = false
			}
			t.find.toggle(c, p, !m.overlayOpen() && pressedOnce(c, ui.Cmd, ui.KeyF))
		}
		if _, ok := m.activeWorkgroup(); ok {
			if glyph(c, p, iconRelay, locale.T(c, "自动接力"), locale.T(c, "工作组自动接力"), false, !m.canSwitchRepo(), true) {
				m.openTeam()
				m.autoRoute()
			}
			if glyph(c, p, iconDM, locale.T(c, "进入群聊"), locale.T(c, "进入群聊"), false, !m.canSwitchRepo(), true) {
				m.inRoom = true
				m.groupRoom().reveal = true
			}
		}
		statusDot(c, p.greenDot)
		ui.Text(c, locale.T(c, "仓库已就绪")).FontSize(12).TextColor(p.ink2)
	})
	if len(m.thread().turns) > 0 || m.waiting != nil || m.thread().pending != "" {
		m.dialogue(c, p, st, pad, h)
		return
	}
	ui.Scroll(c).Grow(1).Children(func() {
		top := float32(20)
		if len(m.taskRecords) == 0 && !m.chatBlocked() {
			// Rest a fresh composer just above the visual midpoint. Leave
			// room below for file references and expanded drafts.
			top = max(top, (h-364)*.39)
		}
		ui.Column(c).Padding(top, pad, 20, pad).Gap(14).Children(func() {
			title := locale.T(c, "开始新任务")
			if st == core.StateTaskDraft {
				title = locale.T(c, "修改任务描述")
			}
			t := m.thread()
			if cfg, cli := m.selection(); cli == "" && !cfg.Route.Edit && t.mode == executeMode && !m.loanAvailable() {
				t.mode = askMode
			}
			caption := locale.T(c, "先核对范围，确认后修改文件。")
			if t.mode == askMode {
				title, caption = locale.T(c, "询问成员"), locale.T(c, "只发送对话与引用资料，不修改仓库。")
			} else if t.mode == planMode {
				title, caption = locale.T(c, "规划任务"), locale.T(c, "只读生成方案，可以修改后再执行。")
			}
			m.hero(c, p, title, caption)
			m.composeContext(c, p)
			m.composerNotices(c, p, st)
			if m.chatBlocked() && !m.usingLoan() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					assets.Symbol(c, iconUnverified).TextColor(p.amber)
					ui.Text(c, locale.T(c, "可以先写草稿。发送前请选择可用成员。")).FontSize(13).Grow(1).TextColor(p.ink2)
					m.actionButton(c, p, locale.T(c, "配置成员"), iconSettings, false, false, func() { m.openPreferences(settingsHome) })
				})
			}
			m.editor(c, p, min(108, max(88, h*.118)), true)
			if !m.panels().Editor.Hidden {
				m.draftIdeas(c, p, t.mode)
			}
			if tasks := m.projectTasks(); len(tasks) > 0 {
				m.recentActivity(c, p, tasks, 4)
			}
		})
	})
}

// Suggestions always populate the draft. Read-only modes must not
// promise edits, tool calls or a verification run.
func (m *Model) draftIdeas(c *ui.Context, p paint, mode composeMode) {
	type idea struct {
		label, body string
		icon        *ui.SVG
	}
	var ideas []idea
	switch mode {
	case askMode:
		ideas = []idea{{"解释这段代码", "", iconSource}, {"哪里可能出错？", "", iconDiff}, {"还缺哪些测试？", "", iconTest}}
	case planMode:
		ideas = []idea{{"拆解项目需求", "", iconFlow}, {"梳理约束与验收条件", "", iconPlan}, {"起草一次方案评审", "", iconPrompt}}
	default:
		ideas = []idea{
			{"补充测试", "为目标函数补充边界用例，覆盖异常输入，并运行相关测试。", iconTest},
			{"修复问题", "定位问题的根因，做最小修复，并添加对应的回归测试。", iconDiff},
			{"重构代码", "简化重复逻辑，保留公开接口和现有行为，运行测试验证。", iconBranch},
		}
	}
	ui.Row(c).Gap(5).Wrap().AlignItems(ui.Center).Children(func() {
		for _, it := range ideas {
			label := locale.T(c, it.label)
			body := label
			if it.body != "" {
				body = locale.T(c, it.body)
			}
			b := assets.Control(c).Label(label).Height(26).Padding(0, 8).Gap(5).Center().Radius(7).Tooltip(locale.T(c, "追加到草稿 · ") + body)
			if b.Hovered() || b.Pressed() {
				b.Background(p.active)
			}
			b.Children(func() {
				assets.Inline(c, it.icon).TextColor(p.ink2)
				ui.Text(c, label).FontSize(12).TextColor(p.ink2).SingleLine()
			})
			if b.Clicked() {
				m.appendDraft(body)
				m.focusDraft = true
				c.After(0)
			}
		}
	})
}

func (m *Model) editor(c *ui.Context, p paint, height float32, tools bool) {
	if tools {
		width, h := c.Size()
		left, _ := m.paneWidths(width)
		available := width - left
		textWidth := available - 2*assets.ReadingInset(available, 16) - 30
		height = max(height, 48+assets.DraftHeight(c, m.draft, textWidth, assets.ReadingSize(c, 14), min(125, h*.17)))
	}
	var offer assets.PromptOffer
	if tools {
		if !m.showEditor(c, p) {
			return
		}
		height = m.editorSize(c, height)
		t := m.thread()
		m.mediaBar(c, p, nil, &t.input)
		if l := len(t.turns); t.input == nil && l > 0 && m.waiting == nil && t.pending == "" && t.mode != executeMode && t.reply == "" && t.extraText == "" && len(t.attachments) == 0 && t.proposal == "" && m.draft == "" {
			last := t.turns[l-1]
			if !m.overlayOpen() {
				offer = t.next.Show(c, last.Question, last.Answer, l, assets.PromptContext{Image: hasImage(last.Files)}, &m.habits)
			}
		}
	}
	expandable := false
	if tools {
		_, h := c.Size()
		height, expandable = m.thread().room.Height(m.draft, height, h*.42)
	}
	borrowed := m.loanRoute(c, p)
	box := assets.Composer(c.Key("project-composer")).Height(height)
	if tools && !m.overlayOpen() {
		if paths := box.DroppedFiles(); len(paths) == 1 {
			m.stageMedia(nil, &m.thread().input, "", paths[0])
		}
	}
	box.Children(func() {
		hint := locale.T(c, "描述工程目标、涉及的文件和验收条件…")
		switch m.thread().mode {
		case askMode:
			hint = locale.T(c, "向成员提问，或引用文件…")
		case planMode:
			hint = locale.T(c, "说明需求与约束，生成可编辑的方案…")
		}
		if m.waiting != nil {
			hint = locale.T(c, "可以先写下一条消息…")
		}
		area := ui.TextAreaBase(c, &m.draft).Grow(1).Padding(3, 4).FontSize(assets.ReadingSize(c, 14)).Placeholder(hint).Label(locale.T(c, "任务描述"))
		offer.Bind(area, &m.draft)
		if expandable {
			m.thread().room.Toggle(c, area, false)
		}
		if m.focusDraft {
			area.Focus()
			m.focusDraft = false
		}
		toolbar := ui.Row(c).Height(30).Gap(6).AlignItems(ui.Center)
		toolbar.Children(func() {
			if !tools {
				m.dispatchRow(c, p)
			} else {
				m.editorTools(c, p)
				if !borrowed && m.modelInComposer(c) {
					m.currentModelButton(c, p, box, true, area.PressedInside() || toolbar.PressedInside())
				}
			}
			if m.waiting != nil {
				m.actionButton(c, p, locale.T(c, "停止请求"), iconStop, false, false, m.waiting)
				return
			}
			send := (!tools || m.mediaReady(nil, m.thread().input)) && !m.overlayOpen() && !m.session.ConflictGate() && !m.chatBlocked() && strings.TrimSpace(m.draft) != ""
			if borrowed {
				send = m.canBorrow() && !m.overlayOpen()
			}
			hint := locale.T(c, "发送 · Ctrl Enter")
			if _, ok := m.activeWorkgroup(); ok && m.dispatchWorkgroup && m.thread().mode == executeMode {
				hint = locale.T(c, "拆分协作 · Ctrl Enter")
			}
			clicked := assets.Send(c, iconSend, locale.T(c, "发送任务"), hint, !send, 30)
			if send && (clicked || pressedOnce(c, ui.Cmd, ui.KeyEnter)) {
				if borrowed {
					m.submitLoan()
				} else {
					m.submitMessage()
				}
			}
		})
		if tools && (!expandable || !m.thread().room.Expanded) {
			m.editorGrip(c, height)
		}
	})
}

func (m *Model) hero(c *ui.Context, p paint, title, caption string) {
	assets.PanoramaActive(c, ui.Column(c).MinHeight(94).Radius(10).Clip(), m.appearance.landscape().ID, !m.modalOpen() && !m.commandOpen).Padding(14, 20).Justify(ui.Center).Children(func() {
		ui.Column(c).MaxWidthPercent(62).Gap(6).Children(func() {
			ui.Text(c, title).FontWeight(600).FontSize(assets.LabelSize(c, 19))
			ui.Text(c, caption).FontSize(assets.ReadingSize(c, 13)).TextColor(p.ink2).LineHeight(1.38)
		})
	})
}

func (m *Model) arenaPage(c *ui.Context, p paint, w *arena.View) {
	m.subHeader(c, p, false, func() {
		if !m.arenaLocked() && glyph(c, p, iconBack, locale.T(c, "返回"), locale.T(c, "返回"), false, false, true) {
			m.arenaOpen = false
		}
		assets.Symbol(c, assets.Experiment).TextColor(p.brand)
		ui.Text(c, locale.T(c, "工程试跑")).Bold().Grow(1)
	})
	ui.Scroll(c.Key(w.Token)).Grow(1).Children(func() {
		assets.Enter(c, ui.Column(c)).Padding(14, 16).Gap(9).Children(func() {
			m.arenaPanel.Show(c, w, false, false, func(a arena.Action) {
				if e := m.arenaAction(a, nil); e != nil && m.sandbox != nil {
					m.sandbox.problem = e.Error()
				}
			})
		})
	})
}
func (m *Model) plan(c *ui.Context, p paint, steps []string) {
	if m.demo == demoNone && (m.arenaOpen || m.arenaLocked()) {
		if v := m.arenaView(); v != nil {
			m.arenaPage(c, p, v)
			return
		}
	}
	m.subHeader(c, p, false, func() {
		assets.Symbol(c, iconPlan).TextColor(p.brand)
		ui.Text(c, locale.T(c, "执行计划")).Bold().Grow(1)
		if m.demo == demoNone && m.arenaEligible(m.session.Live()) {
			m.actionButton(c, p, locale.T(c, "工程试跑"), assets.Experiment, false, false, func() {
				if m.arenaView() != nil {
					m.arenaOpen = true
				}
			})
		}
		pill(c, locale.T(c, "等待确认"), p.amber, p.amberBg, p.amberBg)
	})
	ui.Scroll(c).Grow(1).Children(func() {
		w, _ := c.Size()
		pad := float32(24)
		if m.focusMode {
			pad = max(24, (w-840)/2)
		}
		ui.Column(c).Padding(24, pad).Gap(20).Children(func() {
			m.hero(c, p, fmt.Sprintf(locale.T(c, "核对 %d 个步骤"), len(steps)), locale.T(c, "确认前不会修改文件"))
			if m.demo == demoNone {
				who := m.selectedTitle()
				if m.batch != nil {
					for _, j := range m.batch.Jobs {
						if w, ok := j.Worker.(*poolJob); ok && strings.HasPrefix(w.policy, link.Borrow) {
							who = j.Name
							ui.Text(c, locale.T(c, assets.LoanNotice)).FontSize(13).TextColor(p.ink2)
							break
						}
					}
				}
				ui.Text(c, locale.T(c, "执行成员 · ")+who+"   /   "+locale.T(c, testLabel(m.verify))).Bold().FontSize(13)
				ui.Text(c, locale.T(c, "工作目录 · ")+m.repoPath).TextColor(p.ink2).FontSize(12)
				if m.verify.Label() == "go test ." {
					ui.Text(c, locale.T(c, "仅测试当前包，不含子目录")).TextColor(p.amber).FontSize(13)
				}
				if slices.Contains(steps, "Git · Worktree") {
					ui.Text(c, locale.T(c, "在临时 Git 副本中执行，核对原项目后写回。")).TextColor(p.brand).FontSize(13)
				}
				if task := m.session.Task(); task != nil && len(task.Source.ContextRefs) > 0 {
					var labels []string
					for _, ref := range task.Source.ContextRefs {
						labels = append(labels, ref.Label)
					}
					ui.Text(c, locale.T(c, "引用 · ")+strings.Join(labels, "  ")).FontSize(12).TextColor(p.ink2)
				}
				if m.batch != nil && m.batch.Relay {
					ui.Text(c, locale.T(c, "大幅改动将分批复核，每个复核节点最多调用 8 次。")).FontSize(13).TextColor(p.ink2)
					policy := locale.T(c, "调用失败时停止。")
					if m.failover {
						policy = locale.T(c, "箭头列出候补顺序。额度耗尽、限流或调用失败时，候补会收到本阶段资料，可能另计费。")
					}
					ui.Text(c, policy+locale.T(c, "实现阶段可接收授权文件，复核可接收差异摘录。返修由 ")+m.selectedTitle()+locale.T(c, " 接手。")).FontSize(13).TextColor(p.amber)
				} else if m.batch != nil && len(steps) > 2 {
					ui.Text(c, locale.T(c, "子任务将在独立 Worktree 中执行，合并后统一测试并写入本地审查。后续返修由 ")+m.selectedTitle()+locale.T(c, " 接手。")).TextColor(p.ink2).FontSize(13)
				}
				if t := m.thread(); !m.independentRun && t.proposal != "" {
					ui.Text(c, t.proposal)
				}
				if m.selectedID != "fake" && m.batch == nil {
					hint := locale.T(c, "以下为执行说明。具体文件由 CLI 决定，可返回草稿选择「规划」生成详细方案。")
					if task := m.session.Task(); task != nil && slices.ContainsFunc(task.Source.ContextRefs, func(r core.ContextRef) bool { return r.Kind == "scope" }) {
						if enabled, _ := languageSummary(); enabled != "" {
							ui.Text(c, locale.T(c, "已配置本地语言服务")+" · "+enabled).FontSize(12).TextColor(p.brand)
						}
						hint = locale.T(c, "输入文件或目录。允许模型检索和修改范围内的源码，目录内可新建和移动文件。最多 8 次模型调用。")
						if slices.ContainsFunc(task.Source.ContextRefs, func(r core.ContextRef) bool { return r.Kind == "repair" }) {
							hint += " " + locale.T(c, "测试失败时发送输出摘录，最多自动返修两次")
						}
					} else if cfg, _ := m.selection(); cfg.Route.Edit {
						hint = locale.T(c, "确认后向 ") + m.harness(m.selectedID) + locale.T(c, " 发送引用文件的最新内容，仅可在授权文件内精确替换。")
					}
					ui.Text(c, hint).TextColor(p.ink2).FontSize(13)
				}
				if m.conflictNote != "" {
					ui.Text(c, m.conflictNote).TextColor(p.red)
				}
			}
			if m.focusMode {
				task := m.session.Task()
				if m.demo != demoNone {
					_, task = m.demoTask()
				}
				if task != nil {
					ui.Text(c, task.Description).TextColor(p.ink2)
				}
			}
			ui.Column(c).Radius(14).Border(1, p.line).Padding(0, 16).Children(func() {
				for i, s := range steps {
					if i > 0 {
						ui.Box(c).Height(1).Background(p.line)
					}
					ui.Row(c).AlignItems(ui.Center).Padding(16, 0).Gap(14).Children(func() {
						ui.Box(c).Size(32, 32).Radius(10).Center().Background(p.subtle).Children(func() {
							p.fonts.Monospace(ui.Text(c, fmt.Sprintf("%02d", i+1))).FontSize(13).TextColor(p.brand).Bold()
						})
						label := locale.T(c, stepLabel(s))
						if s == "go-test" && m.demo == demoNone {
							label = locale.T(c, testLabel(m.verify))
						}
						ui.Text(c, label).Grow(1)
					})
				}
			})
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				colorIcon(c, protectedColor, 20)
				ui.Text(c, locale.T(c, "执行前会保存工作区快照。遇到同文件冲突时，Woody 会保留你的编辑并暂停重试。")).Grow(1).FontSize(assets.ReadingSize(c, 12)).TextColor(p.ink2)
			})
		})
	})
	m.footer(c, p, func() {
		p.fonts.Monospace(ui.Text(c, locale.Shortcut("Ctrl Shift Enter"))).FontSize(12).TextColor(p.ink3).Grow(1)
		m.actionButton(c, p, locale.T(c, "返回修改描述"), iconRetry, false, false, m.BackToDraft)
		m.actionButton(c, p, locale.T(c, "确认并执行"), iconPlay, true, false, m.ConfirmPlan)
		if !m.overlayOpen() && pressedOnce(c, ui.Cmd|ui.Shift, ui.KeyEnter) {
			m.ConfirmPlan()
		}
	})
}

func (m *Model) appendDraft(text string) {
	if strings.TrimSpace(m.draft) != "" {
		m.draft += "\n"
	}
	m.draft += text
	m.focusDraft = true
}

func (m *Model) overlayOpen() bool {
	return m.sharing.open || m.blockRemoteDraft()
}

// The pairing panel may stay open while a device submits a task.
func (m *Model) blockRemoteDraft() bool {
	return m.otherModalOpen() || m.commandOpen || m.projectMenuOpen || m.newProjectOpen || m.newWorkgroupOpen || m.confirmKeep || m.confirmRevert || m.confirmDelete
}

func stepLabel(id string) string {
	switch id {
	case "lexical":
		return "仅文本检索"
	case "symbols":
		return "分析代码引用"
	case "read_file":
		return "检索授权范围内的代码"
	case "edit":
		return "执行本次代码修改"
	case "edit-add":
		return "修改 add.go 中的运算逻辑"
	case "edit-test":
		return "在 add_test.go 中补充测试"
	case "go-test":
		return "运行 go test ."
	case "ask-provider":
		return "向配置的模型发送请求"
	case "started":
		return "进行中"
	case "done":
		return "已完成"
	case "failed":
		return "失败"
	default:
		return id
	}
}

func (m *Model) modalOpen() bool {
	return m.center.open || m.github != nil && m.github.open || len(m.permissions) > 0 || m.sharing.open || m.otherModalOpen()
}

func (m *Model) otherModalOpen() bool {
	return m.previews.viewer.open || m.prefs.open || m.switching.open || m.layout.open || m.research.library.open || m.research.browse || m.research.handoff || m.extensions != nil && m.extensions.open || m.picker != nil && m.picker.open || m.aside != nil || m.branchOpen || m.promptPreview || m.teamOpen || m.flowPreview != "" || m.reviewOpen || m.feedbackOpen || m.decisionOpen || m.themeOpen || m.contextOpen || m.testsOpen || m.historyOpen
}
