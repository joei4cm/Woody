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

func (m *Model) destination(node string) *host {
	for _, d := range m.hosts {
		if node != "" && fullAccess(d) && d.view.Work.Node == node {
			return d
		}
	}
	return nil
}

func peerName(dst *host, id string) string {
	if dst != nil {
		if name := findMember(dst.view.Work, id).Name; name != "" {
			return name
		}
	}
	return id
}

func (m *Model) destinationPicker(c *ui.Context, h *host, j *link.Assignment, reader bool) {
	ids, names := []string{""}, []string{locale.T(c, "本地工作区")}
	if !reader && hasPool(h.view.Work) {
		ids = append(ids, link.Pool)
		names = append(names, locale.T(c, "协作主机"))
	}
	for _, d := range m.hosts {
		if d == h || !fullAccess(d) || d.view.Work.Node == "" {
			continue
		}
		ids = append(ids, d.view.Work.Node)
		names = append(names, strings.TrimPrefix(d.client.ActiveEndpoint(), "https://"))
	}
	if len(ids) == 1 && j.Node == "" {
		return
	}
	names[0] = locale.T(c, "本地工作区") + "  ·  " + strings.TrimPrefix(h.client.ActiveEndpoint(), "https://")
	old := j.Node
	pick(c, &j.Node, ids, names, locale.T(c, "离线"))
	if j.Node != old {
		j.Peer = ""
	}
	if j.Node == link.Pool && !reader && hasPool(h.view.Work) {
		if j.Peer == "" {
			j.Peer = link.Auto
		}
		ids, names := []string{link.Auto}, []string{locale.T(c, "自动分配")}
		for _, n := range h.view.Work.Cluster.Nodes {
			if n.Incoming {
				continue
			}
			if a := n.Loan; a != nil && n.Online {
				ids = append(ids, link.Borrow+n.Node+"/"+a.ID)
				names = append(names, locale.T(c, "远端成员")+" · "+a.Name+" @ "+n.Name)
			}
			for _, a := range n.Writers {
				ids = append(ids, n.Node+"/"+a.ID)
				names = append(names, n.Name+" · "+a.Name)
			}
		}
		pick(c, &j.Peer, ids, names, locale.T(c, "离线"))
		if strings.HasPrefix(j.Peer, link.Borrow) {
			loanSummary(c, h, j.Peer)
			return
		}
		muted(c, locale.T(c, "确认计划后自动派发、接收并验证。验收由你决定。"))
		return
	}
	if dst := m.destination(j.Node); dst != nil {
		var writers []link.Preset
		for _, p := range dst.view.Work.Members {
			if !p.Disabled && (reader && p.Reader || !reader && p.Writer) {
				writers = append(writers, link.Preset{ID: p.ID, Name: p.Name})
			}
		}
		hubPicker(c, writers, &j.Peer)
		if !reader {
			muted(c, locale.T(c, "本机成员仅在确认接管后执行"))
		}
	}
}

type trip struct {
	sent, total int

	node, problem string
	busy, confirm bool
	next          time.Time
	result        link.PeerResult
	tool          *link.ToolRequest
}

