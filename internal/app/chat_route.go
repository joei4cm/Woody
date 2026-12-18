package app

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"woody/internal/discover"
	"woody/internal/link"
	"woody/internal/provider"
)

var errChatSource = errors.New("接入已变更，请重新选择")

// Resolve an opaque selection on the host. Keep the speaking member's
// identity and instructions. Never borrow another member's tools or prompt.
func (m *Model) chatSource(id string) (provider.ConfiguredAgent, string, error) {
	a, cli := m.selection()
	if a.Disabled || m.selectedID == "" || strings.HasPrefix(m.selectedID, "provider:") && a.ID == "" {
		return a, cli, errChatSource
	}
	if id == "" {
		return a, cli, nil
	}
	var source provider.ConfiguredAgent
	var program string
	if key, ok := strings.CutPrefix(id, "preset:"); ok {
		if key == "" || provider.Preset(key).Base == "" {
			return a, cli, errChatSource
		}
		source.ProviderID = key
	} else {
		source, program = m.binding(id)
		if source.Disabled || program == "" && source.ID == "" {
			return a, cli, errChatSource
		}
		if program != "" {
			local, _ := m.local(program)
			if _, err := cliLocation(source, local); err != nil || !discover.Readable(program) {
				return a, cli, errChatSource
			}
		}
	}
	a.ProviderID, a.ModelID, a.Route = source.ProviderID, source.ModelID, source.Route
	a.Route.Edit = false
	a.ExecKind, a.ExecCLI, a.CLIPath, a.CLIModel, a.Effort = source.ExecKind, program, source.CLIPath, source.CLIModel, source.Effort
	a.CLIArgs = ""
	a.Transport = source.Transport
	return a, program, nil
}

func modelSource(a provider.ConfiguredAgent, cli string) string {
	if cli != "" {
		return cli + "/" + a.CLIPath + "/" + a.Transport
	}
	r := a.Connection()
	return fmt.Sprintf("%s/%s/%s/%s", a.ProviderID, r.Protocol, r.Base, r.KeyEnv+"/"+r.Engine)
}

func (m *Model) tune(a provider.ConfiguredAgent, cli, id string, o link.ChatOptions) (provider.ConfiguredAgent, error) {
	if id != "" && (!provider.ValidModel(id) || scrub(id) != id) {
		return a, errors.New("请填写有效的模型 ID")
	}
	if id != "" && id != contextModel(a, cli) {
		a.Effort = ""
		a.Route.Reasoning = ""
	}
	if id != "" {
		if cli == "" {
			a.ModelID = id
		} else {
			a.CLIModel = id
		}
	}
	caps := m.controls(a, cli)
	if !caps.Supports(o.Effort) || o.Temperature != "" && caps.NoTemperature {
		return a, errors.New("请检查接入设置")
	}
	if o.Context != "" || !caps.Allows(o.Window) {
		return a, errChatSource
	}
	a.Route.Window = o.Window
	if caps.NoTemperature {
		a.Route.Temperature = ""
	}
	if o.Output != "" {
		n, err := strconv.Atoi(o.Output)
		if err != nil || n <= 0 || n > 4000000 {
			return a, errors.New("长度应为正整数")
		}
		a.Route.MaxOutput = n
	}
	if cli != "" {
		if !discover.Readable(cli) || o.Output != "" || o.Temperature != "" || o.NoStream {
			return a, errChatSource
		}
		local, _ := m.local(cli)
		if _, err := cliLocation(a, local); err != nil {
			return a, errChatSource
		}
		if o.Effort != "" {
			a.Effort = o.Effort
		}
		return m.withWindow(a, cli), nil
	}
	if o.Effort != "" {
		a.Route.Reasoning = o.Effort
		a.Route.Temperature = ""
	}
	if len(o.Temperature) > 12 {
		return a, errors.New("温度须在 0 到 1 之间，请关闭推理强度")
	}
	if o.Temperature != "" {
		a.Route.Temperature = o.Temperature
	}
	a.Route.NoStream = a.Route.NoStream || o.NoStream
	a = m.withWindow(a, cli)
	return a, a.Ready()
}

func (m *Model) resolvedChat() (provider.ConfiguredAgent, string, error) {
	t := m.thread()
	if t.mode == executeMode || t.source == "" {
		a, cli := m.selection()
		if t.mode != executeMode {
			a = m.withWindow(a, cli)
		}
		return a, cli, nil
	}
	a, cli, err := m.chatSource(t.options.Source)
	if err != nil || modelSource(a, cli) != t.source {
		return a, cli, errChatSource
	}
	a, err = m.tune(a, cli, t.model, t.options)
	return a, cli, err
}
func (m *Model) chatModel() (provider.ConfiguredAgent, string) {
	a, cli, _ := m.resolvedChat()
	return a, cli
}
func (m *Model) chatBlocked() bool {
	t := m.thread()
	if t.mode == executeMode || t.source == "" {
		return m.selectedBlocked()
	}
	_, _, err := m.resolvedChat()
	return err != nil
}
func (t *thread) resetModel() {
	t.model, t.source, t.options = "", "", link.ChatOptions{}
}
