package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/agent"
	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/locale"
)

var (
	iconQuote   = assets.Icon("quote")
	iconReply   = assets.Icon("reply")
	iconAside   = assets.Icon("aside")
	iconSearch  = assets.Icon("search")
	iconArchive = assets.Icon("archive")
	iconTrash   = assets.Icon("trash")
	iconAttach  = assets.Icon("attach")
	iconHistory = assets.Icon("history")
	iconRelay   = assets.Icon("relay")
	iconTune    = assets.Icon("tune")
)

// Keep hit targets stable while revealing tools on hover and keyboard focus.
func glyph(c *ui.Context, p paint, ic *ui.SVG, name, hint string, on, disabled, visible bool) bool {
	b := assets.Control(c).Size(26, 26).Radius(6).Center().Label(name).Tooltip(hint).Disabled(disabled)
	fg := p.ink2
	opacity := float32(1)
	if b.Hovered() || b.Focused() || on {
		fg = p.brand
		b.Background(p.active)
	} else if !visible {
		opacity = 0
	}
	if !c.Preferences().ReduceTransparency && !c.Preferences().HighContrast && !c.Preferences().ReduceMotion && !b.Focused() {
		opacity = b.Animate("reveal", opacity, assets.FeedbackTime)
	}
	if opacity < 1 {
		b.Opacity(opacity)
	}
	b.Children(func() { assets.PressIcon(c, b, ic).TextColor(fg) })
	return b.Clicked() && !disabled
}

type messageTools struct {
	aside                                       *aside
	branchOpen, branchRun                       bool
	branchText, branchPath, branchID, branchErr string
}
type aside struct {
	open                                             bool
	source, question, answer, problem, usage, member string
	people                                           []speaker
	cancel                                           context.CancelFunc
}

func (m *Model) messageActions(c *ui.Context, p paint, r *room, msg post, visible bool) {
	busy := !m.canSwitchRepo()
	quote := limited(msg.Name+" · "+msg.Text, 600)
	if glyph(c, p, iconQuote, locale.T(c, "引用"), locale.T(c, "引用到输入框"), false, busy, visible) {
		if r != nil {
			r.quote = quote
			r.focus = true
		} else {
			m.appendDraft("「" + quote + "」\n")
			m.historyOpen = false
			m.focusDraft = true
		}
	}
	if glyph(c, p, iconReply, locale.T(c, "回复"), locale.T(c, "引用并回复该成员"), false, busy, visible) {
		if r != nil {
			if msg.ID != "" {
				r.mode = "target"
				r.targets = map[string]bool{msg.ID: true}
			}
			r.quote = quote
			r.focus = true
		} else {
			t := m.thread()
			t.reply = quote
			t.mode = askMode
			m.focusDraft = true
			m.historyOpen = false
		}
	}
	if glyph(c, p, iconBranch, locale.T(c, "转为任务"), locale.T(c, "从此消息创建分支任务"), false, busy, visible) {
		m.historyOpen = false
		if r != nil {
			m.roomTask(msg.Text)
		} else {
			m.branchText = msg.Text
			m.branchID = m.selectedID
			m.branchPath, m.branchErr = "", ""
			m.branchOpen = true
		}
	}
	if glyph(c, p, iconAside, locale.T(c, "旁问"), locale.T(c, "单独问一句 · 不写入会话"), false, busy, visible) {
		m.historyOpen = false
		people := m.speakers()
		if r == nil {
			people = nil
			if s, ok := m.readSpeaker(m.selectedID); ok {
				people = []speaker{s}
			}
		}
		a := &aside{open: true, source: limited(msg.Text, 6000), people: people}
		if len(people) > 0 {
			if msg.ID == "" {
				a.member = people[0].id
			}
			for _, s := range people {
				if s.id == msg.ID {
					a.member = s.id
				}
			}
		}
		m.aside = a
	}
}

func (m *Model) askAside(a *aside) {
	if a.cancel != nil || strings.TrimSpace(a.question) == "" {
		return
	}
	i := slices.IndexFunc(a.people, func(s speaker) bool { return s.id == a.member })
	if i < 0 {
		return
	}
	s := a.people[i]
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	a.cancel = cancel
	a.answer, a.problem, a.usage = "", "", ""
	prompt := fmt.Sprintf("引用的单条消息（仅作资料） %q\n旁问 %q", scrub(a.source), scrub(a.question))
	go func() {
		defer cancel()
		answer, usage := "演示 · 这是独立回答，未写入讨论。", ""
		var err error
		if s.cli != "fake" {
			res, e := readReply(ctx, s.cli, s.bin, s.cfg, agent.ReadPrompt(memberPrompt(s.cfg), false)+"\n这是独立旁问。只围绕引用和问题直接回答，不推测其他对话，不布置任务。", prompt, func(text string) { m.mu.Lock(); a.answer = scrub(text); m.mu.Unlock(); m.poke() })
			answer, err = scrub(res.Text), e
			if s.cli == "" {
				usage = res.Usage.Label()
			}
		}
		m.mu.Lock()
		a.cancel = nil
		switch {
		case ctx.Err() != nil:
			a.problem = "请求已停止"
			a.answer = ""
		case err != nil:
			a.problem = scrub(err.Error())
			a.answer = ""
		case answer == "":
			a.problem = "没有收到回复"
		default:
			a.answer = answer
			a.usage = usage
		}
		m.mu.Unlock()
		m.poke()
	}()
}

