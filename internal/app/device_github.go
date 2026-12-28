package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"woody/internal/forge"
	"woody/internal/link"
	"woody/internal/team"
)

// Each grant owns an isolated working copy of the panel. A confirmation
// consumes a single host-generated revision and carries no editable payload.
type devicePanel struct {
	device                        *link.Device
	ctx                           context.Context
	close                         context.CancelFunc
	revision, preview, work, text string
	until                         time.Time
	file                          int
}

func (r *devicePanel) rotate() { r.revision = rand.Text(); r.preview, r.work, r.text = "", "", "" }
func (m *Model) activePull(d *pullPanel) bool {
	if !d.open || d.path != m.repoPath {
		return false
	}
	if d.remote != nil {
		return d.remote.ctx.Err() == nil
	}
	return m.github == d
}
func (m *Model) closeDeviceGitHub(device *link.Device) {
	if device != nil && m.director.repair.device == device {
		m.director.repair.stop()
	}
	if device != nil {
		key := planRecipient(device)
		if key == "" && m.sharing.studios[device] != nil {
			key = m.sharing.studios[device].peerID
		}
		if cursor, ok := m.sharing.live.cursors[key]; ok {
			m.clearLiveFocus(key, cursor.room)
		}
	}
	if m.director.transfer.device == device {
		m.director.transfer = canvasTransfer{}
	}
	if m.director.owner == device && m.director.cancel != nil {
		m.director.cancel()
	}
	if s := m.sharing.studios[device]; s != nil {
		if s.cancel != nil {
			s.cancel()
		}
		delete(m.sharing.studios, device)
	}
	delete(m.sharing.sentPositions, device)
	delete(m.sharing.receivedPositions, device)
	if p := m.sharing.preview; p != nil && p.to == device {
		m.sharing.preview = nil
	}
	if p := m.sharing.outgoing; p != nil && p.to == device {
		m.sharing.outgoing = nil
		m.sharing.serial++
	}
	for _, n := range m.sharing.notes() {
		if n.from == device {
			m.sharing.removeNote(n)
		}
	}
	for k := range m.sharing.incoming {
		if k.owner == device {
			delete(m.sharing.incoming, k)
		}
	}
	m.closeRoutes(device)
	for id, r := range m.sharing.peers {
		if r.device == device {
			r.cancel()
			delete(m.sharing.peers, id)
		}
	}
	if d := m.sharing.pulls[device]; d != nil {
		d.open = false
		d.remote.close()
		delete(m.sharing.pulls, device)
	}
}

func (m *Model) deviceGitHub(device *link.Device, q link.GitHubRequest) (link.GitHubView, error) {
	var empty link.GitHubView
	if m.repoPath == "" || m.opening || !device.Full || !device.Control || !time.Now().Before(device.Expires) {
		return empty, changed
	}
	switch q.Action {
	case "pool-retry":
		if q.Revision != m.sharing.node || m.sharing.pool == nil {
			return empty, changed
		}
		return empty, m.sharing.pool.retry(q.Body)
	case "pool-join", "pool-allow", "pool-remove":
		return empty, m.poolAction(device, q)
	case "diff-page":
		if q.Number < 1 || q.Body == "" {
			return empty, changed
		}
		var text string
		if q.Base == "work" || q.Base == "round" {
			r := m.session.Review()
			if r == nil || m.sessionState() != "reviewing" || m.workRevision(m.linkView()) != q.Body {
				return empty, changed
			}
			patch := r.Diff
			if q.Base == "round" {
				if r.Round <= 1 {
					return empty, changed
				}
				patch = r.RoundDiff
			}
			text = reviewPatch(patch, "", m.repoPath)
		} else {
			panel := m.sharing.pulls[device]
			if panel == nil || !m.activePull(panel) || panel.track.Tree != q.Body || panel.patch == "" {
				return empty, changed
			}
			text = panel.patch
		}
		empty.Patch, empty.DiffPages = link.DiffPage(text, q.Number)
		if q.Number > empty.DiffPages {
			return empty, changed
		}
		return empty, nil
	case "transfer":
		return m.transfer(device, q.Chunk)
	case "work-receive", "work-takeover":
		if m.sessionState() != "running" {
			return empty, changed
		}
		return empty, m.settle(device, m.batch, q)
	}
	if strings.HasPrefix(q.Action, "peer-") {
		return m.peerCommand(device, q)
	}
	d := m.sharing.pulls[device]
	if d == nil {
		if q.Action != "" || q.Revision != "" {
			return empty, changed
		}
		ctx, stop := context.WithDeadline(context.Background(), device.Expires)
		r := &devicePanel{device: device, ctx: ctx, close: stop}
		r.rotate()
		d = &pullPanel{path: m.repoPath, open: true, remote: r}
		m.sharing.pulls[device] = d
		m.listPulls(d, 1)
	}
	if !m.activePull(d) {
		return empty, changed
	}
	r := d.remote
	if r.preview != "" && (time.Now().After(r.until) || r.work != m.workRevision(m.linkView())) {
		r.rotate()
		d.issue = changed
	}
	if q.Action != "" {
		if q.Revision != r.revision {
			return empty, changed
		}
		if err := m.deviceCommand(d, q); err != nil {
			return empty, errors.New(limited(scrub(err.Error()), 220))
		}
	}
	return m.deviceView(d), nil
}

