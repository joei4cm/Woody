package app

import (
	"errors"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"woody/internal/discover"
	"woody/internal/extensions/mux"
	"woody/internal/provider"
)

type gatewayEditor struct {
	transport, approval                  string
	showCompare                          bool
	advanced, details, palPane, accounts bool
	palQuery                             string
	settingsTab                          int
	routeEdit                            provider.Route
	outputLimit, priceIn, priceOut       string
	cliPath, cliModel, cliArgs, effort   string
	saveFailed                           bool
	expandedSlots                        bool
}

func (m *Model) loadRoute(a provider.ConfiguredAgent) {
	m.advanced = false
	m.details = false
	m.expandedSlots = false
	m.showCompare = false
	m.routeFocus = "LLM"
	m.transport, m.approval = a.Transport, a.Approval
	m.routeEdit = a.Route
	m.cliPath, m.cliModel, m.cliArgs, m.effort = a.CLIPath, a.CLIModel, a.CLIArgs, a.Effort
	m.outputLimit, m.priceIn, m.priceOut = "", "", ""
	if a.Route.MaxOutput > 0 {
		m.outputLimit = strconv.Itoa(a.Route.MaxOutput)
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
		if _, ok := discover.ACP(a.ExecCLI); ok {
			if m.approval != "" && m.approval != "scope" && m.approval != "deny" {
				return a, errors.New("请检查接入设置")
			}
			a.Approval = m.approval
		} else if m.transport != "" {
			if !paneCLI(a.ExecCLI) || a.CLIArgs != "" {
				return a, errors.New("请检查接入设置")
			}
			if _, err := mux.Resolve(m.transport); err != nil {
				return a, err
			}
			a.Transport = m.transport
		}
		if !m.controls(a, a.ExecCLI).Supports(a.Effort) {
			return a, errors.New("请检查接入设置")
		}
		if a.ExecCLI == "" {
			return a, errors.New("请选择本机 CLI")
		}

		if a.CLIPath != "" && !filepath.IsAbs(a.CLIPath) {
			return a, errors.New("自定义 CLI 需要绝对路径")
		}
		if _, ok := discover.ACP(a.ExecCLI); ok && a.CLIArgs != "" {
			return a, errors.New("ACP 使用固定启动参数")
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
	a.Route.MaxOutput = 0
	a.Route.Context = 0
	if m.outputLimit != "" {
		n, err := strconv.Atoi(m.outputLimit)
		if err != nil || n <= 0 {
			return a, errors.New("长度应为正整数")
		}
		a.Route.MaxOutput = n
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
		caps := m.controls(a, "")
		if a.Route.Edit && caps.NoTools || !caps.Supports(a.Route.Reasoning) {
			return a, errors.New("请检查接入设置")
		}
		a.Route.Context = m.modelLimit(a)
		return a, a.Connection().Validate()
	}
	return a, nil
}

func (m *Model) preset(id string) {
	m.editProvider = id
	m.editModel = ""
	m.outputLimit, m.priceIn, m.priceOut = "", "", ""
	delete(m.route, "LLM")
	m.routeEdit = provider.Route{}
	m.checkResult = ""
	m.editExecKind = "provider"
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
	if id == "codex" && a.Route.Window > 0 {
		args = append(args, "-c", fmt.Sprintf("model_context_window=%d", a.Route.Window))
	}
	if a.Effort != "" {
		switch id {
		case "codex":
			args = append(args, "-c", fmt.Sprintf("model_reasoning_effort=%q", a.Effort))
		case "pi":
			args = append(args, "--thinking", a.Effort)
		case "claude":
			args = append(args, "--effort", a.Effort)
		}
	}
	return args
}

func paneCLI(id string) bool { return id == "codex" || id == "claude" || id == "pi" }
