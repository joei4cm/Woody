package companion

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
)

func (m *Model) settingsPage(c *ui.Context, h *host) {
	w := h.view.Work
	section(c, "config"+h.panel, func() {
		if h.panel == "edit" && h.editor != nil {
			m.edit(c, h)
			return
		}
		if h.panel == "extensions" {
			m.extensions(c, h)
			return
		}
		title(c, "外观")
		ui.Row(c).Gap(4).Children(func() {
			for i, s := range []string{"山林", "大海", "沙丘", "星夜"} {
				if choice(c, s, m.landscape == i) {
					m.landscape = i
				}
			}
		})
		line(c)
		title(c, "成员与模型")
		muted(c, "复用主机连接。编辑会同步到主机，多个项目可共用这些成员。")
		for _, p := range w.Members {
			desc := p.Source
			if p.Model != "" {
				desc += " · " + p.Model
			}
			if p.Disabled {
				desc += " · 已停用"
			}
			if rowItem(c, p.Name, desc, false, !w.Ready || h.busy || p.ID == "fake") {
				h.editor = &p
				h.source = p.ID
				if !p.Managed {
					h.editor.ID = ""
					h.editor.Name += " 副本"
				}
				h.editVersion = w.Revision
				h.panel = "edit"
			}
		}
		if button(c, "＋ 添加成员", false, !w.Ready) {
			h.editor = &link.Member{}
			h.source = ""
			h.editVersion = w.Revision
			h.panel = "edit"
		}
		line(c)
		title(c, "项目测试")
		muted(c, h.view.Verification)
		if w.SkipTests {
			if button(c, "恢复自动测试", false, h.busy || !w.Ready) {
				h.confirm(link.Operation{Kind: "tests", Mode: "run", Text: "恢复自动测试"})
			}
		} else if button(c, "跳过自动测试", false, h.busy || !w.Ready) {
			h.confirm(link.Operation{Kind: "tests", Mode: "skip", Text: "跳过自动测试"})
		}
		line(c)
		title(c, "项目扩展")
		if button(c, "插件、Skill 与 MCP", false, h.busy) {
			h.panel = "extensions"
			if w.Extensions == nil && w.Ready {
				m.issue(h, link.Operation{Kind: "scan"})
			}
		}
		line(c)
		title(c, "设备连接")
		muted(c, h.client.Endpoint)
		muted(c, "完整工作台 · 共享主机的当前项目和会话。断开后需重新配对。")
		if button(c, "断开连接", false, h.busy) {
			m.remove(h)
		}
	})
}

func (m *Model) edit(c *ui.Context, h *host) {
	w, p := h.view.Work, h.editor
	if glyph(c, back, "返回设置", false, false) {
		h.panel = ""
		return
	}
	title(c, "配置成员")
	field(c, "显示名称", &p.Name)
	muted(c, "主机已有连接或内置供应商")
	old := h.source
	var ids, names []string
	for _, a := range w.Members {
		if a.ID != "fake" && (!a.Disabled || a.ID == p.ID) {
			ids = append(ids, a.ID)
			names = append(names, fmt.Sprintf("%d  %s · %s", len(ids), a.Name, a.Source))
		}
	}
	for _, a := range w.Presets {
		ids = append(ids, "preset:"+a.ID)
		names = append(names, "内置 · "+a.Name)
	}
	pick(c, &h.source, ids, names, "选择供应商或成员连接")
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
	if p.Locked {
		muted(c, "部分配置已脱敏或较长，请在主机编辑。")
	}
	if !p.CLI {
		muted(c, "密钥由主机环境提供。开启编辑后仅可修改明确引用的文件。")
		ui.Checkbox(c, &p.Edit, "允许模型编辑引用文件")
		ui.Checkbox(c, &p.NoStream, "关闭流式回复")
	}
	field(c, "模型 ID", &p.Model)
	field(c, "角色", &p.Role)
	field(c, "专长", &p.Specialty)
	field(c, "沟通风格", &p.Personality)
	field(c, "技能 · 逗号分隔", &p.Skills)
	muted(c, "系统提示词")
	ui.TextArea(c, &p.Prompt).Height(135).Placeholder("任务边界、交付格式和工作偏好…")
	ui.Checkbox(c, &p.Disabled, "暂停使用此成员")
	stale := h.editVersion != w.Revision
	if stale {
		muted(c, "配置或任务已更新，请返回设置重新打开。")
	}
	if button(c, "保存成员", true, p.Locked || h.busy || stale || h.source == "" || strings.TrimSpace(p.Name) == "") {
		copy := *p
		h.confirm(link.Operation{Kind: "member", Revision: h.editVersion, Profile: &copy, Target: p.ID, Mode: h.source})
	}
	if p.ID != "" && button(c, "删除成员", false, h.busy || stale) {
		h.confirm(link.Operation{Kind: "delete", Target: p.ID, Revision: h.editVersion})
	}
}

func (m *Model) extensions(c *ui.Context, h *host) {
	w := h.view.Work
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		if glyph(c, back, "返回设置", false, false) {
			h.panel = ""
		}
		title(c, "项目扩展")
		ui.Box(c).Grow(1)
		if glyph(c, reload, "扫描项目扩展", false, h.busy || w.Calling) {
			m.issue(h, link.Operation{Kind: "scan"})
		}
	})
	if len(w.Extensions) == 0 {
		muted(c, "暂无可用的项目扩展。可在主机配置后重新扫描。")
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
				if button(c, "附加至个人会话", true, !w.Ready || w.InRoom) {
					f := h.formFor()
					f.attachment = e.ID
					f.mode = "ask"
					h.goTo(chat)
				}
				return
			}
			muted(c, e.Address)
			if button(c, "列出工具", false, !w.Ready || h.busy || w.Calling) {
				h.confirm(link.Operation{Kind: "list", Target: e.ID})
			}
			if w.Service != e.ID {
				return
			}
			if w.Calling && button(c, "停止工具", false, h.busy) {
				m.issue(h, link.Operation{Kind: "cancelTool"})
			}
			if len(w.Tools) > 0 {
				var ids []string
				for _, tool := range w.Tools {
					ids = append(ids, tool.Name)
				}
				pick(c, &h.tool, ids, ids, "选择工具")
				for _, tool := range w.Tools {
					if tool.Name == h.tool {
						muted(c, tool.Description)
						muted(c, tool.Schema)
						ui.TextArea(c, &h.args).Height(92).Placeholder("JSON 参数")
						if button(c, "调用工具", true, !w.Ready || h.busy || w.Calling) {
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
