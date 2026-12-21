package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/discover"
	"woody/internal/extensions/mux"
	"woody/internal/locale"
	"woody/internal/provider"
)

type option struct{ key, label string }

var sources = []option{{"minimax", "MiniMax Coding Plan"}, {"kimi", "Kimi Code"}, {"zai", "Z.ai Coding Plan"}, {"anthropic", "Anthropic"}, {"openai", "OpenAI"}, {"google", "Gemini"}, {"deepseek", "DeepSeek"}, {"xai", "xAI · Grok"}, {"openrouter", "OpenRouter"}, {"ollama", "Ollama"}, {"lmstudio", "LM Studio"}, {"custom", "自定义端点"}}
var protocols = []option{{provider.Messages, "Messages"}, {provider.Responses, "Responses"}, {provider.Chat, "Chat Completions"}, {provider.Gemini, "Gemini 原生"}}

func sourceOptions(c *ui.Context, list []option) []option {
	opts := slices.Clone(list)
	for i := range opts {
		opts[i].label = locale.T(c, opts[i].label)
	}
	return opts
}
func choose(c *ui.Context, key string, options []option, change func(string)) {
	labels := make([]string, len(options))
	value := key
	for i, item := range options {
		labels[i] = item.label
		if item.key == key {
			value = item.label
		}
	}
	if ui.Select(c, &value, labels).Grow(1).Changed() {
		if i := slices.Index(labels, value); i >= 0 && options[i].key != key {
			change(options[i].key)
		}
	}
}
func disclosure(c *ui.Context, p paint, icon *ui.SVG, name string, show *bool) {
	b := assets.Control(c).Label(name).Height(36).Gap(8).Radius(8).Padding(0, 8).AlignItems(ui.Center)
	if b.Hovered() {
		b.Background(p.hover)
	}
	b.Children(func() {
		assets.Symbol(c, icon).TextColor(p.ink2)
		ui.Text(c, name).FontSize(13).TextColor(p.ink2).Grow(1)
		angle := float32(0)
		if *show {
			angle = 180
		}
		assets.Inline(c, iconDown).TextColor(p.ink2).TransformOrigin(.5, .5).Rotate(b.Animate("expand", angle, assets.ChangeTime))
	})
	if b.Clicked() {
		*show = !*show
	}
}
func tab(c *ui.Context, p paint, ic *ui.SVG, name string, on bool) bool {
	b := assets.Control(c).Height(27).Label(name).Tooltip(name).Center().Gap(5).Padding(0, 7).Radius(6)
	col := p.ink2
	if on {
		col = p.brand
		b.Background(p.active)
	} else if b.Hovered() {
		b.Background(p.hover)
	}
	b.Children(func() {
		assets.PressIcon(c, b, ic).TextColor(col)
		ui.Text(c, name).FontSize(12).TextColor(col).SingleLine()
	})
	return b.Clicked()
}

func sourceName(a provider.ConfiguredAgent) string {
	if a.ExecKind == "cli" {
		label := a.ExecCLI
		if a.Transport != "" {
			label = mux.Label(a.Transport) + " / " + label
		}
		if a.CLIModel != "" {
			label += " / " + a.CLIModel
		}
		return label
	}
	if a.ModelID == "" {
		return "未选择模型"
	}
	if a.Route.Engine == "pi" {
		return "Pi / " + a.ProviderID + " / " + a.ModelID
	}
	return a.ProviderID + " / " + a.ModelID
}

// A new Pal can reuse connection settings without inheriting another
// member's identity, prompt, file permissions or execution arguments.
func sourceLabel(c *ui.Context, a provider.ConfiguredAgent) string {
	if a.ExecKind != "cli" && a.ModelID == "" {
		return locale.T(c, "未选择模型")
	}
	return sourceName(a)
}

