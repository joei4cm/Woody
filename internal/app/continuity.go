package app

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/redact"
	"woody/internal/resume"
	"woody/internal/workspace"
)

var errContinuity = resume.ErrStore

type reviewMark struct {
	evidence   [32]byte
	task, diff string
	round      int
	accepted   bool
}
type storedReview struct {
	Evidence *reviewArchive
	ID       string
	Data     *core.ReviewSave
}
type hostRecovery struct {
	reviewStore                        *resume.Store
	review                             reviewMark
	reviewID                           string
	stale                              bool
	store                              *resume.Store
	timer                              *time.Timer
	last                               desktopMark
	blocked, failed, restored, partial bool
}
type desktopMark struct {
	Member, Group, Draft, RoomDraft, Record, File string
	Page                                          page
	State                                         core.State
	Message, Line, Turns                          int
	Round, Room, Team, Attached, Quoted           bool
	Mode                                          composeMode
}
type hostCheckpoint struct {
	Project, Member, Group, Record, File string
	Message, Line, Offset                int
	Round, Room                          bool
	Drafts                               map[string]savedText
	Held                                 map[string][]savedText `json:",omitempty"`
	Turns                                []turn
	ReviewID                             string
	Chat                                 bool
	Out                                  *savedOffer
	Notes                                []savedDeviceNote
	Sent, Received                       map[string]savedPoint
}
type savedText struct {
	Text string
	Mode composeMode
}
type savedPoint struct {
	ID, Caption string
	Position    link.Position
}
type savedDeviceNote struct{ Grant, Member, Name, Text string }
type savedOffer struct {
	Grant, Name     string
	Offer           link.DraftOffer
	Taken, Recovery bool
}

func hasTrustedEditor(records []link.TrustedDevice) bool {
	return slices.ContainsFunc(records, func(r link.TrustedDevice) bool { return r.Full })
}

func (m *Model) openContinuity(p *pool) {
	if len(p.ResumeKey) != 32 {
		m.sharing.resume.blocked = true
		return
	}
	r := &m.sharing.resume
	// Reject directories that resolve inside the checkout, including aliases.
	root, err := filepath.EvalSymlinks(filepath.Dir(m.appearancePath))
	repo, e := filepath.EvalSymlinks(m.repoPath)
	rel, x := filepath.Rel(repo, root)
	if err != nil || e != nil || x == nil && filepath.IsLocal(rel) {
		r.blocked = true
		return
	}
	r.store, err = resume.New(filepath.Join(root, "continuity"), "desktop/"+m.repoPath, p.ResumeKey)
	if err == nil {
		r.reviewStore, err = resume.New(filepath.Join(root, "continuity"), "review/"+m.repoPath, p.ResumeKey)
	}
	r.blocked = err != nil
}

func (m *Model) closeContinuity(preserve bool) {
	r := &m.sharing.resume
	if r.timer != nil {
		r.timer.Stop()
	}
	if r.store != nil {
		if preserve {
			m.saveContinuity()
		} else {
			err := r.store.Drop()
			if r.reviewStore != nil && r.reviewStore.Drop() != nil {
				err = errContinuity
			}
			if err != nil {
				m.resident.problem = errContinuity.Error()
			}
		}
	}
	*r = hostRecovery{}
}

// Only read layout-owned list positions on the UI thread. Coalesce ordinary
// typing and scrolling. Explicit transfers are committed before acknowledgement.
func (m *Model) observeContinuity() {
	d := &m.sharing
	r := &d.resume
	if r.store == nil || r.blocked || m.opening {
		return
	}
	t := m.thread()
	mark := desktopMark{Member: m.selectedID, Group: m.currentWorkgroupID, Room: m.inRoom, Team: m.dispatchWorkgroup, Page: m.page, State: m.sessionState(), Draft: m.draft, Record: m.boardDetail, File: m.diffFile, Message: d.chatPoint.Visible, Round: m.roundOnly, Turns: len(t.turns), Mode: t.mode}
	mark.Attached = t.input != nil || len(t.attachments) != 0 || t.proposal != "" || t.reply != "" || t.extraText != ""
	if m.inRoom {
		mark.Quoted = m.groupRoom().quote != ""
		mark.RoomDraft = m.groupRoom().draft
	}
	if d.patchRows != nil && m.diffFile != "" {
		mark.Line, _ = d.patchRows.Visible()
	}
	if mark == r.last {
		return
	}
	r.last = mark
	m.scheduleContinuity()
}

