package companion

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
)

var monitor = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"><rect x="2" y="4" width="20" height="13" rx="3"/><path d="M12 17v4m-4 0h8M6 8l3 2-3 2m6 0h4"/></svg>`))
var states = map[string]string{
	"repo-open": "已就绪", "task-draft": "草稿", "planning": "规划中", "planned": "待确认", "running": "执行中", "reviewing": "待验收",
	"kept": "已保留", "reverted": "已回退", "cancelled": "已停止", "failed": "失败", "waiting": "等待", "assembled": "已合并", "blocked": "阻塞", "started": "进行中", "done": "完成", "passed": "通过", "idle": "空闲", "none": "未运行",
}

func label(s string) string {
	if v := states[s]; v != "" {
		return v
	}
	return s
}
func button(c *ui.Context, text string, primary, disabled bool) bool {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(text).Radius(12).Center().Height(44).Padding(0, 15).Disabled(disabled)
	fg := t.Text
	if primary {
		b.Background(t.Accent)
		fg = t.AccentText
		if b.Hovered() {
			b.Background(t.AccentHover)
		}
	} else {
		b.Background(t.Surface).Border(1, t.Border)
		if b.Hovered() {
			b.Background(t.SurfaceHover)
		}
	}
	b.Children(func() { ui.Text(c, text).Bold().FontSize(14).TextColor(fg) })
	return b.Clicked() && !disabled
}
func muted(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(13).TextColor(c.Theme().TextMuted).LineHeight(1.35)
}
func tag(c *ui.Context, text string, col ui.Color) {
	ui.Box(c).Radius(12).Padding(5, 10).Background(col.Alpha(.12)).Center().Children(func() { ui.Text(c, text).FontSize(12).TextColor(col).Bold().SingleLine() })
}
func (m *Model) View(c *ui.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, _ := c.Size()
	wide := w >= 760
	accent := ui.Hex([]string{"#11755e", "#1765b5", "#ae4f28", "#6852bb"}[m.landscape])
	if c.Theme().Dark {
		accent = ui.Hex([]string{"#65ddbc", "#7fc5ff", "#ffac78", "#b9a8ff"}[m.landscape])
	}
	t := c.Theme().WithAccent(accent)
	c.SetTheme(t)
	for _, h := range m.hosts {
		if time.Now().After(h.next) {
			m.poll(h, "")
		}
	}
	if len(m.hosts) > 0 {
		c.After(time.Second)
	}
	if !m.pairing && m.selected != nil && m.selected.view.Work != nil && m.selected.problem == "" {
		m.workspace(c, m.selected, wide)
		return
	}
	if !m.pairing && wide && m.selected == nil && len(m.hosts) > 0 && m.hosts[0].view.Work == nil {
		m.selectHost(m.hosts[0])
	}
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		ui.Row(c).Height(62).Padding(0, 16).AlignItems(ui.Center).Gap(10).Children(func() {
			if !wide && (m.selected != nil || m.pairing && len(m.hosts) > 0) {
				if button(c, "返回", false, m.waiting) {
					m.selectHost(nil)
				}
			} else {
				ui.Icon(c, monitor).TextColor(accent).FontSize(26)
			}
			ui.Text(c, "Woody").FontSize(20).Bold()
			ui.Text(c, "Companion").FontSize(14).TextColor(t.TextMuted).Grow(1).SingleLine()
			if !m.pairing && (!wide || m.selected != nil) && button(c, "＋ 主机", false, false) {
				m.selectHost(nil)
				m.pairing = true
				m.problem = ""
			}
		})
		ui.Box(c).Height(1).Background(t.Border)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			if wide || m.selected == nil && !m.pairing {
				list := ui.Scroll(c)
				if wide {
					list.Width(268)
				} else {
					list.Grow(1)
				}
				list.Children(func() { m.list(c) })
				if wide {
					ui.Box(c).Width(1).Background(t.Border)
				}
			}
			if m.pairing || m.selected != nil || wide {
				pad := max(float32(16), (w-268-660)/2)
				ui.Scroll(c).Grow(1).Key(m.selected).Children(func() {
					ui.Column(c).Padding(22, pad, 32, pad).Gap(15).Children(func() {
						if m.pairing || m.selected == nil {
							m.form(c)
						} else {
							m.detail(c, m.selected)
						}
					})
				})
			}
		})
	})
}
func (m *Model) form(c *ui.Context) {
	ui.Text(c, "连接一台主机").Bold().FontSize(22)
	muted(c, "在主机 Woody 的「设备连接」中开启项目共享。两端连接同一 Tailscale 网络，使用 Serve 提供的 HTTPS 地址。")
	ui.Text(c, "主机地址").Bold()
	ui.TextInput(c, &m.endpoint).Height(46).Placeholder("https://studio.example.ts.net").Capitalize(ui.CapitalizeNone).Autocorrect(false).Disabled(m.waiting)
	ui.Text(c, "本机设备名").Bold()
	ui.TextInput(c, &m.name).Height(46).Placeholder("我的平板").Disabled(m.waiting)
	ui.Text(c, "一次性配对码").Bold()
	ui.TextInput(c, &m.code).Height(46).Password().Placeholder("粘贴主机生成的配对码").Capitalize(ui.CapitalizeNone).Autocorrect(false).Disabled(m.waiting)
	if m.problem != "" {
		ui.Text(c, m.problem).TextColor(c.Theme().Danger)
	}
	title := "配对并连接"
	if m.waiting {
		title = "正在连接…"
	}
	if button(c, title, true, m.waiting || strings.TrimSpace(m.code) == "" || strings.TrimSpace(m.name) == "" || m.endpoint == "") {
		m.pair()
	}
	muted(c, "仅连接你信任的主机。凭据只留在内存中，8 小时后过期。退出应用后需要重新配对。")
}
func (m *Model) list(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Padding(15).Gap(10).Children(func() {
		muted(c, fmt.Sprintf("我的主机   %d", len(m.hosts)))
		if len(m.hosts) == 0 {
			muted(c, "连接后可在这里切换项目和查看各台主机的状态。")
		}
		for _, h := range m.hosts {
			title := h.view.Project
			if title == "" {
				title = "等待主机"
			}
			status, col := label(h.view.State), t.Success
			if h.problem != "" {
				status, col = "离线", t.Danger
			} else if status == "" {
				status = "连接中"
			}
			b := ui.ButtonBase(c).Label(h.client.Endpoint).Padding(13).Radius(16).Border(1, t.Border).Disabled(m.waiting)
			if m.selected == h {
				b.Background(t.Accent.Alpha(.1)).Border(1, t.Accent)
			} else if b.Hovered() {
				b.Background(t.SurfaceHover)
			}
			b.Children(func() {
				ui.Column(c).Grow(1).Gap(7).Children(func() {
					ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(8, 8).Radius(4).Background(col)
						ui.Text(c, title).SingleLine().Bold().Grow(1)
						ui.Text(c, status).FontSize(12).TextColor(t.TextMuted)
					})
					ui.Text(c, strings.TrimPrefix(h.client.Endpoint, "https://")).FontSize(12).SingleLine().TextColor(t.TextMuted)
				})
			})
			if b.Clicked() && !m.waiting {
				m.selectHost(h)
			}
		}
	})
}
func (m *Model) detail(c *ui.Context, h *host) {
	t, v := c.Theme(), h.view
	role := "只读"
	if v.Control {
		role = "可执行"
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, v.Project).SingleLine().FontSize(21).Bold().Grow(1)
		if v.State != "" {
			tag(c, label(v.State), t.Accent)
		}
		tag(c, role, t.TextMuted)
	})
	muted(c, h.client.Endpoint)
	if h.problem != "" {
		ui.Text(c, h.problem).TextColor(t.Danger)
	}
	ui.Row(c).Gap(8).Children(func() {
		if button(c, "刷新", false, h.busy || h.expired) {
			m.poll(h, "")
		}
		if button(c, "断开连接", false, h.busy) {
			m.remove(h)
		}
	})
	if h.problem != "" || v.State == "" {
		return
	}
	ui.Column(c).Gap(10).Padding(16).Radius(16).Background(t.Accent.Alpha(.07)).Children(func() {
		ui.Text(c, v.Agent+"  /  "+v.Branch).FontSize(14).Bold()
		if v.Goal != "" {
			ui.Text(c, v.Goal).FontSize(16).LineHeight(1.4).Selectable()
		}
		muted(c, "验证 · "+v.Verification)
		if len(v.Scope) > 0 {
			muted(c, "引用 · "+strings.Join(v.Scope, "，"))
		}
	})
	for i, step := range v.Steps {
		ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
			tag(c, fmt.Sprintf("%02d", i+1), t.Accent)
			ui.Text(c, step.Title).FontSize(14).Grow(1)
			if step.Status != "" {
				muted(c, label(step.Status))
			}
		})
	}
	if v.Notice != "" {
		muted(c, v.Notice)
	}
	if h.notice != "" {
		ui.Text(c, h.notice).TextColor(t.Accent)
	}
	if v.Tests != "" {
		ui.Text(c, "测试 · "+label(v.Tests)).Bold()
	}
	if len(v.Files) > 0 {
		muted(c, strings.Join(v.Files, "\n"))
	}
	if v.Diff != "" {
		ui.Column(c).Padding(12).Radius(12).Background(t.Surface).Children(func() {
			ui.Text(c, v.Diff).Font("monospace").FontSize(12).Selectable()
		})
	}
	if !v.Control {
		return
	}
	if v.CanPlan {
		ui.Text(c, "新建个人任务").Bold()
		ui.TextArea(c, &h.draft).Height(118).Placeholder("描述目标和验收条件…")
		if button(c, "提交给主机规划", true, h.busy || strings.TrimSpace(h.draft) == "") {
			m.poll(h, link.Plan)
		}
	}
	m.runControls(c, h)
}
func (m *Model) runControls(c *ui.Context, h *host) {
	v := h.view
	if v.CanConfirm || v.CanCancel {
		action, title, hint := link.Confirm, "确认计划", "将由主机的 Agent 执行此计划，可能写入文件、调用外部服务并产生费用。"
		if v.CanCancel {
			action, title, hint = link.Cancel, "停止任务", "将停止当前任务，主机将检查未完成的变更。"
		}
		if h.armed == action {
			ui.Text(c, hint).TextColor(c.Theme().Text)
			ui.Row(c).Gap(10).Children(func() {
				if button(c, "取消", false, false) {
					h.armed = ""
				}
				submit := "开始执行"
				if action == link.Cancel {
					submit = "确认停止"
				}
				if button(c, submit, true, h.busy) {
					m.poll(h, action)
				}
			})
		} else if button(c, title, true, h.busy) {
			h.armed = action
		}
	}
}