func (m *Model) reuseSource(a provider.ConfiguredAgent) {
	routes := m.route
	m.loadRoute(a)
	m.route = routes
	if m.route == nil {
		m.route = map[string]string{}
	}
	delete(m.route, "LLM")
	m.routeEdit.Edit = false
	m.approval = ""
	m.cliArgs = ""
	m.editExecKind, m.editExecCLI = a.ExecKind, a.ExecCLI
	m.editProvider, m.editModel = a.ProviderID, a.ModelID
	if a.ExecKind != "cli" && a.ModelID != "" {
		m.route["LLM"] = sourceName(a)
	}
	m.routeFocus = "LLM"
	m.saveNotice = "已复制接入配置 · 未复制文件授权和额外参数"
	m.saveFailed = false
}
func (m *Model) palSource(c *ui.Context, p paint) {
	a, err := m.editorConfig()
	if err == nil {
		if a.ExecKind == "cli" {
			local, _ := m.local(a.ExecCLI)
			_, err = cliLocation(a, local)
		} else {
			err = a.Ready()
		}
	}
	ui.Column(c).Background(p.subtle).Padding(15).Radius(13).Gap(12).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			source := a.ProviderID
			if a.ExecKind == "cli" {
				source = a.ExecCLI
			}
			assets.ProviderMark(c, source, a.ExecKind == "cli", 38)
			ui.Column(c).Gap(3).Grow(1).Children(func() {
				ui.Text(c, sourceLabel(c, a)).SingleLine().Bold().FontSize(14)
				note, col := locale.T(c, "已配置")+" · "+locale.T(c, "未验证"), p.ink2
				if m.verifiedEndpoint() {
					note, col = m.checkResult, p.green
				}
				if err != nil {
					note, col = err.Error(), p.amber
				}
				if a.ExecKind != "cli" && a.ModelID == "" {
					note, col = locale.T(c, "从左侧选择模型，或切换到本机 CLI"), p.ink2
				}
				ui.Text(c, note).SingleLine().Tooltip(note).TextColor(col).FontSize(12)
			})
			if glyph(c, p, iconTune, locale.T(c, "更改接入"), locale.T(c, "更改接入"), false, false, true) {
				m.settingsTab = 1
			}
		})
		opts := []option{{"", locale.T(c, "复用其他 Pal 的接入…")}}
		for i, a := range m.own {
			if a.Disabled || a.ID == m.editingID || a.ExecKind != "cli" && a.ModelID == "" {
				continue
			}
			opts = append(opts, option{a.ID, fmt.Sprintf("%d  %s  ·  %s", i+1, a.Name(), sourceLabel(c, a))})
		}
		if len(opts) > 1 {
			ui.Row(c).Children(func() {
				choose(c, "", opts, func(id string) {
					for _, a := range m.own {
						if id == a.ID {
							m.reuseSource(a)
							return
						}
					}
				})
			})
		}
	})
}

func (m *Model) palList(c *ui.Context, p paint) {
	ui.Column(c).Padding(16).Gap(12).Children(func() {
		singleInput(c, &m.palQuery, m.currentDensity(), p).Placeholder(locale.T(c, "搜索 Pal、角色或接入"))
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Gap(4).Padding(0, 10).Children(func() {
			n := 0
			for _, a := range m.own {
				if !strings.Contains(strings.ToLower(a.Name()+a.Role+sourceLabel(c, a)), strings.ToLower(m.palQuery)) {
					continue
				}
				n++
				b := assets.Control(c).Height(47).Label(a.Name()).Gap(8).AlignItems(ui.Center).Padding(0, 8).Radius(7)
				if a.ID == m.editingID {
					b.Background(p.active)
				} else if b.Hovered() {
					b.Background(p.hover)
				}
				b.Children(func() {
					m.avatarBadge(c, p, a.AvatarID, a.ID, 26, avatarInitial(a.Name()), p.brand)
					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Text(c, a.Name()).Bold().SingleLine().FontSize(14)
						ui.Text(c, sourceLabel(c, a)).TextColor(p.ink2).SingleLine().FontSize(12)
					})
					if a.Disabled {
						ui.Text(c, locale.T(c, "停用")).FontSize(11).TextColor(p.ink3)
					} else if a.ID == m.editingID {
						assets.Symbol(c, iconReady).TextColor(p.brand)
					}
				})
				if b.Clicked() {
					m.loadEdit(a.ID)
					m.compactCatalog = false
					m.settingsTab = 0
				}
			}
			if n == 0 {
				ui.Text(c, locale.T(c, "暂无匹配的 Pal")).TextColor(p.ink2).FontSize(13)
			}
		})
	})
	m.footer(c, p, func() {
		ui.Text(c, fmt.Sprintf(locale.T(c, "%d 位 Pal · 仅保存在本机"), len(m.own))).TextColor(p.ink2).FontSize(12)
	})
}

