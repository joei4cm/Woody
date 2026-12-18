package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"woody/internal/agent"
	"woody/internal/forge"
	"woody/internal/link"
	"woody/internal/team"
	"woody/internal/workspace"
)

type destination struct{ node, member string }
type issueFlow struct {
	peers                                 map[int]destination
	checked                               []bool
	plan                                  *team.Batch
	fallback                              bool
	issues, more, newIssue, ci            bool
	issuePage, openNumber                 int
	tickets                               []forge.Issue
	ticket                                forge.Issue
	track                                 forge.Delivery
	summary, patch, feedback, title, body string
	verify                                agent.Verification
	stage                                 []string
	report                                forge.Report
	reader, confirmation                  string
	watching, working                     bool
}

func (d *pullPanel) clearTask() {
	d.peers = nil
	d.checked = nil
	d.ticket = forge.Issue{}
	d.track = forge.Delivery{}
	d.summary, d.patch, d.feedback, d.title, d.body, d.confirmation = "", "", "", "", "", ""
	d.newIssue, d.ci = false, false
	d.report = forge.Report{}
	d.stage = nil
	d.plan = nil
	d.fallback = false
}
func (m *Model) loadIssues(d *pullPanel, page int) {
	client := d.client
	m.pullRequest(d, false, func(ctx context.Context) (func(), error) {
		rows, more, e := client.Issues(ctx, page)
		return func() {
			d.reset()
			d.issues, d.tickets, d.issuePage, d.more = true, rows, page, more
			d.query, d.notice = "", ""
		}, e
	})
}

// Redact once before pagination, outside the UI lock. The real candidate
// tree is verified separately by forge before committing.
func reviewPatch(patch, worktree, project string) string {
	text := scrub(patch)
	if worktree != "" {
		text = strings.ReplaceAll(text, worktree, "<worktree>")
	}
	if project != "" {
		text = strings.ReplaceAll(text, project, "<project>")
	}
	return text
}
func (m *Model) loadIssue(d *pullPanel, n int, feedback string) {
	client, home := d.client, filepath.Dir(m.appearancePath)
	project := d.path
	m.pullRequest(d, false, func(ctx context.Context) (func(), error) {
		issue, e := client.Issue(ctx, n)
		if e != nil {
			return nil, e
		}
		tr, e := client.Delivery(home, n)
		if e != nil {
			return nil, e
		}
		var patch string
		if tr.Phase == forge.Review {
			patch, e = client.Diff(ctx, tr)
			patch = reviewPatch(patch, tr.Path(), project)
		}
		return func() {
			d.reset()
			if !d.issues {
				d.query = ""
			}
			d.issues = true
			d.ticket, d.track, d.patch, d.feedback = issue, tr, patch, feedback
			d.checked = make([]bool, len(tr.Evidence))
			d.verify = m.verify
			d.verify.Skip = false
			if tr.Test != "" {
				d.verify.Command, d.verify.Directory = tr.Test, tr.TestDir
			}
			if pos := slices.IndexFunc(d.tickets, func(row forge.Issue) bool { return row.Number == n }); pos >= 0 {
				d.tickets[pos] = issue
			} else {
				d.tickets = append([]forge.Issue{issue}, d.tickets...)
			}

			if len(d.track.Jobs) == 0 {
				m.addIssueJob(d)
			}
			d.title = issue.Title
			d.body = fmt.Sprintf("Closes #%d\n\n%s", issue.Number, tr.Test)
			if tr.Pull != 0 {
				d.body = ""
			}
		}, e
	})
}

func (m *Model) addIssueJob(d *pullPanel) {
	ids := m.writers()
	if wg, ok := m.activeWorkgroup(); ok && len(wg.MemberAgentIDs) > 0 && len(m.teamMembers()) > 0 {
		ids = m.teamMembers()
	}
	j := forge.Assignment{}
	if len(ids) > 0 {
		j.Member = ids[len(d.track.Jobs)%len(ids)]
	}
	d.track.Jobs = append(d.track.Jobs, j)
}