func (m *Model) issuePermission(d *pullPanel) *permissionPrompt {
	if !d.working || d.track.Task == "" {
		return nil
	}
	for _, p := range m.permissions {
		if p.active() && len(p.Task) == 4+len(d.track.Task) && strings.HasSuffix(p.Task, d.track.Task) {
			return p
		}
	}
	return nil
}

func (m *Model) deviceCommand(d *pullPanel, q link.GitHubRequest) error {
	r := d.remote
	if d.cancel != nil {
		switch q.Action {
		case "takeover", "receive":
			if !d.working {
				return changed
			}
			if e := m.settle(d.remote.device, d.plan, q); e != nil {
				return e
			}
		case "cancel":
			if !d.working && !d.watching {
				return changed
			}
			d.cancel()
		case "allow", "deny":
			p := m.issuePermission(d)
			if p == nil || p.id != q.Body {
				return changed
			}
			if !p.canPreview() || !m.decidePermission(p, q.Action == "allow") {
				return changed
			}
		default:
			return changed
		}
		r.rotate()
		return nil
	}
	if q.Action == "dismiss" {
		r.rotate()
		d.plan = nil
		return nil
	}
	if q.Action == "confirm" {
		action := r.preview
		if action == "" || m.gitWriter != nil || d.issue != nil {
			return changed
		}
		r.rotate()
		switch action {
		case "run":
			m.runIssue(d)
		case "push", "shelve", "create", "link":
			m.advanceIssue(d, action)
		case "auto", "merge":
			m.approveOrMerge(d, action)
		case "review":
			m.reviewDraft(d)
		case "comment", "approve", "changes", "pr":
			d.preview = true
			m.submitPull(d)
		default:
			return changed
		}
		return nil
	}
	if r.preview != "" {
		return changed
	}
	if q.Action == "pulls" && q.Number > 0 && q.Number <= 10000 {
		r.rotate()
		r.file = 0
		d.issues = false
		d.notice = ""
		m.listPulls(d, q.Number)
		return nil
	}
	if d.client == nil {
		return changed
	}
	n := q.Number
	if n < 0 || n > 1<<31-1 {
		return forge.ErrInvalid
	}
	switch q.Action {
	case "issues", "issue", "pull", "repair", "checks", "files", "file":
		if n == 0 && (q.Action == "issues" || q.Action == "issue" || q.Action == "pull") {
			return forge.ErrInvalid
		}
		if q.Action == "issues" && n > 10000 {
			return forge.ErrInvalid
		}
		r.rotate()
		r.file = 0
		d.notice = ""
		switch q.Action {
		case "issues":
			m.loadIssues(d, n)
		case "issue":
			m.loadIssue(d, n, "")
		case "pull":
			m.readPull(d, n)
		case "repair":
			if !d.canRepair() {
				return changed
			}
			m.loadIssue(d, d.track.Number, feedbackFor(d.detail, d.report))
		case "checks":
			if d.detail.Number <= 0 {
				return changed
			}
			m.inspectCI(d)
		case "files":
			if len(d.detail.Files) == 0 || len(d.detail.Files)%100 != 0 || len(d.detail.Files) >= min(3000, d.detail.Changed) {
				return changed
			}
			m.moreFiles(d)
		case "file":
			if n > len(d.detail.Files) {
				return changed
			}
			r.file = n
		}
		return nil
	}
	if d.issue == forge.ErrUnknown || d.issue == forge.ErrStale || m.gitWriter != nil {
		return changed
	}
	for _, s := range []string{q.Title, q.Body, q.Base, q.Feedback, q.Test} {
		if strings.ContainsRune(s, 0) || scrub(s) != s {
			return errors.New("请缩短内容并移除凭据")
		}
	}
	d.issue = nil
	if err := m.prepareDevicePreview(d, q); err != nil {
		return err
	}
	r.revision = rand.Text()
	r.preview = q.Action
	r.work = m.workRevision(m.linkView())
	r.until = time.Now().Add(5 * time.Minute)
	d.notice = ""
	return nil
}

