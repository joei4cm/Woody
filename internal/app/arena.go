package app

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"woody/internal/agent"
	"woody/internal/arena"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/provider"
	"woody/internal/team"
)

// One host-owned decision per planned task. The version changes at every
// transition, but remains stable across progress frames and reconnects.
type arenaSession struct {
	drivers                                       []arena.Driver
	scanning, scanned                             bool
	rival                                         *arenaResult
	phase, scope, version, binding, problem, kind string
	candidates                                    []string
	ledger                                        arena.Ledger
	plan                                          *arenaPlan
	run                                           *arena.Run
	edits                                         []team.Edit
	owner                                         *link.Device
	cancel                                        context.CancelFunc
	applying                                      bool
}

func (m *Model) arenaLocked() bool {
	s := m.sandbox
	return s != nil && (s.cancel != nil || s.plan != nil || s.run != nil || s.rival != nil)
}
func (m *Model) closeArena() {
	if s := m.sandbox; s != nil && s.cancel != nil {
		s.cancel()
	}
	m.sandbox = nil
	m.arenaOpen = false
}
func (m *Model) revokeArena(d *link.Device) {
	if s := m.sandbox; s != nil && s.owner != nil && (d == nil || d == s.owner) {
		m.closeArena()
	}
}
func (m *Model) arenaEligible(v core.LiveView) bool {
	return m.practice != nil && m.batch == nil && !m.opening && !m.resident.shuttingDown && v.Task != nil && v.State == core.StatePlanned && !v.Revision && !v.Conflict
}

func (m *Model) arenaBinding(v core.LiveView, members []arenaMember) string {
	h := hmac.New(sha256.New, []byte(m.practice.nonce))
	enc := json.NewEncoder(h)
	_ = enc.Encode([]any{v.Phase, v.Verification, v.Task.ID, v.Task.Description, v.Task.Source.ContextRefs})
	for _, member := range members {
		_ = enc.Encode([]any{member.candidate, os.Getenv(member.cfg.Route.KeyEnv)})
	}
	return hex.EncodeToString(h.Sum(nil))
}
func (m *Model) arenaView() *arena.View {
	v := m.session.Live()
	if !m.arenaEligible(v) {
		return nil
	}
	if m.sandbox == nil || m.sandbox.phase != v.Phase {
		m.closeArena()
		s := &arenaSession{kind: arena.Classify(limited(v.Task.Description, 6000)), phase: v.Phase, scope: rand.Text(), version: rand.Text()}
		m.sandbox = s
		if dir, e := m.privateRoot("engineering", false); e == nil {
			s.ledger, e = arena.Load(dir, m.practice.root)
			dir.Close()
			if e != nil {
				s.problem = invalidLedger
			}
		} else if !errors.Is(e, os.ErrNotExist) {
			s.problem = invalidLedger
		}
		if arena.SupportsVerification(v.Verification) {
			family := arenaFamily(v.Verification)
			for name, f := range m.session.Baseline().Files {
				if !f.IsLink && len(f.Content) > 0 && len(f.Content) <= arenaFiles && arenaSource(name, family, v.Task.Source.ContextRefs) {
					s.candidates = append(s.candidates, name)
				}
			}
			slices.Sort(s.candidates)
			s.candidates = s.candidates[:min(120, len(s.candidates))]
		}
	}
	s := m.sandbox
	members := m.arenaMembers()
	binding := m.arenaBinding(v, members)
	out := &arena.View{Autonomous: true, Scope: s.scope, Token: fmt.Sprintf("%x", sha256.Sum256([]byte(s.version+binding))), Goal: limited(scrub(v.Task.Description), 6000), Test: scrub(testLabel(v.Verification)), Problem: s.problem, Files: s.candidates, Busy: s.cancel != nil}
	now := time.Now()
	out.UsedCalls, out.UsedCost = s.ledger.Used(now)
	out.TaskKind = s.kind
	if len(members) > 0 && !m.arenaLocked() && !s.scanned && !s.scanning && arena.SupportsVerification(v.Verification) {
		m.scanDrivers(s)
	}
	out.MemberHarness = map[string]string{}
	for _, d := range s.drivers {
		out.Harnesses = append(out.Harnesses, d.ID)
	}
	for _, member := range members {
		out.Members = append(out.Members, member.candidate)
		out.MemberHarness[member.candidate.ID] = member.driver.ID
	}
	out.Profiles = s.ledger.Profiles(out.Members, arenaFamily(v.Verification), out.TaskKind, now)
	if s.rival != nil {
		r := *s.rival.run
		out.Rival = &r
		out.RivalImage = s.rival.plan.preview.Image
		out.RivalFiles = s.rival.plan.preview.Files
	}
	switch {
	case s.problem == invalidLedger || s.problem == "执行前工作区已变化，请重新核对":
	case !arena.SupportsVerification(v.Verification) || out.Test != testLabel(v.Verification):
		out.Problem = badArenaTest
	case out.Goal != v.Task.Description || len(out.Goal) > 6000 || strings.TrimSpace(out.Goal) == "":
		out.Problem = "请缩短内容并移除凭据"
	case len(members) == 0:
		out.Problem = noArenaMember
	default:
		out.Ready = true
	}
	if s.binding != "" && s.binding != binding {
		out.Ready = false
		out.Problem = "主机状态已更新，请重新核对"
	}
	if s.plan != nil {
		out.Preview = &s.plan.preview
	}
	if s.run != nil {
		r := *s.run
		out.Run = &r
		if out.Ready && !out.Busy && r.Record.State == "failed" && r.Record.Reviewed && !r.Record.Approved && r.Record.Route.RevisionOf == "" && s.plan != nil && len(s.plan.rejected) > 0 {
			out.RevisionLimit = arena.RevisionTurns*s.plan.selected.grant() + s.plan.reviewer.grant()
		}
	}
	return out
}