// Background hosts have no frame loop. Agent completions and remote actions
// use the same writer without touching list layout state.
func (m *Model) scheduleContinuity() {
	r := &m.sharing.resume
	if r.store == nil || r.blocked || r.timer != nil {
		return
	}
	store := r.store
	r.timer = time.AfterFunc(350*time.Millisecond, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.sharing.resume.store != store {
			return
		}
		r.timer = nil
		if !m.opening {
			m.saveContinuity()
		}
	})
}

func (m *Model) commitPosition(dev *link.Device, notes map[*link.Device]positionNote, old positionNote) bool {
	if dev.ContinuityID() == "" || m.saveContinuity() {
		return true
	}
	if old.id == "" {
		delete(notes, dev)
	} else {
		notes[dev] = old
	}
	return false
}

func durablePoints(notes map[*link.Device]positionNote) map[string]savedPoint {
	out := map[string]savedPoint{}
	for dev, n := range notes {
		id := dev.ContinuityID()
		// A permission and a plan belong to the live process and its deadline.
		if id == "" || n.point.Kind == "tool" || n.point.Kind == "plan" {
			continue
		}
		out[id] = savedPoint{n.id, n.caption, n.point}
	}
	return out
}

// Keep the rollback data separate. Scrolling through a large patch must
// not repeatedly run Git or rewrite megabytes of file history. If a crash
// separates the two renames, a mismatched review is never opened.
func (m *Model) checkpointReview() string {
	r := &m.sharing.resume
	rev, task := m.session.Review(), m.session.Task()
	if rev == nil || task == nil || r.reviewStore == nil {
		return ""
	}
	archive := m.archiveReport()
	key := reviewMark{archive.key(), task.ID, rev.Diff, rev.Round, m.session.HasAccepted()}
	if key == r.review && r.reviewID != "" {
		return r.reviewID
	}
	data, err := m.safeReview()
	id := rand.Text()
	if err != nil || r.reviewStore.Save(storedReview{archive, id, data}) != nil {
		return ""
	}
	r.review, r.reviewID = key, id
	return id
}

