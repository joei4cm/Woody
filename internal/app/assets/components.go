package assets

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
	"woody/internal/workflow"
)

var LibraryIcon = Icon("archive")
var shelfSave = Icon("save")
var shelfAdd, shelfDrop, shelfCheck, shelfCopy, shelfCancel = Icon("plus"), Icon("trash"), Icon("check"), Icon("duplicate"), Icon("close")

type Shelf struct {
	Items                     workflow.ComponentLibrary
	Open, Blocked             bool
	name, search, armed, note string
	summaries                 map[string][2]string
}

func (s *Shelf) Toggle(load func() (workflow.ComponentLibrary, error)) {
	if s.Open {
		s.Open = false
		return
	}
	*s = Shelf{Open: true, Items: s.Items}
	if load != nil {
		l, err := load()
		s.Blocked = err != nil || !l.Valid()
		if !s.Blocked {
			s.Items = l
		}
	}
}

// A shared inline surface. Only a deliberate insertion can edit the graph.
// Selecting a component never starts a job or silently changes a credential.
func (s *Shelf) Panel(c *ui.Context, touch bool, fragment func() (string, error), insert func(string) bool, save func(workflow.ComponentLibrary) error) {
	t := c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	h := float32(30)
	if touch {
		h = 44
	}
	icon := func(ic *ui.SVG, key string, accent, disabled bool) bool {
		b := Control(c).Label(tr(key)).Tooltip(tr(key)).Size(h, h).Radius(7).Center().Disabled(disabled)
		fg := Selection(c, b, b, accent)
		b.Children(func() { PressIcon(c, b, ic).TextColor(fg) })
		return b.Clicked() && !disabled
	}
	change := func(name, raw string) {
		s.note = ""
		if err := s.Items.Change(name, raw, save); errors.Is(err, workflow.ErrStore) {
			s.note = "保存失败，请检查目录权限"
		} else if err != nil {
			s.note = "请使用不重复的短名称，最多 48 个组件"
		} else {
			s.name, s.search, s.armed = "", "", ""
			s.summaries = nil
		}
	}
	Enter(c, ui.Column(c)).Padding(10).Radius(11).Gap(7).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			Symbol(c, LibraryIcon).TextColor(t.Accent)
			ui.Text(c, tr("组件库")).FontSize(14).FontWeight(600).SingleLine().Grow(1).Basis(0)
			ui.Text(c, fmt.Sprintf("%d / 48", len(s.Items))).FontSize(12).TextColor(t.TextMuted)
			if icon(shelfCancel, "关闭", false, false) {
				s.Open = false
			}
		})
		if s.Blocked {
			ui.Text(c, tr("保存失败，请检查目录权限")).TextColor(t.Warning)
			return
		}
		scope := "仅保存在此设备"
		if save == nil {
			scope = "仅本次连接有效"
		}
		ui.Text(c, tr(scope)).FontSize(12).TextColor(t.TextMuted)
		if fragment != nil {
			ui.Text(c, tr("保存子工作流")+"  ↓").FontSize(12).FontWeight(600).TextColor(t.Accent)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c, &s.name).Label(tr("组件名称")).Placeholder(tr("组件名称")).FontSize(13).Height(h).Radius(7).Border(1, InputBorder(c)).Padding(0, 8).Grow(1).Basis(0)
				if icon(shelfSave, "保存子工作流", true, strings.TrimSpace(s.name) == "") {
					raw, err := fragment()
					if err != nil || raw == "" {
						s.note = "请检查工作流"
					} else {
						change(s.name, raw)
					}
				}
			})
		}
		if len(s.Items) > 0 {
			ui.Box(c).Height(1).Background(t.Border)
			ui.Text(c, tr("插入子工作流")).FontSize(12).FontWeight(600).TextColor(t.TextMuted)
		}
		if len(s.Items) > 4 {
			ui.TextInput(c, &s.search).Label(tr("搜索组件")).Placeholder(tr("搜索组件")).Height(h).FontSize(13).Padding(0, 8).Radius(7).Border(1, InputBorder(c))
		}
		if s.note != "" {
			col := t.Warning
			if s.note == "已复制" {
				col = t.Accent
			}
			ui.Text(c, tr(s.note)).FontSize(12).TextColor(col)
		}
		if len(s.Items) == 0 && fragment == nil {
			ui.Text(c, tr("在节点详情保存子工作流")).FontSize(13).TextColor(t.TextMuted)
		}
		for _, v := range s.Items {
			if s.armed != v.Name && len(s.Items) > 4 && !strings.Contains(strings.ToLower(v.Name), strings.ToLower(strings.TrimSpace(s.search))) {
				continue
			}
			removed := false
			ui.Row(c.Key(v.Name)).Gap(3).AlignItems(ui.Center).Children(func() {
				b := Control(c).Label(tr("插入子工作流")+" · "+v.Name).Tooltip(tr("插入子工作流")).Grow(1).Basis(0).Radius(8).Padding(5, 6).Gap(6).AlignItems(ui.Center).Disabled(s.armed != "")
				fg := Selection(c, b, b, false)
				b.Children(func() {
					PressIcon(c, b, shelfAdd).TextColor(t.Accent)
					ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
						ui.Text(c, v.Name).FontWeight(550).FontSize(13).SingleLine()
						ui.Text(c, s.summary(c, v)).FontSize(11).SingleLine().TextColor(fg)
					})
				})
				if b.Clicked() && s.armed == "" {
					if insert(v.Template) {
						s.Open = false
					} else {
						s.note = "请检查工作流"
					}
				}
				if s.armed == v.Name {
					if icon(shelfCancel, "取消", false, false) {
						s.armed = ""
					}
					if icon(shelfCheck, "确认移除", true, false) {
						change(v.Name, "")
						removed = true
					}
				} else {
					if icon(shelfCopy, "复制子工作流", false, false) {
						c.WriteClipboard(v.Template)
						s.note = "已复制"
					}
					if icon(shelfDrop, "删除", false, false) {
						s.armed = v.Name
						s.note = ""
					}
				}
			})
			if removed || !s.Open {
				break
			}
		}
	})
}
func (s *Shelf) summary(c *ui.Context, v workflow.Component) string {
	if s.summaries == nil {
		s.summaries = map[string][2]string{}
	}
	meta, ok := s.summaries[v.Name]
	if !ok {
		r, err := workflow.ParseTemplate(v.Template)
		if err != nil {
			return ""
		}
		label := r.Image
		if r.Video != "" {
			label = r.Video
		}
		if label == "" {
			label = strings.ToUpper(r.Steps[len(r.Steps)-1].Tool)
		}
		meta = [2]string{fmt.Sprint(len(r.Steps)), label}
		s.summaries[v.Name] = meta
	}
	return fmt.Sprintf("%s %s  ·  %s", meta[0], locale.T(c, "步骤"), meta[1])
}
