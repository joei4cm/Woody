package companion

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

var alertIcon = assets.Icon("history")

func (m *Model) settingsPage(c *ui.Context, h *host) {
	w := h.view.Work
	section(c, "config"+h.panel, func() {
		if h.panel == "receipt" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if glyph(c, back, locale.T(c, "返回"), false, false) {
					h.panel = "alerts"
				}
				title(c, locale.T(c, "后台任务"))
			})
			for _, a := range w.Alerts {
				if a.ID != h.focusedTask || a.Receipt == nil {
					continue
				}
				r := a.Receipt
				card(c, func() {
					title(c, locale.T(c, a.Label()))
					muted(c, r.Member+" · "+a.When.Local().Format("01-02 15:04"))
					ui.Text(c, r.Goal).FontSize(14).Selectable()
					muted(c, r.Scope)
				})
				if w.Cluster != nil {
					for _, job := range w.Cluster.Tasks {
						if job.ID == r.ID && job.Retry {
							muted(c, locale.T(c, "执行曾中断，请先核对外部操作再重试。"))
							if m.button(c, locale.T(c, "确认执行"), true, h.busy || h.outstanding != nil) {
								m.pairPool(h, nil, "retry/"+job.ID)
							}
						}
					}
				}
				return
			}
			muted(c, locale.T(c, "通知已过期或任务已变更"))
			return
		}
		if h.panel == "alerts" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if glyph(c, back, locale.T(c, "返回"), false, false) {
					h.panel = ""
				}
				title(c, locale.T(c, "任务通知"))
			})
			m.pushControls(c, h)
			m.acknowledgeAlert(h)
			if len(w.Alerts) == 0 {
				muted(c, locale.T(c, "暂无通知"))
			}
			for _, a := range w.Alerts {
				line(c)
				label := locale.T(c, a.Label())
				if a.Issue > 0 {
					label = fmt.Sprintf("GitHub #%d · %s", a.Issue, label)
				}
				// A short event reference disambiguates simultaneous attempts. This
				// detail stays in the authenticated inbox, never on the lock screen.
				stamp := a.When.Local().Format("01-02 15:04:05")
				ref := a.ID[:min(6, len(a.ID))]
				entry := assets.Control(c).Key(a.ID).Label(label + " · " + stamp + " · " + ref).Gap(8).MinHeight(48).AlignItems(ui.Center)
				entry.Children(func() {
					color := c.Theme().Accent
					if a.State == "failed" || a.State == "interrupted" {
						color = c.Theme().Danger
					}
					if a.State == "approval" || a.State == "planned" {
						color = c.Theme().Warning
					}
					if a.State == "cancelled" || a.State == "approval" && (w.Permission == nil || w.Permission.ID != a.Request) {
						color = c.Theme().TextMuted
					}
					ui.Box(c).Size(7, 7).Radius(4).Background(color)
					ui.Column(c).Basis(0).Grow(1).Gap(2).Children(func() {
						ui.Text(c, label).FontSize(assets.LabelSize(c, 14)).FontWeight(500)
						ui.Text(c, stamp+"  ·  "+ref).FontFeatures("tnum").FontSize(12).TextColor(c.Theme().TextMuted)
					})
					assets.Inline(c, nextIcon).TextColor(c.Theme().TextMuted)
				})
				if entry.Clicked() {
					m.followAlert(h, a.ID)
				}
			}
			return
		}
		if h.panel == "pool" {
			m.poolPage(c, h)
			return
		}
		if h.panel == "edit" && h.editor != nil {
			m.edit(c, h)
			return
		}
		if h.panel == "extensions" {
			m.extensions(c, h)
			return
		}
		if h.panel == "updates" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if glyph(c, back, locale.T(c, "返回设置"), false, false) {
					h.panel = ""
				}
				title(c, locale.T(c, "关于与更新"))
			})
			m.updates.View(c, "bullseye", true, assets.BullseyeMark)
			return
		}
		scene := assets.Scenes[m.landscape]
		theme := assets.Control(c).Label(locale.T(c, "主题")).Height(48).AlignItems(ui.Center).Gap(9)
		theme.Children(func() {
			ui.Box(c).Size(62, 32).Radius(6).Clip().Background(c.Theme().SurfaceHover).Children(func() {
				ui.Image(c, scene.Art).Size(94, 32).Absolute().Right(0).Bottom(0)
			})
			ui.Text(c, locale.T(c, "外观与布局")).FontSize(14).Bold().Grow(1)
			desc := locale.T(c, scene.Name)
			if m.preference.Scene == "" {
				desc += locale.T(c, " · 跟随主机")
			}
			muted(c, desc)
			assets.Inline(c, nextIcon).TextColor(c.Theme().TextMuted)
		})
		if theme.Clicked() {
			m.open = true
		}
		line(c)
		about := locale.T(c, "关于与更新")
		update := assets.Control(c).Label(about).Height(48).AlignItems(ui.Center).Gap(9)
		update.Children(func() {
			assets.BullseyeMark(c, 24)
			ui.Text(c, about).FontSize(14).Bold().Grow(1).SingleLine()
			muted(c, AppName)
			assets.Inline(c, nextIcon).TextColor(c.Theme().TextMuted)
		})
		if update.Clicked() {
			h.panel = "updates"
		}
		line(c)
		entry := assets.Control(c).Label(locale.T(c, "任务通知")).Height(48).AlignItems(ui.Center).Gap(9)
		entry.Children(func() {
			assets.Inline(c, alertIcon).TextColor(c.Theme().Accent)
			ui.Text(c, locale.T(c, "任务通知")).FontSize(14).Bold().Grow(1).SingleLine()
			if len(w.Alerts) > 0 {
				ui.Text(c, w.Alerts[0].When.Local().Format("01-02 15:04")).FontSize(12).TextColor(c.Theme().TextMuted)
			}
			assets.Inline(c, nextIcon).TextColor(c.Theme().TextMuted)
		})
		if entry.Clicked() {
			h.panel = "alerts"
		}
		if len(m.hosts) > 1 || w.Cluster != nil {
			line(c)
			entry := assets.Control(c).Label(locale.T(c, "协作主机")).Height(48).AlignItems(ui.Center).Gap(9)
			entry.Children(func() {
				assets.Inline(c, devices).TextColor(c.Theme().Accent)
				ui.Text(c, locale.T(c, "协作主机")).FontSize(14).Bold().Grow(1)
				if w.Cluster != nil {
					muted(c, fmt.Sprint(len(w.Cluster.Nodes)))
				}
				assets.Inline(c, nextIcon).TextColor(c.Theme().TextMuted)
			})
			if entry.Clicked() {
				h.panel = "pool"
				h.armed = ""
			}
		}
		line(c)
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			title(c, locale.T(c, "成员与模型"))
			ui.Box(c).Grow(1)
			if glyph(c, add, locale.T(c, "添加成员"), false, !w.Ready || h.busy) {
				h.editor = &link.Member{}
				h.source = ""
				h.editVersion = w.Revision
				h.panel = "edit"
				h.details = false
			}
		})
		muted(c, locale.T(c, "成员设置会同步到主机，多个项目可共用。"))
		ui.Column(c).Gap(1).Children(func() {
			for _, p := range w.Members {
				desc := p.Source
				if p.Model != "" {
					desc += " · " + p.Model
				}
				if p.Disabled {
					desc += locale.T(c, " · 已停用")
				}
				if rowItem(c, p.Name, desc, false, !w.Ready || h.busy || p.ID == "fake", p) {
					h.details = false
					h.editor = &p
					h.source = p.ID
					if !p.Managed {
						h.editor.ID = ""
						h.editor.Name += locale.T(c, " 副本")
					}
					h.editVersion = w.Revision
					h.panel = "edit"
				}
			}
		})
		line(c)
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				ui.Text(c, locale.T(c, "项目测试")).Bold().FontSize(14)
				muted(c, h.view.Verification)
			})
			label, mode := locale.T(c, "跳过自动测试"), "skip"
			if w.SkipTests {
				label, mode = locale.T(c, "恢复自动测试"), "run"
			}
			if m.button(c, label, false, h.busy || !w.Ready) {
				h.confirm(link.Operation{Kind: "tests", Mode: mode, Text: label})
			}
		})
		line(c)
		ext := assets.Control(c).Label(locale.T(c, "插件、Skill 与 MCP")).Height(48).AlignItems(ui.Center).Gap(9).Disabled(h.busy)
		ext.Children(func() {
			assets.Symbol(c, localIcon).TextColor(c.Theme().TextMuted)
			ui.Text(c, locale.T(c, "插件、Skill 与 MCP")).Grow(1).Bold().FontSize(14)
			assets.Symbol(c, nextIcon).TextColor(c.Theme().TextMuted)
		})
		if ext.Clicked() && !h.busy {
			h.panel = "extensions"
			if w.Extensions == nil && w.Ready {
				m.issue(h, link.Operation{Kind: "scan"})
			}
		}
		line(c)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				ui.Text(c, locale.T(c, "设备连接")).FontSize(14).Bold()
				h.connectionDetails(c)
				if w.DeviceLabel != "" {
					muted(c, w.DeviceLabel)
				}
				m.showTrust(c, h)
			})
			if m.button(c, locale.T(c, "断开连接"), false, h.busy) {
				m.remove(h)
			}
		})
		muted(c, locale.T(c, "完整工作台 · 共享主机的当前项目和会话。断开后需重新配对。"))
	})
}