// Poll by ID only. Never replay a start, an approval or a result on timeout.
func (m *Model) contact(src, dst *host, t *trip, d *link.Dispatch, action string) {
	if t.busy || !fullAccess(dst) || dst.view.Work.Node != d.Node {
		return
	}
	q := link.GitHubRequest{Action: action, Dispatch: &link.Dispatch{ID: d.ID}}
	if action == "peer-start" {
		q.Dispatch = d
		q.Revision = dst.view.Work.Revision
	}
	if action == "peer-allow" || action == "peer-deny" {
		if t.tool == nil {
			return
		}
		q.Body = t.tool.ID
		if !dst.reserveApproval(&q) {
			return
		}
	}
	client, origin := dst.client, src.client
	t.busy = true
	go func() {
		var v link.GitHubView
		var e error
		if action == "peer-start" && d.Input.Size != 0 {
			e = m.copyArtifact(t, origin, client, d.ID, false, d.Input)
		}
		if e == nil {
			v, e = client.GitHub(context.Background(), q)
		}
		m.mu.Lock()
		defer func() { m.mu.Unlock(); m.refresh() }()
		if q.Ticket != nil && slices.Contains(m.hosts, dst) {
			dst.finishWrite(q.Ticket, e)
			dst.next = time.Time{}
		}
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
	if j.Node == link.Pool {
		if strings.HasPrefix(j.Peer, link.Borrow) {
			loanSummary(c, h, j.Peer)
			return
		}
		muted(c, locale.T(c, "确认计划后自动派发、接收并验证。验收由你决定。"))
		return
	}
	g, d, dst := h.hub, j.Dispatch, m.destination(j.Node)
	ordinary := j.Index != 0
	if ordinary {
		if h.workTrips == nil {
			h.workTrips = map[string]*trip{}
		}
		g = &hubState{trips: h.workTrips, view: link.GitHubView{Repo: "git"}}
	}
	name := locale.T(c, "离线")
	if dst != nil {
		name = strings.TrimPrefix(dst.client.ActiveEndpoint(), "https://")
	}
	who := peerName(dst, j.Peer)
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
		if d.Input.Size != 0 || d.Context != "" {
			tag(c, locale.T(c, "上游交接"), c.Theme().Accent)
			artifact(c, d.Input)
			if d.Context != "" {
				ui.Text(c, d.Context).Selectable().FontSize(12)
			}
		}
		if t.busy && t.total > 0 {
			muted(c, fmt.Sprintf("%s   %d%%  ·  %s", locale.T(c, "传输中"), 100*t.sent/t.total, byteLabel(t.total)))
		}
		if t.problem != "" {
			muted(c, locale.T(c, t.problem))
		}
		if dst != nil && d.Node == j.Node && d.Member == j.Peer && d.Repo == g.view.Repo {
			if !t.busy && time.Now().After(t.next) && (t.result.State == "" || t.result.State == "running") {
				m.contact(h, dst, t, d, "peer-read")
			}

			switch t.result.State {
			case "waiting":
				if !dst.view.Work.Ready {
					muted(c, locale.T(c, "先处理当前任务"))
				}
				muted(c, locale.T(c, "将由主机的 Agent 执行此计划，可能写入文件、调用外部服务并产生费用。"))
				if m.button(c, locale.T(c, "确认并执行"), true, t.busy || g.sending || g.problem != "" || !dst.view.Work.Ready) {
					m.contact(h, dst, t, d, "peer-start")
				}
			case "running":
				tag(c, locale.T(c, "执行中"), c.Theme().Accent)
				if dst.outstanding != nil {
					if m.button(c, locale.T(c, "核对回执"), false, t.busy) {
						m.selectHost(dst)
						dst.goTo(task)
						return
					}
				} else if req := t.tool; req != nil {
					ui.Text(c, req.Kind+"   ·   "+req.Title).FontSize(13).Selectable()
					m.typePicker.Active.ToolInput(c, req.ID, req.Kind, req.Input, true)
					if m.button(c, locale.T(c, "拒绝"), false, t.busy) {
						m.contact(h, dst, t, d, "peer-deny")
					}
					if m.button(c, locale.T(c, "仅允许一次"), true, t.busy) {
						m.contact(h, dst, t, d, "peer-allow")
					}
				}
			case "ready":
				artifact(c, t.result.Output)
				if t.result.Note != "" {
					ui.Text(c, t.result.Note).FontSize(13).Selectable()
				}
				diff := string(t.result.Patch)
				if diff == "" {
					diff = t.result.Preview
				}
				if len(t.result.Patch) == 0 || strings.Contains(diff, "GIT binary patch") {
					muted(c, locale.T(c, "仅显示摘要，请核对文件和校验值"))
				}
				if diff != "" && !strings.Contains(diff, "GIT binary patch") {
					m.diff(c, diff)
				}
				if m.button(c, locale.T(c, "接收改动并验证"), true, g.sending || t.busy) {
					m.resolveTrip(h, dst, j, t, i, false)
				}
			case "closed", "failed":
				muted(c, locale.T(c, "代理执行失败")+"  ·  "+locale.T(c, t.result.Problem))
			}
		}
		if t.confirm {
			muted(c, locale.T(c, "接管后将拒收旧主机的结果"))
			if m.button(c, locale.T(c, "确认")+"  ·  "+j.Member, true, g.sending || t.busy) {
				m.resolveTrip(h, dst, j, t, i, true)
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

func byteLabel(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1<<20 {
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	return fmt.Sprintf("%.2f MiB", float64(n)/(1<<20))
}
func artifact(c *ui.Context, a link.Artifact) {
	if a.Size == 0 {
		return
	}
	ui.Text(c, a.Files).FontSize(13).Selectable()
	ui.Text(c, fmt.Sprintf("%s   ·   SHA-256  %.12s", byteLabel(a.Size), a.Digest)).FontSize(12).TextColor(c.Theme().TextMuted).Selectable().Tooltip(a.Digest)
}
func (m *Model) copyArtifact(t *trip, from, to link.Client, id string, output bool, a link.Artifact) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	defer func() { m.mu.Lock(); t.total = 0; m.mu.Unlock() }()
	return link.CopyArtifact(ctx, from, to, id, output, a, func(n int) {
		m.mu.Lock()
		t.sent, t.total = n, a.Size
		m.mu.Unlock()
		m.refresh()
	})
}
func (m *Model) resolveTrip(h, dst *host, j link.Assignment, t *trip, i int, take bool) {
	result := t.result
	action := "receive"
	if take {
		result = link.PeerResult{ID: j.Dispatch.ID}
		action = "takeover"
	}
	q := link.GitHubRequest{Action: action, Number: i + 1, Result: &result}
	client := h.client
	var from link.Client
	if dst != nil {
		from = dst.client
	}
	ordinary := j.Index != 0
	if ordinary {
		q.Action = "work-" + action
		q.Number = j.Index
	}
	t.busy = true
	t.problem = ""
	g := h.hub
	if !ordinary {
		if g == nil || g.sending {
			t.busy = false
			return
		}
		g.sending = true
		q.Revision = g.view.Revision
	}
	go func() {
		var e error
		if !take && result.Output.Size > link.ChunkSize {
			e = m.copyArtifact(t, from, client, result.ID, true, result.Output)
		}
		if e == nil && ordinary {
			_, e = client.GitHub(context.Background(), q)
		}
		m.mu.Lock()
		defer func() { m.mu.Unlock(); m.refresh() }()
		t.busy = false
		if !ordinary {
			g.sending = false
		}
		if !slices.Contains(m.hosts, h) || !fullAccess(h) {
			return
		}
		if e != nil {
			t.problem = e.Error()
			if ordinary {
				h.next = time.Time{}
			}
			return
		}
		if ordinary {
			h.next = time.Time{}
			return
		}
		if h.hub != g || g.trips[result.ID] != t || g.view.Revision != q.Revision {
			t.problem = "请重试"
			return
		}
		m.exchange(h, q)
	}()
}

func (m *Model) cleanupTrips(trips map[string]*trip, jobs []link.Assignment) {
	for id, t := range trips {
		if !slices.ContainsFunc(jobs, func(j link.Assignment) bool { return j.Dispatch != nil && j.Dispatch.ID == id }) {
			delete(trips, id)
			if dst := m.destination(t.node); dst != nil {
				client := dst.client
				go client.GitHub(context.Background(), link.GitHubRequest{Action: "peer-stop", Dispatch: &link.Dispatch{ID: id}})
			}
		}
	}
}