func (m *Model) arenaCurrent(s *arenaSession) bool {
	if s != m.sandbox || s.owner != nil && !s.owner.CanReceiveDraft() {
		return false
	}
	v := m.session.Live()
	return m.arenaEligible(v) && v.Phase == s.phase && s.binding == m.arenaBinding(v, m.arenaMembers())
}
func arenaContext(d *link.Device, limit time.Duration) (context.Context, context.CancelFunc) {
	end := time.Now().Add(limit)
	if d != nil && d.Expires.Before(end) {
		end = d.Expires
	}
	return context.WithDeadline(context.Background(), end)
}

func (m *Model) arenaAction(a arena.Action, d *link.Device) error {
	w := m.arenaView()
	if w == nil || a.Token == "" || a.Token != w.Token || d != nil && !d.CanReceiveDraft() {
		return changed
	}
	s := m.sandbox
	if a.Kind == "cancel" && s.cancel != nil && !s.applying {
		s.cancel()
		return nil
	}
	if s.cancel != nil {
		return changed
	}
	if a.Kind == "reset" && s.problem != invalidLedger {
		s.version, s.problem = rand.Text(), ""
		if s.rival == nil || s.run != nil {
			s.rival = nil
			s.binding = ""
		}
		s.plan, s.run, s.edits, s.owner = nil, nil, nil, nil
		return nil
	}
	if a.Kind == "recall" || a.Kind == "swap" || a.Kind == "challenge" {
		return s.compare(a.Kind, w.Ready)
	}
	if !w.Ready {
		return changed
	}
	if d != nil && !a.AllowAutonomous && s.plan != nil && s.plan.preview.Choice.Route.Strategy == "autonomous" && (a.Kind == "run" || a.Kind == "apply") {
		return changed
	}
	v := m.session.Live()
	switch a.Kind {
	case "preview":
		rival := s.rival
		if rival != nil {
			a.Image = rival.plan.imageTag
			a.Files = rival.plan.preview.Files
		}
		if s.run != nil || s.plan != nil || len(a.Files) == 0 || len(a.Files) > 12 || arena.ModeLimit(a.Mode) == 0 || len(a.Image) > 200 || scrub(a.Image) != a.Image {
			return changed
		}
		members := m.arenaMembers()
		s.binding = m.arenaBinding(v, members)
		s.version, s.problem, s.owner = rand.Text(), "", d
		ctx, cancel := arenaContext(d, 30*time.Second)
		s.cancel = cancel
		root, ledger := m.repoPath, s.ledger
		p := &arenaPlan{goal: w.Goal, check: v.Verification, kind: w.TaskKind, imageTag: a.Image}
		go func() {
			defer cancel()
			err := p.prepare(ctx, root, v.Task.Source.ContextRefs, members, a, ledger, rival)
			m.mu.Lock()
			defer m.poke()
			defer m.mu.Unlock()
			if s != m.sandbox {
				return
			}
			valid := m.arenaCurrent(s)
			s.cancel = nil
			s.version = rand.Text()
			if err != nil || !valid || ctx.Err() != nil {
				if s.rival == nil {
					s.binding = ""
				}
				s.owner = nil
				s.problem = "主机状态已更新，请重新核对"
				if err != nil {
					s.problem = err.Error()
				}
				if ctx.Err() != nil {
					s.problem = "已取消"
				}
				return
			}
			s.plan = p
		}()
		return nil
	case "run":
		if s.plan == nil || s.run != nil || !m.arenaCurrent(s) {
			return changed
		}
		return m.checkArena(s, d, "run", 0)
	case "revise":
		if !a.AllowAutonomous || w.RevisionLimit <= 0 || a.Mode != "" || a.Harness != "" || a.Image != "" || a.Member != "" || a.Strategy != "" || a.Reviewer != "" || len(a.Files) > 0 || !m.arenaCurrent(s) {
			return changed
		}
		if w.UsedCalls+arena.RevisionTurns+1 > arena.DailyCalls || w.UsedCost+w.RevisionLimit > arena.DailyCost || w.RevisionLimit > arena.ModeLimit(s.plan.preview.Mode) {
			return arena.ErrBudget
		}
		return m.checkArena(s, d, "revise", w.RevisionLimit)
	case "apply":
		if s.run == nil || s.run.Record.State != "passed" || len(s.edits) == 0 || !m.arenaCurrent(s) {
			return changed
		}
		if s.run.Record.Route.RevisionOf != "" && (!s.run.Record.Approved || !s.run.Record.Reviewed || s.run.Amendment == "") {
			return changed
		}
		return m.checkArena(s, d, "apply", 0)
	}
	return changed
}