func (m *Model) edit(c *ui.Context, h *host) {
	w, p := h.view.Work, h.editor
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		if glyph(c, back, locale.T(c, "返回设置"), false, false) {
			h.panel = ""
		}
		title(c, locale.T(c, "配置成员"))
	})
	field(c, locale.T(c, "显示名称"), &p.Name)
	muted(c, locale.T(c, "主机已有连接或内置供应商"))
	old := h.source
	var opts []assets.SourceOption
	for _, a := range w.Members {
		if a.ID != "fake" && (!a.Disabled || a.ID == p.ID) {
			opts = append(opts, assets.SourceOption{ID: a.ID, Label: fmt.Sprintf("%d  %s · %s", len(opts)+1, a.Name, a.Source), Provider: a.Source, CLI: a.CLI})
		}
	}
	for _, a := range w.Presets {
		opts = append(opts, assets.SourceOption{ID: "preset:" + a.ID, Label: locale.T(c, "内置 · ") + a.Name, Provider: a.ID})
	}
	hint := locale.T(c, "选择供应商或成员连接")
	if len(opts) > 0 {
		assets.SourceSelect(c, &h.source, opts, hint, 44)
	} else {
		muted(c, hint)
	}
	if old != h.source {
		p.Model = ""
		p.CLI = false
		p.Edit = false
		p.NoStream = false
		for _, a := range w.Members {
			if a.ID == h.source {
				p.Model = a.Model
				p.CLI = a.CLI
				p.NoStream = a.NoStream
			}
		}
	}
	field(c, locale.T(c, "模型 ID"), &p.Model)
	if p.Locked {
		muted(c, locale.T(c, "部分配置已脱敏或较长，请在主机编辑。"))
	}
	if !p.CLI {
		muted(c, locale.T(c, "密钥由主机环境提供。开启编辑后仅可修改明确引用的文件。"))
		ui.Checkbox(c, &p.Edit, locale.T(c, "允许模型编辑引用文件"))
		ui.Checkbox(c, &p.NoStream, locale.T(c, "关闭流式回复"))
	}
	line(c)
	b := assets.Control(c).Label(locale.T(c, "角色与提示词")).Height(48).AlignItems(ui.Center).Gap(8)
	b.Children(func() {
		ui.Text(c, locale.T(c, "角色与提示词")).FontSize(14).Bold().Grow(1)
		if h.details {
			muted(c, locale.T(c, "收起"))
		} else {
			assets.Symbol(c, down).TextColor(c.Theme().TextMuted)
		}
	})
	if b.Clicked() {
		h.details = !h.details
	}
	if h.details {
		field(c, locale.T(c, "角色"), &p.Role)
		field(c, locale.T(c, "专长"), &p.Specialty)
		field(c, locale.T(c, "沟通风格"), &p.Personality)
		field(c, locale.T(c, "技能 · 逗号分隔"), &p.Skills)
		muted(c, locale.T(c, "系统提示词"))
		ui.TextArea(c, &p.Prompt).Height(110).Placeholder(locale.T(c, "任务边界、交付格式和工作偏好…"))
	}
	ui.Checkbox(c, &p.Disabled, locale.T(c, "暂停使用此成员"))
	stale := h.editVersion != w.Revision
	if stale {
		muted(c, locale.T(c, "配置或任务已更新，请返回设置重新打开。"))
	}
	if m.button(c, locale.T(c, "保存成员"), true, p.Locked || h.busy || stale || h.source == "" || strings.TrimSpace(p.Name) == "") {
		copy := *p
		h.confirm(link.Operation{Kind: "member", Revision: h.editVersion, Profile: &copy, Target: p.ID, Mode: h.source})
	}
	if p.ID != "" && m.button(c, locale.T(c, "删除成员"), false, h.busy || stale) {
		h.confirm(link.Operation{Kind: "delete", Target: p.ID, Revision: h.editVersion})
	}
}

