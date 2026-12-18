package app

import (
	"fmt"
	"strings"

	"woody/internal/forge"
	"woody/internal/link"
	"woody/internal/redact"
)

// Transport only the current page, one selected PR patch and a bounded
// discussion excerpt. The delivery tree itself is always verified on the host.
func (m *Model) deviceView(d *pullPanel) link.GitHubView {
	r := d.remote
	rd := redact.Environment()
	clean := func(s string) string {
		s = rd.String(s)
		if d.track.Head != "" {
			s = strings.ReplaceAll(s, d.track.Path(), "<worktree>")
		}
		return strings.ReplaceAll(s, m.repoPath, "<project>")
	}
	cut := func(s string, n int) string { return limited(clean(s), n) }
	v := link.GitHubView{Revision: r.revision, Busy: d.cancel != nil, Cancelable: d.working || d.watching, Preview: r.preview, PreviewText: clean(r.text), Notice: cut(d.notice, 300), Issues: d.issues}
	if d.issue != nil {
		v.Error = cut(d.issue.Error(), 400)
	}
	if d.client == nil {
		return v
	}
	c := d.client
	v.Repo, v.Login, v.Branch, v.Base, v.SHA = c.Repo, c.Login, cut(c.Branch, 240), c.Default, c.SHA
	item := func(n int, title, author string, draft bool) link.Ticket {
		return link.Ticket{Number: n, Title: cut(title, 256), Author: cut(author, 96), Draft: draft}
	}
	if d.issues {
		v.Page, v.More = max(1, d.issuePage), d.more
		for _, i := range d.tickets {
			v.Rows = append(v.Rows, item(i.Number, i.Title, i.User.Login, false))
		}
	} else {
		v.Page, v.More = max(1, d.page), len(d.rows) >= forge.PageSize
		for _, p := range d.rows {
			v.Rows = append(v.Rows, item(p.Number, p.Title, p.User.Login, p.Draft))
		}
	}
	people := func(ids []string) []link.Preset {
		var out []link.Preset
		for _, id := range ids {
			out = append(out, link.Preset{ID: id, Name: cut(m.relayName(id), 110)})
		}
		return out
	}
	if i := d.ticket; i.Number > 0 {
		tr := d.track
		v.RunID = tr.Task
		v.Item = item(i.Number, i.Title, i.User.Login, false)
		v.State, v.Body = i.State, cut(i.Body, 16000)
		v.Issue, v.Pull, v.Phase = tr.Number, tr.Pull, tr.Phase
		v.Head, v.Target, v.Commit, v.Tree = tr.Branch, tr.Base, tr.Head, tr.Tree
		v.Test, v.Directory = clean(d.verify.Label()), cut(d.verify.Directory, 300)
		v.Patch, v.DiffPages = link.DiffPage(d.patch, 1)
		v.Summary, v.Feedback = cut(d.summary, 6000), cut(d.feedback, 8500)
		for _, stage := range d.stage {
			v.Stages = append(v.Stages, cut(stage, 160))
		}
		v.Fallback = m.failover
		v.Writers = people(m.writers())
		for k, j := range tr.Jobs {
			a := link.Assignment{Criteria: clean(j.Criteria), Member: j.Member, Scope: cut(j.Scope, 512), Goal: cut(j.Goal, 4000), After: j.AfterPrevious}
			if d.plan != nil && k < len(d.plan.Jobs) {
				if w, ok := d.plan.Jobs[k].Worker.(*remoteJob); ok && !w.taken {
					a.Node, a.Peer, a.Dispatch = w.node, w.peer, w.ticket
				}
				if w, ok := d.plan.Jobs[k].Worker.(*poolJob); ok {
					a.Node = link.Pool
					a.Peer = w.policy
				}
				for _, b := range d.plan.Jobs[k].Backups {
					a.Backups = append(a.Backups, cut(b.Name, 110))
				}
			}
			v.Jobs = append(v.Jobs, a)
		}
		if p := m.issuePermission(d); p != nil {
			input, title := p.Input, p.Title
			if p.Repo != "" {
				input = strings.ReplaceAll(input, p.Repo, "<worktree>")
				title = strings.ReplaceAll(title, p.Repo, "<worktree>")
			}
			v.Tool = &link.ToolRequest{ID: p.id, Kind: cut(p.Kind, 100), Title: clean(title), Input: clean(input)}
		}
	}
	if d.track.Tree != "" && (d.ticket.Number > 0 && d.track.Phase != forge.Linked || d.canRepair() && d.report.SHA == d.track.Head) {
		v.Test, v.Tree, v.Directory = clean(d.track.Test), d.track.Tree, clean(d.track.TestDir)
		v.Passed, v.Reviewed = d.report.Passed, d.report.Reviewed
		for _, r := range d.track.Evidence {
			row := link.Evidence{Criterion: clean(r.Criterion), Member: cut(r.Member, 180), Host: r.Host, Scope: cut(r.Scope, 512), Required: r.Required, Accepted: r.Accepted}
			for _, path := range r.Files[:min(len(r.Files), 8)] {
				if !sensitivePath(path) {
					row.Files = append(row.Files, cut(path, 180))
				}
			}
			if len(r.Files) > 8 {
				row.Files = append(row.Files, "…")
			}
			v.Evidence = append(v.Evidence, row)
		}
	}
	if p := d.detail; p.Number > 0 {
		v.Item = item(p.Number, p.Title, p.User.Login, p.Draft)
		v.State, v.Pull, v.Head, v.Target, v.Commit = p.State, p.Number, cut(p.Head.Label, 300), p.Base.Ref, p.Head.SHA
		var body strings.Builder
		fmt.Fprintln(&body, cut(p.Body, 12000))
		for _, rows := range [][]forge.Comment{p.Reviews, p.Inline, p.Comments} {
			for k := len(rows) - 1; k >= 0 && body.Len() < 48000; k-- {
				msg := rows[k]
				fmt.Fprintf(&body, "\n\n@%s  %s  %s\n%s", cut(msg.User.Login, 80), cut(msg.State, 50), cut(msg.Path, 240), cut(msg.Body, 2500))
			}
		}
		v.Body = body.String()
		v.File, v.Count = r.file, p.Changed
		for _, f := range p.Files {
			v.Files = append(v.Files, link.Change{Path: cut(f.Filename, 180), Added: f.Additions, Removed: f.Deletions})
		}
		if r.file > 0 && r.file <= len(p.Files) {
			f := p.Files[r.file-1]
			if !sensitivePath(f.Filename) {
				v.Patch = cut(f.Patch, 100000)
			}
		}
		v.Readers = people(m.reviewReaderIDs())
		v.Draft = cut(d.form.Body, 14000)
		v.CanApprove = c.Valid(forge.Submission{Action: forge.Approve, Target: p.Pull})
		v.CI = d.report.SHA != ""
		if v.CI {
			if d.report.Blocked || !d.report.Passed && !d.report.Pending {
				v.Gate = forge.ErrChecks.Error()
			} else if !d.report.Reviewed {
				v.Gate = forge.ErrReview.Error()
			}
		}
		v.CanMerge, v.CanAuto, v.Repair = d.canMerge(), d.canAuto(), d.canRepair()
		if v.Repair {
			v.Issue = d.track.Number
		}
		for _, x := range d.report.Checks {
			v.Checks = append(v.Checks, link.Check{Name: cut(x.Name, 150), State: cut(x.State, 50), Summary: cut(x.Summary, 600), URL: cut(x.URL, 400)})
		}
	}
	return v
}
