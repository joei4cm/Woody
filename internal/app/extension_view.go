package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/extensions"
	"woody/internal/extensions/mux"
	"woody/internal/locale"
)

var iconExtensions = assets.Icon("extensions")

type extensionPanel struct {
	mux, trustPlugin, pluginError bool
	manifest                      string
	open, trust, confirm          bool
	catalog                       extensions.Catalog
	search, problem, args, result string
	index, selected               int
	tools                         []extensions.Tool
	cancel                        context.CancelFunc
}

func (m *Model) openExtensions() {
	d := &extensionPanel{open: true, args: "{}"}
	var err error
	d.catalog, err = extensions.Discover(m.repoPath)
	if err != nil {
		d.problem = "无法读取项目扩展"
	}
	m.extensions = d
}

func (m *Model) runMCP(d *extensionPanel, call bool) {
	if !d.trust || d.cancel != nil || d.index < 0 || d.index >= len(d.catalog.Entries) {
		return
	}
	server := d.catalog.Entries[d.index].Server
	if server == nil {
		return
	}
	repo, args, name := m.repoPath, d.args, ""
	if call {
		if !d.confirm || d.selected < 0 || d.selected >= len(d.tools) {
			return
		}
		name = d.tools[d.selected].Name
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.problem, d.result = "", ""
	d.confirm = false
	go func() {
		defer cancel()
		var e error
		var tools []extensions.Tool
		var result string
		if call {
			result, e = server.Call(ctx, repo, name, args)
		} else {
			tools, e = server.Tools(ctx, repo)
		}
		m.mu.Lock()
		d.cancel = nil
		if d.open && (m.extensions == d || m.sharing.tools == d) {
			switch {
			case ctx.Err() != nil:
				d.problem = "已停止请求，外部工具可能已执行"
			case e != nil:
				d.problem = scrub(e.Error())
			case call:
				d.result = result
			case len(tools) == 0:
				d.problem = "服务没有提供工具"
			default:
				d.tools = tools
				d.selected = 0
				d.args = "{}"
			}
		}
		m.mu.Unlock()
		m.poke()
	}()
}

func (m *Model) extensionDialog(c *ui.Context, p paint) {
	d := m.extensions
	if d == nil || !d.open {
		return
	}
	ui.DialogBase(c, &d.open, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		w, h := c.Size()
		styleToolPanel(back, panel, p, min(w-40, 880))
		panel.Height(min(h-48, 644))
		ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			assets.Heading(c, iconExtensions).TextColor(p.brand)
			title, count := locale.T(c, "项目扩展"), len(d.catalog.Entries)
			if d.mux {
				title, count = locale.T(c, "多路复用器"), len(m.plugins)
			}
			ui.Text(c, title).Bold().FontSize(18)
			ui.Text(c, fmt.Sprintf(locale.T(c, "%d 项"), count)).Grow(1).TextColor(p.ink2).FontSize(12)
			label := locale.T(c, "多路复用器")
			if d.mux {
				label = locale.T(c, "返回")
			}
			m.actionButton(c, p, label, iconExtensions, false, d.cancel != nil, func() {
				d.mux = !d.mux
				if d.mux {
					m.plugins, m.badPlugins = mux.Installed()
				}
			})
			if !d.mux && len(d.catalog.Entries) > 0 {
				m.toggleInspector(c, p, "扩展列表")
			}
			if glyph(c, p, iconScan, locale.T(c, "重新扫描扩展"), locale.T(c, "重新扫描扩展"), false, d.cancel != nil, true) {
				if d.mux {
					m.plugins, m.badPlugins = mux.Installed()
				} else {
					m.openExtensions()
				}
			}
			if glyph(c, p, iconClose, locale.T(c, "关闭扩展"), locale.T(c, "关闭扩展"), false, false, true) {
				d.open = false
			}
		})
		if d.mux {
			m.multiplexerList(c, p, d)
			return
		}
		if len(d.catalog.Entries) == 0 {
			ui.Column(c).Grow(1).Center().Gap(12).Background(p.subtle).Radius(15).Children(func() {
				assets.Feature(c, iconExtensions).TextColor(p.brand)
				ui.Text(c, locale.T(c, "当前仓库还没有可用扩展")).Bold()
				ui.Text(c, locale.T(c, "在 .agents/skills/<名称>/SKILL.md 放入技能，或通过 .mcp.json 配置工具。")).FontSize(13).TextColor(p.ink2)
				ui.Text(c, locale.T(c, "也可读取 plugins/ 下的 Claude Code 和 Codex 插件包。")).FontSize(13).TextColor(p.ink2)
			})
		} else {
			ui.Row(c).Grow(1).Gap(16).AlignItems(ui.Stretch).Children(func() {
				bar := &m.panelSet("扩展列表").Secondary
				if size := bar.Extent(min(w*.28, 248), 180, min(324, w*.36)); size > 0 {
					ui.Column(c).Width(size).Padding(0, 6, 0, 0).Gap(10).Children(func() {
						singleInput(c, &d.search, m.currentDensity(), p).Placeholder(locale.T(c, "搜索名称、插件或类型"))
						ui.Scroll(c).Grow(1).Children(func() {
							ui.Column(c).Gap(6).Children(func() {
								count := 0
								for i, e := range d.catalog.Entries {
									if !strings.Contains(strings.ToLower(e.Kind+e.Name+e.Bundle+e.Path), strings.ToLower(strings.TrimSpace(d.search))) {
										continue
									}
									count++
									b := assets.Control(c).Label(e.Kind + " " + e.Name).Padding(10).Radius(10).Gap(8).AlignItems(ui.Center).Disabled(d.cancel != nil)
									if d.index == i {
										b.Background(p.active)
									} else if b.Hovered() {
										b.Background(p.hover)
									}
									b.Children(func() {
										ui.Column(c).Grow(1).Gap(4).Children(func() {
											ui.Text(c, e.Name).SingleLine().Bold().FontSize(13)
											owner := e.Bundle
											if owner == "" {
												owner = locale.T(c, "当前项目")
											}
											ui.Text(c, e.Kind+" · "+owner).TextColor(p.ink2).SingleLine().FontSize(12)
										})
										if d.index == i {
											assets.Symbol(c, iconReady).TextColor(p.brand)
										}
									})
									if b.Clicked() && d.index != i {
										*d = extensionPanel{catalog: d.catalog, index: i, search: d.search, open: true, args: "{}"}
									}
								}
								if count == 0 {
									ui.Text(c, locale.T(c, "没有匹配项")).TextColor(p.ink2)
								}
							})
						})
						bar.Grip(c, locale.T(c, "扩展列表"), true, 1, size, 180, min(324, w*.36), m.saveLayout)
					})
				}
				e := d.catalog.Entries[d.index]
				ui.Column(c).Grow(1).Gap(9).Children(func() {
					ui.Text(c, e.Name).Bold().FontSize(16).SingleLine()
					ui.Text(c, e.Path).Tooltip(e.Path).TextColor(p.ink2).FontSize(12).SingleLine()
					ui.Scroll(c).Grow(1).Key(d.index).Children(func() {
						ui.Column(c).Gap(10).Children(func() {
							if e.Server != nil {
								m.serverView(c, p, d, *e.Server)
							} else {
								ui.Text(c, e.Body).FontSize(14).Selectable()
							}
						})
					})
					body, name := e.Body, e.Name
					if e.Server != nil {
						body = d.result
						if d.selected < len(d.tools) {
							name += " / " + d.tools[d.selected].Name
						}
					}
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, locale.T(c, "只在下次私聊询问或规划时发送")).FontSize(12).TextColor(p.ink2).Grow(1)
						m.actionButton(c, p, locale.T(c, "引用到私聊"), iconAttach, true, body == "" || d.cancel != nil, func() {
							t := m.thread()
							t.extraName, t.extraText = scrub(name), scrub(body)
							if t.mode == executeMode {
								t.mode = askMode
							}
							d.open = false
							m.focusDraft = true
						})
					})
				})
			})
		}
		if d.problem != "" {
			ui.Text(c, locale.T(c, d.problem)).TextColor(p.red).FontSize(12)
		}
		if len(d.catalog.Warnings) > 0 {
			ui.Text(c, fmt.Sprintf(locale.T(c, "跳过 %d 项不支持或无效的配置 · %s"), len(d.catalog.Warnings), d.catalog.Warnings[0])).SingleLine().FontSize(12).TextColor(p.amber).Tooltip(strings.Join(d.catalog.Warnings, "\n"))
		}
	})
	if !d.open && d.cancel != nil {
		d.cancel()
	}
}