func (m *Model) extensions(c *ui.Context, h *host) {
	w := h.view.Work
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		if glyph(c, back, locale.T(c, "返回设置"), false, false) {
			h.panel = ""
		}
		ui.Box(c).Grow(1)
		if glyph(c, reload, locale.T(c, "扫描项目扩展"), false, h.busy || w.Calling) {
			m.issue(h, link.Operation{Kind: "scan"})
		}
	})
	if len(w.Extensions) == 0 {
		muted(c, locale.T(c, "暂无可用的项目扩展。可在主机配置后重新扫描。"))
	}
	for _, e := range w.Extensions {
		if rowItem(c, e.Name, e.Kind, h.ext == e.ID, w.Calling) {
			h.ext = e.ID
			h.tool = ""
			h.args = "{}"
		}
		if h.ext != e.ID {
			continue
		}
		card(c, func() {
			if e.Address == "" {
				ui.Text(c, e.Content).Selectable().FontSize(14)
				if m.button(c, locale.T(c, "附加至个人会话"), true, !w.Ready || w.InRoom) {
					f := h.formFor()
					f.attachment = e.ID
					f.mode = "ask"
					h.goTo(chat)
				}
				return
			}
			muted(c, e.Address)
			if m.button(c, locale.T(c, "列出工具"), false, !w.Ready || h.busy || w.Calling) {
				h.confirm(link.Operation{Kind: "list", Target: e.ID})
			}
			if w.Service != e.ID {
				return
			}
			if w.Calling {
				assets.Activity(c, c.Theme().Accent)
			}
			if w.Calling && m.button(c, locale.T(c, "停止工具"), false, h.busy) {
				m.issue(h, link.Operation{Kind: "cancelTool"})
			}
			if len(w.Tools) > 0 {
				var ids []string
				for _, tool := range w.Tools {
					ids = append(ids, tool.Name)
				}
				old := h.tool
				pick(c, &h.tool, ids, ids, locale.T(c, "选择工具"))
				if old != h.tool {
					h.args = "{}"
				}
				for _, tool := range w.Tools {
					if tool.Name == h.tool {
						muted(c, tool.Description)
						muted(c, tool.Schema)
						field := ui.TextArea(c, &h.args).Height(92).Placeholder(locale.T(c, "JSON 参数"))
						valid := assets.ValidArguments(field, h.args)
						if len(h.args) > 18000 {
							muted(c, locale.T(c, "请缩短内容并移除凭据"))
						} else if !valid {
							muted(c, locale.T(c, "参数必须是 JSON 对象，最多 32 KB"))
						}
						if m.button(c, locale.T(c, "调用工具"), true, !valid || len(h.args) > 18000 || !w.Ready || h.busy || w.Calling) {
							h.confirm(link.Operation{Kind: "call", Target: e.ID, Mode: h.tool, Text: h.args})
						}
					}
				}
			}
			if w.Result != "" {
				ui.Text(c, w.Result).FontSize(14).Selectable()
			}
		})
	}
}
