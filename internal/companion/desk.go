package companion

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
)

type compose struct {
	expanded                                                   int
	width, height                                              float32
	saved                                                      *compose
	text, mode, quote, target, path, model, attachment, search string
	options                                                    string
	scroll                                                     ui.ScrollState
}
type desk struct {
	details                                                                   bool
	node                                                                      int
	tab                                                                       int
	panel, hunk                                                               string
	pending                                                                   *link.Operation
	forms                                                                     map[string]*compose
	history, filter, file, feedback, groupName, goal, ext, args, tool, source string
	groupMembers                                                              []string
	parts                                                                     []link.Part
	failover, round, withLog                                                  bool
	editor                                                                    *link.Member
	editVersion                                                               string
}

const (
	chat = iota
	collab
	task
	settings
)

func scope(w *link.Workbench) string {
	if w == nil {
		return ""
	}
	if w.InRoom {
		return "room/" + w.Group
	}
	return "dm/" + w.Member
}

func (f *compose) separate(mode, target, body, quote string) {
	if f.saved == nil {
		saved := *f
		f.saved = &saved
	}
	f.mode, f.target, f.text, f.quote = mode, target, body, quote
	f.path, f.attachment = "", ""
}

func (f *compose) resume() {
	if f.saved != nil {
		*f = *f.saved
	}
}

func (h *host) formFor() *compose {
	if h.forms == nil {
		h.forms = map[string]*compose{}
	}
	k := scope(h.view.Work)
	if h.forms[k] == nil {
		f := &compose{mode: "ask"}
		f.scroll.Y = math.MaxFloat32
		if w := h.view.Work; w != nil {
			f.model = w.Model
			if w.InRoom {
				f.mode = "all"
			} else if !w.CanChat && w.CanWrite {
				f.mode = "execute"
			}
		}
		h.forms[k] = f
	}
	return h.forms[k]
}

func (h *host) goTo(tab int) {
	h.tab, h.panel, h.pending, h.armed, h.notice = tab, "", nil, "", ""
	h.history = ""
}

func (h *host) syncDesk(s link.Snapshot) {
	a, b := h.view.Work, s.Work
	if b == nil {
		return
	}
	if a == nil {
		if s.CanConfirm || s.CanCancel || b.Review != nil {
			h.tab = task
		}
		return
	}
	if a.Revision != b.Revision {
		if h.pending != nil {
			h.notice = "主机状态已更新，请重新核对"
			h.pending = nil
		}
		if scope(a) != scope(b) {
			h.panel = ""
			h.armed = ""
		}
		if a.Group != b.Group {
			h.parts = nil
			h.node = 0
			h.goal = ""
		}
		if a.Review != nil && (b.Review == nil || a.Review.Diff != b.Review.Diff) {
			h.file, h.hunk = "", ""
			h.feedback = ""
			h.round = false
		}
	}
	f := h.formFor()
	if f.scroll.MaxY-f.scroll.Y < 48 && (a.Waiting || len(a.Messages) != len(b.Messages)) {
		f.scroll.Y = math.MaxFloat32
	}
}

func (h *host) completed(o link.Operation, f *compose) {
	h.notice = ""
	h.pending = nil
	switch o.Kind {
	case "send", "discuss", "aside", "branch":
		if strings.TrimSpace(f.text) == strings.TrimSpace(o.Text) {
			f.text = ""
			f.quote = ""
			f.attachment = ""
			f.path = ""
			f.options = ""
			f.target = ""
		}
		f.scroll.Y = math.MaxFloat32
		if o.Kind == "branch" || o.Kind == "aside" {
			f.resume()
		}
		if o.Kind == "branch" || o.Mode == "execute" {
			h.goTo(task)
		} else if o.Kind == "aside" {
			h.panel = "aside"
		}
	case "select", "room", "group":
		h.goTo(chat)
		h.groupMembers = nil
		h.groupName = ""
	case "team", "revise", "partial", "previous", "keep", "revert":
		h.goTo(task)
		h.file, h.hunk = "", ""
		h.feedback = ""
		h.round = false
	case "member", "delete":
		h.editor = nil
		h.panel = ""
		h.notice = "成员设置已更新"
	case "scan":
		h.ext = ""
		h.tool = ""
		h.args = "{}"
	case "save", "restore":
		h.notice = "已更新主机存档"
	case "redraft":
		if h.view.Work != nil && h.view.Work.Review != nil {
			h.goTo(task)
		} else {
			h.goTo(chat)
		}
	}
}