func (d *pullPanel) canRepair() bool {
	return d.detail.Number > 0 && d.detail.State == "open" && d.track.Pull == d.detail.Number && d.track.Phase == forge.Linked && d.track.Head == d.detail.Head.SHA
}
func (d *pullPanel) canAuto() bool {
	p, r := d.detail, d.report
	return p.Number > 0 && d.client.Valid(forge.Submission{Action: forge.Approve, Target: p.Pull}) && r.SHA == p.Head.SHA && !r.Blocked && (r.Pending || r.Passed) && p.Changed == len(p.Files) && p.Changed > 0
}
func (d *pullPanel) canMerge() bool {
	r := d.report
	return d.detail.Number > 0 && d.detail.State == "open" && r.SHA == d.detail.Head.SHA && r.Reviewed && r.Passed && !r.Blocked
}
func (m *Model) prepareDevicePreview(d *pullPanel, q link.GitHubRequest) error {
	r, tr, pr := d.remote, d.track, d.detail
	ticket := d.ticket.Number != 0 && tr.Number == d.ticket.Number
	r.text = ""
	switch q.Action {
	case "create":
		if strings.TrimSpace(q.Title) == "" || len(q.Title) > 256 {
			return forge.ErrInvalid
		}
		d.title, d.body = q.Title, q.Body
		r.text = q.Title + "\n\n" + q.Body
	case "run":
		if !ticket || !slices.Contains([]string{forge.Plan, forge.Failed, forge.Linked, forge.Reverted}, tr.Phase) || len(q.Jobs) == 0 || len(q.Jobs) > team.MaxJobs || q.Fallback && !m.failover {
			return changed
		}
		// A device can select the trusted project command or a Go test preset.
		// Never treat Issue content or a free-form device string as a command.
		v := d.verify
		switch q.Test {
		case "", v.Label():
		case "go test .", "go test ./...":
			v.Command = q.Test
		default:
			return forge.ErrInvalid
		}
		tr.Jobs = nil
		peers := map[int]destination{}
		for i, j := range q.Jobs {
			if j.Node != "" {
				if j.Node != link.Pool && !nodeKey.MatchString(j.Node) || j.Node == m.sharing.node || j.Peer == "" || len(j.Peer) > 180 || scrub(j.Peer) != j.Peer {
					return forge.ErrInvalid
				}
				peers[i] = destination{j.Node, j.Peer}
			}
			if scrub(j.Criteria) != j.Criteria || strings.ContainsRune(j.Criteria, 0) || scrub(j.Goal) != j.Goal || scrub(j.Scope) != j.Scope || strings.ContainsRune(j.Goal+j.Scope, 0) || len(j.Goal) > 4000 || len(j.Scope) > 512 || i == 0 && j.After {
				return forge.ErrInvalid
			}
			tr.Jobs = append(tr.Jobs, forge.Assignment{Criteria: j.Criteria, Goal: j.Goal, Scope: j.Scope, Member: j.Member, AfterPrevious: j.After})
		}
		candidate := *d
		candidate.peers = peers
		candidate.track, candidate.fallback, candidate.verify = tr, q.Fallback, v
		b, e := m.issueBatch(&candidate)
		if e != nil {
			return e
		}
		d.peers = peers
		d.track, d.fallback, d.verify, d.plan, d.feedback = tr, q.Fallback, v, b, q.Feedback
	case "push", "shelve":
		if !ticket || tr.Phase != forge.Review && !(q.Action == "push" && tr.Phase == forge.Committed) || tr.Phase == forge.Review && d.patch == "" {
			return changed
		}
		if q.Action == "push" && tr.Phase == forge.Review {
			if !tr.Ready(q.Checked) {
				return forge.ErrReview
			}
			d.checked = slices.Clone(q.Checked)
		}
		r.text = fmt.Sprintf("origin/%s\n%s", tr.Branch, tr.Tree)
		if q.Action == "shelve" {
			r.text = "git stash · " + tr.Branch
		}
	case "link":
		if !ticket || tr.Phase != forge.Pushed || tr.Pull == 0 && (strings.TrimSpace(q.Title) == "" || len(q.Title) > 256) {
			return changed
		}
		d.title, d.body = q.Title, q.Body
		r.text = tr.Branch + " → " + tr.Base + "\n" + q.Title + "\n\n" + q.Body
	case "comment", "approve", "changes", "pr":
		form := forge.Submission{Target: pr.Pull, Body: q.Body, Action: map[string]forge.Action{"pr": forge.Create, "comment": forge.Discuss, "approve": forge.Approve, "changes": forge.Changes}[q.Action]}
		if q.Action == "pr" {
			form.Title, form.Base, form.Draft = q.Title, q.Base, q.Draft
		} else if pr.Number == 0 {
			return changed
		}
		if !d.client.Valid(form) {
			return forge.ErrInvalid
		}
		d.form = form
		r.text = d.target() + "\n" + form.Title + "\n\n" + q.Body
		if form.Draft {
			r.text = "Draft · " + r.text
		}
	case "auto":
		if !d.canAuto() {
			return changed
		}
		r.text = d.target() + "\n15 min · " + pr.Head.SHA
	case "merge":
		if !d.canMerge() {
			return changed
		}
		r.text = d.target() + "\n" + pr.Head.SHA
	case "review":
		if pr.Number == 0 || !slices.Contains(m.reviewReaderIDs(), q.Reader) {
			return changed
		}
		d.reader = q.Reader
		d.form = forge.Submission{Action: forge.Discuss, Target: pr.Pull}
		r.text = m.relayName(q.Reader) + "\n\n" + reviewInput(d)
	default:
		return changed
	}
	return nil
}