func (p *arenaPlan) prepare(ctx context.Context, root string, refs []core.ContextRef, members []arenaMember, a arena.Action, l arena.Ledger, rival *arenaResult) error {
	if rival != nil && rival.plan.preview.Choice.Route.Strategy == "autonomous" {
		id := rival.plan.preview.Choice.Route.Reviewer
		if a.Reviewer != "" && a.Reviewer != id {
			return errors.New(badJudge)
		}
		a.Reviewer = id
	}
	if err := p.snapshot(ctx, root, a.Files, refs, a.Strategy == "autonomous" || rival != nil); err != nil {
		return err
	}
	family := arenaFamily(p.check)
	routes, e := p.routes(members, a)
	if e != nil {
		return e
	}
	if rival != nil {
		old := rival.plan
		if p.head != old.head || p.base.ID != old.base.ID || p.snapshotID != old.snapshotID || p.check != old.check {
			return changed
		}
		// Both checks now refer to the same immutable host baseline.
		p.base = old.base
		routes = slices.DeleteFunc(routes, func(r arena.Route) bool {
			return r.Key == old.preview.Choice.Route.Key && r.Strategy == old.preview.Choice.Route.Strategy
		})
	}
	ranked := l.RankFor(routes, family, p.kind, a.Mode, time.Now())
	if len(ranked) == 0 {
		return errors.New(noArenaRoute)
	}
	choice := ranked[0]
	for _, m := range members {
		if m.candidate.ID == choice.Route.Key {
			p.selected = m
		}
		if m.candidate.ID == choice.Route.Reviewer {
			p.reviewer = m
		}
	}
	p.role = profile(p.selected)
	image, err := arena.InspectImage(ctx, a.Image)
	if err != nil {
		return errors.New(badArenaImage)
	}
	if rival != nil && rival.plan.imageID != image {
		return changed
	}
	p.imageID = image
	drv := p.selected.driver
	var label string
	if drv.ID != "" {
		if !drv.Current(ctx) {
			return errors.New(badHarness)
		}
		label = drv.Tag() + " · " + strings.TrimPrefix(drv.Digest, "sha256:")[:12]
	}
	p.preview = arena.Preview{Reviewer: p.reviewer.candidate.Name, Harness: drv.ID, HarnessImage: label, Name: p.selected.candidate.Name, Test: testLabel(p.check), Image: a.Image + " · " + strings.TrimPrefix(image, "sha256:")[:12], Family: family, Mode: a.Mode, Alternatives: ranked[1:], Files: slices.Clone(a.Files), Choice: choice}
	return nil
}