func (m *Model) issue(h *host, o link.Operation) {
	if h.busy || h.view.Work == nil {
		return
	}
	m.request(h, "", &o)
}

func (h *host) confirm(o link.Operation) {
	if o.Revision == "" {
		o.Revision = h.view.Work.Revision
	}
	o.Confirmed = true
	h.pending = &o
}

func icon(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
}

var (
	revealNav   = icon("M3 4h18v16H3zM3 15h18M9 10l3-3 3 3")
	nextIcon    = icon("M9 5l7 7-7 7")
	play        = assets.Icon("play")
	localIcon   = assets.Icon("agent-local")
	historyIcon = icon("M3 11a9 9 0 1 1 2 7M3 5v6h6M12 7v6l4 2")
	gear        = assets.Icon("settings-providers")
	repo        = assets.Icon("repo")
	ready       = assets.Icon("status-ready")
	down        = icon("M6 9l6 6 6-6")
	more        = icon("M5 12h.3M12 12h.3M19 12h.3")
	attach      = icon("M21 10l-9 9a6 6 0 0 1-8-9l7-7a4 4 0 0 1 6 6l-8 8a2 2 0 0 1-3-3l8-8")
	palette     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3a9 9 0 0 0 0 18c3 0 1-3 1-4 0-3 8 1 8-6 0-4-4-8-9-8z"/><path d="M7 12h.6M9 8h.6M14 7h.6M17 10h.6" stroke-width="2.7"/></svg>`))

	dm     = assets.Icon("dm")
	nodes  = assets.Icon("board")
	checks = assets.Icon("canvas")
	tune   = icon("M4 7h6m4 0h6M4 17h2m4 0h10M10 5h4v4h-4zM6 15h4v4H6z")

	reload = assets.Icon("scan")
	add    = icon("M5 12h14M12 5v14")
	xmark  = icon("M6 6l12 12M6 18 18 6")

	send   = assets.Icon("send-up")
	back   = icon("M15 5l-7 7 7 7")
	people = icon("M14 8a4 4 0 1 1-8 0 4 4 0 0 1 8 0M3 20c0-8 14-8 14 0M17 5q6 3 0 6m1 3q4 1 4 6")

	branch    = assets.Icon("branch")
	reply     = icon("M10 5l-7 7 7 7v-5c6 0 9 1 11 5 0-7-3-11-11-11z")
	quote     = icon("M4 6h6v6l-4 6H3l3-6H4zM14 6h6v6l-4 6h-3l3-6h-2z")
	asideIcon = icon("M3 4h18v13h-9l-5 4v-4H3zM10 9a2 2 0 1 1 3 1.5l-1 1M12 14h.1")
	copyIcon  = icon("M8 8h12v13H8zM15 5V3H3v13h2")
)

func glyph(c *ui.Context, ico *ui.SVG, name string, on, disabled bool) bool {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(name).Tooltip(name).Size(42, 42).Radius(10).Center().Disabled(disabled)
	fg := t.TextMuted
	if on {
		fg = t.AccentText
		b.Background(t.Accent)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
		fg = t.Accent
	}
	b.Children(func() { ui.Icon(c, ico).FontSize(16).TextColor(fg) })
	return b.Clicked() && !disabled
}

func title(c *ui.Context, s string) { ui.Text(c, s).Bold().FontSize(16) }

