package companion

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

func (m *Model) destination(node string) *host {
	for _, d := range m.hosts {
		if node != "" && fullAccess(d) && d.view.Work.Node == node {
			return d
		}
	}
	return nil
}
func (m *Model) destinationPicker(c *ui.Context, h *host, j *link.Assignment) {
	ids, names := []string{""}, []string{locale.T(c, "本地工作区")}
	for _, d := range m.hosts {
		if d == h || !fullAccess(d) || d.view.Work.Node == "" {
			continue
		}
		ids = append(ids, d.view.Work.Node)
		names = append(names, strings.TrimPrefix(d.client.Endpoint, "https://"))
	}
	if len(ids) == 1 && j.Node == "" {
		return
	}
	names[0] = locale.T(c, "本地工作区") + "  ·  " + strings.TrimPrefix(h.client.Endpoint, "https://")
	old := j.Node
	pick(c, &j.Node, ids, names, locale.T(c, "离线"))
	if j.Node != old {
		j.Peer = ""
	}
	if dst := m.destination(j.Node); dst != nil {
		var writers []link.Preset
		for _, p := range dst.view.Work.Members {
			if !p.Disabled && p.Writer {
				writers = append(writers, link.Preset{ID: p.ID, Name: p.Name})
			}
		}
		hubPicker(c, writers, &j.Peer)
		muted(c, locale.T(c, "本机成员仅在确认接管后执行"))
	}
}

type trip struct {
	node, problem string
	busy, confirm bool
	next          time.Time
	result        link.PeerResult
	tool          *link.ToolRequest
}

// Poll by ID only. Never replay a start, an approval or a result on timeout.
func (m *Model) contact(dst *host, t *trip, d *link.Dispatch, action string) {
	if t.busy || !fullAccess(dst) || dst.view.Work.Node != d.Node {
		return
	}
	q := link.GitHubRequest{Action: action, Dispatch: &link.Dispatch{ID: d.ID}}
	if action == "peer-start" {
		q.Dispatch = d
		q.Revision = dst.view.Work.Revision
	}
	if t.tool != nil && (action == "peer-allow" || action == "peer-deny") {
		q.Body = t.tool.ID
	}
	client := dst.client
	t.busy = true
	go func() {
		v, e := client.GitHub(context.Background(), q)
		m.mu.Lock()
		defer func() { m.mu.Unlock(); m.refresh() }()
		t.busy = false
		t.next = time.Now().Add(2 * time.Second)
		if e != nil || v.Result == nil || v.Result.ID != d.ID {
			t.problem = "请求结果未知，请核对最新状态后再操作"
			if e != nil {
				t.problem = e.Error()
			}
			t.result = link.PeerResult{}
			t.tool = nil
			return
		}
		if action != "peer-read" || v.Result.State != "waiting" {
			t.problem = ""
		}
		t.result = *v.Result
		t.tool = v.Tool
	}()
}

