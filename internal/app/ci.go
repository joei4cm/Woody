package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/agent"
	"woody/internal/forge"
	"woody/internal/locale"
)

func linkedTask(client *forge.Client, home string, pr forge.Pull) (forge.Delivery, bool) {
	n := linkedNumber(pr)
	if n == 0 {
		return forge.Delivery{}, false
	}
	tr, e := client.Delivery(home, n)
	return tr, e == nil && tr.Pull == pr.Number && tr.Head == pr.Head.SHA && tr.Base == pr.Base.Ref && tr.Phase == forge.Linked
}
func (m *Model) inspectCI(d *pullPanel) {
	client, pr, home := d.client, d.detail.Pull, filepath.Dir(m.appearancePath)
	d.ci, d.files = true, false
	d.report = forge.Report{}
	d.track = forge.Delivery{}
	m.pullRequest(d, false, func(ctx context.Context) (func(), error) {
		fresh, err := client.Read(ctx, pr.Number)
		if err != nil {
			return nil, err
		}
		report, e := client.Report(ctx, pr)
		if fresh.Head != pr.Head || fresh.Base != pr.Base {
			return nil, forge.ErrStale
		}
		tr, ok := linkedTask(client, home, pr)
		return func() {
			d.report = report
			if len(fresh.Files) < len(d.detail.Files) {
				fresh.Files = d.detail.Files
			}
			d.detail = fresh
			if ok {
				d.track = tr
			}
		}, e
	})
}

func checksView(c *ui.Context, p paint, r forge.Report) {
	for k, check := range r.Checks {
		color := p.red
		switch check.State {
		case "success":
			color = p.green
		case "in_progress", "pending", "queued", "waiting", "requested":
			color = p.amber
		}
		ui.Row(c.Key(k)).Gap(10).Height(32).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(7).Height(7).Radius(4).Background(color)
			ui.Text(c, check.Name).FontSize(13).SingleLine().Tooltip(check.Name).Grow(1).Basis(0)
			ui.Text(c, check.State).FontSize(12).TextColor(color)
			if check.URL != "" && glyph(c, p, iconDuplicate, locale.T(c, "复制"), check.URL, false, false, true) {
				c.WriteClipboard(check.URL)
			}
		})
		if check.Summary != "" {
			ui.Text(c, scrub(check.Summary)).FontSize(12).TextColor(p.ink2).Selectable()
		}
	}
}
func (m *Model) reviewReaderIDs() []string {
	var ids []string
	add := func(id string) {
		if _, ok := m.readSpeaker(id); ok && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, s := range m.speakers() {
		add(s.id)
	}
	if m.fixture {
		add("fake")
	}
	for _, a := range m.own {
		add("provider:" + a.ID)
	}
	for _, a := range m.agents {
		add(a.ID)
	}
	return ids
}
func (m *Model) ciDetail(c *ui.Context, p paint, d *pullPanel) {
	pr, r, busy := d.detail, d.report, d.cancel != nil
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, fmt.Sprintf("CI   /   %.10s", pr.Head.SHA)).FontWeight(600).FontSize(14).Grow(1)
				if glyph(c, p, iconScan, "CI ↻", locale.T(c, "刷新"), false, busy, true) {
					m.inspectCI(d)
				}
			})
			if r.SHA == "" {
				return
			}
			if d.canRepair() && r.SHA == d.track.Head {
				evidenceView(c, p, d, false)
			}
			checksView(c, p, r)
			ui.Box(c).Height(1).Background(p.line)
			if r.Blocked || !r.Pending && !r.Passed {
				ui.Text(c, locale.T(c, "CI 未通过或证据不完整")).FontSize(12).TextColor(p.amber)
			} else if !r.Reviewed {
				ui.Text(c, locale.T(c, "需要当前版本的独立审查")).FontSize(12).TextColor(p.ink2)
			}
			if d.canRepair() {
				m.actionButton(c, p, fmt.Sprintf("Issue #%d  ·  %s", d.track.Number, locale.T(c, "转为执行")), iconBack, false, busy, func() { m.loadIssue(d, d.track.Number, feedbackFor(pr, r)) })
			}
			ids := m.reviewReaderIDs()
			if len(ids) > 0 {
				if !slices.Contains(ids, d.reader) {
					d.reader = ids[0]
				}
				ui.Text(c, locale.T(c, "代码审查")).FontSize(13).FontWeight(600)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Height(32).Grow(1).Basis(0).Children(func() { choose(c, d.reader, m.memberOptions(ids), func(id string) { d.reader = id }) })
					m.actionButton(c, p, locale.T(c, "生成审查草稿"), iconScan, false, busy || d.form.Body != "", func() { d.confirmation = "review" })
				})
			}
			ui.Row(c).Gap(8).Children(func() {
				if d.client.Valid(forge.Submission{Action: forge.Approve, Target: pr.Pull}) {
					m.actionButton(c, p, locale.T(c, "CI 通过后批准此版本"), iconReady, false, busy || d.form.Body != "" || !d.canAuto(), func() { d.confirmation = "auto" })
				}
				if pr.State == "open" {
					m.actionButton(c, p, locale.T(c, "压缩并合并"), iconBranch, true, busy || !d.canMerge(), func() { d.confirmation = "merge" })
				}
			})
		})
	})
}
func reviewInput(d *pullPanel) string {
	pr := d.detail
	var buf strings.Builder
	if d.canRepair() && d.report.SHA == d.track.Head {
		fmt.Fprintf(&buf, "本轮验收记录 · %s · 整体验证 %q · CI passed=%t · reviewed=%t\n", d.track.Tree, d.track.Test, d.report.Passed, d.report.Reviewed)
		for _, r := range d.track.Evidence {
			fmt.Fprintf(&buf, "%q · %q · %.450q\n", r.Member, limited(r.Criterion, 400), strings.Join(r.Files, ", "))
			if buf.Len() > 5000 {
				buf.WriteString("[truncated]\n")
				break
			}
		}
	}
	fmt.Fprintf(&buf, "PR #%d @ %s · %.500s\n%.2000s\n%s\nDiff excerpts (%d/%d loaded):\n", pr.Number, pr.Head.SHA, pr.Title, pr.Body, feedbackFor(pr, d.report), len(pr.Files), pr.Changed)
	for _, file := range pr.Files {
		if sensitivePath(file.Filename) || file.Patch == "" {
			buf.WriteString("[file omitted]\n")
			continue
		}
		fmt.Fprintf(&buf, "%s\n%.23000s\n", file.Filename, file.Patch)
		if buf.Len() > 23000 {
			text := []rune(buf.String())
			return scrub(string(text[:min(len(text), 23000)]) + "\n[truncated]")
		}
	}
	return scrub(buf.String())
}

