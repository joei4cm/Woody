package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/agent"
	"woody/internal/app/assets"
	"woody/internal/discover"
	"woody/internal/locale"
	"woody/internal/modelopts"
	"woody/internal/provider"
	"woody/internal/runner"
)

type personalCLI struct {
	agent.Agent
	prompt string
}

func (a *personalCLI) SubprocessRun() bool {
	sub, ok := a.Agent.(agent.SubprocessAgent)
	return ok && sub.SubprocessRun()
}
func (a *personalCLI) Run(ctx context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	req.Role = a.prompt
	return a.Agent.Run(ctx, req, emit)
}

func (m *Model) local(id string) (discover.Agent, bool) {
	for _, a := range m.agents {
		if a.ID == id {
			return a, true
		}
	}
	return discover.Agent{}, false
}
func (m *Model) selection() (provider.ConfiguredAgent, string) {
	return m.binding(m.selectedID)
}
func (m *Model) binding(id string) (provider.ConfiguredAgent, string) {
	for _, a := range m.own {
		if "provider:"+a.ID == id {
			if a.ExecKind == "cli" {
				if a.Transport != "" {
					a.Route.Edit = true
				}
				if !m.controls(a, a.ExecCLI).Supports(a.Effort) {
					a.Effort = ""
				}
				return a, a.ExecCLI
			}
			caps := m.controls(a, "")
			if !caps.Supports(a.Route.Reasoning) {
				a.Route.Reasoning = ""
			}
			if caps.NoTools {
				a.Route.Edit = false
			}
			a.Route.Context = m.modelLimit(a)
			return a, ""
		}
	}
	return provider.ConfiguredAgent{}, id
}

func (m *Model) connectionKey() string {
	if m.editExecKind == "cli" {
		return fmt.Sprintf("cli/%q", []string{m.editExecCLI, m.cliPath, m.cliModel, m.transport, m.cliArgs})
	}
	return fmt.Sprintf("%q/%q/%#v/%v", m.editProvider, m.editModel, m.routeEdit, m.outputLimit)
}

// A syntactically valid configuration is not a successful model call.
func (m *Model) verifiedEndpoint() bool {
	return m.editExecKind != "cli" && m.checkOK && !m.checking && m.checkResult != "" && m.checkedSource == m.connectionKey()
}
func (m *Model) connectionPanel(c *ui.Context, p paint) {
	label := locale.T(c, "检查连接")
	hint := locale.T(c, "向 所选端点发送一条简短请求，可能计费。不会发送仓库内容。")
	if m.editExecKind == "cli" {
		hint = locale.T(c, "仅检查本机命令与登录状态，不发起模型调用。")
		if _, acp := discover.ACP(m.editExecCLI); acp {
			hint = locale.T(c, "创建临时 ACP 会话读取模型能力，不发送消息。")
		}
	}
	if m.checking {
		label = locale.T(c, "检查中…")
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		m.actionButton(c, p, label, iconScan, false, m.checking, m.checkConnection)
		ui.Text(c, hint).Basis(0).Grow(1).FontSize(11.5).TextColor(p.ink2)
	})
	if !m.checking && m.checkedSource == m.connectionKey() && m.checkResult != "" {
		col := p.amber
		if m.checkOK {
			col = p.green
		}
		ic := iconUnverified
		if m.checkOK {
			ic = iconReady
		}
		assets.Enter(c, ui.Row(c)).Gap(6).AlignItems(ui.Center).Children(func() {
			assets.Inline(c, ic).TextColor(col)
			ui.Text(c, agentNotice(c, m.checkResult)).Basis(0).Grow(1).FontSize(12).TextColor(col)
		})
	}
}
func (m *Model) checkConnection() {
	if m.checking {
		return
	}
	key, cli, model := m.connectionKey(), m.editExecKind == "cli", m.editModel
	id := m.editExecCLI
	cfg, configErr := m.editorConfig()
	m.checking = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var found []discover.Agent
		var profiles map[string]modelopts.Controls
		msg := "请先绑定模型"
		ok := false
		if configErr != nil {
			msg = configErr.Error()
		} else if args, acp := discover.ACP(id); cli && acp {
			bin := cfg.CLIPath
			if bin == "" {
				bin = id
			}
			probe := runner.ACP{Binary: bin, Args: args, Model: cfg.CLIModel}
			levels, err := probe.Inspect(ctx)
			ok = err == nil
			if ok {
				profiles = map[string]modelopts.Controls{cfg.CLIModel: {Efforts: modelopts.Efforts(levels)}}
			}
			msg = "请检查 CLI 登录与版本"
			if ok {
				msg = "ACP v1 · 连接正常，登录状态未验证"
			}
		} else if cli && cfg.CLIPath != "" {
			_, err := cliLocation(cfg, discover.Agent{})
			ok = err == nil
			msg = "路径可执行 · 登录状态待验证"
			if err != nil {
				msg = "找不到可执行文件"
			}
		} else if cli {
			found = discover.Discover(ctx)
			msg = "请选择本机 CLI"
			for _, a := range found {
				if a.ID == id {
					ok = a.Status == discover.Ready
					msg = a.Name + " · " + map[discover.Status]string{discover.Ready: "已登录", discover.Missing: "未安装", discover.InstalledUnverified: "已安装，登录状态未验证", discover.NotLoggedIn: "未登录 · " + a.LoginHint}[a.Status]
				}
			}
		} else if model != "" {
			resp, err := provider.Generate(ctx, cfg, "", "Reply only OK.", false, nil)
			if err != nil {
				msg = err.Error()
			} else {
				msg = fmt.Sprintf("%s · 连接成功 · %d ms", model, resp.DurationMs)
				ok = true
			}
		}
		m.mu.Lock()
		if profiles != nil {
			m.rememberProfiles(cfg, id, profiles)
			if m.connectionKey() == key && !m.controls(cfg, id).Supports(m.effort) {
				m.effort = ""
			}
		}
		if found != nil {
			m.agents = found
		}
		m.checkedSource, m.checkResult, m.checkOK, m.checking = key, msg, ok, false
		m.mu.Unlock()
		m.poke()
	}()
}

// Member preferences travel through the same path for planning, code edits
// and review. Never include the endpoint, login state or provider credentials.
func memberPrompt(cfg provider.ConfiguredAgent) string {
	var lines []string
	for _, field := range []struct{ label, text string }{
		{"角色", cfg.Role}, {"专长", cfg.Specialty}, {"技能", strings.Join(cfg.Skills, "、")}, {"表达风格", cfg.Personality}, {"项目要求", cfg.SystemPrompt},
	} {
		if text := strings.TrimSpace(field.text); text != "" {
			lines = append(lines, field.label+" · "+text)
		}
	}
	return strings.Join(lines, "\n")
}
