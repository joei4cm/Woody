package companion

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
)

type compose struct {
	saved                                                      *compose
	text, mode, quote, target, path, model, attachment, search string
	options                                                    bool
	scroll                                                     ui.ScrollState
}
type desk struct {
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
			f.options = false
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
	dm        = icon("M5 4h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2h-8l-5 4v-4H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2M8 9h8M8 13h5")
	nodes     = icon("M3 3h7v6H3zM14 15h7v6h-7zM7 9v7a2 2 0 0 0 2 2h5M17 15V8a2 2 0 0 0-2-2h-5")
	checks    = icon("M6 3h12a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2M8 9l2 2 5-5M8 16h8")
	tune      = icon("M4 7h6m4 0h6M4 17h2m4 0h10M10 5h4v4h-4zM6 15h4v4H6z")
	reload    = icon("M21 10a9 9 0 1 0-2 8M21 4v6h-6")
	add       = icon("M5 12h14M12 5v14")
	xmark     = icon("M6 6l12 12M6 18 18 6")
	send      = icon("M12 20V4m-7 7 7-7 7 7")
	back      = icon("M15 5l-7 7 7 7")
	people    = icon("M14 8a4 4 0 1 1-8 0 4 4 0 0 1 8 0M3 20c0-8 14-8 14 0M17 5q6 3 0 6m1 3q4 1 4 6")
	branch    = icon("M6 4v12m0 0a3 3 0 1 0 .1 0M6 15q12 0 12-6m0-6a3 3 0 1 0 .1 0")
	reply     = icon("M10 5l-7 7 7 7v-5c6 0 9 1 11 5 0-7-3-11-11-11z")
	quote     = icon("M4 6h6v6l-4 6H3l3-6H4zM14 6h6v6l-4 6h-3l3-6h-2z")
	asideIcon = icon("M3 4h18v13h-9l-5 4v-4H3zM10 9a2 2 0 1 1 3 1.5l-1 1M12 14h.1")
	copyIcon  = icon("M8 8h12v13H8zM15 5V3H3v13h2")
)

func glyph(c *ui.Context, ico *ui.SVG, name string, on, disabled bool) bool {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(name).Tooltip(name).Size(42, 42).Radius(13).Center().Disabled(disabled)
	fg := t.TextMuted
	if on {
		fg = t.AccentText
		b.Background(t.Accent)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
		fg = t.Accent
	}
	b.Children(func() { ui.Icon(c, ico).FontSize(20).TextColor(fg) })
	return b.Clicked() && !disabled
}

func title(c *ui.Context, s string) { ui.Text(c, s).Bold().FontSize(19) }

func line(c *ui.Context) { ui.Box(c).Height(1).Background(c.Theme().Border) }

func card(c *ui.Context, body func()) {
	ui.Column(c).Radius(16).Background(c.Theme().Surface).Padding(14).Gap(10).Children(body)
}

func section(c *ui.Context, key string, body func()) {
	ui.Scroll(c).Key(key).Grow(1).Children(func() { ui.Column(c).Padding(16).Gap(14).Children(body) })
}

func choice(c *ui.Context, label string, active bool) bool {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Grow(1).Basis(0).Height(40).Radius(11).Center()
	col := t.TextMuted
	if active {
		b.Background(t.Accent.Alpha(.12))
		col = t.Accent
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() { ui.Text(c, label).FontSize(14).Bold().SingleLine().TextColor(col) })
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

func (m *Model) nav(c *ui.Context, h *host) {
	t := c.Theme()
	ui.Row(c).Padding(5, 8).Gap(4).Children(func() {
		for i, ic := range []*ui.SVG{dm, nodes, checks, tune} {
			b := ui.ButtonBase(c).Label(tabs[i]).Height(54).Grow(1).Basis(0).Center().Radius(14)
			col := t.TextMuted
			if h.tab == i {
				col = t.Accent
				b.Background(t.Accent.Alpha(.11))
			}
			b.Children(func() {
				ui.Column(c).Gap(3).Center().Children(func() {
					ui.Icon(c, ic).TextColor(col).FontSize(21)
					ui.Text(c, tabs[i]).TextColor(col).Bold().FontSize(12)
				})
			})
			if b.Clicked() {
				h.goTo(i)
			}
		}
	})
}

func (m *Model) workspace(c *ui.Context, h *host, wide bool) {
	t := c.Theme()
	v, w := h.view, h.view.Work
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		ui.Row(c).Height(60).Padding(0, 10).AlignItems(ui.Center).Gap(7).Children(func() {
			if glyph(c, monitor, "我的主机", false, false) {
				m.selectHost(nil)
			}
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, v.Project).FontSize(17).Bold().SingleLine()
				ui.Text(c, v.Branch+"   /   "+strings.TrimPrefix(h.client.Endpoint, "https://")).SingleLine().FontSize(11).TextColor(t.TextMuted)
			})
			b := ui.ButtonBase(c).Label("当前任务").Center().Height(44)
			b.Children(func() { tag(c, label(v.State), t.Accent) })
			if b.Clicked() {
				h.goTo(task)
			}
			if glyph(c, reload, "刷新", false, h.busy) {
				m.poll(h, "")
			}
		})
		line(c)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			if wide {
				ui.Column(c).Width(251).Background(t.Surface).Children(func() {
					m.nav(c, h)
					section(c, "roster", func() { m.roster(c, h) })
				})
				ui.Box(c).Width(1).Background(t.Border)
			}
			ui.Column(c).Grow(1).Basis(0).Children(func() {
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
						ui.Text(c, w.Aside).Selectable()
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
					m.teamPage(c, h)
				case h.tab == settings:
					m.settingsPage(c, h)
				}
			})
		})
		if !wide {
			line(c)
			m.nav(c, h)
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