func (m *Model) gateway(c *ui.Context, p paint) {
	cli := m.editExecKind == "cli"
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		if tab(c, p, iconAgentWoody, locale.T(c, "模型 API"), !cli) {
			m.editExecKind = "provider"
			m.accounts = false
			m.editExecCLI = ""
			m.checkResult = ""
		}
		if tab(c, p, iconAgentLocal, locale.T(c, "本机 CLI"), cli) {
			m.editExecKind = "cli"
			m.checkResult = ""
			if m.editExecCLI == "" {
				m.editExecCLI = "claude"
				for _, a := range m.agents {
					if selectable(a.Status) {
						m.editExecCLI = a.ID
						break
					}
				}
			}
		}
		ui.Box(c).Grow(1)
		if !cli && tab(c, p, iconSearch, locale.T(c, "选择模型"), false) {
			m.pickSource(true)
		}
		if cli && glyph(c, p, iconScan, locale.T(c, "重新扫描"), locale.T(c, "重新扫描"), false, m.scanning, true) {
			m.ScanAgents()
		}
	})
	field := func(label string, v *string, hint string) {
		ui.Column(c).Basis(0).Grow(1).Gap(6).Children(func() {
			ui.Text(c, label).Bold().FontSize(12)
			singleInput(c, v, m.currentDensity(), p).Placeholder(hint)
		})
	}
	pick := func(label, id string, opts []option, branded bool, changed func(string)) {
		ui.Column(c).Basis(0).Grow(1).Gap(6).Children(func() {
			ui.Text(c, label).Bold().FontSize(12)
			ui.Row(c).Height(m.currentDensity().controlHeight()).Children(func() {
				if !branded {
					choose(c, id, opts, changed)
					return
				}
				items := make([]assets.SourceOption, 0, len(opts))
				for _, o := range opts {
					items = append(items, assets.SourceOption{ID: o.key, Label: o.label, Provider: o.key, CLI: cli})
				}
				value := id
				if assets.SourceSelect(c, &value, items, id, m.currentDensity().controlHeight()).Grow(1).Changed() && value != id {
					changed(value)
				}
			})
		})
	}
	if cli {
		var known []option
		for _, a := range discover.Known() {
			known = append(known, option{a.ID, a.Name})
		}
		ui.Row(c).Gap(12).Children(func() {
			pick(locale.T(c, "本机程序"), m.editExecCLI, known, true, func(id string) {
				m.approval, m.transport = "", ""
				m.editExecCLI = id
				m.cliPath, m.cliModel, m.effort, m.cliArgs = "", "", "", ""
			})
			field(locale.T(c, "模型 · 选填"), &m.cliModel, locale.T(c, "跟随 CLI 默认值"))
		})
		local, _ := m.local(m.editExecCLI)
		hint := locale.T(c, "自动查找 PATH 中的程序")
		if local.BinaryPath != "" {
			hint = local.BinaryPath
		}
		ui.Text(c, hint).Tooltip(hint).SingleLine().FontSize(12).TextColor(p.ink2)
		m.cliInfo(c, p)
		if local.Status == discover.Missing || local.Status == discover.NotLoggedIn {
			ui.Text(c, locale.T(c, statusLabel(local.Status))).FontSize(12).TextColor(p.amber)
			if local.Status == discover.NotLoggedIn {
				for _, account := range accounts {
					if account.program == local.ID && strings.Contains(account.login, "login") {
						cmd := account.login
						m.actionButton(c, p, locale.T(c, "复制命令")+" · "+cmd, iconKey, false, false, func() { c.WriteClipboard(cmd) })
					}
				}
			}
		}
		if _, acp := discover.ACP(m.editExecCLI); acp {
			ui.Row(c).Children(func() {
				pick(locale.T(c, "工具审批"), m.approval, []option{{"", locale.T(c, "逐次确认")}, {"scope", locale.T(c, "自动批准已授权文件")}, {"deny", locale.T(c, "拒绝额外权限")}}, false, func(v string) { m.approval = v })
			})
		} else if paneCLI(m.editExecCLI) {
			if m.plugins == nil {
				m.plugins, m.badPlugins = mux.Installed()
			}
			options := []option{{"", locale.T(c, "直接运行")}}
			found := m.transport == ""
			for _, plugin := range m.plugins {
				kind := locale.T(c, "内置")
				if strings.Contains(plugin.Key, "@") {
					kind = locale.T(c, "社区")
				}
				options = append(options, option{plugin.Key, plugin.Name + " · " + kind})
				if m.transport == plugin.Key {
					found = true
				}
			}
			if !found {
				options = append(options, option{m.transport, mux.Label(m.transport) + " · " + locale.T(c, "请重新选择插件")})
			}
			ui.Row(c).AlignItems(ui.End).Gap(8).Children(func() {
				pick(locale.T(c, "运行方式"), m.transport, options, false, func(v string) { m.transport = v; m.checkResult = "" })
				if glyph(c, p, iconScan, locale.T(c, "重新扫描扩展"), mux.Directory(), false, false, true) {
					m.plugins, m.badPlugins = mux.Installed()
				}
			})
			if len(m.badPlugins) > 0 || !found {
				ui.Text(c, locale.T(c, "请重新选择插件")+" · "+strings.Join(m.badPlugins, ", ")).FontSize(12).SingleLine().TextColor(p.amber)
			}
			if m.transport != "" {
				ui.Text(c, locale.T(c, "新建独立窗格，仅提交授权文件的修改建议。")).FontSize(12).TextColor(p.ink2)
				if strings.Contains(m.transport, "@") {
					path := mux.Directory() + "/" + mux.Label(m.transport) + ".json"
					ui.Text(c, path).SingleLine().Tooltip(path + " · " + m.transport).Selectable().FontSize(12).TextColor(p.amber)
				}
			}
		}
		if m.editExecCLI != "agy" {
			assets.EffortSlider(c, m.controls(provider.ConfiguredAgent{CLIModel: m.cliModel, CLIPath: m.cliPath, Transport: m.transport}, m.editExecCLI), &m.effort)
		}
		if m.cliPath != "" || m.cliArgs != "" {
			ui.Text(c, locale.T(c, "使用自定义路径或参数，请核对高级设置。")).FontSize(12).TextColor(p.amber)
		}
		disclosure(c, p, iconTune, locale.T(c, "路径、推理强度与参数"), &m.advanced)
		if m.advanced {
			assets.Enter(c, ui.Row(c)).Children(func() { field(locale.T(c, "程序绝对路径"), &m.cliPath, hint) })
			ui.Row(c).Gap(12).Children(func() {
				_, acp := discover.ACP(m.editExecCLI)
				if !acp && m.transport == "" {
					field(locale.T(c, "执行附加参数"), &m.cliArgs, locale.T(c, "按空白分隔，不解析 Shell"))
				}
			})
			if _, acp := discover.ACP(m.editExecCLI); !acp {
				ui.Text(c, locale.T(c, "请在终端登录。附加参数仅在确认执行后传递，可能改变权限。")).FontSize(12).TextColor(p.amber)
			}
		}
	} else {
		id := m.editProvider
		if id == "" {
			id = "anthropic"
		}
		ui.Row(c).Gap(12).Children(func() {
			pick(locale.T(c, "供应商"), id, sourceOptions(c, sources), true, func(id string) {
				m.preset(id)
				m.accounts = false
				m.providerPick = id
				m.modelQuery = ""
				m.refilter()
				m.advanced = provider.Preset(id).Base == ""
				m.palPane = false
			})
			field(locale.T(c, "模型 ID"), &m.editModel, locale.T(c, "从目录选择或直接填写"))
		})
		ui.Row(c).Children(func() {
			pick(locale.T(c, "执行引擎"), m.routeEdit.Engine, []option{{"", "Woody"}, {"pi", "Pi CLI"}}, false, func(id string) { m.routeEdit.Engine = id; m.routeEdit.Reasoning = "" })
		})
		preset := provider.Preset(m.editProvider)
		cfg, err := m.editorConfig()
		conn := cfg.Connection()
		assets.EffortSlider(c, m.controls(cfg, ""), &m.routeEdit.Reasoning)
		custom := preset.Base == "" || m.routeEdit.Base != ""
		if err == nil {
			err = cfg.Ready()
		}
		ui.Column(c).Gap(6).Padding(14).Background(p.subtle).Radius(12).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				col, ic := p.ink2, iconUnverified
				label := locale.T(c, "已配置") + " · " + locale.T(c, "未验证")
				if m.verifiedEndpoint() {
					label, col, ic = m.checkResult, p.green, iconReady
				}
				if err != nil {
					col, ic = p.amber, iconKey
					label = err.Error()
				}
				assets.Symbol(c, ic).TextColor(col)
				ui.Text(c, label).Grow(1).SingleLine().Tooltip(label).FontSize(13).TextColor(col)
				ui.Text(c, conn.Protocol).FontSize(12).TextColor(p.ink2)
			})
			if conn.Validate() == nil {
				ui.Text(c, conn.Base).FontSize(12).SingleLine().TextColor(p.ink2)
			}
		})
		if custom || preset.KeyEnv != "" || m.advanced {
			key := preset.KeyEnv
			if custom || key == "" {
				key = locale.T(c, "仅本机地址可留空")
			}
			ui.Row(c).Children(func() { field(locale.T(c, "密钥环境变量名 · 请勿粘贴密钥"), &m.routeEdit.KeyEnv, key) })
		}
		if custom || m.advanced {
			assets.Enter(c, ui.Row(c)).Gap(12).Children(func() {
				pick(locale.T(c, "接口协议"), conn.Protocol, sourceOptions(c, protocols), false, func(id string) { m.routeEdit.Protocol = id })
				field(locale.T(c, "端点 · 包含版本路径"), &m.routeEdit.Base, preset.Base)
			})
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if m.controls(cfg, "").NoTools {
				m.routeEdit.Edit = false
				ui.Text(c, locale.T(c, "仅文本"))
				return
			}
			ui.Checkbox(c, &m.routeEdit.Edit, locale.T(c, "允许文件工具"))
			ui.Text(c, locale.T(c, "仅在核对执行计划后写入")).FontSize(12).TextColor(p.ink2)
		})
		disclosure(c, p, iconTune, locale.T(c, "高级设置 · 协议、用量与工具"), &m.advanced)
		if m.advanced {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locale.T(c, "上下文窗口")).FontSize(12).TextColor(p.ink2)
				ui.Text(c, assets.WindowSize(c, cfg.Route.Context)).FontSize(12)
			})
			ui.Row(c).Gap(10).Children(func() {
				field(locale.T(c, "输出上限"), &m.outputLimit, "4096")
				field(locale.T(c, "输入单价"), &m.priceIn, locale.T(c, "选填"))
				field(locale.T(c, "输出单价"), &m.priceOut, locale.T(c, "选填"))
			})
			ui.Text(c, locale.T(c, "按输入字符预检，单价为每百万 tokens 的美元数。")).FontSize(12).TextColor(p.ink2)
			ui.Row(c).Gap(8).Children(func() {
				stream := !m.routeEdit.NoStream
				ui.Checkbox(c, &stream, locale.T(c, "流式回复"))
				m.routeEdit.NoStream = !stream
			})
		}
		if m.routeEdit.Edit {
			ui.Text(c, locale.T(c, "已启用文件工具 · 确认后只可修改指定文件，聊天始终只读。")).FontSize(12).TextColor(p.amber)
		}
	}
	m.connectionPanel(c, p)
}

