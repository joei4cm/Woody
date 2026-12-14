package app

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/agent"
	"woody/internal/discover"
	"woody/internal/provider"
)

type personalCLI struct {
	agent.Agent
	prompt string
}

func (*personalCLI) SubprocessRun() bool { return true }
func (a *personalCLI) Run(ctx context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	req.SystemPrompt = a.prompt + "\n" + req.SystemPrompt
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
	for _, a := range m.own {
		if "provider:"+a.ID == m.selectedID {
			if a.ExecKind == "cli" {
				return a, a.ExecCLI
			}
			return a, ""
		}
	}
	return provider.ConfiguredAgent{}, m.selectedID
}

func (m *Model) connectionKey() string {
	if m.editExecKind == "cli" {
		return "cli/" + m.editExecCLI
	}
	return m.editProvider + "/" + m.editModel
}
func (m *Model) connectionPanel(c *ui.Context, p paint) {
	label := "检查连接"
	hint := "向 Anthropic 兼容端点发送一条简短请求，可能计费。不会发送仓库内容。"
	if m.editExecKind == "cli" {
		hint = "仅检查本机命令与登录状态，不发起模型调用。"
	}
	if m.checking {
		label = "检查中…"
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		m.actionButton(c, p, label, iconScan, false, m.checking, m.checkConnection)
		ui.Text(c, hint).Grow(1).FontSize(11.5).TextColor(p.ink2)
	})
	if !m.checking && m.checkedSource == m.connectionKey() && m.checkResult != "" {
		col := p.amber
		if m.checkOK {
			col = p.green
		}
		ui.Text(c, m.checkResult).FontSize(12).TextColor(col)
	}
}
func (m *Model) checkConnection() {
	if m.checking {
		return
	}
	key, cli, model := m.connectionKey(), m.editExecKind == "cli", m.editModel
	id := m.editExecCLI
	m.checking = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var found []discover.Agent
		msg := "请先绑定模型"
		ok := false
		if cli {
			found = discover.Discover(ctx)
			msg = "请选择本机 CLI"
			for _, a := range found {
				if a.ID == id {
					ok = a.Status == discover.Ready
					msg = a.Name + " · " + map[discover.Status]string{discover.Ready: "已登录", discover.Missing: "未安装", discover.InstalledUnverified: "已安装，登录状态未验证", discover.NotLoggedIn: "未登录 · " + a.LoginHint}[a.Status]
				}
			}
		} else if model != "" {
			resp, err := provider.Complete(ctx, model, "", "Reply only OK.")
			if err != nil {
				msg = err.Error()
			} else {
				msg = fmt.Sprintf("%s · 连接成功 · %d ms", model, resp.DurationMs)
				ok = true
			}
		}
		m.mu.Lock()
		if cli {
			m.agents = found
		}
		m.checkedSource, m.checkResult, m.checkOK, m.checking = key, msg, ok, false
		m.mu.Unlock()
		m.poke()
	}()
}
