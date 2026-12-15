package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/provider"
)

type modelPicker struct {
	open, editor, loading  bool
	cfg                    provider.ConfiguredAgent
	id, query, notice, cli string
	ids                    []string
	list                   ui.ListState
}

func (m *Model) pickSource(editor bool) {
	var a provider.ConfiguredAgent
	var cli string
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
		a, cli = m.chatModel()
	}
	id := a.ModelID
	if cli != "" {
		id = a.CLIModel
	}
	d := &modelPicker{open: true, cfg: a, editor: editor, id: id, cli: cli}
	if cli == "" {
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
		if cli != "" && v.ExecKind == "cli" && v.ExecCLI == cli && v.CLIModel != "" {
			d.ids = append(d.ids, v.CLIModel)
		}
		if cli == "" && v.ExecKind != "cli" && v.ProviderID == a.ProviderID && v.ModelID != "" {
			d.ids = append(d.ids, v.ModelID)
		}
	}
	slices.Sort(d.ids)
	d.ids = slices.Compact(d.ids)
	m.picker = d
}
func (m *Model) fetchModels(d *modelPicker) {
	d.loading = true
	d.notice = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ids, e := provider.ListModels(ctx, d.cfg)
		m.mu.Lock()
		if m.picker == d && d.open {
			d.loading = false
			if e != nil {
				d.notice = e.Error()
			} else {
				d.ids = ids
				d.query = ""
				d.notice = fmt.Sprintf("此端点返回 %d 个模型", len(ids))
			}
		}
		m.mu.Unlock()
		m.poke()
	}()
}
func (m *Model) chatModel() (provider.ConfiguredAgent, string) {
	a, cli := m.selection()
	t := m.thread()
	if t.mode != executeMode && t.model != "" && t.source == modelSource(a, cli) {
		if cli == "" {
			a.ModelID = t.model
		} else {
			a.CLIModel = t.model
		}
	}
	return a, cli
}
func modelSource(a provider.ConfiguredAgent, cli string) string {
	if cli != "" {
		return cli + "/" + a.CLIPath
	}
	return a.ProviderID + "/" + a.Connection().Base
}
func (m *Model) applyModel(d *modelPicker) {
	id := strings.TrimSpace(d.id)
	if !provider.ValidModel(id) || scrub(id) != id {
		d.notice = "请填写有效的模型 ID"
		return
	}
	if d.editor {
		if d.cli == "" {
			m.editModel = id
		} else {
			m.cliModel = id
		}
		m.checkResult = ""
	} else {
		t := m.thread()
		t.source, t.model = modelSource(d.cfg, d.cli), id
	}
	d.open = false
}
func (m *Model) modelDialog(c *ui.Context, p paint) {
	d := m.picker
	if d == nil || !d.open {
		return
	}
	ui.DialogBase(c, &d.open, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(back, panel, p, 540)
		_, h := c.Size()
		title := locale.T(c, "为成员选择模型")
		if !d.editor {
			title = locale.T(c, "切换私聊模型")
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			source := d.cfg.ProviderID
			if d.cli != "" {
				source = d.cli
			}
			assets.ProviderMark(c, source, d.cli != "", 28)
			ui.Text(c, title).Bold().FontSize(18).Grow(1)
			if glyph(c, p, iconClose, locale.T(c, "关闭模型选择"), locale.T(c, "关闭"), false, false, true) {
				d.open = false
			}
		})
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
		singleInput(c, &d.query, m.currentDensity(), p).Placeholder(locale.T(c, "搜索模型"))
		var rows []string
		for _, id := range d.ids {
			if strings.Contains(strings.ToLower(id), strings.ToLower(strings.TrimSpace(d.query))) {
				rows = append(rows, id)
			}
		}
		if len(rows) > 0 {
			d.list.Key = func(i int) any { return rows[i] }
			ui.List(c, &d.list, len(rows)).Height(min(232, h*.3, float32(len(rows))*40)).Rows(func(row ui.ListRow) {
				id := rows[row.Index]
				b := assets.Control(row.Context).Label(locale.T(c, "选择 ")+id).Height(40).Radius(9).AlignItems(ui.Center).Padding(0, 12)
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
			singleInput(c, &d.id, m.currentDensity(), p).Grow(1)
		})
		if d.notice != "" {
			ui.Text(c, locale.T(c, d.notice)).TextColor(p.ink2).FontSize(12)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if !d.editor {
				ui.Text(c, locale.T(c, "仅用于当前私聊的询问和规划")).FontSize(12).TextColor(p.ink2).Grow(1)
				m.actionButton(c, p, locale.T(c, "跟随成员"), nil, false, false, func() { m.thread().model = ""; d.open = false })
			} else {
				ui.Text(c, locale.T(c, "保存成员后生效")).FontSize(12).TextColor(p.ink2).Grow(1)
			}
			m.actionButton(c, p, locale.T(c, "应用模型"), iconReady, true, strings.TrimSpace(d.id) == "", func() { m.applyModel(d) })
		})
	})
}
