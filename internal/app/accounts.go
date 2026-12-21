package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/discover"
	"woody/internal/locale"
)

// Account providers delegate sign-in and entitlement checks to the user's CLI.
// A discovered executable does not establish that a subscription is active.
var accounts = []struct{ brand, name, program, login string }{
	{"openai", "OpenAI · ChatGPT", "codex", "codex login"},
	{"anthropic", "Anthropic · Claude", "claude", "claude auth login"},
	{"agy", "Antigravity", "agy", "agy"},
	{"antigravity", "Google · Antigravity", "antigravity", "antigravity acp --process-per-session"},
	{"grok", "xAI · Grok Build", "grok", "grok agent stdio"},
	{"codex", "Codex · ACP", "codex-acp", "codex-acp"},
	{"claude", "Claude Code · ACP", "claude-agent-acp", "claude-agent-acp"},
	{"opencode", "OpenCode", "opencode", "opencode acp"},
	{"kimi", "Kimi Code", "kimi", "kimi acp"},
	{"minimax", "MiniMax Code", "mcode", "mcode acp"},
	{"minimax", "MiniMax Code · ACP", "code-acp", "code-acp acp"},
	{"google", "Gemini CLI", "gemini", "gemini --acp"},
	{"pi", "Pi", "pi", "pi"},
}

func (m *Model) useAccount(id string) {
	if id != m.editExecCLI || m.editExecKind != "cli" {
		m.transport, m.approval = "", ""
		m.cliPath, m.cliArgs, m.cliModel, m.effort = "", "", "", ""
	}
	if m.editingID == "" && m.editName == "" {
		for _, a := range discover.Known() {
			if a.ID == id {
				m.editName = a.Name
				break
			}
		}
	}
	m.editExecKind, m.editExecCLI = "cli", id
	a, ok := m.local(id)
	m.settingsTab, m.advanced = 1, !ok || a.Status == discover.Missing
	m.checkResult, m.saveNotice = "", ""
}

func (m *Model) accountPane(c *ui.Context, p paint) {
	ui.Scroll(c).Grow(1).Children(func() {
		assets.Enter(c, ui.Column(c)).Gap(7).Padding(14, 12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, locale.T(c, "订阅")).FontSize(14).Bold().Grow(1)
				if glyph(c, p, iconScan, locale.T(c, "重新扫描"), locale.T(c, "重新扫描本机 CLI"), false, m.scanning, true) {
					m.ScanAgents()
				}
			})
			ui.Text(c, locale.T(c, "在终端登录，订阅权限与费用由 CLI 决定。")).FontSize(12).LineHeight(1.4).TextColor(p.ink2)
			for _, item := range accounts {
				active := m.editExecKind == "cli" && item.program == m.editExecCLI
				a, ok := m.local(item.program)
				row := assets.Control(c).Gap(9).Padding(8).Radius(7).AlignItems(ui.Center).Label(item.name).Tooltip(item.login)
				if active {
					row.Background(p.active)
				} else if row.Hovered() {
					row.Background(p.hover)
				}
				row.Children(func() {
					assets.ProviderMark(c, item.brand, true, 30)
					ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
						ui.Text(c, item.name).SingleLine().FontSize(13).FontWeight(550)
						p.fonts.Monospace(ui.Text(c, item.login)).SingleLine().FontSize(11).TextColor(p.ink2).Tooltip(item.login)
					})
					if ok {
						statusBadge(c, p, a.Status)
					}
					if active {
						assets.Inline(c, iconReady).TextColor(p.brand)
					} else {
						assets.Inline(c, iconForward).TextColor(p.ink3)
					}
				})
				if row.Clicked() {
					m.useAccount(item.program)
					m.compactCatalog = false
				}
			}
		})
	})
}

func (m *Model) cliInfo(c *ui.Context, p paint) {
	args, acp := discover.ACP(m.editExecCLI)
	if !acp {
		return
	}
	name := strings.Join(append([]string{m.editExecCLI}, args...), " ")
	ui.Column(c).Gap(4).Padding(10, 12).Radius(8).Background(p.subtle).Children(func() {
		p.fonts.Monospace(ui.Text(c, name)).FontSize(12).SingleLine().Selectable()
		ui.Text(c, locale.T(c, "在终端登录，订阅权限与费用由 CLI 决定。")).FontSize(12).TextColor(p.ink2)
	})
}

func (m *Model) newCLI(a discover.Agent) bool {
	if !discover.Readable(a.ID) || a.Status == discover.Missing {
		return false
	}
	for _, saved := range m.own {
		if saved.ExecKind == "cli" && saved.ExecCLI == a.ID {
			return false
		}
	}
	return true
}
func (m *Model) offerCLI(c *ui.Context, p paint, a discover.Agent) {
	if !m.newCLI(a) {
		return
	}
	label := locale.T(c, "添加为成员")
	if glyph(c, p, iconPlus, label+" · "+a.Name, label+" · "+a.BinaryPath, false, !m.canSwitchRepo(), true) {
		m.NewProvider()
		m.useAccount(a.ID)
		m.editName = a.Name
		m.cliPath = a.BinaryPath
		m.page = pageProvider
		m.accounts = true
		m.saveNotice = "保存后添加为成员"
	}
}
