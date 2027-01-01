package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"woody/internal/core"
	"woody/internal/discover"
	"woody/internal/link"
	"woody/internal/redact"
)

// The revision protects actions addressed to a particular conversation,
// member configuration or review. Progress and streaming deltas do not
// invalidate the Stop button. Nothing from the hash input travels as JSON.
func (m *Model) workRevision(v link.Snapshot) string {
	t := m.thread()
	hash := hmac.New(sha256.New, m.sharing.revisionKey)
	enc := json.NewEncoder(hash)
	_ = enc.Encode([]any{m.sharing.serial, v.Version, m.currentProjectID, m.currentWorkgroupID, m.inRoom, m.own, m.workgroups, m.verify, m.waiting != nil, m.session.ConflictGate(), t.model, t.options, t.source, len(t.turns), t.attachments, t.proposal, m.draft, m.session.Review(), m.inspectionRevision(), m.cycleView()})
	if p := m.sharing.pool; p != nil {
		_ = enc.Encode(p.Links)
	}
	if m.inRoom {
		r := m.groupRoom()
		_ = enc.Encode([]any{len(r.posts), r.posts[max(0, len(r.posts)-1):], r.draft, r.quote})
	}
	if d := m.sharing.tools; d != nil {
		_ = enc.Encode([]any{d.index, d.cancel != nil, len(d.tools)})
	}
	if p := m.activeTool(); p != nil {
		_ = enc.Encode(p.id)
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

func (m *Model) workView(v link.Snapshot) *link.Workbench {
	if v.Version == "" {
		return nil
	}
	t := m.thread()
	w := &link.Workbench{SupportsPositions: true, Node: m.sharing.node, GitHub: true, Scene: m.appearance.landscape().ID, SkipTests: m.verify.Skip, Revision: m.workRevision(v), Member: m.selectedID, Group: m.currentWorkgroupID, InRoom: m.inRoom, Ready: m.canSwitchRepo(), Waiting: m.waiting != nil, Conflict: m.session.ConflictGate(), HasDraft: t.input != nil || m.draft != "" && !m.previousGoal(), SavedChat: t.savedChat, SavedReview: t.savedReview}
	w.Borrowed = m.borrowedBatch()
	if w.Group != "" && w.Ready {
		w.Crew = m.projectCrew()
	}
	cfg, cli := m.selection()
	w.CanCode = cfg.Route.Edit && cli == "" && cfg.Route.Engine == "" && !w.InRoom
	if w.CanCode {
		w.ConfiguredLSP, w.TextOnlyLanguages = languageSummary()
	}
	if v.CanConfirm {
		w.PlanID = v.Version
	}
	if t := m.session.Task(); t != nil {
		w.CurrentTask = t.ID
		w.Loop = m.cycleView()
		w.Timeline = m.timeline()
		w.TaskUsage = m.taskUsage()
		for _, ref := range t.Source.ContextRefs {
			if ref.Kind == "scope" {
				w.ScopedCode = true
			}
			if ref.Kind == "repair" {
				w.AutoRepair = true
			}
		}
	}
	// Keep the response bounded even with a large chat or a long task history.
	red := redact.Environment()
	remaining := 360000
	clean := func(s string, n int) string {
		text := red.String(s)
		if len(text) > remaining {
			w.Truncated = true
			text = limited(text, remaining/4)
		}
		text = limited(text, n)
		remaining = max(0, remaining-len(text))
		return text
	}
	w.Problem = clean(m.toolError, 400)
	if m.conflictNote != "" {
		w.Problem = clean(m.conflictNote, 400)
	}
	if f := m.session.Failure(); f != nil && v.State == "failed" {
		w.Problem = clean(f.TechnicalDetail, 600)
		for _, name := range f.ConflictFiles {
			w.Conflicts = append(w.Conflicts, clean(name, 240))
		}
	}
	if a := m.session.Cancellation(); a != nil && v.State == "cancelled" {
		for _, name := range a.ConflictFiles {
			w.Conflicts = append(w.Conflicts, clean(name, 240))
		}
	}
	if r := m.session.Review(); r != nil && v.State == "reviewing" {
		m.probeReview(r)
		review := &link.Review{Round: r.Round, Answer: clean(r.Answer, 8000), Notice: clean(r.Notice, 500), Stale: r.Stale, Output: clean(reviewExcerpt(r.OutputTail, m.repoPath), 5001), CanRetest: r.TestCommand != ""}
		full := red.String(r.Diff)
		review.Diff, review.Pages = link.DiffPage(strings.ReplaceAll(full, m.repoPath, "<project>"), 1)
		review.Partial = len(r.Files) > 256 || strings.Contains(full, m.repoPath)
		review.Diff = clean(review.Diff, 60000)
		for _, file := range r.Files[:min(256, len(r.Files))] {
			name := clean(file, 512)
			review.Partial = review.Partial || file != name
			review.Files = append(review.Files, name)
		}
		roundPatch := ""
		if r.Round > 1 {
			roundPatch = reviewPatch(r.RoundDiff, "", m.repoPath)
			review.RoundDiff, review.RoundPages = link.DiffPage(roundPatch, 1)
			review.RoundDiff = clean(review.RoundDiff, 60000)
		}
		review.Hunks = map[string][]string{}
		if !review.Partial && review.Pages == 1 {
			for name, section := range splitDiff(review.Diff) {
				if !m.session.SupportsHunks(name) {
					continue
				}
				for _, l := range section.lines {
					if strings.HasPrefix(l, "@@ ") {
						review.Hunks[name] = append(review.Hunks[name], limited(l, 120))
					}
				}
			}
		}
		if !review.Partial && !w.Truncated {
			log := ""
			if r.TestStatus == core.TestFailed {
				log = review.Output
			}
			m.reviewCoordinates(review, full, roundPatch, log)
		}
		review.PatchID = m.anchor(w.CurrentTask, r.Round, r.Diff, r.RoundDiff)
		w.Review = review
	}
	for _, source := range sources {
		if source.key != "custom" {
			w.Presets = append(w.Presets, link.Preset{ID: source.key, Name: source.label})
		}
	}
	writers := m.writers()
	add := func(id string) {
		a, cli := m.binding(id)
		_, reader := m.readSpeaker(id)
		p := link.Member{ID: id, Name: clean(m.agentDisplayName(id), 96), Source: clean(a.ProviderID, 120), Model: clean(a.ModelID, 128), Managed: a.ID != "", Disabled: a.Disabled, Reader: reader, Writer: slices.Contains(writers, id)}
		if reader {
			_, p.Lendable = m.loanSpeaker(id)
		}
		p.CLI = cli != ""
		_, p.ACP = discover.ACP(cli)
		if p.ACP {
			switch a.Approval {
			case "scope", "deny":
				p.ToolPolicy = a.Approval
			case "":
				p.ToolPolicy = "ask"
			}
		}
		if cli == "codex" && reader && !a.Disabled {
			w.Codex = m.codexModels
		}
		if id == m.selectedID {
			m.inspectLocal(a, cli)
		}
		p.Controls = m.controls(a, cli)
		if !p.CLI {
			p.WindowSize = a.Route.Context
		}
		p.Edit, p.NoStream = a.Route.Edit, a.Route.NoStream
		if cli != "" {
			p.Source = clean(cli, 80)
			p.Model = clean(a.CLIModel, 128)
		}
		if p.Managed {
			if _, ok := AvatarMeta(a.AvatarID); ok {
				p.AvatarID = a.AvatarID
			}
			p.Role = clean(a.Role, 150)
			p.Specialty = clean(a.Specialty, 300)
			p.Personality = clean(a.Personality, 300)
			p.Skills = clean(strings.Join(a.Skills, ", "), 400)
			p.Prompt = clean(a.SystemPrompt, 4000)
			// A clipped or redacted field must never overwrite its full value.
			model := a.ModelID
			if p.CLI {
				model = a.CLIModel
			}
			p.Locked = p.Prompt != a.SystemPrompt || p.Name != a.Name() || p.Model != model || p.Role != a.Role || p.Skills != strings.Join(a.Skills, ", ") || p.Specialty != a.Specialty || p.Personality != a.Personality
		}
		if id == m.selectedID {
			w.CanChat = reader
			w.CanWrite = p.Writer
		}
		w.Members = append(w.Members, p)
	}
	if m.fixture {
		add("fake")
	}
	for _, a := range m.agents {
		if a.ID != "fake" {
			add(a.ID)
		}
	}
	for _, a := range m.own[:min(len(m.own), 64)] {
		add("provider:" + a.ID)
	}
	if r := w.Review; r != nil && !r.Stale && !r.Partial && len(r.Files) > 0 {
		r.CanInspect = true
		r.CanLoop = m.canCycle(m.session.Live())
		task := m.session.Task()
		for _, member := range w.Members {
			if member.Reader && m.independent(member.ID, task) {
				r.Reviewers = append(r.Reviewers, member.ID)
			}
		}
		r.TeamRepair = m.batch != nil
		r.NeedsRiskAck = m.riskAck()
		if report := m.reviewReport(); report != nil && report.Historical {
			r.History = report
		} else {
			r.Inspection = report
		}
	}
	if w.Loop != nil && w.Loop.CanRecheck {
		w.Loop.CanRecheck = w.Review != nil && w.Review.CanLoop && slices.Contains(w.Review.Reviewers, m.cycle.reader.id)
		for _, s := range m.cycle.second {
			w.Loop.CanRecheck = w.Loop.CanRecheck && slices.Contains(w.Review.Reviewers, s.id)
		}
	}
	for _, g := range m.workgroups[:min(64, len(m.workgroups))] {
		w.Groups = append(w.Groups, link.Group{ID: g.ID, Name: clean(g.Name, 100), Members: slices.Clone(g.MemberAgentIDs)})
	}
	if m.inRoom {
		r := m.groupRoom()
		w.HasDraft = r.draft != "" || r.quote != ""
		if r.notice != "" {
			w.Problem = clean(r.notice, 300)
		}
		w.MessageBase = max(0, len(r.posts)-40)
		for _, p := range r.posts[max(0, len(r.posts)-40):] {
			w.Messages = append(w.Messages, link.Message{Phase: p.Phase, Failed: p.Failed, Name: clean(p.Name, 96), Text: clean(p.Text, 6000), Quote: clean(p.Quote, 600), Mine: p.ID == "" && p.Name == "我", Member: p.ID})
		}
		if r.active != "" {
			w.Messages = append(w.Messages, link.Message{Name: clean(r.active, 100), Text: clean(r.stream, 6000), Pending: true})
		}
	} else {
		w.Model = clean(t.model, 256)
		w.Chat = t.options
		if a, cli, err := m.resolvedChat(); err == nil && t.mode != executeMode {
			m.inspectLocal(a, cli)
			w.Controls = m.controls(a, cli)
			w.Window = m.chatWindow(a, cli)
		}
		w.Usage = clean(t.usage, 160)
		w.ReplySummary = clean(t.summary(), 4096)
		w.CanRegenerate = m.canRegenerate() && len(t.lastReply.Question) <= 6000 && scrub(t.lastReply.Question) == t.lastReply.Question
		w.MessageBase = 2 * max(0, len(t.turns)-20)
		for _, p := range t.turns[max(0, len(t.turns)-20):] {
			w.Messages = append(w.Messages, link.Message{Name: "我", Text: clean(p.Question, 6000), Mine: true}, link.Message{Name: v.Agent, Member: m.selectedID, Text: clean(p.Answer, 10000), Proposal: p.Plan})
		}
		if t.pending != "" {
			w.Messages = append(w.Messages, link.Message{Name: "我", Text: clean(t.pending, 6000), Mine: true}, link.Message{Name: v.Agent, Member: m.selectedID, Text: clean(t.stream, 8000), Pending: true})
		}
	}
	for i, msg := range w.Messages {
		if !msg.Pending {
			idx := w.MessageBase + i
			if !w.InRoom {
				idx += t.anchorOffset
			}
			w.Messages[i].Anchor = m.anchor(w.Conversation(), idx, msg.Member, msg.Text, msg.Mine)
		}
	}
	if w.Truncated {
		w.CanRegenerate = false
	}
	if a := m.sharing.aside; a != nil {
		w.Asking = a.cancel != nil
		w.AsideQuestion = clean(a.question, 500)
		w.Aside = clean(a.answer+a.problem, 5000)
	}
	for i, row := range m.projectTasks() {
		if i >= 80 || remaining < 1500 {
			w.Truncated = true
			break
		}
		task := link.Task{Issue: row.Issue, Pull: row.Pull, ID: row.ID, Goal: clean(row.Description, 1800), Owner: clean(m.owner(row), 100), State: row.Status}
		for _, part := range row.Parts {
			task.Parts = append(task.Parts, link.Part{Goal: clean(part.Goal, 300), Scope: clean(part.Scope, 200), Status: part.Status, Member: clean(m.agentDisplayName(part.Member), 100), After: slices.Clone(part.After)})
		}
		w.Tasks = append(w.Tasks, task)
	}
	if d := m.sharing.tools; d != nil {
		w.Calling = d.cancel != nil
		w.Result = clean(d.result+d.problem, 8000)
		for i, e := range d.catalog.Entries[:min(50, len(d.catalog.Entries))] {
			ext := link.Extension{ID: strconv.Itoa(i), Kind: e.Kind, Name: clean(e.Name, 120), Content: clean(e.Body, 3000)}
			if e.Server != nil {
				ext.Address = clean(e.Server.Address(), 400)
				if i == d.index {
					w.Service = ext.ID
				}
			}
			w.Extensions = append(w.Extensions, ext)
		}
		for _, t := range d.tools[:min(50, len(d.tools))] {
			w.Tools = append(w.Tools, link.Tool{Name: clean(t.Name, 100), Description: clean(t.Description, 300), Schema: clean(string(t.InputSchema), 800)})
		}
	}
	if p := m.activeTool(); p != nil {
		if p.canPreview() {
			w.Permission = m.toolPreview(p)
			w.PermissionMillis = max(0, time.Until(p.until).Milliseconds())
		} else {
			w.Problem = "工具请求过长，请在主机核对"
		}
	}
	if v.State == string(core.StatePlanned) {
		w.Arena = m.arenaView()
	}
	w.Learning = m.learningView()
	return w
}