func line(c *ui.Context) { ui.Box(c).Height(1).Background(c.Theme().Border) }

func card(c *ui.Context, body func()) {
	ui.Column(c).Radius(10).Background(c.Theme().Background).Padding(11).Gap(7).Children(body)
}

func section(c *ui.Context, key string, body func()) {
	ui.Scroll(c).Key(key).Grow(1).Children(func() { ui.Column(c).Padding(14).Gap(10).Children(body) })
}

func choice(c *ui.Context, label string, active bool) bool {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Grow(1).Basis(0).Height(42).Radius(7).Center()
	col := t.TextMuted
	if active {
		b.Background(t.Accent.Alpha(.12))
		col = t.Accent
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() { ui.Text(c, label).FontSize(13).SingleLine().TextColor(col) })
	return b.Clicked()
}

func field(c *ui.Context, label string, value *string) {
	muted(c, label)
	ui.TextInput(c, value).Height(44).Capitalize(ui.CapitalizeNone).Autocorrect(false)
}

func pick(c *ui.Context, id *string, ids, labels []string, placeholder string) {
	if len(ids) == 0 {
		muted(c, placeholder)
		return
	}
	current := placeholder
	for i, k := range ids {
		if k == *id {
			current = labels[i]
		}
	}
	if ui.Select(c, &current, labels).Height(44).Changed() {
		for i, v := range labels {
			if current == v {
				*id = ids[i]
				return
			}
		}
	}
}

var tabs = []string{"对话", "协作", "任务", "设置"}
var tabIcons = []*ui.SVG{dm, nodes, checks, gear}

// In phone landscape, move the four tabs into the header to make room for chat.
func landscapeTabs(c *ui.Context) bool {
	width, height := c.Size()
	return width >= 620 && width < 760 && height < 490
}

func sidebarWidth(w float32) float32 {
	if w < 760 {
		return 0
	}
	return min(216, w*.246)
}

func phoneChat(c *ui.Context, h *host) bool {
	width, _ := c.Size()
	return sidebarWidth(width) == 0 && !landscapeTabs(c) && h.tab == chat && h.panel == ""
}

func (m *Model) nav(c *ui.Context, h *host, wide bool) {
	_, height := c.Size()
	strip := ui.Row(c).Gap(2)
	n, width, bar := len(tabs), float32(0), float32(48)
	if wide {
		if !m.panels.Side.Hidden {
			n--
		}
		width = 76
		if n == 4 {
			width = 62
		}
	} else if landscapeTabs(c) {
		width = 62
	} else {
		strip.Grow(1)
	}
	if height < 490 {
		bar = 44
	}
	if !wide && !landscapeTabs(c) {
		bar = m.panels.Nav.Extent(bar, 44, 84)
	}
	strip.Children(func() {
		for i := range n {
			if assets.SectionTab(c, tabIcons[i], tabs[i], h.tab == i, !wide && height >= 490, width, bar) {
				h.goTo(i)
			}
		}
	})
}

