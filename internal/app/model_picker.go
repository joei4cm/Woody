package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/discover"
	"woody/internal/extensions/mux"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/provider"
)

type modelPicker struct {
	open, editor, loading, more, searching bool
	options                                link.ChatOptions
	owner                                  *thread
	cfg                                    provider.ConfiguredAgent
	id, query, notice, cli                 string
	ids                                    []string
	list                                   ui.ListState
}

func (m *Model) pickSource(editor bool) {
	var a provider.ConfiguredAgent
	var cli string
	var options link.ChatOptions
	if editor {
		var e error
		a, e = m.editorConfig()
		if e != nil {
			m.saveNotice = e.Error()
			m.saveFailed = true
			return
		}
		if a.ExecKind == "cli" {
			cli = a.ExecCLI
		}
	} else {
		var err error
		a, cli, err = m.resolvedChat()
		if err != nil {
			a, cli = m.selection()
		} else {
			options = m.thread().options
		}
	}
	id := a.ModelID
	if cli != "" {
		id = a.CLIModel
	}
	d := &modelPicker{open: true, cfg: a, editor: editor, id: id, cli: cli}
	if !editor {
		// Editing one override must not turn previous overrides into defaults.
		if base, _, err := m.chatSource(options.Source); err == nil {
			d.cfg.Effort = base.Effort
			d.cfg.Route.Reasoning = base.Route.Reasoning
			d.cfg.Route.MaxOutput = base.Route.MaxOutput
		}
		d.owner = m.thread()
		d.options = options
	}
	m.loadModels(d)
}
func (m *Model) loadModels(d *modelPicker) {
	a, cli := d.cfg, d.cli
	if !d.editor {
		m.inspectLocal(a, cli)
	}
	if cli == "codex" {
		for id := range m.codexModels {
			d.ids = append(d.ids, id)
		}
	}
	if cli == "" {
		if source, _ := a.CatalogKey(); source == "openai" {
			// The names-only catalog can predate the embedded model capabilities.
			d.ids = append(d.ids, provider.WindowModels(a)...)
		}
		source := a.ProviderID
		if source == "" {
			source = "anthropic"
		}
		for _, v := range m.models {
			if v.ProviderID == source {
				d.ids = append(d.ids, v.ModelID)
			}
		}
	}
	for _, v := range m.own {
		if v.Disabled || modelSource(v, cli) != modelSource(a, cli) {
			continue
		}
		if cli != "" && v.ExecKind == "cli" && v.ExecCLI == cli && v.CLIModel != "" {
			d.ids = append(d.ids, v.CLIModel)
		}
		if cli == "" && v.ExecKind != "cli" && v.ProviderID == a.ProviderID && v.ModelID != "" {
			d.ids = append(d.ids, v.ModelID)
		}
	}
	if !d.editor && cli != "" {
		d.ids = append(d.ids, "")
	}
	slices.Sort(d.ids)
	d.ids = slices.Compact(d.ids)
	if source, _ := a.CatalogKey(); cli == "codex" || cli == "" && source == "openai" {
		slices.Reverse(d.ids)
		if i := slices.Index(d.ids, d.id); i > 0 {
			copy(d.ids[1:i+1], d.ids[:i])
			d.ids[0] = d.id
		}
	}
	m.picker = d
}
func (m *Model) fetchModels(d *modelPicker) {
	cfg := d.cfg
	d.loading = true
	d.notice = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ids, limits, profiles, e := provider.DiscoverProfiles(ctx, cfg)
		m.mu.Lock()
		if m.picker == d && d.open {
			d.loading = false
			if e != nil {
				d.notice = e.Error()
			} else {
				if m.modelLimits == nil {
					m.modelLimits = make(map[string]map[string]int)
				}
				m.modelLimits[modelSource(cfg, "")] = limits
				m.rememberProfiles(cfg, "", profiles)
				d.ids = ids
				d.query = ""
				d.notice = fmt.Sprintf("此端点返回 %d 个模型", len(ids))
			}
		}
		m.mu.Unlock()
		m.poke()
	}()
}
func (m *Model) changeSource(d *modelPicker, source string) {
	a, cli, err := m.chatSource(source)
	if err != nil {
		d.notice = err.Error()
		return
	}
	id := a.ModelID
	if cli != "" {
		id = a.CLIModel
	}
	// Replace the picker so a pending model list cannot populate another endpoint.
	next := &modelPicker{open: true, owner: d.owner, cfg: a, cli: cli, id: id, options: link.ChatOptions{Source: source}}
	m.loadModels(next)
	if source == "" {
		d.owner.resetModel()
	} else if cli != "" || id != "" {
		m.applyModel(next)
	}
}

