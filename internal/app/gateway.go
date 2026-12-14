package app

import (
	"errors"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/discover"
	"woody/internal/provider"
)

type gatewayEditor struct {
	settingsTab                                  int
	routeEdit                                    provider.Route
	outputLimit, contextLimit, priceIn, priceOut string
	cliPath, cliModel, cliArgs, effort           string
	saveFailed                                   bool
	expandedSlots                                bool
}

func (m *Model) loadRoute(a provider.ConfiguredAgent) {
	m.routeEdit = a.Route
	m.cliPath, m.cliModel, m.cliArgs, m.effort = a.CLIPath, a.CLIModel, a.CLIArgs, a.Effort
	m.outputLimit, m.contextLimit, m.priceIn, m.priceOut = "", "", "", ""
	if a.Route.MaxOutput > 0 {
		m.outputLimit = strconv.Itoa(a.Route.MaxOutput)
	}
	if a.Route.Context > 0 {
		m.contextLimit = strconv.Itoa(a.Route.Context)
	}
	if a.Route.InputRate != 0 {
		m.priceIn = fmt.Sprint(a.Route.InputRate)
	}
	if a.Route.OutputRate != 0 {
		m.priceOut = fmt.Sprint(a.Route.OutputRate)
	}
	m.saveNotice, m.checkResult = "", ""
	m.route = map[string]string{}
}

func (m *Model) editorConfig() (provider.ConfiguredAgent, error) {
	a := provider.ConfiguredAgent{ModelID: strings.TrimSpace(m.editModel), ProviderID: m.editProvider, Route: m.routeEdit, ExecKind: m.editExecKind, ExecCLI: m.editExecCLI, CLIPath: strings.TrimSpace(m.cliPath), CLIModel: strings.TrimSpace(m.cliModel), CLIArgs: strings.TrimSpace(m.cliArgs), Effort: m.effort}
	if a.ExecKind == "cli" {
		a.Route = provider.Route{}
		if a.ExecCLI == "" {
			return a, errors.New("请选择本机 CLI")
		}

		if a.CLIPath != "" && !filepath.IsAbs(a.CLIPath) {
			return a, errors.New("自定义 CLI 需要绝对路径")
		}
		opts := strings.ToLower(a.CLIArgs)
		if scrub(a.CLIArgs) != a.CLIArgs || strings.Contains(opts, "sk-") || strings.Contains(opts, "token") || strings.Contains(opts, "api-key") || strings.Contains(opts, "api_key") || strings.Contains(opts, "password") || strings.Contains(opts, "secret") {
			return a, errors.New("请通过 CLI 原生登录，不要将凭据写入参数")
		}
		return a, nil
	}
	a.CLIPath, a.CLIModel, a.CLIArgs, a.Effort = "", "", "", ""
	a.Route.KeyEnv = strings.TrimSpace(a.Route.KeyEnv)
	a.Route.Base = strings.TrimRight(strings.TrimSpace(a.Route.Base), "/")
	for v, field := range map[*int]string{&a.Route.MaxOutput: m.outputLimit, &a.Route.Context: m.contextLimit} {
		*v = 0
		if field != "" {
			n, err := strconv.Atoi(field)
			if err != nil || n <= 0 {
				return a, errors.New("长度应为正整数")
			}
			*v = n
		}
	}
	for v, field := range map[*float64]string{&a.Route.InputRate: m.priceIn, &a.Route.OutputRate: m.priceOut} {
		*v = 0
		if field != "" {
			n, err := strconv.ParseFloat(field, 64)
			if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
				return a, errors.New("请填写非负数字单价")
			}
			*v = n
		}
	}
	if a.ModelID != "" || a.Route.KeyEnv != "" || a.Route.Base != "" {
		return a, a.Connection().Validate()
	}
	return a, nil
}

