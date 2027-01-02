package companion

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/modelopts"
)

var editQuestion = assets.Icon("compose-note")
var retryAnswer = assets.Icon("retry")

// Reflow by message identity. Never restore a stale row number into a
// different history window. An explicit handoff has higher priority.
func (f *compose) keepReading(h *host, width, height float32) {
	w := h.view.Work
	changed := f.width != width || f.height != height || f.base != w.MessageBase
	f.base = w.MessageBase
	if !changed || f.jumpToTail || f.search != "" || h.chatPoint.Jump != 0 || f.readingAnchor == "" || f.scroll.MaxY-f.scroll.Y < 48 {
		return
	}
	for i, msg := range w.Messages {
		if msg.Anchor == f.readingAnchor {
			h.chatPoint.Jump = i + 1
			return
		}
	}
	f.readingAnchor = ""
}

func initial(c *ui.Context, s string) {
	t := c.Theme()
	r, _ := utf8.DecodeRuneInString(s)
	ui.Box(c).Size(26, 26).Radius(7).Center().Background(t.Accent.Alpha(.13)).Children(func() { ui.Text(c, strings.ToUpper(string(r))).FontSize(15).TextColor(t.Accent).Bold() })
}

func rowItem(c *ui.Context, name, detail string, active, disabled bool, member ...link.Member) bool {
	t := c.Theme()
	b := assets.Control(c).Label(name).MinHeight(48).Radius(7).Padding(6, 8).Gap(8).AlignItems(ui.Center).Disabled(disabled)
	if active {
		b.Background(t.SurfacePressed)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		if len(member) > 0 {
			avatar(c, member[0], 25)
		} else {
			initial(c, name)
		}
		ui.Column(c).Gap(1).Grow(1).Basis(0).Children(func() {
			ui.Text(c, name).FontSize(13).SingleLine()
			ui.Text(c, detail).FontSize(11).TextColor(t.TextMuted).SingleLine()
		})
	})
	return b.Clicked() && !disabled
}

