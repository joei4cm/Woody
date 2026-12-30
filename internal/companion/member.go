package companion

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

// Keep Save and navigation reachable while a long prompt is being edited.
// Both panes edit the same draft even when rotation changes the layout.
func (m *Model) edit(c *ui.Context, h *host) {
	w, p := h.view.Work, h.editor
	tr := func(k string) string { return locale.T(c, k) }
	width, _ := viewport(c)
	split := width-m.sideWidth(width) >= 660
	stale := h.editVersion != w.Revision
	busy := stale || h.busy || h.outstanding != nil || !fullAccess(h) || !w.Ready
	warning := ""
	switch {
	case stale:
		warning = tr("配置或任务已更新，请返回设置重新打开。")
	case p.Locked:
		warning = tr("部分配置已脱敏或较长，请在主机编辑。")
	default:
		// Match editWorkMember's rune limits. Show errors from both panes.
		for _, f := range []struct {
			key, value string
			max        int
		}{
			{"显示名称", p.Name, 96}, {"模型 ID", p.Model, 128}, {"角色", p.Role, 150}, {"专长", p.Specialty, 300}, {"沟通风格", p.Personality, 300}, {"技能 · 逗号分隔", p.Skills, 400}, {"系统提示词", p.Prompt, 4000},
		} {
			if n := utf8.RuneCountInString(f.value); n > f.max {
				warning = fmt.Sprintf("%s · %d / %d", tr(f.key), n, f.max)
				break
			}
		}
	}
	if noMemberTools(h) {
		p.Edit = false
	}
	summary := func() {
		assets.ProviderMark(c, p.Source, p.CLI, 24)
		label := p.Model
		if label == "" {
			label = tr("未选择模型")
			if p.CLI {
				label = tr("跟随 CLI 默认值")
			}
		}
		ui.Text(c, label).FontSize(13).FontWeight(550).SingleLine().Basis(0).Grow(1).Tooltip(label)
		policy := p.ToolPolicy
		if policy == "ask" {
			policy = ""
		} else if policy == "" {
			policy = "unknown"
		}
		ui.Row(c).MaxWidthPercent(54).Children(func() { assets.MemberAccess(c, p.CLI, p.ACP, p.Edit, p.Disabled, policy) })
	}
	ui.Row(c).Padding(0, 12, 0, 4).AlignItems(ui.Center).Gap(6).Children(func() {
		if glyph(c, back, tr("返回设置"), false, false) {
			h.panel = ""
		}
		avatar(c, *p, 32)
		ui.Column(c).Basis(0).Grow(1).Children(func() {
			name := strings.TrimSpace(p.Name)
			if name == "" {
				name = tr("添加成员")
			}
			ui.Text(c, name).FontSize(assets.LabelSize(c, 15)).FontWeight(600).SingleLine()
			label := strings.TrimSpace(p.Role)
			if label == "" {
				label = tr("通用工程成员")
			}
			ui.Text(c, label).FontSize(12).TextColor(c.Theme().TextMuted).SingleLine()
		})
		if split && h.source != "" {
			ui.Row(c).Basis(0).Grow(1.3).AlignItems(ui.Center).Gap(9).Padding(0, 8).Children(summary)
		}
		if m.button(c, tr("保存成员"), true, busy || warning != "" || h.source == "" || strings.TrimSpace(p.Name) == "") {
			profile := *p
			h.confirm(link.Operation{Kind: "member", Revision: h.editVersion, Profile: &profile, Target: p.ID, Mode: h.source})
		}
	})
	if !split && h.source != "" {
		ui.Row(c).Padding(5, 14, 8, 14).AlignItems(ui.Center).Gap(8).Children(summary)
	}
	if warning != "" {
		ui.Column(c).Padding(4, 14).Children(func() { ui.Text(c, warning).FontSize(13).TextColor(c.Theme().Danger) })
	}
	connection := func() {
		if split {
			title(c, tr("接入"))
		}
		card(c, func() {
			field(c, tr("显示名称"), &p.Name)
			muted(c, tr("主机已有连接或内置供应商"))
			memberSource(c, h)
			field(c, tr("模型 ID"), &p.Model)
		})
		card(c, func() {
			if !p.CLI {
				muted(c, tr("密钥由主机环境提供。开启编辑后仅可修改明确引用的文件。"))
				if noMemberTools(h) {
					muted(c, tr("仅文本"))
				} else {
					memberSwitch(c, tr("允许模型编辑引用文件"), &p.Edit)
				}
				line(c)
				stream := !p.NoStream
				memberSwitch(c, tr("流式回复"), &stream)
				p.NoStream = !stream
				line(c)
			}
			memberSwitch(c, tr("暂停使用此成员"), &p.Disabled)
		})
		muted(c, tr("成员设置会同步到主机，多个项目可共用。"))
		if p.ID != "" && m.button(c, tr("删除成员"), false, busy) {
			h.confirm(link.Operation{Kind: "delete", Target: p.ID, Revision: h.editVersion})
		}
	}
	role := func() {
		if split {
			title(c, tr("角色与提示词"))
		}
		card(c, func() {
			field(c, tr("角色"), &p.Role)
			field(c, tr("专长"), &p.Specialty)
			field(c, tr("沟通风格"), &p.Personality)
			field(c, tr("技能 · 逗号分隔"), &p.Skills)
		})
		card(c, func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr("系统提示词")).FontSize(assets.LabelSize(c, 14)).FontWeight(550).Basis(0).Grow(1)
				muted(c, fmt.Sprintf("%d / 4000", utf8.RuneCountInString(p.Prompt)))
			})
			ui.TextArea(c, &p.Prompt).Label(tr("系统提示词")).Height(150).Placeholder(tr("任务边界、交付格式和工作偏好…"))
		})
	}
	if split {
		line(c)
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(func() { section(c, "member-access", connection) })
			ui.Box(c).Width(1).Background(c.Theme().Border)
			ui.Column(c).Grow(1).Basis(0).Children(func() { section(c, "member-role", role) })
		})
		return
	}
	ui.Row(c).Padding(0, 14).Gap(6).Children(func() {
		if choice(c, tr("接入"), !h.details) {
			h.details = false
		}
		if choice(c, tr("角色与提示词"), h.details) {
			h.details = !h.details
		}
	})
	if h.details {
		sectionBody(c, assets.Enter(c, ui.Scroll(c).Grow(1).Key("member-role")), 0, role)
	} else {
		sectionBody(c, assets.Enter(c, ui.Scroll(c).Grow(1).Key("member-access")), 0, connection)
	}
}

