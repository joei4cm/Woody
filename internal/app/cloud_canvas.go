package app

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workflow"
)

type cloudPanel struct {
	switchModel  string
	switchID     int
	client       workflow.Cloud
	open, plus   bool
	key, problem string
	cancel       context.CancelFunc
}

func (m *Model) canvasModels(local []string) []string {
	return append(m.cloud.client.Models(), local...)
}

func (m *Model) connectTapNow() {
	p := &m.cloud
	if p.cancel != nil {
		return
	}
	client, plus := p.client, p.plus
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	p.cancel, p.problem = cancel, ""
	go func() {
		defer cancel()
		next, err := client.ConnectTapNow(ctx, plus)
		m.mu.Lock()
		defer m.mu.Unlock()
		p.cancel = nil
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
		case err == nil:
			p.client = next
		case errors.Is(err, exec.ErrNotFound):
			p.problem = "npm install -g mcp-remote"
		case errors.Is(err, workflow.ErrCloudTools):
			p.problem = "未发现兼容的生成工具"
		default:
			p.problem = "请检查云端授权"
		}
		m.poke()
	}()
}

func (m *Model) cloudSettings(c *ui.Context, p paint, split bool) {
	d := &m.cloud
	tr := func(k string) string { return locale.T(c, k) }
	models := d.client.Models()
	hasKey := slices.Contains(models, workflow.Soul)
	tap := len(models)
	if hasKey {
		tap -= 3
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		assets.Symbol(c, assets.CloudIcon).TextColor(p.brand)
		ui.Text(c, tr("云端生成")).FontWeight(600).FontSize(15).Grow(1)
		if glyph(c, p, iconClose, tr("返回"), tr("返回"), false, false, true) {
			d.open = false
			d.key = ""
		}
	})
	card := func(name string, enabled bool, inner func()) {
		assets.Change(c, ui.Column(c).Gap(8).Radius(10).Padding(12).Background(p.subtle), enabled).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				col := p.ink3
				if enabled {
					col = p.green
				}
				statusDot(c, col)
				ui.Text(c, name).FontSize(14).FontWeight(600).Grow(1)
				if enabled {
					ui.Text(c, tr("已配置")).FontSize(12).TextColor(p.green)
				}
			})
			inner()
		})
	}
	content := func() {
		assets.Enter(c, ui.Column(c)).Gap(10).Children(func() {
			ui.Text(c, tr("密钥仅留在主机内存。完整权限设备可确认付费生成。")).FontSize(13).LineHeight(1.45).TextColor(p.ink2)
			card("Higgsfield", hasKey, func() {
				ui.Text(c, "Soul 2  ·  Seedance 2.0  /  4–15 s").FontSize(12).TextColor(p.ink2)
				if !hasKey {
					hint := "API Key"
					if workflow.HiggsfieldKey() != "" {
						hint = "API Key  ·  " + tr("已配置")
					}
					ui.TextInput(c.Key("cloud-key"), &d.key).Label("Higgsfield API Key").Password().Placeholder(hint).Border(1, p.lineStrong).Radius(7).Height(34)
				}
				ui.Row(c).Gap(5).Wrap().Children(func() {
					if hasKey {
						m.actionButton(c, p, tr("停用"), iconClose, false, d.cancel != nil, func() { m.disableCloud(true) })
					} else {
						key := strings.TrimSpace(d.key)
						if key == "" {
							key = workflow.HiggsfieldKey()
						}
						key = strings.TrimSpace(strings.TrimPrefix(key, "Key "))
						m.actionButton(c, p, tr("启用"), iconCheck, true, d.cancel != nil || len(key) < 8 || len(key) > 1024 || strings.ContainsAny(key, " \t\r\n"), func() {
							d.client = d.client.WithHiggsfield(key)
							d.key = ""
						})
					}
					m.actionButton(c, p, "API", iconForward, false, false, func() { c.OpenURL("https://open.higgsfield.ai/quick-start") })
				})
			})
			card("TapNow", tap > 0, func() {
				if tap > 0 {
					for _, name := range models {
						if provider := workflow.CloudProvider(name); provider != "Higgsfield" {
							ui.Text(c, fmt.Sprintf("%s  ·  MCP  × %d", provider, tap)).FontSize(13).TextColor(p.ink2)
							break
						}
					}
					m.actionButton(c, p, tr("停用"), iconClose, false, false, func() { m.disableCloud(false) })
					return
				}
				if d.cancel != nil {
					assets.Activity(c, p.brand)
					m.actionButton(c, p, tr("连接中")+" · "+tr("取消"), iconClose, false, false, d.cancel)
					return
				}
				region := "ai"
				if d.plus {
					region = "plus"
				}
				ui.Row(c).Height(32).Children(func() {
					choose(c, region, []option{{"ai", "app.tapnow.ai"}, {"plus", "TapNow .plus / .media / .tv"}}, func(v string) { d.plus = v == "plus" })
				})
				ui.Text(c, "MCP  ·  mcp-remote  ·  OAuth").FontSize(12).TextColor(p.ink2)
				ui.Row(c).Gap(5).Wrap().Children(func() {
					m.actionButton(c, p, tr("启用"), iconCheck, true, false, m.connectTapNow)
					m.actionButton(c, p, "MCP", iconForward, false, false, func() { c.OpenURL("https://docs.tapnow.ai/en/docs/mcp/add-a-custom-connector") })
				})
				if d.problem != "" {
					if strings.HasPrefix(d.problem, "npm ") {
						ui.Text(c, d.problem).FontSize(12).Selectable()
						m.actionButton(c, p, tr("复制命令"), iconClipFile, false, false, func() { c.WriteClipboard(d.problem) })
					} else {
						ui.Text(c, tr(d.problem)).FontSize(13).TextColor(p.amber)
						site := "https://app.tapnow.ai"
						if d.plus {
							site = "https://app.tapnow.plus"
						}
						m.actionButton(c, p, "TapNow ↗", iconForward, false, false, func() { c.OpenURL(site) })
					}
				}
			})
			m.actionButton(c, p, tr("返回"), iconBack, false, false, func() { d.open = false; d.key = "" })
		})
	}
	if split {
		ui.Scroll(c).Grow(1).Children(content)
	} else {
		content()
	}
}

// Disabling a provider must also stop the worker's immutable snapshot from
// submitting further nodes. A running remote job can still incur charges.
func (m *Model) disableCloud(higgsfield bool) {
	if higgsfield {
		m.cloud.client = m.cloud.client.WithHiggsfield("")
	} else {
		m.cloud.client = m.cloud.client.WithoutTapNow()
	}
	d := &m.director
	changed := false
	for i := range d.Tasks {
		r := &d.Tasks[i]
		if !r.CloudApproved || m.cloud.client.Ready(*r) {
			continue
		}
		if r.ID == d.active && d.cancel != nil {
			d.cancel()
		}
		if r.State == workflow.Waiting && !r.Due.IsZero() {
			r.State = workflow.Paused
			changed = true
		}
	}
	if changed {
		m.saveDirector()
		m.wakeDirector()
	}
}

func (m *Model) selectedCloud() string {
	id := m.director.selected
	if id >= 0 && id < len(m.director.proposal.Steps) && m.director.proposal.Steps[id].Tool == "shot" {
		return workflow.CloudProvider(m.canvasModel())
	}
	if id >= firstClip && id-firstClip < len(m.director.Clips) {
		return workflow.CloudProvider(m.director.Clips[id-firstClip].Model)
	}
	return ""
}