func (m *Model) preset(id string) {
	m.editProvider = id
	m.editModel = ""
	m.outputLimit, m.contextLimit, m.priceIn, m.priceOut = "", "", "", ""
	delete(m.route, "LLM")
	m.routeEdit = provider.Route{}
	m.checkResult = ""
	m.editExecKind = "provider"
}
func (m *Model) gateway(c *ui.Context, p paint) {
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		m.execKindChip(c, p, "provider", "模型 API")
		m.execKindChip(c, p, "cli", "本机 CLI")
		ui.Box(c).Grow(1)
		if m.editExecKind == "cli" {
			m.actionButton(c, p, "重新扫描", iconScan, false, m.scanning, m.ScanAgents)
		}
	})
	field := func(label string, v *string, hint string) {
		ui.Column(c).Basis(0).Grow(1).Gap(5).Children(func() {
			ui.Text(c, label).FontSize(12).Bold()
			singleInput(c, v, m.currentDensity(), p).Placeholder(hint)
		})
	}
	if m.editExecKind == "cli" {
		ui.Row(c).Gap(6).Wrap().Children(func() {
			for _, known := range discover.Known() {
				m.dispatchChip(c, p, known.Name, m.editExecCLI == known.ID, func() {
					if m.editExecCLI != known.ID {
						m.cliPath, m.cliArgs, m.cliModel, m.effort = "", "", "", ""
					}
					m.editExecCLI = known.ID
				})
			}
		})
		path := "自动查找 PATH 中的程序"
		if local, ok := m.local(m.editExecCLI); ok && local.BinaryPath != "" {
			path = local.BinaryPath
		}
		ui.Row(c).Children(func() { field("程序路径 · 选填", &m.cliPath, path) })
		ui.Row(c).Gap(10).Children(func() {
			field("模型 · 选填", &m.cliModel, "使用 CLI 默认模型")
			field("执行附加参数", &m.cliArgs, "按空白分隔，不解析 Shell")
		})
		if m.editExecCLI == "codex" || m.editExecCLI == "claude" {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "推理强度").FontSize(12)
				for _, e := range []string{"", "low", "medium", "high"} {
					label := e
					if label == "" {
						label = "跟随 CLI"
					}
					m.dispatchChip(c, p, label, m.effort == e, func() { m.effort = e })
				}
			})
		}
		ui.Text(c, "只使用可信程序。附加参数仅在确认写入后传递，可能改变 CLI 权限。请在终端完成登录。").FontSize(12).TextColor(p.amber)
	} else {
		ui.Row(c).Gap(6).Wrap().Children(func() {
			for _, entry := range []struct{ id, title string }{{"anthropic", "Anthropic"}, {"openai", "OpenAI"}, {"google", "Gemini"}, {"deepseek", "DeepSeek"}, {"openrouter", "OpenRouter"}, {"ollama", "Ollama"}, {"lmstudio", "LM Studio"}, {"custom", "自定义"}} {
				m.dispatchChip(c, p, entry.title, entry.id == m.editProvider || m.editProvider == "" && entry.id == "anthropic", func() {
					if entry.id != m.editProvider {
						m.preset(entry.id)
					}
				})
			}
		})
		preset := provider.Preset(m.editProvider)
		protocol := m.routeEdit.Protocol
		if protocol == "" {
			protocol = preset.Protocol
		}
		ui.Row(c).Gap(6).Wrap().Children(func() {
			for _, entry := range []struct{ id, title string }{{provider.Messages, "Messages"}, {provider.Responses, "Responses"}, {provider.Chat, "Chat Completions"}, {provider.Gemini, "Gemini 原生"}} {
				m.dispatchChip(c, p, entry.title, protocol == entry.id, func() { m.routeEdit.Protocol = entry.id })
			}
		})
		ui.Row(c).Gap(12).Children(func() {
			field("模型 ID", &m.editModel, "选择目录或直接填写")
			key := preset.KeyEnv
			if m.routeEdit.Base != "" || key == "" {
				key = "仅本机地址可留空"
			}
			field("密钥环境变量名", &m.routeEdit.KeyEnv, key)
		})
		ui.Row(c).Children(func() {
			base := preset.Base
			if base == "" {
				base = "https://example.org/v1"
			}
			field("接口地址 · 包含版本路径", &m.routeEdit.Base, base)
		})
		ui.Row(c).Gap(10).Children(func() {
			field("上下文预算", &m.contextLimit, "32768")
			field("输出上限", &m.outputLimit, "4096")
			field("输入单价", &m.priceIn, "选填")
			field("输出单价", &m.priceOut, "选填")
		})
		ui.Text(c, "预算按输入字符预检，单价为每百万 tokens 的美元数。仅保存变量名，请勿粘贴密钥。").FontSize(12).TextColor(p.ink2)
		ui.Row(c).Gap(8).Children(func() {
			m.dispatchChip(c, p, "流式回复", !m.routeEdit.NoStream, func() { m.routeEdit.NoStream = !m.routeEdit.NoStream })
			m.dispatchChip(c, p, "允许文件工具", m.routeEdit.Edit, func() { m.routeEdit.Edit = !m.routeEdit.Edit })
		})
		if m.routeEdit.Edit {
			ui.Text(c, "确认执行后允许模型在指定的现有文本文件内做精确替换。询问、规划和群聊始终只读。").FontSize(12).TextColor(p.amber)
		}
		cfg, err := m.editorConfig()
		if err == nil {
			err = cfg.Ready()
		}
		if err != nil {
			ui.Text(c, err.Error()).FontSize(12).TextColor(p.amber)
		} else {
			ui.Text(c, "配置就绪 · "+cfg.ProviderID+" / "+cfg.ModelID).FontSize(12).TextColor(p.green).SingleLine()
		}
	}
	m.connectionPanel(c, p)
}
func cliLocation(a provider.ConfiguredAgent, local discover.Agent) (string, error) {
	if a.CLIPath != "" {
		if !filepath.IsAbs(a.CLIPath) {
			return "", errors.New("CLI 需要绝对路径")
		}
		return exec.LookPath(a.CLIPath)
	}
	if !selectable(local.Status) {
		return "", errors.New("CLI 未就绪")
	}
	if local.BinaryPath != "" {
		return local.BinaryPath, nil
	}
	return local.ID, nil
}
func cliOptions(id string, a provider.ConfiguredAgent) []string {
	var args []string
	if a.CLIModel != "" {
		args = append(args, "--model", a.CLIModel)
	}
	if a.Effort != "" {
		switch id {
		case "codex":
			args = append(args, "-c", fmt.Sprintf("model_reasoning_effort=%q", a.Effort))
		case "claude":
			args = append(args, "--effort", a.Effort)
		}
	}
	return args
}
