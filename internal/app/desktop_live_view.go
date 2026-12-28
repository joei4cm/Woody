package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// Incoming changes briefly tint only the affected cards. No ambient loop or
// positional animation changes the hit target underneath the pointer.
func (l *desktopLive) accent(c *ui.Context, p paint, card ui.Element, id int) {
	if l.conflict != nil && slices.Contains(l.conflict.ids, id) {
		card.Border(2, p.amber).Background(p.amberBg)
		return
	}
	if !l.flash[id] || !card.InView() || !c.WindowActive() || c.Preferences().ReduceMotion || c.Preferences().HighContrast {
		return
	}
	const duration = 650 * time.Millisecond
	if elapsed := c.Now().Sub(l.received); elapsed >= 0 && elapsed < duration {
		k := 1 - float32(elapsed)/float32(duration)
		card.Background(p.elevated.Mix(p.brand, .16*k*k))
		c.After(time.Second / 30)
	}
}

func (m *Model) liveBadge(c *ui.Context, p paint) {
	d := &m.director
	r := m.liveRoom()
	if r == nil {
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	color, label := p.ink2, tr("加入协作")
	if l := d.live; l != nil {
		count := 0
		for _, dev := range m.sharing.host.Devices() {
			if m.liveMember(dev) {
				count++
			}
		}
		color, label = p.green, fmt.Sprintf("%s · %d", tr("实时协作"), count+1)
		switch {
		case l.conflict != nil:
			color, label = p.amber, tr("同步冲突")
		case l.problem != "":
			color, label = p.red, tr("未同步")
		case l.dirty:
			color = p.amber
		case r.Submitted:
			label = tr("主机已接收操作")
		}
	}
	b := assets.Control(c).Label(tr("跨设备接续")).Tooltip(tr("跨设备接续")).Height(30).Gap(6).Padding(0, 9).AlignItems(ui.Center).Radius(8).Background(color.Alpha(.08))
	if b.Hovered() || d.transfer.open && d.transfer.boards == nil {
		b.Background(color.Alpha(.15))
	}
	b.Children(func() {
		assets.PressIcon(c, b, iconDevices).TextColor(color)
		ui.Text(c, label).FontSize(12).FontWeight(550).TextColor(color).SingleLine().Shrink(1)
		if d.live != nil && r.Author != "" && r.Author != "Woody" {
			assets.Change(c, ui.Row(c).MaxWidth(140), r.Version).Children(func() {
				ui.Text(c, r.Author).FontSize(12).TextColor(p.ink2).SingleLine().Shrink(1).Tooltip(tr("最新编辑") + " · " + r.Author)
			})
		}
	})
	if b.Clicked() {
		d.transfer = canvasTransfer{open: !d.transfer.open || d.transfer.boards != nil}
	}
}

func (m *Model) liveControls(c *ui.Context, p paint) {
	d := &m.director
	r := m.liveRoom()
	l := d.live
	tr := func(k string) string { return locale.T(c, k) }
	blocked := d.planning || m.creative.cancel != nil || d.reviewing
	fail := func(err error) {
		if err != nil {
			d.problem = "保存失败，请检查目录权限"
			if err == changed {
				d.problem = "请检查工作流"
			}
		} else {
			d.problem = ""
		}
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		assets.Inline(c, iconFlow).TextColor(p.brand)
		ui.Text(c, tr("实时协作")).FontWeight(600).FontSize(13)
		if r != nil {
			ui.Text(c, tr("最新编辑")+" · "+r.Author).FontSize(12).TextColor(p.ink2).SingleLine().Shrink(1)
		}
		ui.Spacer(c)
		if l == nil {
			label := tr("开始协作")
			if r != nil {
				label = tr("加入协作")
				ui.Text(c, r.Name).FontSize(13).FontWeight(550).MaxWidth(180).SingleLine().Shrink(1)
				if d.nodeCount() > 0 {
					m.actionButton(c, p, tr("开始协作"), iconPlus, false, blocked || d.transfer.device != nil || len(m.liveBoards()) >= maxLiveBoards, func() { fail(m.enterDesktopLive(true)) })
				}
			}
			m.actionButton(c, p, label, iconForward, true, blocked || d.transfer.device != nil, func() { fail(m.enterDesktopLive(r == nil)) })
			return
		}
		if r == nil {
			return
		}
		canExit := !blocked && m.canLeaveBoard()
		if canExit && d.transfer.endVersion != "" && d.transfer.endVersion == r.Version {
			ui.Text(c, tr("结束协作")).FontSize(13).TextColor(p.amber)
			m.actionButton(c, p, tr("取消"), iconClose, false, false, func() { d.transfer.endVersion = "" })
			m.actionButton(c, p, tr("确认停止"), iconStop, true, false, func() {
				err := m.endLive()
				if err == nil {
					m.detachDesktopLive()
				}
				fail(err)
			})
			return
		}
		d.transfer.endVersion = ""
		m.actionButton(c, p, tr("退出协作"), iconBack, false, !canExit, func() { m.detachDesktopLive() })
		m.actionButton(c, p, tr("结束协作"), iconStop, false, !canExit, func() { d.transfer.endVersion = r.Version })
	})
	if !d.transfer.open {
		return
	}
	ui.Text(c, tr("选中设备可查看并编辑此画布和引用的图片，后续修改自动同步。")).FontSize(12).TextColor(p.ink2)
	if l == nil || r == nil {
		return
	}
	for _, dev := range m.sharing.host.Devices() {
		if !dev.CanReceiveDraft() {
			continue
		}
		member := m.liveMember(dev)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			col := p.ink3
			if member {
				col = p.green
			}
			assets.Inline(c, iconDevices).TextColor(col)
			ui.Text(c, deviceLabel(dev)).FontSize(13).Grow(1).Basis(0).SingleLine().Tooltip(deviceLabel(dev))
			if member {
				for _, a := range l.activity.peers {
					if a.Name == deviceLabel(dev) {
						d.boardEditorLink(c, p, a, true)
					}
				}
				assets.Inline(c, iconCheck).TextColor(col)
				m.actionButton(c, p, tr("撤销"), iconClose, false, false, func() { fail(m.setLiveMember(dev, false)) })
			} else {
				m.actionButton(c, p, tr("邀请"), iconPlus, false, l.conflict != nil || l.problem != "", func() { fail(m.setLiveMember(dev, true)) })
			}
		})
	}
}

