package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/discover"
	"woody/internal/locale"
	"woody/internal/provider"
)

// The local checks do not make a network request. A draft can be saved
// without a usable connection, but it cannot become the active chat agent.
func (m *Model) connectionProblem(a provider.ConfiguredAgent, err error) string {
	if err != nil {
		return err.Error()
	}
	if a.ExecKind != "cli" {
		if err := a.Ready(); err != nil {
			return err.Error()
		}
		return ""
	}
	local, _ := m.local(a.ExecCLI)
	if _, err := cliLocation(a, local); err != nil {
		if a.CLIPath != "" {
			return "找不到可执行文件"
		}
		if local.Status == discover.Missing || local.Status == discover.NotLoggedIn {
			return statusLabel(local.Status)
		}
		return "CLI 未就绪"
	}
	if (m.settingsFromResearch || m.repoPath == "") && !discover.Readable(a.ExecCLI) {
		return "此 CLI 暂无只读适配，请选择 Claude、Codex、Pi 或已配置的文本模型"
	}
	return ""
}

func (m *Model) chatSetupProblem() string {
	if m.editDisabled {
		return "已停用"
	}
	if strings.TrimSpace(m.editName) == "" {
		return "请填写成员名称"
	}
	return m.connectionProblem(m.editorConfig())
}

func agentNotice(c *ui.Context, s string) string {
	if key, ok := strings.CutPrefix(s, "缺少环境变量 "); ok {
		return fmt.Sprintf(locale.T(c, "缺少环境变量 %s"), key)
	}
	if name, ok := strings.CutPrefix(s, "已保存到本机 · "); ok {
		return locale.T(c, "已保存到本机 · ") + name
	}
	if model, ms, ok := strings.Cut(s, " · 连接成功 · "); ok {
		if n, err := strconv.Atoi(strings.TrimSuffix(ms, " ms")); err == nil {
			return fmt.Sprintf(locale.T(c, "%s · 连接成功 · %d ms"), model, n)
		}
	}
	return locale.T(c, s)
}

func (m *Model) agentIdentity(c *ui.Context, p paint) {
	name := strings.TrimSpace(m.editName)
	if name == "" {
		name = locale.T(c, "新成员")
	}
	role := strings.TrimSpace(m.editRole)
	if role == "" {
		role = locale.T(c, "通用工程成员")
	}
	cli := m.editExecKind == "cli"
	_, acp := discover.ACP(m.editExecCLI)
	ui.Row(c).AlignItems(ui.Center).Gap(11).Padding(12, 14).Radius(11).Background(p.canvas.Mix(p.brand, .048)).Children(func() {
		m.avatarBadge(c, p, m.editAvatarID, m.editingID, 38, avatarInitial(name), p.brand)
		ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(17).FontWeight(600).SingleLine().Tooltip(name)
			ui.Text(c, role).FontSize(12).TextColor(p.ink2).SingleLine().Tooltip(role)
		})
		ui.Row(c).MaxWidthPercent(49).Children(func() {
			assets.MemberAccess(c, cli, acp, m.routeEdit.Edit, m.editDisabled, m.approval)
		})

	})
}

// Keep the local validation result next to the action that makes a probe.
// A remote response is only attributed to the exact connection it tested.
func (m *Model) probeRow(c *ui.Context, p paint, a provider.ConfiguredAgent, err error) {
	issue := m.connectionProblem(a, err)
	source := a.Connection().Base
	if a.ExecKind == "cli" {
		local, _ := m.local(a.ExecCLI)
		source = a.CLIPath
		if source == "" {
			source = local.BinaryPath
		}
		if source == "" {
			source = locale.T(c, "自动查找 PATH 中的程序")
		}
	} else if a.Connection().Validate() != nil {
		source = ""
	}
	ui.Column(c).Padding(10, 12).Gap(6).Radius(9).Background(p.subtle).Children(func() {
		if m.checking || m.checkedSource != m.connectionKey() || m.checkResult == "" || issue != "" {
			color, icon := p.ink2, iconUnverified
			status := locale.T(c, "已配置") + " · " + locale.T(c, "未验证")
			if issue != "" {
				status, color, icon = agentNotice(c, issue), p.amber, iconKey
			}
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				assets.Inline(c, icon).TextColor(color)
				ui.Text(c, status).SingleLine().Tooltip(status).TextColor(color).FontSize(12).Basis(0).Grow(1)
				if a.ExecKind != "cli" {
					ui.Text(c, a.Connection().Protocol).FontSize(12).TextColor(p.ink2)
				}
			})
		}
		if source != "" {
			ui.Text(c, source).Tooltip(source).SingleLine().FontSize(12).TextColor(p.ink2).Selectable()
		}
		m.connectionPanel(c, p)
	})
}

func (m *Model) saveAndChat() {
	if !m.canSwitchRepo() || m.chatSetupProblem() != "" {
		return
	}
	m.SaveProvider()
	if m.editingID == "" || m.saveFailed {
		return
	}
	id := "provider:" + m.editingID
	if n := m.research.current; (m.settingsFromResearch || m.repoPath == "") && n != nil {
		n.selectSpeaker(id)
		n.focus = true
		m.page = pageResearch
		return
	}
	m.SelectAgent(id)
	m.page = pageDM
}
