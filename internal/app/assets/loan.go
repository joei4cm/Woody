package assets

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

var loanAgent, loanClose, loanSend, loanDevices = Icon("agent-local"), Icon("close"), Icon("send-up"), Icon("devices")

const NewLoanPlan = "请先保留或回退，再为远端成员创建新计划。"
const LoanNotice = "目标、路径和代码片段会发送给远端成员及其模型服务。请在项目主机上核对差异，再批准验证。"
const LendingNotice = "允许这台主机使用所选成员的模型额度，不开放本机文件或终端。"

type Lending struct{ Node, ID string }

func (x *Lending) Pick(c *ui.Context, n link.Machine, options []link.Preset, touch bool, apply func(string)) {
	if !n.Incoming {
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	h := float32(32)
	if touch {
		h = 48
	}
	active := n.Lending != ""
	if x.Node != n.Node && !active {
		if len(options) == 0 {
			return
		}
		b := Control(c).Height(h).Radius(7).Label(tr("共享成员")).Gap(7).AlignItems(ui.Center).Padding(0, 7)
		b.Children(func() { Inline(c, loanAgent).TextColor(c.Theme().Accent); ui.Text(c, tr("共享成员")).FontSize(13) })
		if b.Clicked() {
			x.Node, x.ID = n.Node, options[0].ID
		}
		return
	}
	Enter(c, ui.Column(c).Key(n.Node+"-lend").Gap(6).Padding(10).Radius(9).Background(c.Theme().Surface)).Children(func() {
		ui.Text(c, tr(LendingNotice)).FontSize(12).TextColor(c.Theme().TextMuted)
		label := tr("停止共享")
		if !active {
			label = tr("共享成员")
		}
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			if active {
				name := n.Lending
				for _, o := range options {
					if o.ID == n.Lending {
						name = o.Name
					}
				}
				ui.Text(c, name).Grow(1).Basis(0).SingleLine().FontSize(13).FontWeight(550)
			} else {
				var names []string
				var selected string
				for i, o := range options {
					name := fmt.Sprintf("%02d  %s", i+1, o.Name)
					names = append(names, name)
					if o.ID == x.ID {
						selected = name
					}
				}
				if ui.Select(c, &selected, names).Label(label).Height(h).Grow(1).Basis(0).Changed() {
					if i := slices.Index(names, selected); i >= 0 {
						x.ID = options[i].ID
					}
				}
				close := Control(c).Size(h, h).Center().Label(tr("取消"))
				close.Children(func() { PressIcon(c, close, loanClose) })
				if close.Clicked() {
					*x = Lending{}
					return
				}
			}
			b := Control(c).Height(h).Padding(0, 9).Label(label).Radius(7).Background(c.Theme().Accent.Alpha(.10)).Center()
			b.Children(func() { ui.Text(c, label).FontSize(13).TextColor(c.Theme().Accent).FontWeight(550) })
			if b.Clicked() {
				id := x.ID
				if active {
					id = ""
				}
				apply(id)
				*x = Lending{}
			}
		})
	})
}

type Guidance map[string]string

func (g *Guidance) Show(c *ui.Context, tasks []link.Activity, touch, locked bool, submit func(link.Activity, string)) {
	for id := range *g {
		if !slices.ContainsFunc(tasks, func(a link.Activity) bool { return a.ID == id }) {
			delete(*g, id)
		}
	}
	for _, a := range tasks {
		if a.Round == 0 || a.State != "running" && a.State != "offline" {
			continue
		}
		if *g == nil {
			*g = Guidance{}
		}
		t := c.Theme()
		Enter(c, ui.Column(c).Key("instruction-"+a.ID).Gap(6).Padding(9, 12).Radius(10).Background(t.Surface)).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				Inline(c, loanDevices).TextColor(t.Accent)
				ui.Text(c, a.Name).FontWeight(550).FontSize(13).Grow(1).Basis(0).SingleLine().Tooltip(a.Name)
				Change(c, ui.Text(c, fmt.Sprintf("↻ %02d", a.Round)), a.Round).FontSize(12).TextColor(t.Accent)
			})
			status := a.Scope
			if a.State == "offline" {
				status += "  ·  " + locale.T(c, "离线")
			}
			if a.Pending > 0 {
				status += "  ·  " + locale.T(c, "下一轮") + fmt.Sprintf(" +%d", a.Pending)
			}
			if a.Delivered > 0 {
				status += "  ·  " + locale.T(c, "已送达") + fmt.Sprintf(" %d", a.Delivered)
			}
			ui.Text(c, status).FontSize(12).TextColor(t.TextMuted)
			if a.Steering == "" {
				return
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				h := float32(32)
				if touch {
					h = 48
				}
				text := (*g)[a.ID]
				label := locale.T(c, "追加指令")
				Field(c, &text, h).Grow(1).Basis(0).FontSize(13).Label(label).Placeholder(label + "  ·  " + locale.T(c, "下一轮"))
				(*g)[a.ID] = text
				if Send(c, loanSend, label, label, locked || strings.TrimSpace(text) == "" || len(text) > 1000, h) {
					submit(a, text)
				}
			})
		})
	}
}