// Repository scans can take seconds. Invalidate the current confirmation
// immediately and keep both the UI and the device lock free while scanning.
func (m *Model) checkArena(s *arenaSession, d *link.Device, kind string, limit int) error {
	ctx, cancel := arenaContext(d, 30*time.Second)
	s.owner, s.cancel, s.version = d, cancel, rand.Text()
	root := m.repoPath
	refs := m.session.Live().Task.Source.ContextRefs
	old := s.plan
	go func() {
		defer cancel()
		var next arenaPlan
		valid := false
		if kind == "revise" {
			// Build a new test tree without changing the published view or the rejected candidate.
			next = *old
			next.previous = s.run
			route := &next.preview.Choice.Route
			route.RevisionOf, route.Limit, route.Calls = s.run.Record.ID, limit, arena.RevisionTurns+1
			next.preview.Alternatives = nil
			valid = next.snapshot(ctx, root, next.preview.Files, refs, true) == nil && next.head == old.head && next.base.ID == old.base.ID && next.snapshotID == old.snapshotID
			if valid {
				image, e := arena.InspectImage(ctx, next.imageTag)
				valid = e == nil && image == next.imageID
			}
		} else {
			valid = old.unchanged(ctx, root)
		}
		drv := s.plan.selected.driver
		engineChanged := valid && kind != "apply" && drv.ID != "" && !drv.Current(ctx)
		m.mu.Lock()
		defer m.poke()
		defer m.mu.Unlock()
		if m.sandbox != s {
			return
		}
		s.cancel = nil
		s.version = rand.Text()
		if engineChanged {
			s.problem = badHarness
			return
		}
		if !valid || ctx.Err() != nil || !m.arenaCurrent(s) {
			s.problem = "执行前工作区已变化，请重新核对"
			if ctx.Err() != nil {
				s.problem = "已取消"
			}
			return
		}
		var err error
		if kind == "apply" {
			err = m.publishArena(s, d)
		} else {
			if kind == "revise" {
				s.plan = &next
			}
			err = m.runArena(s, d)
			if err != nil && kind == "revise" {
				s.plan = old
			}
		}
		if err != nil && s.problem == "" {
			s.problem = err.Error()
		}
	}()
	return nil
}