func (m *Model) dispatchCard(c *ui.Context, h *host, i int, j link.Assignment) {
	g, d, dst := h.hub, j.Dispatch, m.destination(j.Node)
	name := locale.T(c, "离线")
	if dst != nil {
		name = strings.TrimPrefix(dst.client.Endpoint, "https://")
	}
	who := j.Peer
	if dst != nil {
		for _, member := range dst.view.Work.Members {
			if member.ID == j.Peer {
				who = member.Name
				break
			}
		}
	}
	ui.Text(c, "→  "+name+"   /   "+who).TextColor(c.Theme().Accent).FontWeight(600).FontSize(13)
	if d == nil {
		return
	}
	if g.trips == nil {
		g.trips = map[string]*trip{}
	}
	if g.trips[d.ID] == nil {
		g.trips[d.ID] = &trip{node: j.Node}
	}
	t := g.trips[d.ID]
	assets.Enter(c, ui.Column(c).Key(d.ID).Gap(7).Padding(10).Radius(9).Background(c.Theme().Surface)).Children(func() {
		muted(c, fmt.Sprintf("Git  %.10s   ·   #%.8s", d.Base, d.ID))
		if dst != nil && d.Node == j.Node && d.Member == j.Peer && d.Repo == g.view.Repo {
			if !t.busy && time.Now().After(t.next) && (t.result.State == "" || t.result.State == "running") {
				m.contact(dst, t, d, "peer-read")
			}
			if t.problem != "" {
				muted(c, locale.T(c, t.problem))
			}
			switch t.result.State {
			case "waiting":
				if !dst.view.Work.Ready {
					muted(c, locale.T(c, "先处理当前任务"))
				}
				muted(c, locale.T(c, "将由主机的 Agent 执行此计划，可能写入文件、调用外部服务并产生费用。"))
				if m.button(c, locale.T(c, "确认并执行"), true, t.busy || g.sending || g.problem != "" || !dst.view.Work.Ready) {
					m.contact(dst, t, d, "peer-start")
				}
			case "running":
				tag(c, locale.T(c, "执行中"), c.Theme().Accent)
				if req := t.tool; req != nil {
					ui.Text(c, req.Kind+"   ·   "+req.Title+"\n"+req.Input).FontSize(13).Selectable()
					if m.button(c, locale.T(c, "拒绝"), false, t.busy) {
						m.contact(dst, t, d, "peer-deny")
					}
					if m.button(c, locale.T(c, "仅允许一次"), true, t.busy) {
						m.contact(dst, t, d, "peer-allow")
					}
				}
			case "ready":
				m.diff(c, string(t.result.Patch))
				if m.button(c, locale.T(c, "接收改动并验证"), true, g.sending) {
					m.exchange(h, link.GitHubRequest{Action: "receive", Number: i + 1, Result: &t.result})
				}
			case "closed", "failed":
				muted(c, locale.T(c, "代理执行失败")+"  ·  "+locale.T(c, t.result.Problem))
			}
		}
		if t.confirm {
			muted(c, locale.T(c, "接管后将拒收旧主机的结果"))
			if m.button(c, locale.T(c, "确认")+"  ·  "+j.Member, true, g.sending) {
				m.exchange(h, link.GitHubRequest{Action: "takeover", Number: i + 1, Result: &link.PeerResult{ID: d.ID}})
			}
			if m.button(c, locale.T(c, "取消"), false, false) {
				t.confirm = false
			}
		} else if m.button(c, locale.T(c, "本机接管"), false, g.sending) {
			t.confirm = true
		}
	})
}

func reviewReady(v link.GitHubView, checked []bool) bool {
	for i, r := range v.Evidence {
		if r.Required && !r.Accepted && (i >= len(checked) || !checked[i]) {
			return false
		}
	}
	return true
}
func showEvidence(c *ui.Context, v link.GitHubView, checked []bool) {
	if len(v.Evidence) == 0 {
		return
	}
	title(c, fmt.Sprintf("%s   ·   %.10s", locale.T(c, "验收标准"), v.Tree))
	muted(c, locale.T(c, "整体验证，单项需人工核对")+"   ·   "+v.Directory+"  "+v.Test)
	if v.CI {
		if v.Passed {
			tag(c, "CI ✓", c.Theme().Success)
		}
		if v.Reviewed {
			tag(c, locale.T(c, "代码审查")+" ✓", c.Theme().Success)
		}
	}
	for i, r := range v.Evidence {
		card(c, func() {
			owner := r.Member
			if r.Host != "" {
				owner = fmt.Sprintf("%.8s  /  %s", r.Host, r.Member)
			}
			if r.Accepted {
				owner = "✓   " + owner
			}
			muted(c, fmt.Sprintf("%02d   %s   ·   %s", i+1, owner, r.Scope))
			ui.Text(c, r.Criterion).FontSize(14).Selectable()
			files := strings.Join(r.Files, "   ·   ")
			if files == "" {
				files = locale.T(c, "没有文件差异")
			}
			if files != r.Scope {
				muted(c, files)
			}
			if r.Required && !r.Accepted && i < len(checked) {
				ui.Checkbox(c, &checked[i], fmt.Sprintf("%s   %02d", locale.T(c, "确认"), i+1))
			}
		})
	}
}