func (m *Model) header(c *ui.Context, h *host, wide bool) {
	v, t := h.view, c.Theme()
	width, height := c.Size()
	barHeight := float32(48)
	if height < 490 {
		barHeight = 44
	}
	ui.Row(c).Height(barHeight).Background(t.Background).Padding(0, 10).Gap(5).AlignItems(ui.Center).Children(func() {
		left := ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Gap(6)
		left.Children(func() {
			b := ui.ButtonBase(c).Label("我的主机").Tooltip("切换主机").Height(44).Grow(1).Basis(0).Gap(7).AlignItems(ui.Center)
			b.Children(func() {
				assets.BrandMark(c, 24)
				if width >= 970 {
					ui.Text(c, "Woody").FontSize(15).Bold()
					ui.Box(c).Size(1, 20).Background(t.Border)
				}
				if wide {
					ui.Icon(c, repo).FontSize(16).TextColor(t.TextMuted)
				}
				ui.Column(c).Shrink(1).Gap(1).Children(func() {
					ui.Text(c, v.Project).FontSize(13).Bold().SingleLine()
					server := strings.TrimPrefix(h.client.Endpoint, "https://")
					if v.Branch != "" {
						server = v.Branch + "  ·  " + server
					}
					ui.Text(c, server).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
				})
				ui.Icon(c, down).FontSize(14).TextColor(t.TextMuted)
			})
			if b.Clicked() {
				m.selectHost(nil)
			}
		})
		if wide || landscapeTabs(c) {
			m.nav(c, h, wide)
		}
		right := ui.Row(c).AlignItems(ui.Center)
		if wide {
			right.Basis(0).Grow(1)
		}
		right.Children(func() {
			if wide {
				ui.Box(c).Grow(1)
			}
			status := ui.ButtonBase(c).Label("任务状态").Center().Gap(6).Height(44).Padding(0, 5)
			if width < 360 || landscapeTabs(c) {
				status.Width(40).Tooltip(label(v.State))
			}
			status.Children(func() {
				col := t.Success
				switch v.State {
				case "failed":
					col = t.Danger
				case "planned", "reviewing":
					col = t.Warning
				case "running", "planning":
					col = t.Accent
				}
				ui.Box(c).Size(7, 7).Radius(4).Background(col)
				if width >= 360 && !landscapeTabs(c) {
					ui.Text(c, label(v.State)).TextColor(t.TextMuted).FontSize(12).SingleLine()
				}
			})
			if status.Clicked() {
				h.goTo(task)
			}
			if (h.tab != settings || h.panel != "") && glyph(c, palette, "主题", false, false) {
				m.open = true
			}
			if !wide && !landscapeTabs(c) && m.panels.Nav.Hidden {
				if glyph(c, revealNav, "展开导航栏", false, false) {
					m.panels.Nav.Hidden = false
					m.savePanels()
				}
			} else if glyph(c, reload, "刷新", false, h.busy) {
				m.poll(h, "")
			}
		})
	})
	if !wide {
		line(c)
	}
}

func (m *Model) workspace(c *ui.Context, h *host, wide bool) {
	t, w := c.Theme(), h.view.Work
	width, _ := c.Size()
	if wide && !m.panels.Side.Hidden && h.panel == "roster" {
		h.panel = ""
	}
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		if !phoneChat(c, h) {
			m.header(c, h, wide)
		}
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
			if size := m.sideWidth(width); wide && size > 0 {
				ui.Column(c).Width(size).Children(func() {
					ui.Scroll(c).Grow(1).Children(func() { ui.Column(c).Padding(4, 6).Gap(2).Children(func() { m.roster(c, h) }) })
					line(c)
					b := ui.ButtonBase(c).Height(46).Padding(0, 14).Gap(10).AlignItems(ui.Center).Label("设置")
					if h.tab == settings {
						b.Background(t.SurfacePressed)
					}
					b.Children(func() {
						ui.Icon(c, gear).FontSize(18).TextColor(t.Accent)
						ui.Text(c, "成员与设置").FontSize(13).Bold()
					})
					if b.Clicked() {
						h.goTo(settings)
					}
					m.panels.Side.Grip(c, "会话栏", true, 1, size, 168, min(400, width-508), m.savePanels)
				})
			}
			panel := ui.Column(c).Grow(1).Basis(0).Background(t.Surface)
			if wide {
				start := float32(0)
				if m.panels.Side.Hidden {
					start = 8
				}
				panel.Margin(0, 8, 8, start).Radius(12).Border(1, t.Border).Clip()
			}
			panel.Children(func() {
				if h.notice != "" || w.Problem != "" {
					msg := h.notice
					if msg == "" {
						msg = w.Problem
					}
					ui.Text(c, msg).TextColor(t.Danger).Padding(8, 15).FontSize(13).MaxLines(3)
				}
				switch {
				case h.panel == "roster":
					section(c, "people", func() { m.roster(c, h) })
				case h.panel == "aside":
					section(c, "answer", func() {
						title(c, "独立旁问")
						muted(c, w.AsideQuestion)
						assets.Answer(c, w.Aside, w.Asking)
						if w.Asking {
							if button(c, "停止旁问", false, h.busy) {
								m.issue(h, link.Operation{Kind: "stop", Target: "aside"})
							}
						}
						if button(c, "回到对话", true, false) {
							h.panel = ""
						}
					})
				case h.tab == chat:
					m.chatPage(c, h, wide)
				case h.tab == task:
					m.taskPage(c, h)
				case h.tab == collab:
					m.teamPage(c, h, wide)
				case h.tab == settings:
					m.settingsPage(c, h)
				}
			})
		})
		if !wide && !landscapeTabs(c) && !m.panels.Nav.Hidden {
			line(c)
			ui.Row(c).Background(t.Background).Padding(0, 6, 2, 6).Children(func() {
				m.nav(c, h, false)
				_, height := c.Size()
				auto := float32(48)
				if height < 490 {
					auto = 44
				}
				m.panels.Nav.Grip(c, "导航栏", false, -1, m.panels.Nav.Extent(auto, 44, 84), 44, 84, m.savePanels)
			})
		}
	})
	if o := h.pending; o != nil {
		m.confirmSheet(c, h, o)
	}
}