func (m *Model) saveContinuity() bool {
	d := &m.sharing
	r := &d.resume
	if r.blocked {
		return false
	}
	if r.store == nil {
		return true
	}
	s := hostCheckpoint{Project: m.currentProjectID, Member: m.selectedID, Room: m.inRoom, Group: m.currentWorkgroupID, Drafts: map[string]savedText{}, Sent: durablePoints(d.sentPositions), Received: durablePoints(d.receivedPositions)}
	if m.page == pageBoard {
		s.Record = m.boardDetail
	}
	if m.page == pageDM {
		s.Chat = true
		s.Message = d.chatPoint.Visible
		if d.chatPoint.Jump > 0 {
			s.Message = d.chatPoint.Jump
		}
	}
	r.partial = false
	for k, t := range m.threads {
		member, ok := strings.CutPrefix(k, m.repoPath+"\x00")
		if !ok || member == "" {
			continue
		}
		for _, v := range t.held {
			if len(v.refs) > 0 || v.extraText != "" || v.reply != "" || v.proposal != "" || !safeLocalText(v.text) {
				r.partial = true
				continue
			}
			if s.Held == nil {
				s.Held = map[string][]savedText{}
			}
			s.Held[member] = append(s.Held[member], savedText{v.text, v.mode})
		}
		text := t.draft
		if member == m.selectedID {
			if m.dispatchWorkgroup && !m.inRoom || m.previousGoal() || !canCompose(m.sessionState()) {
				continue
			}
			text = m.draft
		}
		if text == "" {
			continue
		}
		if t.input != nil || len(t.attachments) != 0 || t.proposal != "" || t.reply != "" || t.extraText != "" || !safeLocalText(text) {
			r.partial = true
			continue
		}
		s.Drafts["dm/"+member] = savedText{text, t.mode}
	}
	for k, room := range m.rooms {
		id, ok := strings.CutPrefix(k, m.repoPath+"\x00")
		if !ok || id == "" || room.draft == "" {
			continue
		}
		if room.quote != "" || !safeLocalText(room.draft) {
			r.partial = true
			continue
		}
		s.Drafts["room/"+id] = savedText{Text: room.draft}
	}
	if !m.inRoom {
		t := m.thread()
		start := max(0, len(t.turns)-20)
		s.Offset = t.anchorOffset + 2*start
		if s.Message > 0 {
			s.Message = max(1, s.Message-2*start)
		}
		clean := redact.Environment()
		for _, a := range t.turns[start:] {
			s.Turns = append(s.Turns, turn{limited(clean.String(a.Question), 6000), limited(clean.String(a.Answer), 10000), a.Plan, a.Files})
		}
	}
	if m.sessionState() == core.StateReviewing {
		if s.ReviewID = m.checkpointReview(); s.ReviewID != "" {
			s.File, s.Round = m.diffFile, m.roundOnly
			if r.last.File == s.File && r.last.Round == s.Round {
				s.Line = r.last.Line
			}
		} else {
			r.partial = true
		}
	}
	if p := d.outgoing; p != nil && p.to.ContinuityID() != "" && (p.taken || m.matchesDelivery(p)) && validDraftText(p.offer.Text) {
		s.Out = &savedOffer{p.to.ContinuityID(), p.name, p.offer, p.taken, p.recoveryOnly}
	}
	for _, n := range d.notes() {
		if id := n.from.ContinuityID(); id != "" && validDraftText(n.text) {
			s.Notes = append(s.Notes, savedDeviceNote{id, n.member, n.name, n.text})
		}
	}
	err := r.store.Save(s)
	if err == nil && s.ReviewID == "" && r.reviewID != "" {
		if r.reviewStore.Drop() != nil {
			r.partial = true
		} else {
			r.reviewID = ""
			r.review = reviewMark{}
		}
	}
	r.failed = err != nil
	if r.failed {
		m.poke()
	}
	return !r.failed
}