func (m *Model) roster(c *ui.Context, h *host) {
	w := h.view.Work
	if h.panel == "roster" {
		if m.button(c, locale.T(c, "返回会话"), false, false) {
			h.panel = ""
		}
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(0, 6).Children(func() {
		assets.Symbol(c, people).TextColor(c.Theme().Accent)
		ui.Text(c, locale.T(c, "工作组")).FontSize(12).Bold().Grow(1)
		if !(h.tab == collab && w.Group == "") && glyph(c, add, locale.T(c, "新建工作组"), false, false) {
			h.groupGoal = ""
			h.goTo(collab)
			h.panel = "group"
		}
	})
	for _, g := range w.Groups {
		if rowItem(c, g.Name, fmt.Sprintf(locale.T(c, "%d 名成员"), len(g.Members)), w.InRoom && w.Group == g.ID, h.busy || !w.Ready) {
			m.issue(h, link.Operation{Kind: "room", Target: g.ID})
		}
	}
	if len(w.Groups) == 0 {
		muted(c, locale.T(c, "添加工作组以开启讨论"))
	}
	line(c)
	ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(8, 6).Children(func() {
		assets.Symbol(c, localIcon).TextColor(c.Theme().Accent)
		ui.Text(c, locale.T(c, "执行成员")).FontSize(12).Bold()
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
		muted(c, locale.T(c, "当前任务结束后可切换会话"))
	}
}

func memberPick(c *ui.Context, key *string, w *link.Workbench, filter func(link.Member) bool) {
	var ids, labels []string
	for _, p := range w.Members {
		if !filter(p) {
			continue
		}
		ids = append(ids, p.ID)
		label := fmt.Sprintf("%d  %s", len(ids), p.Name)
		if p.Source != "" {
			label += " · " + p.Source
		}
		labels = append(labels, label)
	}
	pick(c, key, ids, labels, locale.T(c, "选择成员"))
}

func (f *compose) toggleOptions(panel string) {
	if f.options == panel {
		f.options = ""
	} else {
		f.options = panel
	}
}

// Run on the UI thread only. A server refresh should not pull a reader
// away from earlier messages, including when a keyboard changes the viewport.
func (f *compose) updateViewport(width, height float32) {
	resized := width != f.width || height != f.height
	if f.jumpToTail || (resized || f.followTail) && f.scroll.MaxY-f.scroll.Y < 48 {
		f.scroll.Y = math.MaxFloat32
	}
	f.width, f.height = width, height
	f.jumpToTail, f.followTail = false, false
}

// Only pair adjacent question and answer messages. A host snapshot
// may start with an answer or end while a question is pending.
func chatOutline(w *link.Workbench) []assets.OutlineRow {
	rows := make([]assets.OutlineRow, 0, len(w.Messages))
	for i := 0; i < len(w.Messages); i++ {
		msg := w.Messages[i]
		row := assets.OutlineRow{Speaker: msg.Name, Start: i + 1, End: i + 1, Media: msg.Media != ""}
		if msg.Mine {
			row.Question = msg.Text
			if !w.InRoom && i+1 < len(w.Messages) && !w.Messages[i+1].Mine {
				i++
				reply := w.Messages[i]
				row.Speaker, row.Answer, row.End = reply.Name, reply.Text, i+1
				row.Media = row.Media || reply.Media != ""
			}
		} else {
			row.Answer = msg.Text
		}
		rows = append(rows, row)
	}
	return rows
}

func (m *Model) chatPage(c *ui.Context, h *host, wide bool) {
	w, t, f := h.view.Work, c.Theme(), h.formFor()
	var modelTrigger ui.Element
	name := h.view.Agent
	if w.InRoom {
		for _, g := range w.Groups {
			if g.ID == w.Group {
				name = g.Name
			}
		}
	}
	if name == "" {
		name = locale.T(c, "选择会话")
	}
	member := findMember(w, w.Member)
	if !w.InRoom && member.Name != "" {
		name = member.Name
	}
	width, height := viewport(c)
	compact := phoneChat(c, h)
	showRoute := !w.InRoom && (len(m.hosts) > 1 || hasPool(w) || f.route.Node != "") && f.mode != "branch" && f.mode != "aside"
	// Keep at most two actions beside the model on a phone. The options
	// panel always retains the secondary tools and the full host identity.
	showPosition := compact && fullAccess(h) && w.SupportsPositions && !m.panels.Nav.Hidden && w.AsideQuestion == "" && width >= 365 && (!showRoute || width >= 490)
	showPalette := width >= 384 && w.AsideQuestion == "" && !showPosition && (!showRoute || width >= 490)
	available := len(w.Messages) >= 5 && w.Permission == nil && !w.Waiting && w.Ready
	showOutline := available && (!compact || w.AsideQuestion == "" && !m.panels.Nav.Hidden && !showPosition && (!showRoute || width >= 490 || width < 365 && f.route.Node == ""))

	ui.Row(c).Gap(2).AlignItems(ui.Center).Padding(0, brandInset).Height(brandSlot).Background(t.Background).Children(func() {
		if compact {
			host := assets.Control(c).Label(locale.T(c, "我的主机")).Tooltip(hostIdentity(h)).Size(brandSlot, brandSlot).Shrink(0).Center()
			host.Children(func() { headerMark(c) })
			if host.Clicked() {
				m.selectHost(nil)
			}
		}
		if wide && !m.panels.Side.Hidden {
			ic := dm
			if w.InRoom {
				ic = people
			}
			assets.Symbol(c, ic).TextColor(t.Accent).Margin(0, 7)
			ui.Text(c, name).FontSize(13).Bold().SingleLine().Shrink(1)
		} else {
			switcher := assets.Control(c).Label(locale.T(c, "切换会话")).Tooltip(name + " · " + hostIdentity(h)).Height(48).Basis(0).Grow(1).AlignItems(ui.Center)
			switcher.Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Text(c, name).FontSize(14).Bold().SingleLine().Shrink(1)
						assets.Inline(c, down).TextColor(t.TextMuted)
					})
					if compact {
						subtitle := h.view.Project
						if subtitle == "" {
							subtitle = hostIdentity(h)
						} else if len(m.hosts) > 1 {
							subtitle = h.shortHost() + " · " + subtitle
						}
						if h.view.State != "repo-open" && h.view.State != "" {
							subtitle += " · " + locale.T(c, h.taskStateLabel())
						}
						h.connectionLine(c, subtitle, 11)
					}
				})
			})
			if switcher.Clicked() {
				h.panel = "roster"
			}
		}
		if f.route.Node != "" && !w.InRoom && f.mode != "aside" && f.mode != "branch" {
			name := locale.T(c, "离线")
			if f.route.Node == link.Pool {
				name = locale.T(c, "协作主机")
				if strings.HasPrefix(f.route.Peer, link.Borrow) {
					name = loanName(h, f.route.Peer)
					if name == "" {
						name = locale.T(c, "离线")
					}
				}
			}
			if dst := m.destination(f.route.Node); dst != nil {
				name = peerName(dst, f.route.Peer)
			}
			ui.Text(c, "→  "+name).FontSize(12).SingleLine().MaxWidth(max(66, width*.28)).TextColor(t.Accent).Shrink(1)
		} else if !w.InRoom && f.mode != "branch" && f.mode != "aside" && f.mode != "execute" && w.CanChat {
			source := member
			if f.chat.Source != "" {
				source = findMember(w, f.chat.Source)
			}
			model := source.Model
			if f.model != "" {
				model = f.model
			}
			if model == "" {
				model = source.Source
				if model == "" {
					model = strings.TrimPrefix(f.chat.Source, "preset:")
				}
			}
			if model != "" && f.chat.Effort != "" {
				model += " · " + assets.ChoiceName(c, assets.Efforts, f.chat.Effort)
			}
			if model != "" {
				b := assets.Control(c).Label(locale.T(c, "当前模型")).MinWidth(48).Height(48).Padding(0, 6).Gap(4).Center().Tooltip(model)
				b.Children(func() {
					maxWidth := min(float32(165), width*.26)
					if compact {
						// Leave a full name and project column between 48 dp targets.
						maxWidth = min(142, max(78, width*.29))
					}
					ui.Text(c, model).SingleLine().MaxWidth(maxWidth).FontSize(12).TextColor(t.TextMuted)
					assets.Inline(c, down).TextColor(t.TextMuted)
				})
				modelTrigger = b
				if b.Clicked() {
					f.toggleOptions("model")
				}
			}
		}
		if wide {
			ui.Box(c).Grow(1)
		}
		if w.AsideQuestion != "" && glyph(c, asideIcon, locale.T(c, "旁问结果"), false, false) {
			h.panel = "aside"
		}
		if compact && m.panels.Nav.Hidden {
			if glyph(c, revealNav, locale.T(c, "展开导航栏"), false, false) {
				m.panels.Nav.Hidden = false
				m.savePanels()
			}
		} else if showPosition {
			if glyph(c, monitor, locale.T(c, "跨设备接续"), h.unseenPosition(), false) {
				h.positionMenu = true
			}
		} else if showOutline {
			if f.outline.Button(c, true) {
				f.options = ""
				f.search = ""
			}
		} else if compact && showPalette && glyph(c, palette, locale.T(c, "主题"), false, false) {
			m.open = true
		}
		if showRoute && (!compact || width >= 365 || f.route.Node != "" || hasLoan(w)) {
			if glyph(c, devices, locale.T(c, "执行主机"), f.options == "route" || f.route.Node != "", false) {
				f.toggleOptions("route")
			}
		}
		if glyph(c, tune, locale.T(c, "对话选项"), f.options == "all", false) {
			f.toggleOptions("all")
		}
	})
	line(c)
	if compact {
		m.positionRow(c, h)
	}
	menu := f.options == "model" && w.Ready && !w.Waiting && !m.panels.Input.Hidden
	if !available || f.options != "" || h.chatPoint.Jump != 0 {
		f.outline = assets.Outline{}
	}
	if f.outline.Open {
		content := width
		if wide {
			content -= m.sideWidth(width) + 16
		}
		f.outline.View(c, chatOutline(w), &h.chatPoint, assets.ReadingInset(content, 12), true)
		return
	}
	if f.options != "" && !menu {
		inlineRoute := f.options == "route" && height >= 600
		render := func() {
			all := f.options == "all"
			if all {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					title(c, locale.T(c, "对话选项"))
					ui.Box(c).Grow(1)
					if compact && (!showPalette || m.panels.Nav.Hidden || showOutline) && glyph(c, palette, locale.T(c, "主题"), false, false) {
						m.open = true
					}
					if compact && glyph(c, reload, locale.T(c, "刷新"), false, h.busy) {
						m.poll(h, "")
					}
				})
				if compact {
					muted(c, h.view.Project+" · "+h.view.Branch+" · "+strings.TrimPrefix(h.client.ActiveEndpoint(), "https://"))
				}
			}
			if all && available && !showOutline && gitActionRow(c, assets.OutlineIcon, locale.T(c, "对话速览"), false) {
				f.options, f.search = "", ""
				f.outline.Toggle()
			}
			if all && w.Studio != nil && w.Studio.Canvas != nil {
				label := locale.T(c, "创作画布")
				if w.Studio.Incoming != nil {
					label = locale.T(c, "接收画布") + " · " + w.Studio.Incoming.From
				}
				if gitActionRow(c, editorJoin, label, !fullAccess(h)) {
					f.options = ""
					h.openCanvas()
				}
			}
			if all && w.SupportsPositions && gitActionRow(c, devices, locale.T(c, "跨设备接续"), !fullAccess(h)) {
				h.positionMenu = true
			}
			if all && !w.InRoom && f.saved == nil && w.DraftInbox != "" {
				switch w.DraftInbox {
				case "pending", "occupied":
					muted(c, locale.T(c, "桌面有待处理的设备草稿"))
				case "ready":
					if strings.TrimSpace(f.text) != "" {
						if gitActionRow(c, monitor, locale.T(c, "交给桌面继续"), !h.canOfferDraft(f)) {
							h.confirm(link.Operation{Kind: "handoff", Target: w.Member, Text: f.text})
						}
						if len(f.text) > link.DraftLimit {
							muted(c, locale.T(c, "请缩短内容并移除凭据"))
						}
					}
				}
			}
			if all || f.options == "search" {
				field(c, locale.T(c, "查找消息"), &f.search)
			}
			if !w.InRoom {
				if (all || f.options == "route") && (len(m.hosts) > 1 || hasPool(w) || f.route.Node != "") && f.mode != "aside" && f.mode != "branch" {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						title(c, locale.T(c, "执行主机"))
						ui.Box(c).Grow(1)
						if inlineRoute && glyph(c, xmark, locale.T(c, "关闭"), false, false) {
							f.options = ""
						}
					})
					m.destinationPicker(c, h, &f.route, f.mode != "execute")
					if f.route.Node != "" {
						if f.mode == "execute" {
							field(c, locale.T(c, "修改范围 · 仓库相对路径"), &f.path)
						} else {
							muted(c, locale.T(c, "只发送问题和选中的引用"))
						}
					}
				}
				if f.route.Node == "" && w.CanChat && (all || f.options == "model") {
					f.connection(c, w)
				}
				if f.route.Node == "" && (all || f.options == "files") {
					muted(c, locale.T(c, "文件引用 · 仓库相对路径，每行一个"))
					ui.TextArea(c, &f.path).Height(90).Placeholder("internal/app/model.go")
					if f.mode == "execute" && w.CanCode {
						ui.Checkbox(c, &f.coding, locale.T(c, "授权编码范围"))
						if f.coding {
							languageServices(c, w)
							muted(c, locale.T(c, "输入文件或目录。允许模型检索和修改范围内的源码，目录内可新建和移动文件。最多 8 次模型调用。"))
							if !w.SkipTests {
								ui.Checkbox(c, &f.repair, locale.T(c, "自动返修"))
								muted(c, locale.T(c, "测试失败时发送输出摘录，最多自动返修两次"))
							}
						} else {
							f.repair = false
						}
					}
				}
				if all {
					if m.button(c, locale.T(c, "保存会话"), false, h.busy || !w.Ready) {
						h.confirm(link.Operation{Kind: "save"})
					}
					if w.SavedChat && m.button(c, locale.T(c, "恢复会话"), false, h.busy || !w.Ready) {
						h.confirm(link.Operation{Kind: "restore"})
					}
				}
			} else if all {
				muted(c, locale.T(c, "在消息中输入 @名字 可指定发言成员。主持模式会先开场再汇总。"))
			}
			if !inlineRoute && m.button(c, locale.T(c, "完成"), true, false) {
				f.options = ""
			}
		}
		if !inlineRoute {
			section(c, "options/"+f.options, render)
			return
		}
		assets.Enter(c, ui.Column(c).Key("inline-destination").Gap(6).Padding(6, 14, 12).Background(t.Surface)).Children(render)
		line(c)
	}
	content := width
	if wide {
		content -= m.sideWidth(width) + 16
	}
	pad := assets.ReadingInset(content, 12)
	if content < 340 {
		pad = 7
	}
	f.keepReading(h, content, height)
	// An explicit reading point wins over tail following after rotation
	// or dismissal of the on-screen keyboard.
	if h.chatPoint.Jump != 0 {
		f.jumpToTail, f.followTail = false, false
		f.width, f.height = content, height
	} else {
		f.updateViewport(content, height)
	}
	if f.search != "" {
		ui.Row(c).Padding(0, 12).Gap(6).AlignItems(ui.Center).Background(t.SurfaceHover).Children(func() {
			assets.Symbol(c, historyIcon).TextColor(t.Accent)
			ui.Text(c, f.search).FontSize(13).Grow(1).SingleLine()
			if glyph(c, xmark, locale.T(c, "清除搜索"), false, false) {
				f.search = ""
			}
		})
	}
	// A task started on the desktop can have no local chat transcript.
	// Show the real work instead of onboarding a user in the middle of it.
	summary := !w.Ready && !w.Waiting && w.Permission == nil && len(w.Messages) == 0 && f.consult == nil && f.search == "" && h.view.Goal != "" && height >= 490
	viewport := ui.Scroll(c).Key(f).TrackScroll(f.scroll).Grow(1)
	h.chatPoint.Begin(viewport)
	viewport.Children(func() {
		ui.Column(c).Gap(8).Padding(10, pad).Children(func() {
			if w.Truncated {
				muted(c, locale.T(c, "内容较多，仅显示部分记录"))
			}
			if summary {
				m.landscapeBanner(c, repo, h.view.Project)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, h.view.Agent).FontSize(14).Bold().SingleLine().Basis(0).Grow(1)
					tag(c, locale.T(c, h.taskStateLabel()), t.Accent)
				})
				m.liveSteps(c, h)
				ui.Text(c, h.view.Goal).FontSize(assets.ReadingSize(c, 15)).LineHeight(1.4).MaxLines(5)
				if h.view.Verification != "" {
					muted(c, locale.T(c, "验证 · ")+h.view.Verification)
				}
				if gitActionRow(c, checks, locale.T(c, "查看当前任务"), false) {
					h.goTo(task)
				}
			} else if len(w.Messages) == 0 && f.consult == nil && w.Ready {
				cover := max(float32(108), min(178, height*.202))
				assets.Landing(c, assets.Scenes[m.landscape].ID, AppName, locale.T(c, "开始对话"), assets.BullseyeMark, content-2*pad, cover, !m.open && h.pending == nil, false)
				switch {
				case w.InRoom:
					muted(c, locale.T(c, "输入讨论主题，邀请组内成员独立思考，或请主持人汇总。"))
				case !w.CanChat && !w.CanWrite && hasLoan(w):
					muted(c, locale.T(c, "执行主机")+" → "+locale.T(c, "远端成员"))
				case !w.CanChat && !w.CanWrite:
					muted(c, locale.T(c, "从会话列表选择可用成员，或在设置中配置成员。"))
				default:
					muted(c, locale.T(c, "先讨论方案，或直接提出任务。写入文件前需要你确认执行计划。"))
					if height >= 490 && !f.room.Expanded && !w.HasDraft && !w.Waiting && !m.panels.Input.Hidden && f.mode != "aside" && f.mode != "branch" && f.search == "" && f.route.Node == "" {
						if text := assets.Starters(c, content-2*pad, true); text != "" {
							if f.text != "" && !strings.HasSuffix(f.text, "\n") {
								f.text += "\n"
							}
							f.text += text + "\n"
							f.focusStarter = true
						}
						if w.Studio != nil && fullAccess(h) && f.options == "" {
							ui.Row(c).Center().Gap(6).Children(func() {
								if w.Studio.Canvas != nil && assets.StudioLink(c, editorJoin, "创作画布", true) {
									h.openCanvas()
								}
								if assets.StudioLink(c, studioIcon, "工作流", true) {
									h.openStudio(f.text)
								}
							})
						}
					}
				}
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
				muted(c, locale.T(c, "没有找到匹配的消息"))
			}
			// A refreshed host can replace the visible history in place.
			if i := f.expanded - 1; i >= 0 && (w.MessageBase != f.expandedBase || !slices.Contains(visible, i) || w.Messages[i] != f.expandedMessage) {
				f.expanded, f.expandedMessage = 0, link.Message{}
			}
			automatic := height >= 490 && f.expanded == 0
			for _, i := range visible {
				h.chatPoint.Observe(c, m.message(c, h, f, w.Messages[i], i+1, i == latest && automatic && f.expanded == 0), i+1)
			}
			if f.consult != nil {
				m.consultCard(c, h, f)
			}
			if w.Usage != "" && f.search == "" && !w.Waiting {
				muted(c, assets.UsageLabel(c, w.Usage))
			}
		})
	})
	if i := h.chatPoint.Visible - 1; i >= 0 && i < len(w.Messages) && f.search == "" {
		f.readingAnchor = w.Messages[i].Anchor
	}
	if f.scroll.MaxY-f.scroll.Y >= 48 && height >= 490 && f.search == "" && len(w.Messages) > 0 {
		rows := chatOutline(w)
		starts := make([]int, len(rows))
		for i, r := range rows {
			starts[i] = r.Start
		}
		if assets.ReadingRail(c, &h.chatPoint, starts, true) {
			f.jumpToTail = true
		}

	}
	if a := h.recovery.variant; a != nil && !w.InRoom && a.Member == w.Member {
		m.variantCard(c, h, f)
	} else if w.Offer != nil && fullAccess(h) {
		m.incomingDraft(c, h, f)
	} else if w.HasDraft {
		muted(c, locale.T(c, "主机保留了未发送草稿，请先在主机处理。"))
	}
	if w.Waiting {
		if w.Permission == nil && !m.open && h.pending == nil {
			assets.Activity(c, t.Accent)
		}
		if m.button(c, locale.T(c, "停止回复"), false, h.busy) {
			m.issue(h, link.Operation{Kind: "stop"})
		}
		return
	}
	if !w.Ready {
		if w.Permission == nil && !summary {
			m.taskShortcut(c, h)
		}
		return
	}
	if m.panels.Input.Hidden {
		ui.Row(c).Center().Children(func() {
			b := assets.Control(c).Height(48).Label(locale.T(c, "展开输入区")).Padding(0, 12).Gap(6).Center()
			b.Children(func() {
				assets.Symbol(c, dm).TextColor(t.Accent)
				ui.Text(c, locale.T(c, "展开输入区")).FontSize(13).TextColor(t.Accent)
			})
			if b.Clicked() {
				m.panels.Input.Hidden = false
				m.savePanels()
			}
		})
		return
	}
	ui.Column(c).Padding(4, pad, 8, pad).Gap(4).Background(t.Surface).Children(func() {
		special := f.mode == "aside" || f.mode == "branch"
		if special {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				muted(c, map[bool]string{true: locale.T(c, "旁问"), false: locale.T(c, "分支任务")}[f.mode == "aside"])
				ui.Column(c).Grow(1).Basis(0).Children(func() {
					memberPick(c, &f.target, w, func(p link.Member) bool {
						if f.mode == "aside" {
							return p.Reader
						}
						return p.Writer
					})
				})
				if glyph(c, xmark, locale.T(c, "退出独立模式"), false, false) {
					f.resume()
				}
			})
		}
		if f.media.item.ID != "" {
			ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
				label := locale.T(c, "引用素材") + " · " + strings.ToUpper(f.media.item.Format) + "  " + studioSize(f.media.item.Size)
				color := t.Accent
				if !f.canSendMedia(h) {
					label = locale.T(c, "接入已变更，请重新选择")
					color = t.Danger
				} else if h.studio.inline == f.media.item && h.studio.picture != nil {
					ui.Image(c, h.studio.picture).Size(40, 32).Fit(ui.Contain)
				} else {
					assets.Symbol(c, attach).TextColor(t.Accent)
				}
				ui.Text(c, label).FontSize(13).Grow(1).Basis(0).MaxLines(2).TextColor(color)
				if glyph(c, xmark, locale.T(c, "移除引用"), false, false) {
					f.media = chatReference{}
				}
			})
		}
		if f.quote != "" || f.attachment != "" || f.path != "" {
			description := strings.TrimSpace(f.quote + " " + f.path)
			if f.attachment != "" {
				description = locale.T(c, "扩展资料 · ") + description
			}
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, description).SingleLine().Grow(1).TextColor(t.Accent).FontSize(13)
				if glyph(c, xmark, locale.T(c, "移除引用"), false, false) {
					f.quote = ""
					f.path = ""
					f.coding, f.repair = false, false
					f.attachment = ""
					if !special {
						f.target = ""
					}
				}
			})
		}
		remote := !w.InRoom && !special && f.route.Node != ""
		tooLong := remote && (len(f.text) > 8500 || len(f.quote) > 24000 || f.mode == "execute" && (len(f.text) > 6000 || len(f.quote) > 2000))
		if f.mode == "execute" && !remote {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(0, 4).Children(func() {
				assets.Inline(c, repo).TextColor(t.Accent)
				ui.Text(c, hostIdentity(h)).TextColor(t.TextMuted).FontSize(12).MaxLines(2).Basis(0).Grow(1)
			})
		}
		if tooLong {
			muted(c, locale.T(c, "请缩短内容并移除凭据"))
		}
		placeholder := map[string]string{"ask": locale.T(c, "向成员提问…"), "execute": locale.T(c, "描述目标和验收条件…"), "plan": locale.T(c, "想解决什么问题？"), "aside": locale.T(c, "仅围绕引用提问…"), "branch": locale.T(c, "编辑分支任务…")}[f.mode]
		if placeholder == "" {
			placeholder = locale.T(c, "和团队讨论，@ 指定成员…")
		}

		var offer assets.PromptOffer
		if l := len(w.Messages); f.media.item.ID == "" && l > 0 && height >= 390 && w.Permission == nil && !m.open && h.pending == nil && f.search == "" && !special && !h.busy && !w.Waiting && w.Ready && !w.HasDraft && (w.CanChat || w.InRoom) && f.mode != "execute" && f.text == "" && f.quote == "" && f.attachment == "" && f.options == "" && f.consult == nil {
			last := w.Messages[l-1]
			if !last.Pending && !last.Mine && !last.Failed && !last.Proposal {
				q := ""
				if l >= 2 && w.Messages[l-2].Mine {
					q = w.Messages[l-2].Text
				}
				items, _ := messageOutputs(h, last)
				ctx := assets.PromptContext{Team: w.InRoom, Touch: true, SoftKeyboard: m.softKeyboard, Image: slices.ContainsFunc(items, func(item link.Output) bool { return item.Format == "png" })}
				offer = f.next.Show(c, q, last.Text, w.MessageBase+l, ctx, &m.habits)
			}
		}
		available := content - 2*pad - 28
		size := m.panels.Input.Extent(assets.DraftHeight(c, f.text, available, assets.ReadingSize(c, 15), min(94, height*.14)), 48, min(height*.24, 230))
		size = max(48, size, assets.ReadingSize(c, 15)*1.5+8)
		expandable := false
		if height >= 490 && f.options == "" {
			size, expandable = f.room.Height(f.text, size, height*.36)
		}
		if height >= 490 && (!expandable || !f.room.Expanded) {
			ui.Box(c).Height(7).Center().Children(func() {
				ui.Box(c).Size(30, 2).Radius(1).Background(t.TextMuted.Alpha(.32))
				m.panels.Input.Grip(c, locale.T(c, "输入区"), false, -1, size, 48, min(height*.24, 230), m.savePanels)
			})
		}
		box := assets.Composer(c.Key("chat-composer")).Padding(5, 6, 4, 6)
		box.Children(func() {
			area := ui.TextAreaBase(c, &f.text).Label(locale.T(c, "输入消息")).FontSize(assets.ReadingSize(c, 15)).Padding(3, 6).Placeholder(placeholder).Height(size)
			offer.Bind(area, &f.text)
			if expandable {
				f.room.Toggle(c, area, true)
			}
			if f.focusStarter {
				area.Focus()
				f.focusStarter = false
			}
			inline := height < 490 && content >= 520
			if inline {
				box.Row().AlignItems(ui.Center)
				area.Grow(1).Basis(0).Height(max(36, size))
			}
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				if !special {
					composeTools(c, w, f, content-2*pad-14, inline)
				}
				if !inline && special {
					ui.Box(c).Grow(1)
				}
				blocked := !w.InRoom && !special && ((f.mode == "execute" && !w.CanWrite) || (f.mode != "execute" && !w.CanChat))
				disabled := h.busy || blocked || (w.HasDraft && !special) || strings.TrimSpace(f.text) == "" || special && f.target == ""
				if remote {
					dst := m.destination(f.route.Node)
					var peer link.Member
					if dst != nil {
						peer = findMember(dst.view.Work, f.route.Peer)
					}
					disabled = tooLong || h.busy || strings.TrimSpace(f.text) == "" || peer.Disabled || f.attachment != ""
					if f.mode == "execute" {
						disabled = disabled || !peer.Writer && !(f.route.Node == link.Pool && m.routeValid(h, f.route.Node, f.route.Peer)) || !w.CanWrite && !(f.route.Node == link.Pool && strings.HasPrefix(f.route.Peer, link.Borrow)) || w.HasDraft || strings.TrimSpace(f.path) == ""
					} else {
						disabled = disabled || !peer.Reader || f.path != "" || f.consult != nil && !f.consult.done()
					}
				}
				if assets.Send(c, send, locale.T(c, "发送"), locale.T(c, "发送"), disabled || !f.canSendMedia(h) || h.outstanding != nil, 48) {
					o := link.Operation{Kind: "send", Text: f.text, Mode: f.mode, Path: f.path, Quote: f.quote, Model: f.model, Chat: f.chat, Target: f.attachment, Media: f.media.item.ID}
					if !remote && w.CanCode && f.mode == "execute" && f.coding {
						o.ScopedCode = true
						o.AutoRepair = f.repair && !w.SkipTests
					}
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
					if f.options == "route" {
						f.options = ""
					}
					if remote && f.mode != "execute" {
						f.previewConsult()
					} else {
						if remote {
							o.Node, o.Peer = f.route.Node, f.route.Peer
						}
						m.issue(h, o)
					}
				}
			})
			if menu {
				if area.PressedInside() || f.mode == "execute" || f.options != "model" {
					if f.options == "model" {
						f.options = ""
					}
				} else if !assets.ModelMenu(c, box, modelTrigger, func() {
					f.connection(c, w)
				}) {
					f.options = ""
				}
			}

		})
	})
}