func (m *Model) confirmSheet(c *ui.Context, h *host, o *link.Operation) {
	open := true
	ui.DialogBase(c, &open, func(bg, panel ui.Element) {
		t := c.Theme()
		width, height := c.Size()
		bg.Background(ui.RGBA(8, 20, 24, .36))
		panel.Width(min(430, width-28)).MaxHeight(height - 20).Gap(14).Padding(20).Radius(20).Background(t.Background)
		title(c, link.Actions[o.Kind])
		muted(c, h.view.Project+"  /  "+h.view.Branch)
		warning := map[string]string{
			"resolve": "请先核对并处理主机上的冲突文件。确认后当前工作区将成为新基线。",
			"tests":   "更改将用于该主机项目后续任务。",
			"keep":    "将接受本轮全部待审查变更，不会提交 Git。",
			"revert":  "将撤销尚未保留的变更，恢复主机工作区。",
			"partial": "确认" + map[string]string{"keep": "保留",
				"revert": "撤销"}[o.Mode] + "所选变更 · " + o.Target, "previous": "当前轮次的修改将被撤销。",
			"list":    "只信任已知服务。列出工具可能在主机启动本地程序。",
			"call":    "将调用外部工具 " + o.Mode + "，可能修改主机或发送数据。",
			"delete":  "该成员将从主机移除。",
			"member":  "成员设置将更新到主机，并影响使用该成员的其他项目。",
			"save":    "在主机保存当前进度，将覆盖之前的存档。",
			"restore": "将从主机载入已有进度并替换当前会话。",
			"retest":  "将运行主机的项目测试。",
			"redraft": "将返回草稿或上一轮审查。",
			"revise":  "将把反馈写入任务历史，待核对后再执行。",
		}[o.Kind]
		ui.Text(c, warning).FontSize(15)
		if h.view.Tests == "failed" {
			ui.Text(c, "注意 · 当前测试失败").TextColor(t.Danger)
		}
		if o.Text != "" {
			ui.Text(c, o.Text).MaxLines(3).FontSize(13).TextColor(t.TextMuted)
		}
		ui.Row(c).Gap(10).Children(func() {
			if button(c, "取消", false, false) {
				open = false
			}
			if button(c, "确认"+link.Actions[o.Kind], true, h.busy) {
				m.issue(h, *o)
				open = false
			}
		})
	})
	if !open {
		h.pending = nil
	}
}