func (m *Model) loadContinuity(p *pool) {
	if len(p.ResumeKey) == 0 {
		m.sharing.resume.blocked = hasTrustedEditor(p.Trusted)
		return
	}
	d := &m.sharing
	r := &d.resume
	if r.store == nil {
		m.openContinuity(p)
	}
	if r.store == nil || r.blocked {
		return
	}
	var s hostCheckpoint
	err := r.store.Load(&s)
	if os.IsNotExist(err) {
		return
	}
	if err != nil || s.Project != m.currentProjectID {
		r.blocked = true
		return
	}
	devices := map[string]*link.Device{}
	for _, dev := range d.host.Devices() {
		if id := dev.ContinuityID(); id != "" {
			devices[id] = dev
		}
	}
	if len(devices) == 0 {
		return
	}
	// A recovering scheduler, user edits or a newly opened project take priority.
	idle := m.sessionState() == core.StateRepoOpen && m.canSwitchRepo() && m.draft == ""
	if idle && m.knownMember(s.Member) {
		if s.Chat && m.page != pageResearch {
			m.page = pageDM
		}
		m.SelectAgent(s.Member)
		m.dispatchWorkgroup = false
		t := m.thread()
		if len(t.turns) == 0 && !s.Room {
			t.turns, t.anchorOffset = s.Turns, s.Offset
		}
		if s.Room && slices.ContainsFunc(m.workgroups, func(g workspace.Workgroup) bool { return g.ID == s.Group }) {
			m.selectWorkgroup(s.Group)
		}
		if s.ReviewID != "" {
			r.reviewID = s.ReviewID
			var review storedReview
			if r.reviewStore.Load(&review) == nil && review.ID == s.ReviewID && review.Data != nil && len(review.Data.Rounds) > 0 && m.restoreReview(review.Data) == nil {
				rev := m.session.Review()
				m.restoreReport(review.Evidence)
				r.review = reviewMark{review.Evidence.key(), m.session.Task().ID, rev.Diff, rev.Round, m.session.HasAccepted()}
				m.diffFile, m.roundOnly = s.File, s.Round
				d.patchRows = &ui.ListState{}
				d.patchFile, d.patchRound = s.File, s.Round
				d.patchRows.ScrollTo(s.Line, ui.Start)
				d.patchPoint.Jump = s.Line + 1
			} else {
				r.stale = true
			}
		} else if s.Message > 0 && (!s.Room || m.inRoom && m.groupRoom().saved && len(m.groupRoom().posts) >= s.Message) {
			d.chatPoint.Jump = s.Message
			t.older = 20
		}
	}
	for member, variants := range s.Held {
		if !m.knownMember(member) {
			continue
		}
		k := threadKey(m.repoPath, member)
		if m.threads == nil {
			m.threads = map[string]*thread{}
		}
		if m.threads[k] == nil {
			m.threads[k] = &thread{showLatest: true}
		}
		t := m.threads[k]
		if len(t.held) != 0 {
			continue
		}
		for _, v := range variants {
			if safeLocalText(v.Text) && v.Mode >= executeMode && v.Mode <= planMode {
				t.held = append(t.held, heldDraft{text: v.Text, mode: v.Mode})
			}
		}
	}
	for key, a := range s.Drafts {
		if !safeLocalText(a.Text) || a.Mode < executeMode || a.Mode > planMode {
			continue
		}
		if member, ok := strings.CutPrefix(key, "dm/"); ok && m.knownMember(member) {
			k := threadKey(m.repoPath, member)
			t := m.threads[k]
			if t == nil {
				t = &thread{showLatest: true}
				m.threads[k] = t
			}
			if t.draft == "" && (member != m.selectedID || m.draft == "") {
				t.draft, t.mode = a.Text, a.Mode
				if member == m.selectedID {
					m.draft = a.Text
				}
			}
		} else if group, ok := strings.CutPrefix(key, "room/"); ok {
			for _, g := range m.workgroups {
				if group != g.ID {
					continue
				}
				current := m.currentWorkgroupID
				m.currentWorkgroupID = group
				room := m.groupRoom()
				m.currentWorkgroupID = current
				if room.draft == "" {
					room.draft = a.Text
				}
			}
		}
	}
	if idle && s.Record != "" && m.page != pageResearch {
		for _, task := range m.projectTasks() {
			if task.ID == s.Record {
				m.showRecord(task.ID)
				break
			}
		}
	}
	if out := s.Out; out != nil && devices[out.Grant] != nil && validDraftText(out.Offer.Text) {
		item := &outgoingDraft{to: devices[out.Grant], name: out.Name, offer: out.Offer, taken: out.Taken, recoveryOnly: out.Recovery}
		if !item.taken && !m.matchesDelivery(item) {
			item.taken = true
			item.recoveryOnly = true
		}
		d.outgoing = item
	}
	for _, n := range s.Notes {
		if dev := devices[n.Grant]; dev != nil && validDraftText(n.Text) {
			d.addNote(&deviceNote{from: dev, member: n.Member, name: n.Name, text: n.Text})
		}
	}
	w := m.workView(m.linkView())
	if w != nil {
		restore := func(src map[string]savedPoint) map[*link.Device]positionNote {
			notes := map[*link.Device]positionNote{}
			for key, n := range src {
				dev := devices[key]
				if dev == nil || n.ID == "" {
					continue
				}
				if !n.Position.Matches(w) && n.Position.Kind == "task" {
					n.Position = link.Position{Kind: "board", Target: n.Position.Target}
				}
				if n.Position.Matches(w) {
					notes[dev] = positionNote{id: n.ID, caption: n.Caption, point: n.Position}
				} else {
					r.stale = true
				}
			}
			return notes
		}
		d.sentPositions, d.receivedPositions = restore(s.Sent), restore(s.Received)
	}
	r.restored = true
}

func (m *Model) recoveryStatus(c *ui.Context, p paint) {
	r := &m.sharing.resume
	switch {
	case r.failed || r.blocked:
		ui.Text(c, locale.T(c, "无法保存接续进度")).TextColor(p.red).FontSize(13)
	case r.partial || r.stale:
		ui.Text(c, locale.T(c, "部分内容无法恢复，请核对原设备")).TextColor(p.amber).FontSize(13)
	case r.store != nil:
		label := "接续进度自动加密保存"
		if r.restored {
			label = "已恢复接续进度"
		}
		ui.Text(c, locale.T(c, label)).TextColor(p.brand).FontSize(13)
	}
}