func (m *Model) issueBatch(d *pullPanel) (*team.Batch, error) {
	if !m.canSwitchRepo() || d.ticket.State != "open" || d.verify.Skip {
		return nil, forge.ErrInvalid
	}
	b := &team.Batch{Relay: true}
	ids := m.writers()
	for k, a := range d.track.Jobs {
		scope := strings.TrimRight(strings.TrimSpace(a.Scope), "/")
		if !slices.Contains(ids, a.Member) || strings.TrimSpace(a.Goal) == "" {
			return nil, fmt.Errorf("请为第 %d 项选择可用成员并填写任务", k+1)
		}
		if scope == "" || sensitivePath(scope) || !filepath.IsLocal(scope) {
			return nil, fmt.Errorf("第 %d 项需要仓库内的文件或目录路径", k+1)
		}
		w, _ := m.workerFor(a.Member)
		j := team.Job{Member: a.Member, Name: m.relayName(a.Member), Goal: strings.TrimSpace(a.Goal), Scope: scope, Worker: w}
		if k > 0 && a.AfterPrevious {
			j.After = []int{k - 1}
		}
		if len(a.Criteria) > 3000 || strings.Count(a.Criteria, "\n") >= 12 || scrub(a.Criteria) != a.Criteria {
			return nil, forge.ErrInvalid
		}
		if criteria := strings.TrimSpace(a.Criteria); criteria != "" {
			j.Goal += "\n验收标准\n" + criteria
		}
		if dest, ok := d.peers[k]; ok {
			if d.remote == nil {
				return nil, forge.ErrInvalid
			}
			if dest.node == link.Pool {
				if e := m.poolJob(&j, dest.member, d.client.Repo); e != nil {
					return nil, e
				}
			} else {
				j.Worker = &remoteJob{device: d.remote.device, model: m, local: w, member: j.Member, node: dest.node, peer: dest.member, scope: scope, repo: d.client.Repo}
			}
		} else if d.fallback {
			if e := m.routeJob(&j, "", ids, true, false); e != nil {
				return nil, e
			}
		}
		b.Jobs = append(b.Jobs, j)
	}
	return b, b.Validate()
}

func (m *Model) trackTask(d *pullPanel) {
	tr := d.track
	if m.ws == nil || tr.Task == "" || len(tr.Jobs) == 0 {
		return
	}
	phase := tr.Phase
	if phase == forge.Committed || phase == forge.Pushed || phase == forge.Linked || phase == forge.Merged {
		phase = "kept"
	}
	rec := workspace.TaskRecord{ID: tr.Task, ProjectID: m.currentProjectID, Issue: tr.Number, Pull: tr.Pull, Branch: tr.Branch, Description: fmt.Sprintf("Issue #%d · %s", tr.Number, scrub(d.ticket.Title)), Status: phase, AssigneeID: tr.Jobs[0].Member, AssigneeKind: "agent"}
	for k, j := range tr.Jobs {
		part := workspace.Part{Member: j.Member, Goal: scrub(j.Goal), Scope: j.Scope, Status: phase}
		for _, r := range tr.Evidence {
			if r.Job != k+1 {
				continue
			}
			part.Member = r.Member
			if r.Host != "" {
				part.Member = fmt.Sprintf("%.8s / %s", r.Host, r.Member)
			}
			if k == 0 {
				rec.AssigneeID = part.Member
			}
			break
		}
		if k > 0 && j.AfterPrevious {
			part.After = []int{k - 1}
		}
		rec.Parts = append(rec.Parts, part)
	}
	if e := m.ws.RecordTask(rec); e != nil {
		d.issue = e
	}
	m.reloadWorkspace()
}

