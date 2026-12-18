package companion

import (
	"context"
	"crypto/rand"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/redact"
)

// A consultation is scoped to the current conversation, with no automatic
// upload of private history or files. Quoting the answer is a user action.
type consultation struct {
	job     link.Dispatch
	state   trip
	started bool
}

func (q *consultation) done() bool {
	switch q.state.result.State {
	case "ready", "closed", "failed":
		return true
	}
	return false
}
func (f *compose) previewConsult() {
	f.consult = &consultation{job: link.Dispatch{ID: rand.Text(), Node: f.route.Node, Member: f.route.Peer, Mode: f.mode, Goal: f.text, Context: f.quote}}
	rd := redact.Environment()
	if rd.String(f.text) != f.text || rd.String(f.quote) != f.quote {
		f.consult.state.problem = "请缩短内容并移除凭据"
	}
	f.scroll.Y = math.MaxFloat32
}
func (m *Model) consultCard(c *ui.Context, h *host, f *compose) {
	q := f.consult
	t, d := &q.state, &q.job
	dst := m.destination(d.Node)
	name := locale.T(c, "离线")
	if dst != nil {
		name = strings.TrimPrefix(dst.client.Endpoint, "https://")
	}
	card(c, func() {
		muted(c, "→  "+name+"  /  "+peerName(dst, d.Member))
		ui.Text(c, d.Goal).FontSize(14).Selectable()
		if d.Context != "" {
			muted(c, d.Context)
		}
		if t.problem != "" {
			muted(c, locale.T(c, t.problem))
		}
		if q.started && !t.busy && !q.done() && t.result.State != "waiting" && dst != nil {
			if time.Now().After(t.next) {
				m.contact(h, dst, t, d, "peer-read")
			}
			c.After(time.Second)
		}
		switch t.result.State {
		case "ready":
			m.typePicker.Active.Answer(c, t.result.Note, false)
			ui.Row(c).Wrap().Gap(8).Children(func() {
				if m.button(c, locale.T(c, "回复"), false, dst == nil) {
					f.quote = excerpt(t.result.Note, 1800)
					f.route = link.Assignment{Node: d.Node, Peer: d.Member}
					f.mode = d.Mode
				}
				if m.button(c, locale.T(c, "引用到会话"), false, false) {
					f.quote = excerpt(t.result.Note, 600)
					f.mode = d.Mode
					f.route = link.Assignment{}
				}
			})
		case "failed", "closed":
			muted(c, locale.T(c, "代理执行失败"))
		default:
			if !q.started || t.result.State == "waiting" {
				muted(c, locale.T(c, "只发送问题和选中的引用"))
				if dst != nil && !dst.view.Work.Ready {
					muted(c, locale.T(c, "先处理当前任务"))
				}
				if m.button(c, locale.T(c, "确认"), true, t.busy || dst == nil || !dst.view.Work.Ready || !q.started && t.problem != "") {
					if f.text == d.Goal && f.quote == d.Context {
						f.text, f.quote = "", ""
					}
					q.started = true
					m.contact(h, dst, t, d, "peer-start")
				}
			} else {
				tag(c, locale.T(c, "执行中"), c.Theme().Accent)
			}
		}
		label := locale.T(c, "取消")
		if q.done() {
			label = locale.T(c, "关闭")
		}
		if m.button(c, label, false, t.busy) {
			if dst != nil && q.started {
				go dst.client.GitHub(context.Background(), link.GitHubRequest{Action: "peer-stop", Dispatch: &link.Dispatch{ID: d.ID}})
			}
			f.consult = nil
		}
	})
}

func excerpt(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