var palTemplates = []struct{ label, body string }{
	{"架构规划", "先说明要解决的问题、验收条件和现有限制。比较可选方案的兼容性、实现成本和回退路径，把关键假设留给实现成员验证。"},
	{"实现开发", "先定位受影响的接口和调用者，沿用现有抽象。保持兼容，补充覆盖行为变化的最小测试。"},
	{"测试验证", "从可复现的失败出发，覆盖正常路径、边界和错误处理。说明断言能捕获哪种回归，不削弱已有检查。"},
	{"协作主持", "先界定需要决定的问题。把不同建议放在同一组验收条件下比较，标注尚无证据的结论。把共识整理成范围互不冲突、可以独立验证的任务。"},
	{"代码审查", "按影响排序，给出问题位置、触发条件、用户影响和最小修复建议。区分确认的问题和待验证的推断。"},
	{"交互设计", "逐步走查首次使用、等待、空状态、失败与恢复。关注键盘操作、窗口缩放、对比度和明确的操作反馈。"},
}

func templateOptions(c *ui.Context, title string) []option {
	choices := []option{{"", title}}
	for _, item := range palTemplates {
		choices = append(choices, option{item.label, locale.T(c, item.label)})
	}
	return choices
}
func templateBody(role string) string {
	for _, item := range palTemplates {
		if item.label == role {
			return item.body
		}
	}
	return ""
}
func (m *Model) quickRole(c *ui.Context, role string) {
	oldTemplate := ""
	for _, item := range palTemplates {
		if m.editRole == locale.T(c, item.label) || m.editRole == item.label {
			oldTemplate = item.body
			break
		}
	}
	if m.editName == "" || m.editName == m.editRole && m.editingID == "" {
		m.editName = locale.T(c, role)
	}
	if m.editPrompt == "" || m.editPrompt == oldTemplate || m.editPrompt == locale.T(c, oldTemplate) {
		m.editPrompt = locale.T(c, templateBody(role))
	}
	m.editRole = locale.T(c, role)
}