func composeTools(c *ui.Context, w *link.Workbench, f *compose, width float32, inline bool) {
	t := c.Theme()
	modes := [][2]string{{"execute", locale.T(c, "执行")}, {"ask", locale.T(c, "询问")}, {"plan", locale.T(c, "规划")}}
	if w.InRoom {
		modes = [][2]string{{"all", locale.T(c, "讨论")}, {"host", locale.T(c, "主持")}, {"ideas", locale.T(c, "头脑风暴")}}
	}
	// Reserve full hit targets for send, search and attachment, plus
	// a text area in the short landscape layout.
	budget := width - 3*48
	if w.InRoom {
		budget += 48
	}
	if inline {
		budget -= 148
	}
	slot := max(48, budget/3)
	icons := map[string]*ui.SVG{"execute": play, "ask": dm, "plan": checks, "all": people, "ideas": nodes, "host": localIcon}
	for _, mode := range modes {
		if !w.InRoom && ((mode[0] == "execute" && !w.CanWrite && !hasLoan(w)) || (mode[0] != "execute" && !w.CanChat)) {
			continue
		}
		active := f.mode == mode[0]
		b := assets.Control(c).Role(ui.RoleRadio).Checked(active).Label(mode[1]).Height(48).MinWidth(48).Center()
		tw, _ := c.MeasureText(600, ui.Span{Text: mode[1], Size: 12, Font: t.Font})
		withIcon := !w.InRoom && tw+28 <= slot
		iconOnly := tw+9 > slot
		b.MaxWidth(slot).Tooltip(mode[1])
		b.Children(func() {
			bg := assets.Feedback(c, ui.Row(c).Height(28).MinWidth(42).Padding(0, 4).Radius(9).Gap(4).Center())
			fg := assets.Selection(c, b, bg, active)
			bg.Children(func() {
				if iconOnly || withIcon {
					assets.TabInk(c, b, active, icons[mode[0]], fg)
					if iconOnly {
						return
					}
				}
				ui.Text(c, mode[1]).FontSize(12).Shrink(1).TextColor(fg).SingleLine()
			})
		})
		if b.Clicked() {
			if f.route.Node != "" && (f.mode == "execute") != (mode[0] == "execute") {
				f.options = "route"
			}
			if mode[0] != "execute" && f.route.Node == link.Pool {
				f.route = link.Assignment{}
			}
			if f.mode != mode[0] {
				f.coding, f.repair = false, false
			}
			f.mode = mode[0]
			f.target = ""
		}
	}
	if !inline {
		ui.Box(c).Grow(1)
	}
	if !w.InRoom && f.route.Node == "" && glyph(c, attach, locale.T(c, "引用文件"), f.path != "", false) {
		f.options = "files"
	}
	if glyph(c, historyIcon, locale.T(c, "查找消息"), f.search != "", false) {
		f.options = "search"
	}
}