func (m *Model) pickConnection(c *ui.Context, d *modelPicker) {
	var items []assets.SourceOption
	add := func(id, name string, a provider.ConfiguredAgent, cli string) {
		brand := a.ProviderID
		if cli != "" {
			brand = cli
		}
		label := brand
		if a.Transport != "" {
			label = mux.Label(a.Transport) + " / " + brand
		} else if cli == "" && a.Route.Engine == "pi" {
			label = "Pi / " + brand
		}
		items = append(items, assets.SourceOption{ID: id, Label: name + "  ·  " + label, Provider: brand, CLI: cli != ""})
	}
	a, cli := m.selection()
	add("", locale.T(c, "跟随成员"), a, cli)
	for _, v := range m.own {
		id := "provider:" + v.ID
		if id == m.selectedID || v.Disabled {
			continue
		}
		api, k, err := m.chatSource(id)
		if err == nil {
			add(id, v.Name(), api, k)
		}
	}
	for _, v := range m.agents {
		if v.ID != m.selectedID && selectable(v.Status) && discover.Readable(v.ID) {
			items = append(items, assets.SourceOption{ID: v.ID, Label: v.Name, Provider: v.ID, CLI: true})
		}
	}
	for _, v := range sources {
		if v.key != "custom" {
			items = append(items, assets.SourceOption{ID: "preset:" + v.key, Label: v.label + "  ·  API", Provider: v.key})
		}
	}
	next := d.options.Source
	trigger := assets.SourceSelect(c, &next, items, locale.T(c, "供应商"), 30)
	trigger.Border(0, c.Theme().Border)
	if trigger.Hovered() {
		trigger.Background(c.Theme().SurfaceHover)
	}
	if trigger.Changed() && next != d.options.Source {
		m.changeSource(d, next)
	}
}
func (m *Model) applyModel(d *modelPicker) {
	id := strings.TrimSpace(d.id)
	if !(id == "" && d.cli != "") && (!provider.ValidModel(id) || scrub(id) != id) {
		d.notice = "请填写有效的模型 ID"
		return
	}
	if d.editor {
		if d.cli == "" {
			if m.editModel != id {
				m.routeEdit.Reasoning = ""
			}
			m.editModel = id
		} else {
			if m.cliModel != id {
				m.effort = ""
			}
			m.cliModel = id
		}
		m.checkResult = ""
		d.open = false
	} else {
		t := m.thread()
		a, cli, err := m.chatSource(d.options.Source)
		if err != nil || t != d.owner || m.waiting != nil || modelSource(d.cfg, d.cli) != modelSource(a, cli) {
			d.notice = errChatSource.Error()
			return
		}
		if a, err = m.tune(a, cli, id, d.options); err != nil {
			d.notice = err.Error()
			return
		}
		m.inspectLocal(a, cli)
		t.source, t.model, t.options = modelSource(a, cli), id, d.options
		d.notice = ""
	}
}
func (m *Model) modelDialog(c *ui.Context, p paint) {
	d := m.picker
	if d == nil || !d.open || !d.editor {
		return
	}
	ui.DialogBase(c, &d.open, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		w, h := c.Size()
		styleToolPanel(back, panel, p, min(w-24, 510))
		panel.Padding(17).Gap(10).Radius(12).MaxHeight(h - 20)
		title := locale.T(c, "为成员选择模型")
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			source := d.cfg.ProviderID
			if d.cli != "" {
				source = d.cli
			}
			assets.ProviderMark(c, source, d.cli != "", 28)
			ui.Text(c, title).FontWeight(600).FontSize(16).SingleLine().Grow(1)
			if glyph(c, p, iconClose, locale.T(c, "关闭模型选择"), locale.T(c, "关闭"), false, false, true) {
				d.open = false
			}
		})
		ui.Scroll(c).MaxHeight(max(90, h-220)).Children(func() {
			ui.Column(c).Gap(9).Children(func() { m.modelRows(c, p, d, min(138, max(68, h-570))) })
		})
		if d.notice != "" {
			ui.Text(c, locale.T(c, d.notice)).TextColor(p.ink2).FontSize(12).MaxLines(2).Tooltip(d.notice)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locale.T(c, "保存成员后生效")).FontSize(12).TextColor(p.ink2).Grow(1)
			m.actionButton(c, p, locale.T(c, "应用模型"), iconReady, true, d.cli == "" && strings.TrimSpace(d.id) == "", func() { m.applyModel(d) })
		})
	})
}