// Keep the journal handle open until settlement, even on revocation. No
// cancellation or delayed response can refund an admitted operation.
func (m *Model) runArena(s *arenaSession, d *link.Device) error {
	p := s.plan
	probe, err := provider.PrepareProbe(p.selected.cfg, arenaOutput)
	if err != nil || !m.arenaCurrent(s) {
		return changed
	}
	var review provider.ProbeCall
	if p.preview.Choice.Route.Strategy == "autonomous" {
		if !p.reviewer.independent(p.selected) || p.reviewer.candidate.ID != p.preview.Choice.Route.Reviewer {
			return changed
		}
		review, err = provider.PrepareProbe(p.reviewer.cfg, arenaOutput)
		if err != nil {
			return changed
		}
	}
	dir, err := m.privateRoot("engineering", true)
	if err != nil {
		return errors.New(invalidLedger)
	}
	project := m.practice.root
	r := arena.Record{TaskKind: p.kind, Harness: p.selected.driver.ID, ID: rand.Text(), Family: p.preview.Family, State: "running", Route: p.preview.Choice.Route}
	l, e := arena.Reserve(dir, project, s.ledger.Revision, r)
	if e != nil {
		s.plan = nil
		if s.rival == nil && p.previous == nil {
			s.binding = ""
		}
		s.version = rand.Text()
		s.ledger, err = arena.Load(dir, project)
		dir.Close()
		if err != nil {
			s.problem = invalidLedger
			s.rival = nil
		} else {
			s.problem = "主机状态已更新，请重新核对"
		}
		return changed
	}
	s.ledger = l
	start := time.Now()
	ctx, cancel := arenaContext(d, 5*time.Minute)
	s.cancel, s.owner, s.version = cancel, d, rand.Text()
	s.problem = ""
	run := arena.Run{Reviewer: p.preview.Reviewer, HarnessImage: p.preview.HarnessImage, Name: p.preview.Name, Stage: "baseline", Record: l.Records[0]}
	if old := p.previous; old != nil {
		rec := old.Record
		run.Prior = &arena.PriorReview{Quality: rec.Quality, Calls: rec.Calls, Cost: rec.Cost, Repairs: rec.Repairs, Millis: rec.Millis, Estimated: rec.Estimated, Findings: old.Findings}
	}
	initial := run
	s.run = &initial
	go func() {
		defer dir.Close()
		defer cancel()
		progress := func(next arena.Run) bool {
			m.mu.Lock()
			defer m.poke()
			defer m.mu.Unlock()
			if ctx.Err() != nil || !m.arenaCurrent(s) {
				cancel()
				return false
			}
			s.run = &next
			return true
		}
		var result arena.Run
		var edits []team.Edit
		if review != nil {
			result, edits = p.autonomous(ctx, probe, review, run, progress, start)
		} else {
			result, edits = p.execute(ctx, probe, run, progress)
		}
		m.mu.Lock()
		defer m.poke()
		defer m.mu.Unlock()
		result.Record.Millis = min(elapsedMS(start), 300000)
		if !m.arenaCurrent(s) || ctx.Err() != nil {
			result.Record.State = "cancelled"
			result.Amendment = ""
			result.Diff, result.Problem, result.Findings, edits = "", "", nil, nil
		}
		ledger, err := arena.Finish(dir, project, result.Record)
		if s != m.sandbox {
			return
		}
		s.cancel = nil
		s.version = rand.Text()
		if err != nil {
			s.problem = invalidLedger
			s.rival = nil
			s.edits = nil
			s.run = nil
			s.plan = nil
			return
		}
		s.ledger, s.run, s.edits = ledger, &result, edits
		p.files, p.sources = nil, nil
		if p.previous != nil || result.Record.State != "failed" {
			p.rejected = nil
		}
		p.previous = nil
	}()
	return nil
}

// Only publish the exact replacements that passed. The normal session
// footprint, conflict handling and user acceptance still own the worktree.
type verifiedPatch struct {
	plan    *arenaPlan
	edits   []team.Edit
	summary string
}

func (*verifiedPatch) Plan(context.Context, agent.Request) ([]string, error) { return nil, changed }
func (p *verifiedPatch) Run(ctx context.Context, q agent.Request, emit func(agent.Step)) (agent.Result, error) {
	if q.BaselineID != p.plan.base.ID || q.Verification != p.plan.check || p.plan.head != arenaHead(ctx, q.Repo) {
		return agent.Result{}, changed
	}
	emit(agent.Step{StepID: "edit", Status: "started"})
	if err := team.Publish(ctx, q, p.plan.base, p.edits); err != nil {
		return agent.Result{}, err
	}
	emit(agent.Step{StepID: "edit", Status: "done"})
	zero := 0
	return agent.Result{TestExit: &zero, TestCommand: "Docker · " + p.plan.check.Label(), OutputTail: p.summary}, nil
}

func (m *Model) publishArena(s *arenaSession, d *link.Device) error {
	cfg := s.plan.selected.cfg
	ref := core.AgentRef{Kind: core.AgentWoodyProvider, ID: cfg.ID, Name: s.plan.selected.label(), ProviderID: cfg.ProviderID, ModelID: cfg.ModelID}
	patch := &verifiedPatch{s.plan, s.edits, s.run.Before + " → " + s.run.After}
	ctx, cancel := arenaContext(d, time.Minute)
	s.cancel, s.owner, s.applying = cancel, d, true
	s.version = rand.Text()
	go func() {
		defer cancel()
		err := m.session.PublishAt(ctx, s.phase, s.plan.base.ID, ref, patch)
		m.mu.Lock()
		defer m.poke()
		defer m.mu.Unlock()
		if err != nil {
			if m.sandbox == s {
				s.problem = "执行前工作区已变化，请重新核对"
				s.applying = false
				s.cancel = nil
			}
			return
		}
		if m.sandbox == s {
			m.closeArena()
		}
		st := m.sessionState()
		m.recordTask(st)
		if st == core.StateReviewing {
			m.alert(m.reviewStatus(), 0)
		}
		m.scheduleContinuity()
	}()
	return nil
}