func (m *Model) message(c *ui.Context, h *host, f *compose, msg link.Message, index int, showActions bool) ui.Element {
	t := c.Theme()
	row := ui.Row(c).Key(fmt.Sprintf("%d:%s", h.view.Work.MessageBase+index, msg.Anchor))
	w := h.view.Work
	if msg.Mine {
		row.AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1)
			if !w.InRoom && w.CanChat && w.Ready && index == len(w.Messages)-1 && !w.Messages[index].Mine && !w.Messages[index].Pending && !w.Truncated && f.saved == nil {
				if glyph(c, editQuestion, locale.T(c, "重新编辑"), false, f.text != "" || f.quote != "" || h.busy) {
					f.text = msg.Text
					f.mode = "ask"
					if w.Messages[index].Proposal {
						f.mode = "plan"
					}
					f.search = ""
					f.jumpToTail = true
				}
			}
			m.typePicker.Active.Prompt(c, msg.Text, msg.Quote, 84)
		})
		return row
	}
	row.AlignItems(ui.Start).Gap(9).Children(func() {
		outputs, mediaOnly := messageOutputs(h, msg)
		retry := index == len(w.Messages) && showActions && w.CanRegenerate && w.CanChat && fullAccess(h) && !w.InRoom && f.saved == nil && f.route.Node == "" && f.attachment == "" && f.chat == w.Chat && f.model == w.Model && msg.Anchor != ""
		headingHeight := float32(26)
		summary := ""
		if !w.InRoom && index == len(w.Messages) && !msg.Pending {
			summary = w.ReplySummary
		}
		expanded := false
		// Keep the five conversation actions together even on a 320pt screen.
		// Sending to Studio changes destinations, so it belongs in the header.
		showMore := !mediaOnly && !showActions && !msg.Pending
		studio := !mediaOnly && !msg.Pending && w.Studio != nil && fullAccess(h) && (showActions || f.expanded == index)
		if summary != "" || retry || studio || showMore {
			headingHeight = 48
		}
		portrait := ui.Box(c).Size(24, headingHeight).Center()
		portrait.Children(func() { avatar(c, findMember(h.view.Work, msg.Member), 24) })
		ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Height(headingHeight).Children(func() {
				ui.Text(c, msg.Name).FontSize(14).FontWeight(600).SingleLine().Shrink(1)
				if msg.Proposal {
					tag(c, locale.T(c, "方案"), t.Accent)
				}
				if msg.Phase == "idea" {
					tag(c, locale.T(c, "提案"), t.Accent)
				}
				if msg.Phase == "synthesis" {
					tag(c, locale.T(c, "汇总"), t.Success)
				}
				if msg.Pending {
					muted(c, locale.T(c, "正在回复…"))
				}
				expanded = assets.SummaryToggle(c, summary, true)
				if retry || studio || showMore {
					ui.Spacer(c)
				}
				if studio && glyph(c, studioIcon, locale.T(c, "转到工作流"), false, false) {
					h.openStudio(msg.Text)
				}
				if retry {
					if glyph(c, retryAnswer, locale.T(c, "重新生成"), false, h.busy || !w.Ready || f.text != "" || f.quote != "" || h.outstanding != nil) {
						m.issue(h, link.Operation{Kind: "send", Mode: "regenerate", Target: msg.Anchor})
					}
				}
				if showMore {
					if glyph(c, more, locale.T(c, "消息操作"), f.expanded == index, false) {
						if f.expanded == index {
							f.expanded, f.expandedMessage = 0, link.Message{}
						} else {
							f.expanded, f.expandedMessage, f.expandedBase = index, msg, h.view.Work.MessageBase
						}
					}
				}
			})
			bubble := ui.Column(c).MaxWidthPercent(100).AlignSelf(ui.Start).Gap(6)
			if msg.Failed {
				bubble.Radius(8).Padding(8).Background(t.Danger.Alpha(.08)).Border(1, t.Danger)
			}
			bubble.Children(func() {
				assets.SummaryBody(c, summary, expanded)
				assets.QuoteStrip(c, msg.Quote, t.TextMuted)
				if mediaOnly {
					return
				}
				if msg.Text != "" {
					m.typePicker.Active.Answer(c, msg.Text, msg.Pending)
				} else {
					muted(c, "…")
				}
			})
			for _, item := range outputs {
				m.chatOutput(c, h, f, item)
			}
			if mediaOnly {
				return
			}
			if msg.Pending || (!showActions && index != f.expanded) {
				return
			}
			ui.Row(c).Gap(1).Wrap().Children(func() {
				if glyph(c, copyIcon, locale.T(c, "复制"), false, false) {
					c.WriteClipboard(msg.Text)
				}
				if glyph(c, quote, locale.T(c, "引用"), false, false) {
					f.text += "「" + msg.Text + "」\n"
				}
				if glyph(c, reply, locale.T(c, "回复"), false, false) {
					f.resume()
					f.quote = msg.Name + " · " + msg.Text
					f.mode = "ask"
					if h.view.Work.InRoom {
						f.target = msg.Member
						f.mode = "all"
					}
				}
				if glyph(c, branch, locale.T(c, "转为任务"), false, false) {
					if h.view.Work.InRoom {
						h.goal = appendGoal(h.goal, msg.Text)
						h.goTo(collab)
					} else {
						f.separate("branch", msg.Member, msg.Text, "")
					}
				}
				if glyph(c, asideIcon, locale.T(c, "旁问"), false, false) {
					f.separate("aside", msg.Member, "", msg.Text)
				}
			})
		})

	})
	return row
}