func (m *Model) serverView(c *ui.Context, p paint, d *extensionPanel, s extensions.Server) {
	note := locale.T(c, "将向此服务发送 MCP 请求。请确认地址可信。")
	if s.Command != "" {
		note = locale.T(c, "将以当前用户权限在仓库中启动程序，可能读写文件或访问网络。")
	}
	ui.Text(c, note).FontSize(12).TextColor(p.amber)
	ui.Column(c).Background(p.subtle).Padding(12).Radius(10).Children(func() {
		p.fonts.Monospace(ui.Text(c, s.Address())).FontSize(12).Selectable()
	})
	if d.cancel != nil {
		assets.Activity(c, p.brand)
		m.actionButton(c, p, locale.T(c, "停止请求"), iconStop, false, false, d.cancel)
		return
	}
	ui.Checkbox(c, &d.trust, locale.T(c, "我信任此服务，允许连接"))
	if len(d.tools) == 0 {
		m.actionButton(c, p, locale.T(c, "读取工具列表"), iconScan, true, !d.trust, func() { m.runMCP(d, false) })
		return
	}
	var opts []option
	for i, t := range d.tools {
		opts = append(opts, option{fmt.Sprint(i), fmt.Sprintf("%d  %s", i+1, t.Name)})
	}
	ui.Row(c).Children(func() {
		choose(c, fmt.Sprint(d.selected), opts, func(v string) {
			for i := range opts {
				if opts[i].key == v {
					d.selected = i
				}
			}
			d.confirm = false
			d.result = ""
			d.args = "{}"
			d.problem = ""
		})
	})
	tool := d.tools[d.selected]
	ui.Text(c, scrub(tool.Description)).FontSize(13)
	ui.Text(c, scrub(string(tool.InputSchema))).FontSize(11).TextColor(p.ink2).Selectable()
	ui.Text(c, locale.T(c, "参数 · JSON 对象")).FontSize(12).Bold()
	field := ui.TextArea(c, &d.args).Height(68)
	if field.Changed() {
		d.confirm = false
		d.result = ""
	}
	valid := assets.ValidArguments(field, d.args)
	if !valid {
		d.confirm = false
		ui.Text(c, locale.T(c, "参数必须是 JSON 对象，最多 32 KB")).FontSize(12).TextColor(p.red)
	}
	ui.Checkbox(c, &d.confirm, locale.T(c, "允许执行此工具一次，可能产生外部操作")).Disabled(!valid)
	m.actionButton(c, p, locale.T(c, "调用工具"), iconPlay, true, !valid || !d.trust || !d.confirm, func() { m.runMCP(d, true) })
	if d.result != "" {
		ui.Text(c, locale.T(c, "工具返回")).FontSize(12).Bold()
		assets.Enter(c, ui.Column(c)).Children(func() { ui.Text(c, d.result).FontSize(13).Selectable() })
	}
}