func (m *Model) modelRows(c *ui.Context, p paint, d *modelPicker, maxList float32) {
	if d.cli == "" {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			r := d.cfg.Connection()
			addr := locale.T(c, "请检查接入设置")
			if r.Validate() == nil {
				addr = r.Base
			}
			ui.Text(c, addr).Tooltip(addr).Grow(1).SingleLine().FontSize(12).TextColor(p.ink2)
			label := locale.T(c, "获取模型")
			if d.loading {
				label = locale.T(c, "正在获取…")
			}
			m.actionButton(c, p, label, iconScan, false, d.loading || r.Validate() != nil, func() { m.fetchModels(d) })
		})
	} else {
		ui.Text(c, locale.T(c, "本机 ")+d.cli+locale.T(c, " · 可直接输入 CLI 支持的模型名称")).FontSize(13).TextColor(p.ink2)
	}
	if len(d.ids) > 4 {
		singleInput(c, &d.query, m.currentDensity(), p).Placeholder(locale.T(c, "搜索模型"))
	}
	var rows []string
	for _, id := range d.ids {
		if strings.Contains(strings.ToLower(id), strings.ToLower(strings.TrimSpace(d.query))) {
			rows = append(rows, id)
		}
	}
	if len(rows) > 0 {
		d.list.Key = func(i int) any { return rows[i] }
		ui.List(c, &d.list, len(rows)).Height(min(maxList, float32(len(rows))*34)).Rows(func(row ui.ListRow) {
			id := rows[row.Index]
			b := assets.Control(row.Context).Label(locale.T(c, "选择 ")+id).Height(34).Radius(6).AlignItems(ui.Center).Padding(0, 12)
			if id == d.id {
				b.Background(p.active)
			} else if b.Hovered() {
				b.Background(p.hover)
			}
			b.Children(func() {
				ui.Text(row.Context, id).SingleLine().Grow(1).Tooltip(id).FontSize(13)
				if id == d.id {
					assets.Symbol(row.Context, iconReady).TextColor(p.brand)
				}
			})
			if b.Clicked() {
				d.id = id
			}
		})
	} else {
		ui.Text(c, locale.T(c, "没有匹配项，可在下方填写模型 ID。")).FontSize(13).TextColor(p.ink2)
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locale.T(c, "模型 ID")).FontSize(13).Bold()
		singleInput(c, &d.id, m.currentDensity(), p).Grow(1).Label(locale.T(c, "模型 ID"))
	})
}