func (f *compose) connection(c *ui.Context, w *link.Workbench) {
	member := findMember(w, w.Member)
	sourceLabel := func(label, source string) string {
		if source == "" {
			return label
		}
		return label + " · " + source
	}
	options := []assets.SourceOption{{ID: "", Label: sourceLabel(locale.T(c, "跟随成员"), member.Source), Provider: member.Source, CLI: member.CLI}}
	for _, v := range w.Members {
		if v.ID != w.Member && v.Reader && v.ID != "fake" && !v.Disabled {
			options = append(options, assets.SourceOption{ID: v.ID, Label: sourceLabel(v.Name, v.Source), Provider: v.Source, CLI: v.CLI})
		}
	}
	for _, v := range w.Presets {
		options = append(options, assets.SourceOption{ID: "preset:" + v.ID, Label: v.Name + " · API", Provider: v.ID})
	}
	source := f.chat.Source
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Basis(0).Grow(1).Children(func() {
			if assets.SourceSelect(c, &source, options, locale.T(c, "接入已变更，请重新选择"), 48).Changed() && source != f.chat.Source {
				f.chat = link.ChatOptions{Source: source}
				f.model = ""
			}
		})
		if f.options == "model" && glyph(c, xmark, locale.T(c, "完成"), false, false) {
			f.options = ""
		}
	})
	cli := ""
	for _, v := range options {
		if v.ID == source && v.CLI {
			cli = v.Provider
		}
	}
	if source != "" {
		muted(c, locale.T(c, "历史消息和引用将发送到所选接入。"))
	}
	if source != "" {
		member = findMember(w, source)
	}
	hintModel := member.Model
	if hintModel == "" {
		hintModel = locale.T(c, "模型 ID")
	}
	before := f.model
	var entry ui.Element
	if cli == "codex" && len(w.Codex) > 0 {
		ids := make([]string, 0, len(w.Codex))
		for id := range w.Codex {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		slices.Reverse(ids)
		entry = ui.Autocomplete(c, &f.model, ids)
	} else {
		entry = ui.TextInput(c, &f.model)
	}
	entry.Label(locale.T(c, "临时模型 · 仅用于询问和规划")).Placeholder(hintModel).Height(48).Capitalize(ui.CapitalizeNone).Autocorrect(false)
	if before != f.model {
		f.chat.Window = 0
		f.chat.Effort = ""
	}
	var window link.ContextUsage
	var caps modelopts.Controls
	if f.model == "" || f.model == member.Model {
		window.Size = member.WindowSize
		caps = member.Controls
	}
	if cli == "codex" && f.model != "" {
		caps = w.Codex[f.model]
	}
	if source == "preset:openai" {
		caps = modelopts.OpenAI(f.model)
	}
	if f.model == w.Model && f.chat.Source == w.Chat.Source {
		if w.Controls != (modelopts.Controls{}) {
			caps = w.Controls
		}
		if f.chat.Window == w.Chat.Window && (w.Window.Size > 0 || w.Window.Reported) {
			window = w.Window
		}
	}
	if window.Size == 0 {
		window.Size = caps.Standard
	}
	assets.GenerationFields(c, &f.chat, cli, &f.more, window, caps)
	if f.more || f.options == "all" {
		muted(c, locale.T(c, "留空使用成员默认模型。执行任务时始终使用主机配置。"))
	}
}