func (m *Model) runIssue(d *pullPanel) {
	b := d.plan
	if b == nil || !m.canSwitchRepo() {
		d.issue = forge.ErrInvalid
		d.confirmation = ""
		return
	}
	tr, client, i, feedback, v := d.track, d.client, d.ticket, d.feedback, d.verify
	m.journalBatch(b, i.Number, client.Login)
	previous := tr.Task
	project := d.path
	tr.Jobs = slices.Clone(tr.Jobs)
	i.Body, i.Title = scrub(i.Body), scrub(i.Title)
	d.stage = make([]string, len(tr.Jobs))
	for k := range d.stage {
		d.stage[k] = taskStatusLabel("waiting")
	}
	d.working = true
	b.Update = func(_ string, k int, member string, status, note string) {
		m.mu.Lock()
		if m.activePull(d) && k >= 0 && k < len(d.stage) {
			if d.track.Task != tr.Task {
				d.track = tr
				m.trackTask(d)
			}
			d.stage[k] = taskStatusLabel(status)
			if member != tr.Jobs[k].Member {
				d.stage[k] += "  ·  " + m.relayName(member)
			}
		}
		m.mu.Unlock()
		m.poke()
	}
	m.timedPull(d, true, link.TaskWindow, func(ctx context.Context) (func(), error) {
		result, err := client.Run(ctx, &tr, i, b, v, scrub(feedback))
		var patch string
		if err == nil {
			patch, err = client.Diff(ctx, tr)
			patch = reviewPatch(patch, tr.Path(), project)
		}
		cancelled := ctx.Err() != nil
		return func() {
			state := "reviewing"
			if errors.Is(ctx.Err(), context.Canceled) {
				state = "cancelled"
			} else if err != nil {
				state = "failed"
			}
			m.publishAlert(link.Alert{State: state, Task: tr.Task, Issue: i.Number}, nil)
			d.checked = make([]bool, len(tr.Evidence))
			d.peers = nil
			d.track, d.patch = tr, patch
			d.plan = nil
			d.summary = scrub(strings.TrimSpace(result.AgentOutput + "\n" + result.OutputTail))
			if err == nil {
				d.feedback = ""
			}
			if err != nil {
				d.issue = errors.New(scrub(err.Error()))
			}
			if tr.Task != previous {
				record := *d
				if cancelled && tr.Phase == forge.Failed {
					record.track.Phase = "cancelled"
				}
				m.trackTask(&record)
				d.issue = record.issue
			}
		}, nil
	})
}

func (m *Model) advanceIssue(d *pullPanel, action string) {
	checked := slices.Clone(d.checked)
	client, tr, title, body := d.client, d.track, d.title, d.body
	m.timedPull(d, true, 2*time.Minute, func(ctx context.Context) (func(), error) {
		var e error
		var n int
		switch action {
		case "create":
			var i forge.Issue
			i, e = client.CreateIssue(ctx, title, body)
			n = i.Number
		case "shelve":
			e = client.Shelve(ctx, &tr)
		case "push":
			if tr.Phase == forge.Review {
				e = client.CommitReviewed(ctx, &tr, checked)
			}
			if e == nil {
				e = client.Push(ctx, &tr)
				if e == nil && tr.Pull != 0 {
					n, e = client.OpenPull(ctx, &tr, "", "", false)
				}
			}
		case "link":
			n, e = client.OpenPull(ctx, &tr, title, body, false)
		default:
			e = forge.ErrInvalid
		}
		return func() {
			d.track = tr
			if e != nil {
				d.issue = e
				return
			}
			if action == "create" {
				d.notice = fmt.Sprintf("Issue #%d", n)
				m.loadIssue(d, n, "")
				return
			}
			m.trackTask(d)
			if action == "shelve" {
				d.summary, d.patch = "", ""
				d.notice = "git stash"
				return
			}
			if action == "link" || (action == "push" && n > 0) {
				d.notice = client.URL(n)
				m.readPull(d, n)
				return
			}
			d.body = fmt.Sprintf("Closes #%d\n\n`%s` ✓", tr.Number, tr.Test)
		}, nil
	})
}

func linkedNumber(p forge.Pull) int {
	s, ok := strings.CutPrefix(p.Head.Ref, "woody/issue-")
	if !ok {
		return 0
	}
	n, _ := strconv.Atoi(s)
	if n <= 0 || strconv.Itoa(n) != s {
		return 0
	}
	return n
}
func feedbackFor(detail forge.Detail, report forge.Report) string {
	var text strings.Builder
	fmt.Fprintf(&text, "PR #%d · %.10s\n", detail.Number, detail.Head.SHA)
	for _, v := range report.Checks {
		if v.State != "success" {
			fmt.Fprintf(&text, "CI · %.180s · %s\n%s\n", v.Name, v.State, v.Summary)
			if text.Len() > 3600 {
				break
			}
		}
	}
	for _, rows := range [][]forge.Comment{detail.Reviews, detail.Inline, detail.Comments} {
		for _, item := range slices.Backward(rows) {
			if strings.TrimSpace(item.Body) != "" {
				fmt.Fprintf(&text, "%s %s · %.1000s\n", item.State, item.Path, item.Body)
			}
			if text.Len() > 6000 {
				break
			}
		}
	}
	return scrub(text.String())
}