func memberSwitch(c *ui.Context, label string, on *bool) {
	t := c.Theme()
	row := ui.SwitchBase(c, on).MinHeight(48).AlignItems(ui.Center).Gap(10).Label(label)
	row.Children(func() {
		ui.Text(c, label).FontSize(assets.LabelSize(c, 14)).Basis(0).Grow(1)
		bg := t.TextMuted
		if *on {
			bg = t.Accent
		}
		assets.Feedback(c, ui.Row(c)).Size(36, 20).Radius(10).Padding(3).Background(bg).Children(func() {
			offset := float32(0)
			if *on {
				offset = 16
			}
			if !c.Preferences().ReduceMotion {
				offset = row.Animate("switch", offset, assets.FeedbackTime)
			}
			if c.Direction() == ui.RightToLeft {
				offset = -offset
			}
			ui.Box(c).Size(14, 14).Radius(7).Translate(offset, 0).Background(ui.RGB(255, 255, 255))
		})
	})
}

func memberSource(c *ui.Context, h *host) {
	w := h.view.Work
	p := h.editor
	old := h.source
	var opts []assets.SourceOption
	for _, a := range w.Members {
		if a.ID != "fake" && (!a.Disabled || a.ID == p.ID) {
			opts = append(opts, assets.SourceOption{ID: a.ID, Label: a.Name + " · " + a.Source, Provider: a.Source, CLI: a.CLI})
		}
	}
	for _, a := range w.Presets {
		opts = append(opts, assets.SourceOption{ID: "preset:" + a.ID, Label: locale.T(c, "内置 · ") + a.Name, Provider: a.ID})
	}
	hint := locale.T(c, "选择供应商或成员连接")
	if len(opts) > 0 {
		assets.SourceSelect(c, &h.source, opts, hint, 48)
	} else {
		muted(c, hint)
	}
	if old != h.source {
		selectMemberSource(h)
	}
}

func selectMemberSource(h *host) {
	p := h.editor
	p.Source = strings.TrimPrefix(h.source, "preset:")
	p.Model, p.ToolPolicy = "", ""
	p.CLI, p.ACP, p.Edit, p.NoStream = false, false, false, false
	for _, a := range h.view.Work.Members {
		if a.ID != h.source {
			continue
		}
		p.Source, p.Model, p.CLI, p.ACP, p.NoStream = a.Source, a.Model, a.CLI, a.ACP, a.NoStream
		if p.ACP {
			p.ToolPolicy = "ask"
			if p.ID == a.ID {
				p.ToolPolicy = a.ToolPolicy
			}
		}
		return
	}
}

func noMemberTools(h *host) bool {
	for _, a := range h.view.Work.Members {
		if a.ID == h.source && a.Model == h.editor.Model {
			return a.Controls.NoTools
		}
	}
	return false
}