func languageServices(c *ui.Context, w *link.Workbench) {
	if w.ConfiguredLSP != "" {
		muted(c, locale.T(c, "已配置本地语言服务")+" · "+w.ConfiguredLSP)
	}
	if w.TextOnlyLanguages != "" {
		muted(c, locale.T(c, "仅文本检索")+" · "+w.TextOnlyLanguages)
	}
}

type chatReference struct {
	item          link.Output
	member, model string
	chat          link.ChatOptions
}

func (f *compose) mediaSource(w *link.Workbench) bool {
	if w == nil || !w.MediaInputs || w.InRoom {
		return false
	}
	id := f.chat.Source
	if id == "" {
		id = w.Member
	}
	member := findMember(w, id)
	return member.ID == id && member.ACP && member.Reader && !member.Disabled
}

func (f *compose) canSendMedia(h *host) bool {
	r := f.media
	return r.item.ID == "" || h.hasOutput(r.item) && f.mediaSource(h.view.Work) && h.view.Work.Member == r.member && f.model == r.model && f.chat == r.chat && f.mode == "ask" && f.attachment == "" && f.route.Node == "" && f.saved == nil
}

func (m *Model) chatOutput(c *ui.Context, h *host, f *compose, item link.Output) {
	s := &h.studio
	tr := func(key string) string { return locale.T(c, key) }
	active := s.inline == item
	preview := active && s.picture != nil
	card := ui.Column(c.Key(item.ID)).Radius(10).Clip().Background(c.Theme().SurfaceHover).Padding(6, 8).Gap(4)
	card.Children(func() {
		if preview {
			ui.Box(c).Height(184).Center().Radius(7).Clip().Background(c.Theme().Background).Children(func() {
				assets.Enter(c, ui.Image(c, s.picture).Fill().Fit(ui.Contain))
				close := assets.Control(c).Absolute().Top(0).Right(0).Size(48, 48).Center().Label(tr("收起")).Disabled(s.transfer != nil)
				close.Children(func() {
					assets.Feedback(c, ui.Box(c).Size(28, 28).Radius(14).Center().Background(c.Theme().Background.Alpha(.94)).Border(1, c.Theme().Border)).Children(func() {
						assets.PressIcon(c, close, down).TextColor(c.Theme().Text)
					})
				})
				if close.Clicked() && s.transfer == nil {
					s.inline, s.picture = link.Output{}, nil
				}
			})
		}
		ui.Row(c).AlignItems(ui.Center).Gap(4).Wrap().Children(func() {
			ui.Text(c, strings.ToUpper(item.Format)+" · "+studioSize(item.Size)).FontSize(12).Grow(1).SingleLine()
			if s.transfer != nil && s.transfer.id == item.ID {
				muted(c, fmt.Sprintf("%d%%", s.transfer.percent))
				if glyph(c, xmark, tr("取消"), false, false) {
					s.stopDownload()
				}
				return
			}
			busy := s.transfer != nil
			if preview {
				if glyph(c, studioIcons[3], tr("图生视频"), false, busy) {
					h.openStudio("")
					s.frame, s.image, s.mode = item.ID, s.picture, 3
				}
			} else if item.Format == "png" && glyph(c, previewIcon, tr("预览"), false, busy) {
				m.fetchOutput(h, item, true)
			}
			if f.mediaSource(h.view.Work) && f.saved == nil && f.route.Node == "" && item.Size <= 8<<20 && (item.Format == "png" || item.Format == "wav") {
				if glyph(c, attach, tr("引用素材"), f.media.item == item, busy || f.attachment != "") {
					f.mode = "ask"
					f.media = chatReference{item, h.view.Work.Member, f.model, f.chat}
					f.jumpToTail = true
				}
			}
			if glyph(c, reviewSave, tr("下载"), false, busy) {
				m.fetchOutput(h, item, false)
			}
		})
		if active && s.note != "" {
			muted(c, tr(s.note))
		}
	})
}

// Resolve only the current grant’s tickets. A caption that merely looks like
// an ACP format summary is still text if its backing outputs are absent.
func messageOutputs(h *host, msg link.Message) ([]link.Output, bool) {
	if msg.Media == "" || !fullAccess(h) || h.view.Work.Studio == nil {
		return nil, false
	}
	var items []link.Output
	var formats []string
	for i, id := range strings.Fields(msg.Media) {
		if i >= 4 {
			break
		}
		for _, item := range h.view.Work.Studio.Items {
			if item.ID == id && item.Valid() {
				items = append(items, item)
				formats = append(formats, strings.ToUpper(item.Format))
				break
			}
		}
	}
	return items, len(items) > 0 && msg.Text == "ACP · "+strings.Join(formats, " · ")
}