func liveDifference(c *ui.Context, g, other workflow.Canvas, id int) string {
	if id == 0 {
		return fmt.Sprintf("%s · %d · %s %s", locale.T(c, "步骤"), len(g.Nodes), g.Image, g.Aspect)
	}
	n := g.Node(id)
	if n == nil {
		return locale.T(c, "删除")
	}
	i := slices.IndexFunc(g.Nodes, func(x workflow.CanvasNode) bool { return x.ID == id })
	details := []string{fmt.Sprintf("%02d %s", i+1, locale.T(c, planTools[n.Tool].name))}
	peer := other.Node(id)
	if peer == nil || !slices.Equal(n.Inputs, peer.Inputs) {
		for _, in := range n.Inputs {
			k := slices.IndexFunc(g.Nodes, func(x workflow.CanvasNode) bool { return x.ID == in })
			details = append(details, fmt.Sprintf("← %02d", k+1))
		}
	}
	if text := n.Sampling.Continuity.Prompt(n.Text); text != "" && (peer == nil || peer.Sampling.Continuity.Prompt(peer.Text) != text) {
		details = append(details, text)
	}
	if n.Tool == "video" && (peer == nil || peer.Trim != n.Trim) {
		details = append(details, locale.T(c, "保留区间")+" · "+n.Trim.String())
	}
	if (n.Tool == "video" || n.Tool == "shot") && (peer == nil || n.Sampling != peer.Sampling || n.Model != peer.Model || n.Frame != peer.Frame || g.Image != other.Image) {
		model := n.Model
		if n.Tool == "shot" {
			model = g.Image
		}
		if model != "" {
			details = append(details, model)
		}
		if n.Sampling.Valid(model, g.Aspect) {
			details = append(details, n.Sampling.Summary(model, g.Aspect))
		}
		if n.Sampling.Negative != "" {
			details = append(details, "− "+n.Sampling.Negative)
		}
		if n.Frame != "" {
			details = append(details, "PNG · "+limited(n.Frame, 6))
		}
	}
	if peer == nil || n.X != peer.X || n.Y != peer.Y {
		details = append(details, fmt.Sprintf("X %.1f  Y %.1f", n.X, n.Y))
	}
	return strings.Join(details, " · ")
}

func (m *Model) liveNotices(c *ui.Context, p paint) {
	l := m.director.live
	tr := func(k string) string { return locale.T(c, k) }
	if l.problem != "" {
		ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr(l.problem)).FontSize(13).TextColor(p.red)
			m.actionButton(c, p, tr("刷新"), iconRetry, false, false, func() { l.problem = "" })
		})
	}
	cf := l.conflict
	if cf == nil {
		return
	}
	r := m.liveRoom()
	if r == nil || r.Version != cf.version {
		return
	}
	assets.Enter(c, ui.Column(c)).Gap(6).Radius(10).Background(p.amberBg).Padding(8, 12).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			assets.Inline(c, iconUnverified).TextColor(p.amber)
			ui.Text(c, tr("同步冲突")).FontWeight(600).FontSize(13)
			ui.Spacer(c)
			m.actionButton(c, p, tr("使用共享版本"), iconDevices, false, false, func() { m.resolveDesktopLive(cf, false, c.Now()) })
			m.actionButton(c, p, tr("保留我的版本"), iconCheck, false, false, func() { m.resolveDesktopLive(cf, true, c.Now()) })
		})
		ui.Row(c).Gap(10).Children(func() {
			for i, g := range []workflow.Canvas{cf.local, cf.remote} {
				ui.Column(c).Basis(0).Grow(1).Gap(4).Children(func() {
					title := tr("仅限本机")
					other := cf.remote
					if i == 1 {
						title = tr("最新编辑") + " · " + r.Author
						other = cf.local
					}
					ui.Text(c, title).FontSize(12).FontWeight(550).TextColor(p.ink2)
					for _, id := range cf.ids {
						value := liveDifference(c, g, other, id)
						ui.Text(c, value).FontSize(13).MaxLines(3).Selectable().Tooltip(limited(value, 500))
					}
				})
			}
		})
	})
}