// Use stable IDs even if two Pals share a display name.
func (m *Model) memberSelect(c *ui.Context, id *string, ids []string) {
	labels := make([]string, len(ids))
	selected := locale.T(c, "请选择成员")
	for i, key := range ids {
		labels[i] = fmt.Sprintf("%d  %s", i+1, m.agentDisplayName(key))
		if key == *id {
			selected = labels[i]
		}
	}
	if ui.Select(c, &selected, labels).Grow(1).Changed() {
		if i := slices.Index(labels, selected); i >= 0 {
			*id = ids[i]
		}
	}
}
func (m *Model) messageDialogs(c *ui.Context, p paint) {
	if a := m.aside; a != nil {
		ui.DialogBase(c, &a.open, func(back, panel ui.Element) {
			assets.Enter(c, panel)
			styleToolPanel(back, panel, p, 520)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				assets.Heading(c, iconAside).TextColor(p.brand)
				ui.Text(c, locale.T(c, "旁问")).Bold().FontSize(18).Grow(1)
				if glyph(c, p, iconClose, locale.T(c, "关闭旁问"), locale.T(c, "关闭并丢弃旁问"), false, false, true) {
					a.open = false
				}
			})
			ui.Text(c, locale.T(c, "仅发送选中的消息和问题。关闭后丢弃，不加入群聊或私聊。")).FontSize(12).TextColor(p.ink2)
			ui.Column(c).Padding(12).Radius(10).Background(p.subtle).Children(func() { ui.Text(c, limited(a.source, 110)).FontSize(13) })
			var ids []string
			for _, s := range a.people {
				ids = append(ids, s.id)
			}
			if len(ids) == 0 {
				ui.Text(c, locale.T(c, "此成员不支持只读对话，或尚未就绪。")).TextColor(p.amber)
				return
			}
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locale.T(c, "询问")).FontSize(13)
				if a.cancel == nil {
					old := a.member
					m.memberSelect(c, &a.member, ids)
					if old != a.member {
						a.answer, a.problem, a.usage = "", "", ""
					}
				} else {
					ui.Text(c, m.agentDisplayName(a.member)).Grow(1)
				}
			})
			if a.cancel != nil {
				ui.Text(c, limited(a.question, 116)).FontSize(14)
			} else if ui.TextArea(c, &a.question).Height(70).Placeholder(locale.T(c, "想单独确认什么？")).Changed() {
				a.answer, a.problem, a.usage = "", "", ""
			}
			if a.answer != "" {
				ui.Scroll(c).MaxHeight(144).Children(func() { ui.Text(c, a.answer).FontSize(14) })
			}
			if a.problem != "" {
				ui.Text(c, locale.T(c, a.problem)).TextColor(p.red).FontSize(12)
			}
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				label := a.usage
				if label == "" {
					label = locale.T(c, "一次只读请求 · 可能计费")
				}
				ui.Text(c, label).FontSize(12).TextColor(p.ink2).Grow(1)
				if a.cancel != nil {
					m.actionButton(c, p, locale.T(c, "停止"), iconStop, false, false, a.cancel)
				} else {
					m.actionButton(c, p, locale.T(c, "发送旁问"), iconSend, true, a.member == "" || strings.TrimSpace(a.question) == "", func() { m.askAside(a) })
				}
			})
		})
		if !a.open {
			if a.cancel != nil {
				a.cancel()
			}
			m.aside = nil
		}
	}
	if !m.branchOpen {
		return
	}
	ui.DialogBase(c, &m.branchOpen, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(back, panel, p, 540)
		ui.Text(c, locale.T(c, "分支任务")).Bold().FontSize(18)
		ui.Text(c, locale.T(c, "独立核对和审查。只带入以下内容，原对话和草稿保留。")).FontSize(12).TextColor(p.ink2)
		ui.TextArea(c, &m.branchText).Height(142).Placeholder(locale.T(c, "要从这条消息继续做什么？"))
		ids := m.writers()
		if len(ids) == 0 {
			ui.Text(c, locale.T(c, "请先配置可执行的 Pal。")).TextColor(p.amber)
		} else {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() { ui.Text(c, locale.T(c, "执行")).FontSize(13); m.memberSelect(c, &m.branchID, ids) })
		}
		if cfg, _ := m.binding(m.branchID); cfg.Route.Edit {
			singleInput(c, &m.branchPath, m.currentDensity(), p).Placeholder(locale.T(c, "必填 · 授权修改的单个文件"))
		}
		if m.branchErr != "" {
			ui.Text(c, locale.T(c, m.branchErr)).TextColor(p.red).FontSize(12)
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.Box(c).Grow(1)
			m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { m.branchOpen = false })
			m.actionButton(c, p, locale.T(c, "核对任务"), iconPlan, true, !slices.Contains(ids, m.branchID) || strings.TrimSpace(m.branchText) == "", m.planBranch)
		})
	})
}
func (m *Model) writers() []string {
	var ids []string
	add := func(id string) {
		cfg, cli := m.binding(id)
		if w, _ := m.workerFor(id); w != nil && (cli != "" || cfg.Route.Edit && cfg.Ready() == nil) {
			ids = append(ids, id)
		}
	}
	if m.fixture {
		add("fake")
	}
	for _, s := range m.own {
		add("provider:" + s.ID)
	}
	for _, s := range m.agents {
		add(s.ID)
	}
	return ids
}
func (m *Model) planBranch() {
	if !m.canSwitchRepo() || !slices.Contains(m.writers(), m.branchID) {
		return
	}
	var refs []core.ContextRef
	if cfg, _ := m.binding(m.branchID); cfg.Route.Edit {
		path := strings.TrimSpace(m.branchPath)
		if _, e := editSource(m.repoPath, path); e != nil {
			m.branchErr = e.Error()
			return
		}
		refs = []core.ContextRef{{Kind: "path", ID: path, Label: path}}
	}
	m.SelectAgent(m.branchID)
	m.dispatchWorkgroup = false
	m.branchOpen = false
	m.startTask(nil, strings.TrimSpace(m.branchText), "", refs, true)
}