func (m *Model) reviewDraft(d *pullPanel) {
	s, ok := m.readSpeaker(d.reader)
	if !ok || d.form.Body != "" {
		d.confirmation = ""
		d.issue = forge.ErrInvalid
		return
	}
	input := reviewInput(d)
	m.timedPull(d, false, 3*time.Minute, func(ctx context.Context) (func(), error) {
		result, e := readReply(ctx, s.cli, s.bin, s.cfg, agent.PullReviewPrompt(memberPrompt(s.cfg)), input, nil)
		if e != nil {
			return nil, errors.New(scrub(e.Error()))
		}
		if strings.TrimSpace(result.Text) == "" {
			return nil, forge.ErrRequest
		}
		return func() {
			d.form.Action, d.form.Body = forge.Discuss, scrub(result.Text)
			d.ci = false
		}, e
	})
}

func (m *Model) approveOrMerge(d *pullPanel, action string) {
	client, pr, expected, home := d.client, d.detail.Pull, d.report, filepath.Dir(m.appearancePath)
	d.watching = action == "auto"
	m.timedPull(d, true, 16*time.Minute, func(ctx context.Context) (func(), error) {
		if action == "auto" {
			_, err := client.WaitApproval(ctx, pr, expected, "", func(r forge.Report) {
				m.mu.Lock()
				if m.activePull(d) {
					d.report = r
				}
				m.mu.Unlock()
				m.poke()
			})
			if err != nil {
				return nil, err
			}
		} else {
			if e := client.Merge(ctx, pr); e != nil {
				return nil, e
			}
			if tr, ok := linkedTask(client, home, pr); ok {
				tr.Phase = forge.Merged
				if e := tr.Save(); e != nil {
					return nil, e
				}
			}
		}
		return func() {
			d.notice = client.URL(pr.Number)
			m.readPull(d, pr.Number)
		}, nil
	})
}
