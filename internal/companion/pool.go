package companion

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

func hasPool(w *link.Workbench) bool {
	return w != nil && w.Cluster != nil && slices.ContainsFunc(w.Cluster.Nodes, func(n link.Machine) bool { return !n.Incoming })
}
func (m *Model) routeValid(h *host, node, peer string) bool {
	if node == link.Pool {
		return hasPool(h.view.Work) && peer != ""
	}
	return peer != "" && m.destination(node) != nil
}
func (m *Model) pairPool(h, d *host, remove string) {
	var ticket *link.WriteTicket
	if strings.HasPrefix(remove, "retry/") {
		if !fullAccess(h) || h.busy {
			return
		}
		var ok bool
		ticket, ok = h.reserveWrite("pool-retry")
		if !ok {
			return
		}
	}
	from, origin := h.client, h.view.Work.Node
	h.busy = true
	h.notice = ""
	h.armed = ""
	var target link.Client
	var node string
	if d != nil {
		target, node = d.client, d.view.Work.Node
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		var e error
		if id, ok := strings.CutPrefix(remove, "retry/"); ok {
			_, e = from.GitHub(ctx, link.GitHubRequest{Action: "pool-retry", Ticket: ticket, Revision: origin, Body: id})
		} else if remove != "" {
			_, e = from.GitHub(ctx, link.GitHubRequest{Action: "pool-remove", Revision: origin, Base: remove})
		} else {
			_, e = target.GitHub(ctx, link.GitHubRequest{Action: "pool-allow", Revision: node, Base: origin, Title: strings.TrimPrefix(from.Endpoint, "https://")})
			if e == nil {
				_, e = from.GitHub(ctx, link.GitHubRequest{Action: "pool-join", Revision: origin, Base: node, Title: strings.TrimPrefix(target.Endpoint, "https://"), Body: target.Endpoint})
				if e != nil {
					// Never remove an established grant on a lost acknowledgement.
					if v, err := from.Fetch(ctx); err == nil && v.Work != nil && v.Work.Node == origin {
						if v.Work.Cluster == nil || !slices.ContainsFunc(v.Work.Cluster.Nodes, func(n link.Machine) bool { return n.Node == node }) {
							_, _ = target.GitHub(ctx, link.GitHubRequest{Action: "pool-remove", Revision: node, Base: origin})
						}
					}
				}
			}
		}
		m.mu.Lock()
		if ticket != nil && slices.Contains(m.hosts, h) {
			h.finishWrite(ticket, e)
		}
		if e != nil {
			h.notice = e.Error()
		}
		h.busy = false
		h.next = time.Time{}
		if d != nil {
			d.next = time.Time{}
		}
		m.mu.Unlock()
		m.refresh()
	}()
}
func (m *Model) poolPage(c *ui.Context, h *host) {
	w := h.view.Work
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if glyph(c, back, locale.T(c, "返回"), false, false) {
			h.panel = ""
			h.armed = ""
		}
		title(c, locale.T(c, "协作主机"))
	})
	muted(c, locale.T(c, "主机可独立运行 Agent 和传输文件。断开手机不会撤销主机间的授权。"))
	if x := w.Cluster; x != nil {
		jobs := x.Tasks
		if h.focusedTask != "" {
			jobs = slices.Clone(jobs)
			if i := slices.IndexFunc(jobs, func(a link.Activity) bool { return a.ID == h.focusedTask }); i > 0 {
				jobs[0], jobs[i] = jobs[i], jobs[0]
			}
		}
		for _, a := range jobs {
			if !a.Retry {
				continue
			}
			card(c, func() {
				muted(c, locale.T(c, "执行曾中断，请先核对外部操作再重试。"))
				ui.Text(c, a.Member+" · "+a.Scope).Bold().FontSize(13)
				ui.Text(c, a.Goal).Selectable().FontSize(14)
				if m.button(c, locale.T(c, "确认执行"), true, h.busy || h.outstanding != nil) {
					m.pairPool(h, nil, "retry/"+a.ID)
				}
			})
		}
		activities(c, x)
		for _, n := range x.Nodes {
			card(c, func() {
				state := locale.T(c, "离线")
				if n.Online {
					state = locale.T(c, "执行中")
					if n.Ready {
						state = locale.T(c, "已就绪")
					}
				}
				if n.Incoming {
					state = locale.T(c, "接收任务")
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					assets.Inline(c, devices).TextColor(c.Theme().Accent)
					ui.Text(c, n.Name).FontSize(14).Bold().Grow(1).SingleLine()
					tag(c, state, c.Theme().Accent)
				})
				if n.Platform != "" {
					muted(c, strings.Join([]string{n.Project, n.Platform, fmt.Sprintf(locale.T(c, "%d 名成员"), len(n.Writers))}, "  ·  "))
				}
				for _, a := range n.Writers {
					ui.Text(c, a.Name).SingleLine().FontSize(13)
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					muted(c, fmt.Sprintf("%.8s  ·  %s", n.Node, expiry(c, n.Until)))
					ui.Box(c).Grow(1)
					if h.armed == "remove"+n.Node {
						if m.button(c, locale.T(c, "确认"), true, h.busy) {
							m.pairPool(h, nil, n.Node)
						}
						if glyph(c, xmark, locale.T(c, "取消"), false, false) {
							h.armed = ""
						}
					} else if m.button(c, locale.T(c, "撤销"), false, h.busy) {
						h.armed = "remove" + n.Node
					}
				})
			})
		}
	}
	listed := false
	for _, d := range m.hosts {
		if h == d || !fullAccess(d) || d.view.Work.Node == "" || w.Cluster != nil && slices.ContainsFunc(w.Cluster.Nodes, func(n link.Machine) bool { return n.Node == d.view.Work.Node }) {
			continue
		}
		if !listed {
			line(c)
			title(c, locale.T(c, "执行主机"))
			listed = true
		}
		node := d.view.Work.Node
		if rowItem(c, strings.TrimPrefix(d.client.ActiveEndpoint(), "https://"), fmt.Sprintf("%s  ·  %.8s", d.view.Project, node), h.armed == node, h.busy) {
			h.armed = node
		}
		if h.armed == node {
			muted(c, h.view.Project+"   →   "+d.view.Project)
			if m.button(c, locale.T(c, "确认"), true, h.busy) {
				m.pairPool(h, d, "")
			}
			if m.button(c, locale.T(c, "取消"), false, h.busy) {
				h.armed = ""
			}
		}
	}
}
func activities(c *ui.Context, x *link.Cluster) {
	if x == nil {
		return
	}
	if x.Warning != "" {
		muted(c, locale.T(c, x.Warning))
	}
	if len(x.Tasks) == 0 && x.Bytes == 0 {
		return
	}
	card(c, func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if len(x.Tasks) == 0 {
				title(c, locale.T(c, "交付物"))
			} else {
				title(c, locale.T(c, "后台任务"))
			}
			ui.Box(c).Grow(1)
			muted(c, byteLabel(int(x.Bytes))+" / 512 MiB")
		})
		for i, a := range x.Tasks {
			state := locale.T(c, label(a.State))
			if a.State == "transfer" && a.Size > 0 {
				state = fmt.Sprintf("%d%%", a.Sent*100/a.Size)
			}
			assets.Enter(c, ui.Row(c).Key(fmt.Sprint(i)+a.ID+a.State).Gap(8).AlignItems(ui.Center)).Children(func() {
				ui.Text(c, fmt.Sprintf("%02d", i+1)).FontSize(12).TextColor(c.Theme().Accent)
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					ui.Text(c, a.Scope).SingleLine().FontSize(13)
					ui.Text(c, a.Name).SingleLine().FontSize(11).TextColor(c.Theme().TextMuted)
				})
				tag(c, state, c.Theme().Accent)
			})
		}
	})
}
