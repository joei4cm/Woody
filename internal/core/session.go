package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"woody/internal/agent"
	"woody/internal/baseline"
	"woody/internal/perf"
)

// ErrBusy is returned when a second task is opened while one is open.
var ErrBusy = errors.New("a task is already open")

// ErrState is returned when an operation does not apply to the current state.
var ErrState = errors.New("operation is not valid in the current state")

// ErrNoRepo is returned when a task is drafted before a repository is open.
var ErrNoRepo = errors.New("no repository is open")

// ErrConflictGate is returned when a new task is drafted while files from
// the last failure or cancellation are still in conflict. The user has to
// resolve them first; the gate clears on ResolveConflicts.
var ErrConflictGate = errors.New("a file conflict must be resolved before a new task can start")

// ErrNoChanges is returned when Keep or Revert is asked to accept an empty
// diff. The review stays open and no kept or reverted event is emitted.
var ErrNoChanges = errors.New("no file changes to keep")

// Session is one open repository and, at most, one task.
type Session struct {
	activity []Activity

	staleID      string
	testCancel   context.CancelFunc
	phaseID      string // rotated for every new plan and run, including same-task revisions
	history      []checkpoint
	accepted     bool
	verification agent.Verification
	instructions string
	mu           sync.Mutex
	state        State
	cancelling   bool
	conflictGate bool
	// redrafted marks a task-draft that Redraft backed into, where sending
	// again must work. A plain double draft stays busy.
	redrafted  bool
	repo       string
	repoInfo   RepoOpen
	base       baseline.Baseline
	exitSnap   *baseline.Baseline
	runClashes []string
	// traceLost marks a run whose write trace failed or died mid-run. The
	// write credits are then incomplete, so no restore of that run may
	// report success: leftover agent bytes could be presented as the
	// user's concurrent edits. Every restore of such a run turns into a
	// conflict gate.
	traceLost bool
	// revertPreserved holds the files the last revert left untouched as
	// the user's concurrent edits. The UI words that outcome with Peter's
	// agreed copy instead of a conflict alarm.
	revertPreserved []string
	task            *Task
	review          *Review
	failure         *Failure
	cancelled       *Cancellation
	agent           agent.Agent
	agentRef        AgentRef
	events          []Event
	seenSteps       map[string]struct{}
	// notedSteps holds the step ids that already opened an ownership
	// boundary, so a terminal status cannot open another one.
	notedSteps map[string]struct{}
	// assignProjectID, assignWorkgroupID and assign place the next drafted
	// task in the project tree. Empty strings mean no project and a
	// workgroup-less direct dispatch.
	assignProjectID   string
	assignWorkgroupID string
	assign            Assignee
	clock             func() time.Time
	runCancel         context.CancelFunc
	done              chan struct{}
	// beforeRestore is a test seam run after the exit snapshot is taken
	// and before the tree is put back, the window a user write can land
	// in. It runs under the session lock and must not call back into the
	// session. It is nil outside tests.
	beforeRestore func()
}

// New starts a session in idle. agent is the worker Confirm will run.
func New(agent agent.Agent) *Session {
	return &Session{state: StateIdle, agent: agent, clock: time.Now}
}

// SetBeforeRestore sets a seam that runs after the exit snapshot and before
// the tree is put back. Tests use it to land a user write in that window.
// It runs under the session lock and must not call back into the session.
func (s *Session) SetBeforeRestore(fn func()) {
	s.mu.Lock()
	s.beforeRestore = fn
	s.mu.Unlock()
}

// SetClock replaces the clock. Tests pass a fixed clock.
func (s *Session) SetClock(now func() time.Time) {
	s.mu.Lock()
	s.clock = now
	s.mu.Unlock()
}

// SetAgent swaps the worker and the reference recorded on the next task.
func (s *Session) SetAgent(a agent.Agent, ref AgentRef) {
	s.mu.Lock()
	s.agent = a
	s.agentRef = ref
	s.mu.Unlock()
}

// State returns the current state and whether a cancel is in progress.
func (s *Session) State() (State, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, s.cancelling
}

// Events returns a copy of the event log.
func (s *Session) Events() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Event, len(s.events))
	copy(out, s.events)
	return out
}

// AppendEvents extends a reader's private copy of this session's append-only
// event log. The caller must start with an empty slice for a new session.
// Like Events, maps inside event records are immutable after publication.
func (s *Session) AppendEvents(dst []Event) []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(dst) > len(s.events) {
		dst = dst[:0]
	}
	return append(dst, s.events[len(dst):]...)
}

// Task returns a copy of the current task, or nil.
func (s *Session) Task() *Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.task == nil {
		return nil
	}
	cp := *s.task
	return &cp
}

// Review returns the review, or nil outside reviewing.
func (s *Session) Review() *Review {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.review == nil {
		return nil
	}
	cp := *s.review
	return &cp
}

// Failure returns the failure, or nil.
func (s *Session) Failure() *Failure {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure == nil {
		return nil
	}
	cp := *s.failure
	return &cp
}

// Cancellation returns the cancellation, or nil.
func (s *Session) Cancellation() *Cancellation {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelled == nil {
		return nil
	}
	cp := *s.cancelled
	return &cp
}

// Repo returns the open repository summary.
func (s *Session) Repo() (string, RepoOpen) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repo, s.repoInfo
}

// ConflictGate reports whether the session is stopped because files from
// the last failure or cancellation are still in conflict.
func (s *Session) ConflictGate() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conflictGate
}

// RevertPreservedFiles names the files the last revert left untouched as
// the user's concurrent edits. Empty unless the reverted run preserved
// something; the UI uses it to word the outcome without an alarm.
func (s *Session) RevertPreservedFiles() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.revertPreserved...)
}

// ResolveConflicts clears the conflict stop-gate once the user has dealt
// with the files the last failure or cancellation reported. The tree as
// it stands now becomes the new baseline, so an edit the user chose to
// keep is not mistaken for task output by the next restore. Only a gated
// failed or cancelled session can resolve.
func (s *Session) ResolveConflicts() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != StateFailed && s.state != StateCancelled {
		return ErrState
	}
	if !s.conflictGate {
		return ErrState
	}
	base, err := baseline.CaptureBaseline(s.repo)
	if err != nil {
		return err
	}
	s.base = base
	s.conflictGate = false
	taskID := ""
	if s.task != nil {
		taskID = s.task.ID
	}
	s.emitLocked("conflicts.resolved", map[string]any{
		"task_id":     taskID,
		"baseline_id": base.ID,
	})
	return nil
}

// Baseline returns the fingerprint taken when the repository was opened.
func (s *Session) Baseline() baseline.Baseline {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.base
}

// OpenRepo opens root. A baseline that cannot be captured refuses the open.
// An existing dirty tree is reported and does not block the open.
func (s *Session) OpenRepo(root string) (RepoOpen, error) {
	commit, err := PrepareRepo(root)
	if err != nil {
		s.fail(root, "", "", err)
		return RepoOpen{}, err
	}
	return commit(s), nil
}

// PrepareRepo validates the candidate without displacing a live session.
// Commit once, while holding the same admission lock as device operations.
func PrepareRepo(root string) (func(*Session) RepoOpen, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	perf.MarkStart("repo.open")
	defer perf.MarkEnd("repo.open")
	base, err := baseline.CaptureBaseline(abs)
	if err != nil {
		return nil, fmt.Errorf("baseline snapshot failed: %w", err)
	}
	info, err := inspectRepo(abs)
	if err != nil {
		return nil, err
	}
	return func(s *Session) RepoOpen {
		s.mu.Lock()
		s.history = nil
		s.accepted = false
		s.state = StateRepoOpen
		s.verification = agent.Verification{}
		s.instructions = ""
		s.repo = abs
		s.repoInfo = info
		s.base = base
		s.task = nil
		s.review = nil
		s.failure = nil
		s.cancelled = nil
		s.cancelling = false
		s.conflictGate = false
		s.emitLocked("repo.opened", map[string]any{
			"path":        abs,
			"baseline_id": base.ID,
			"repo_name":   info.RepoName,
			"branch":      info.Branch,
		})
		s.mu.Unlock()
		return info
	}, nil
}

func inspectRepo(root string) (RepoOpen, error) {
	info := RepoOpen{RepoName: filepath.Base(root)}
	branch, err := git(root, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return RepoOpen{}, fmt.Errorf("git rev-parse: %w", err)
	}
	info.Branch = strings.TrimSpace(branch)
	status, err := git(root, "status", "--porcelain")
	if err != nil {
		return RepoOpen{}, fmt.Errorf("git status: %w", err)
	}
	for _, line := range strings.Split(status, "\n") {
		if strings.TrimSpace(line) != "" {
			info.DirtyFilesCount++
		}
	}
	return info, nil
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// SetAssignment records where the next drafted task belongs. An empty
// workgroup id means the task is given straight to a member of the project.
// The provider is not stored here; it stays on the agent that runs the task.
func (s *Session) SetAssignment(projectID, workgroupID string, assignee Assignee) {
	s.mu.Lock()
	s.assignProjectID = projectID
	s.assignWorkgroupID = workgroupID
	s.assign = assignee
	s.mu.Unlock()
}

// DraftTask records a description. It is refused while a task is open and
// while the conflict stop-gate is set. The assignment last set is copied onto
// the task.
func (s *Session) DraftTask(description string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.repo == "" {
		return ErrNoRepo
	}
	if s.conflictGate {
		return ErrConflictGate
	}
	var priorID string
	switch s.state {
	case StateRepoOpen, StateKept, StateReverted, StateFailed, StateCancelled:
	case StateTaskDraft:
		// A redraft (返回修改描述) lands here with the last task's husk
		// and the text kept, and sending again is how that screen goes
		// on. Sending while a draft is already drafted stays busy.
		if !s.redrafted {
			return ErrBusy
		}
		priorID = s.task.ID
		s.redrafted = false
	default:
		return ErrBusy
	}
	s.history = nil
	s.accepted = false
	s.instructions = ""
	s.task = &Task{ID: priorID,
		ProjectID:   s.assignProjectID,
		WorkgroupID: s.assignWorkgroupID,
		Assignee:    s.assign,
		Description: strings.TrimSpace(description),
		AgentRef:    s.agentRef,
		Source:      Source{Surface: SurfaceDM, ContextRefs: []ContextRef{}},
		Writeback:   Writeback{Status: string(StateTaskDraft), Decision: DecisionPending},
	}
	s.review = nil
	s.failure = nil
	s.cancelled = nil
	s.state = StateTaskDraft
	return nil
}

// Plan asks the agent for steps and stops in planned.
func (s *Session) Plan(ctx context.Context) error {
	s.mu.Lock()
	if s.state != StateTaskDraft || s.task == nil {
		s.mu.Unlock()
		return ErrState
	}
	if s.agent == nil {
		s.mu.Unlock()
		return errors.New("no agent is configured")
	}
	if s.task.ID == "" {
		s.task.ID = newID()
	}
	// Planning must not roll back a preceding task or intervening edits.
	s.exitSnap = &s.base
	s.runClashes = nil
	s.traceLost = false
	s.task.BaselineID = s.base.ID
	s.task.Source.SourceID = s.task.ID
	s.phaseID = newID()
	s.state = StatePlanning
	task := *s.task
	repo := s.repo
	worker := s.agent
	ctx, cancel := context.WithCancel(ctx)
	s.runCancel = cancel
	s.done = make(chan struct{})
	done := s.done
	s.activity = nil
	s.observe("规划中", "started", "")
	s.emitLocked("task.started", map[string]any{
		"task_id":     task.ID,
		"baseline_id": task.BaselineID,
	})
	s.mu.Unlock()

	perf.MarkStart("agent.first_progress")
	planRequest := agent.Request{Repo: repo, TaskID: task.ID, Description: task.Description}
	applyGrants(&planRequest, task.Source.ContextRefs)
	steps, err := worker.Plan(ctx, planRequest)
	s.mu.Lock()
	defer func() { close(done) }()
	defer s.mu.Unlock()
	s.runCancel = nil
	if s.state != StatePlanning {
		return nil
	}
	if s.cancelling || ctx.Err() != nil {
		s.finishCancelLocked()
		return nil
	}
	if err != nil {
		s.finishFailLocked(err)
		return nil
	}
	if len(steps) == 0 {
		s.finishFailLocked(errors.New("agent returned no plan"))
		return nil
	}
	if s.verification.Skip {
		filtered := make([]string, 0, len(steps))
		for _, step := range steps {
			if step != "go-test" {
				filtered = append(filtered, step)
			}
		}
		steps = filtered
	}
	s.task.Steps = append([]string(nil), steps...)
	s.task.Plan = planText(steps)
	s.phaseID = newID()
	s.state = StatePlanned
	s.task.Writeback.Status = string(StatePlanned)
	s.observe("规划中", "done", "")
	s.emitLocked("task.plan_ready", map[string]any{
		"task_id": task.ID,
		"steps":   append([]string(nil), steps...),
	})
	perf.MarkEnd("agent.first_progress")
	return nil
}

// Confirm runs the planned task. A failing test stays in reviewing.
func (s *Session) Confirm(ctx context.Context) error {
	return s.ConfirmAt(ctx, "", nil)
}

// ConfirmAt checks the observed plan while claiming the run. A delayed
// confirmation cannot start another plan, even if it has the same task ID.
// started runs after the transition and before any agent work.
func (s *Session) ConfirmAt(ctx context.Context, phase string, started func()) error {
	return s.confirm(ctx, phase, "", started, nil)
}

// RepairAt claims only this exact reviewed phase. There is no public planned
// state for another device to confirm and no change to the user's task text.
func (s *Session) RepairAt(ctx context.Context, phase, evidence string, started func()) error {
	if phase == "" || evidence == "" || len(evidence) > 48000 {
		return ErrState
	}
	return s.confirm(ctx, phase, evidence, started, nil)
}

// A verified publication owns this phase only. Never replace the user's
// default agent or give the proposed model a live tool session.
type publication struct {
	base  string
	ref   AgentRef
	patch agent.Agent
}

func (s *Session) PublishAt(ctx context.Context, phase, base string, ref AgentRef, patch agent.Agent) error {
	if phase == "" || base == "" || patch == nil || ref.ID == "" {
		return ErrState
	}
	return s.confirm(ctx, phase, "", nil, &publication{base, ref, patch})
}

func (s *Session) confirm(ctx context.Context, phase, evidence string, started func(), pub *publication) error {
	s.mu.Lock()
	if s.task == nil || (phase != "" && phase != s.phaseID) {
		s.mu.Unlock()
		return ErrState
	}
	var base baseline.Baseline
	if evidence != "" {
		if ctx.Err() != nil || s.verification.Skip || len(s.history)+1 >= maxReviewRounds || s.agent == nil || s.task.TrialAgent != nil || s.agentRef.ID != s.task.AgentRef.ID {
			s.mu.Unlock()
			return ErrState
		}
		if err := s.reviewReady(); err != nil {
			s.mu.Unlock()
			return err
		}
		if ctx.Err() != nil {
			s.mu.Unlock()
			return ctx.Err()
		}
		base = *s.exitSnap
		s.stageRevision("")
	} else {
		if s.state != StatePlanned {
			s.mu.Unlock()
			return ErrState
		}
		// A confirmed run owns a distinct baseline, including all earlier kept
		// changes and any edits made while considering the plan.
		var err error
		base, err = baseline.CaptureBaseline(s.repo)
		if err != nil {
			s.mu.Unlock()
			return fmt.Errorf("执行前快照失败: %w", err)
		}
		if s.hasPrevious() && s.history[len(s.history)-1].exit.ID != base.ID {
			s.mu.Unlock()
			return errors.New("工作区已变更，请返回审查并核对后再执行")
		}
	}
	if pub != nil {
		if pub.base != base.ID || s.hasPrevious() || s.conflictGate || s.verification.Skip || ctx.Err() != nil {
			s.mu.Unlock()
			return ErrState
		}
		s.task.TrialAgent = &pub.ref
	}
	s.base = base
	s.task.BaselineID = base.ID
	verification, instructions := s.verification, s.instructions
	runID := newID()
	revision := s.hasPrevious()
	s.phaseID = runID
	s.state = StateRunning
	s.observe("确认并执行", "done", "")
	s.seenSteps = make(map[string]struct{})
	s.notedSteps = make(map[string]struct{})
	task := *s.task
	repo := s.repo
	worker := s.agent
	if pub != nil {
		worker = pub.patch
	}
	ctx, cancel := context.WithCancel(ctx)
	s.runCancel = cancel
	s.traceLost = false
	s.revertPreserved = nil
	s.done = make(chan struct{})
	done := s.done
	s.mu.Unlock()

	if started != nil {
		started()
	}
	fp := baseline.NewFootprint(base)
	// A run with no process behind it must not claim disk writes: nothing
	// separates an in-process write from the user's edit, and a claimed
	// user edit is wiped on restore. Sampling only; restore keeps bytes.
	if sa, ok := worker.(agent.SubprocessAgent); !ok || !sa.SubprocessRun() {
		fp.SetStepAttribution(false)
	}
	if cur, err := baseline.CaptureBaseline(repo); err == nil {
		fp.Observe(cur)
	}
	watchStop, watchDone := make(chan struct{}), make(chan struct{})
	watchReady := make(chan struct{})
	go watchFootprint(repo, fp, watchStop, watchDone, watchReady)
	<-watchReady
	req := agent.Request{RunID: runID, BaselineID: base.ID, Revision: revision, Verification: verification, SystemPrompt: instructions,
		Repo: repo, TaskID: task.ID, Description: task.Description,
		TraceWrites: fp.NoteAgentWrite, OnPublished: fp.Published,
		OnTraceActive: func() { fp.SetChildTracing(true) },
		// The trace dying mid-run is the same kind of hole as watch
		// overflow: write credits are incomplete, so nothing may be
		// restored as if attribution held. Overflow turns reconciliation
		// off and marks every observed change a clash, which keeps the
		// bytes on disk and gates retry. The event says so out loud
		// instead of reporting a restore that cannot be trusted.
		OnTraceLost: func(reason string) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.traceLost = true
			fp.NoteOverflow()
			if s.state == StateRunning {
				s.emitLocked("task.trace_lost", map[string]any{
					"task_id": task.ID,
					"reason":  reason,
				})
			}
		},
	}
	applyGrants(&req, task.Source.ContextRefs)
	if evidence != "" {
		req.ReviewEvidence = evidence
		req.Repair = false // Never nest the separate log-driven retry budget.
	}
	res, runErr := worker.Run(ctx, req, func(step agent.Step) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.state != StateRunning {
			return
		}
		name := step.StepID
		if name == "" {
			name = step.StepName
		}
		status := step.Status
		if status == "" {
			status = "started"
		}
		if step.Observation {
			s.observe(name, status, step.SummaryLine)
			return
		}
		detail := ""
		if name == "go-test" {
			detail = s.verification.Label()
		}
		s.observe(name, status, detail)
		// A step callback bounds the writes of the work it reports. A step
		// that is starting work is always a new boundary: the runner reports
		// one per assistant round, so a repeated step id bounds a new write.
		// A step reporting its own end opens the boundary once, for the
		// writes its work already made, and never on repeats, so a late
		// status cannot swallow edits that land while the tree is being put
		// back. Noting happens before the event is deduped for the same
		// reason. The order follows the boundary that is open: with one
		// still open it first attributes that round's queued writes, wave
		// evidence intact, and then opens the next; with none open it opens
		// first, so writes no sample has caught yet belong to the work this
		// callback covers, while anything a sample already saw stays where
		// it was put.
		_, noted := s.notedSteps[name]
		if !noted || stepOpens(status) {
			fp.OpenStep(repo)
		}
		if !noted {
			if s.notedSteps == nil {
				s.notedSteps = map[string]struct{}{}
			}
			s.notedSteps[name] = struct{}{}
		}
		key := name + "\x00" + status
		if _, seen := s.seenSteps[key]; seen {
			return
		}
		if s.seenSteps == nil {
			s.seenSteps = map[string]struct{}{}
		}
		s.seenSteps[key] = struct{}{}
		s.emitLocked("task.step_updated", map[string]any{
			"task_id": task.ID,
			"step_id": name,
			"status":  status,
		})
	})
	close(watchStop)
	<-watchDone
	fp.Reconcile()
	exitFootprint := fp.Exit()
	clashes := fp.Clashes()

	s.mu.Lock()
	defer func() { close(done) }()
	defer s.mu.Unlock()
	defer s.resumeOnFailure()
	s.exitSnap = &exitFootprint
	s.runClashes = clashes
	s.runCancel = nil
	if s.state != StateRunning {
		return nil
	}
	if s.cancelling || ctx.Err() != nil {
		s.finishCancelLocked()
		return nil
	}
	if runErr != nil || res.ExitCode != 0 {
		err := runErr
		if err == nil {
			err = fmt.Errorf("agent exited %d", res.ExitCode)
		}
		if res.Reason != "" {
			err = errors.New(res.Reason)
		}
		s.finishFailLocked(err)
		return nil
	}
	s.finishReviewLocked(base, res)
	return nil
}

// Cancel asks the running plan or run to stop. The state stays where it is,
// with the cancelling mark, until the work stops and the tree is restored.
func (s *Session) Cancel() error { return s.CancelAt("") }
func (s *Session) CancelAt(phase string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if (phase != "" && (s.phaseID != phase || s.cancelling)) || (s.state != StatePlanning && s.state != StateRunning) {
		return ErrState
	}
	s.cancelling = true
	if s.runCancel != nil {
		s.runCancel()
	}
	return nil
}

// Wait blocks until the plan or run that is in flight has settled.
func (s *Session) Wait() {
	s.mu.Lock()
	done := s.done
	s.mu.Unlock()
	if done != nil {
		<-done
	}
}

// RerunTests reruns the supported test command for the current review.
// It keeps the review locked against keep and revert until the process exits.
func (s *Session) RerunTests(onRunning func()) error {
	return s.RerunTestsAt(context.Background(), "", onRunning)
}

// RerunTestsAt binds a delegated test to the exact phase the user approved.
func (s *Session) RerunTestsAt(parent context.Context, phase string, onRunning func()) error {
	s.mu.Lock()
	if parent.Err() != nil || phase != "" && phase != s.phaseID {
		s.mu.Unlock()
		return ErrState
	}
	if s.state != StateReviewing || s.review == nil || s.review.TestStatus == TestRunning || s.review.TestCommand == "" || s.review.TestCommand != s.verification.Label() {
		s.mu.Unlock()
		return ErrState
	}
	if err := s.reviewReady(); err != nil {
		s.mu.Unlock()
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	s.testCancel = cancel
	review, repo, spec := s.review, s.repo, s.verification
	s.phaseID = newID()
	review.OutputTail = ""
	s.task.Writeback.TestExitCode = nil
	review.TestStatus = TestRunning
	s.observe("重新验证", "started", spec.Label())
	s.mu.Unlock()
	if onRunning != nil {
		onRunning()
	}

	code, output, _ := spec.Verify(ctx, repo)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.review == review && s.state == StateReviewing {
		s.testCancel = nil
		status := "done"
		if code != 0 {
			status = "failed"
		}
		if ctx.Err() != nil {
			status = "cancelled"
		}
		if err := s.checkSnapshot(); err != nil {
			s.observe("重新验证", "failed", ErrReviewChanged.Error())
			return err
		}
		s.observe("重新验证", status, spec.Label())
		if ctx.Err() != nil {
			review.TestStatus = TestIdle
			review.ExitCode = 0
			return nil
		}
		review.ExitCode, review.OutputTail = code, output
		review.TestStatus = verificationStatus(code, output)
		s.task.Writeback.TestExitCode = &review.ExitCode
		s.emitLocked("test.finished", map[string]any{
			"task_id":   s.task.ID,
			"exit_code": review.ExitCode,
			"status":    string(review.TestStatus),
			"rerun":     true,
		})
	}
	return nil
}

// Keep accepts the review. It is the explicit confirmation a failing test
// also needs. Nothing is committed. An empty diff is refused: there is
// nothing to keep, and the review stays open.
func (s *Session) Keep() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != StateReviewing || s.task == nil || (s.review != nil && s.review.TestStatus == TestRunning) {
		return ErrState
	}
	if s.review == nil || len(s.review.Files) == 0 {
		return ErrNoChanges
	}
	if err := s.reviewReady(); err != nil {
		return err
	}
	s.history = nil
	s.state = StateKept
	s.task.Writeback.Status = string(StateKept)
	s.task.Writeback.Decision = DecisionKept
	s.emitLocked("changes.kept", map[string]any{"task_id": s.task.ID})
	return nil
}

// Revert restores the baseline from reviewing and lands in reverted.
// An empty diff is refused, same as Keep: there is no change set to undo.
func (s *Session) Revert() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != StateReviewing || s.task == nil || (s.review != nil && s.review.TestStatus == TestRunning) {
		return ErrState
	}
	if s.review == nil || len(s.review.Files) == 0 {
		return ErrNoChanges
	}
	rep, err := baseline.RestoreKeeping(s.repo, s.base, s.exitSnap, s.runClashes)
	if err != nil {
		return err
	}
	// A lost write trace makes attribution untrusted for the whole run:
	// agent bytes left on disk could be presented as the user's concurrent
	// edits. Never report a successful restore; gate instead and say why.
	if s.traceLost && rep.Restored {
		return s.traceLostRevertLocked(rep)
	}
	// A task file that changed again after the run is a real conflict: the
	// user's edit and the undo cannot be separated. Keep the bytes, fail,
	// and gate the next task.
	if !rep.Restored {
		s.failure = &Failure{
			UserMessage:     "The task could not be reverted: a file changed again while it ran.",
			TechnicalDetail: strings.Join(rep.ConflictFiles, "\n"),
			WorkspaceDirty:  true,
			ConflictFiles:   fileList(rep.ConflictFiles),
		}
		s.conflictGate = true
		s.state = StateFailed
		s.task.Writeback.Status = string(StateFailed)
		s.task.Writeback.Decision = DecisionFailed
		s.emitLocked("task.failed", map[string]any{
			"task_id":         s.task.ID,
			"baseline_id":     s.task.BaselineID,
			"restored":        false,
			"reason":          "conflict",
			"workspace_dirty": true,
			"conflict_files":  fileList(rep.ConflictFiles),
			"retry_blocked":   len(rep.ConflictFiles) > 0,
		})
		return nil
	}
	// Preserved files are the user's concurrent edits; they stay on disk.
	// The event names them so the review can say the tree still differs
	// from the baseline instead of raising a false conflict gate.
	s.history = nil
	s.state = StateReverted
	s.revertPreserved = fileList(rep.PreservedFiles)
	s.task.Writeback.Status = string(StateReverted)
	s.task.Writeback.Decision = DecisionReverted
	s.emitLocked("changes.reverted", map[string]any{
		"task_id":         s.task.ID,
		"restored":        true,
		"preserved_files": fileList(rep.PreservedFiles),
	})
	return nil
}

// traceLostRevertLocked turns a revert under a lost write trace into a
// conflict gate. RestoreKeeping kept every byte (nothing was owned), so
// the tree is untouched; what is refused is the claim that the agent's
// changes were put back, because with the trace dead there is no way to
// tell an agent leftover from the user's edit. The gate stands until the
// user resolves the tree.
func (s *Session) traceLostRevertLocked(rep baseline.Report) error {
	files := mergeFileLists(rep.ConflictFiles, rep.PreservedFiles)
	s.failure = &Failure{
		UserMessage:     "The write trace was lost during the run, so the changes cannot be put back reliably.",
		TechnicalDetail: strings.Join(files, "\n"),
		WorkspaceDirty:  true,
		ConflictFiles:   files,
	}
	s.conflictGate = true
	s.state = StateFailed
	s.task.Writeback.Status = string(StateFailed)
	s.task.Writeback.Decision = DecisionFailed
	s.emitLocked("task.failed", map[string]any{
		"task_id":         s.task.ID,
		"baseline_id":     s.task.BaselineID,
		"restored":        false,
		"reason":          "trace-lost",
		"workspace_dirty": true,
		"conflict_files":  files,
		"retry_blocked":   true,
	})
	return nil
}

// mergeFileLists unions two file lists, preserving order, dropping
// duplicates.
func mergeFileLists(a, b []string) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, name := range append(append([]string{}, a...), b...) {
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

// Redraft returns from failed, cancelled, planned, or an empty review to
// task-draft, keeping the description. The conflict stop-gate has to be
// cleared first. An empty review emits neither kept nor reverted.
func (s *Session) Redraft() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == StatePlanned && s.hasPrevious() {
		s.popReview()
		return nil
	}
	switch s.state {
	case StateFailed, StateCancelled, StatePlanned:
	case StateReviewing:
		if s.review == nil || len(s.review.Files) != 0 || s.review.TestStatus == TestRunning {
			return ErrState
		}
	default:
		return ErrState
	}
	if s.conflictGate {
		return ErrConflictGate
	}
	if s.task == nil {
		return ErrState
	}
	s.task.Steps = nil
	s.task.Plan = ""
	s.task.BaselineID = ""
	s.task.Writeback = Writeback{Status: string(StateTaskDraft), Decision: DecisionPending}
	s.review = nil
	s.failure = nil
	s.cancelled = nil
	s.conflictGate = false
	s.redrafted = true
	s.state = StateTaskDraft
	return nil
}

func (s *Session) finishReviewLocked(base baseline.Baseline, res agent.Result) {
	perf.MarkStart("diff.ready")
	diff, files, err := baseline.UnifiedDiff(s.repo, base)
	perf.MarkEnd("diff.ready")
	if err != nil {
		s.finishFailLocked(err)
		return
	}
	if s.exitSnap == nil {
		exit, err := baseline.CaptureBaseline(s.repo)
		if err != nil {
			s.finishFailLocked(err)
			return
		}
		s.exitSnap = &exit
	}
	status := TestIdle
	code := 0
	if res.TestExit != nil {
		code = *res.TestExit
		status = verificationStatus(code, res.OutputTail)
	}
	perf.MarkStart("diff.present")
	s.review = &Review{Round: len(s.history) + 1,
		Answer:      res.AgentOutput,
		Diff:        diff,
		Files:       files,
		ExitCode:    code,
		OutputTail:  res.OutputTail,
		TestStatus:  status,
		TestCommand: res.TestCommand,
	}
	if s.hasPrevious() {
		cumulative, all, err := baseline.UnifiedDiff(s.repo, s.history[0].base)
		if err != nil {
			s.review = nil
			s.finishFailLocked(err)
			return
		}
		s.review.RoundDiff, s.review.RoundFiles = diff, files
		s.review.Diff, s.review.Files = cumulative, all
		files = all
		s.base = s.history[0].base
		s.task.BaselineID = s.base.ID
	}
	s.state = StateReviewing
	s.observe("文件变更", "done", strings.Join(files[:min(6, len(files))], " · "))
	s.task.Writeback.Status = string(StateReviewing)
	s.task.Writeback.DiffSummary = summarize(files)
	s.task.Writeback.TestExitCode = res.TestExit
	s.emitLocked("task.diff_ready", map[string]any{
		"task_id": s.task.ID,
		"files":   append([]string(nil), files...),
		"empty":   len(files) == 0,
	})
	if res.TestExit != nil {
		s.observe("验证", string(status), s.review.TestCommand)
		s.emitLocked("test.finished", map[string]any{
			"task_id":   s.task.ID,
			"exit_code": code,
			"status":    string(status),
		})
	}
	if len(files) == 0 {
		s.emitLocked("task.no_changes", map[string]any{"task_id": s.task.ID})
	}
}

const footprintSample = 350 * time.Millisecond

// watchFootprint uses native events when available, and otherwise
// samples the tree. Either way it observes once more after stop. It reports
// whether the filesystem watch started, so the caller can fall back.
func watchFootprint(repo string, fp *baseline.Footprint, stop, done, ready chan struct{}) {
	defer close(done)
	if baseline.Watch(repo, fp, stop, func() { close(ready) }) {
		return
	}
	close(ready)
	sampleFootprint(repo, fp, stop)
}

func sampleFootprint(repo string, fp *baseline.Footprint, stop chan struct{}) {
	sample := func() {
		cur, err := baseline.CaptureBaseline(repo)
		if err != nil {
			return
		}
		fp.Observe(cur)
	}
	intermediate := baseline.NewSampler(repo)
	tick := time.NewTimer(footprintSample)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			sample()
			return
		case <-tick.C:
			if fp.NeedsStepSample() {
				intermediate.Observe(fp)
			}
			tick.Reset(footprintSample)
		}
	}
}

// stepOpens reports whether a step status starts work and therefore opens
// an ownership boundary. Terminal statuses do not: their writes are already
// behind the boundary their start opened.
func stepOpens(status string) bool {
	switch status {
	case "started", "in_progress", "running":
		return true
	}
	return false
}

// snapshotExitLocked returns the footprint captured while the agent ran.
// Planning has none, so it captures the tree at the moment of restore.
func (s *Session) snapshotExitLocked() *baseline.Baseline {
	if s.exitSnap != nil {
		return s.exitSnap
	}
	exit, err := baseline.CaptureBaseline(s.repo)
	if err != nil {
		return nil
	}
	s.exitSnap = &exit
	return s.exitSnap
}

func (s *Session) finishFailLocked(err error) {
	exitSnap := s.snapshotExitLocked()
	if s.beforeRestore != nil {
		s.beforeRestore()
	}
	rep, rerr := baseline.RestoreKeeping(s.repo, s.base, exitSnap, s.runClashes)
	// A lost write trace makes the restore claim untrustworthy for the
	// whole run: name what was left behind and gate instead of reporting a
	// successful put-back.
	if s.traceLost && rep.Restored {
		rep.Restored = false
		rep.ConflictFiles = mergeFileLists(rep.ConflictFiles, rep.PreservedFiles)
	}
	restored := rerr == nil && rep.Restored
	detail := err.Error()
	if rerr != nil {
		detail = detail + "; restore: " + rerr.Error()
	}
	s.failure = &Failure{
		UserMessage:     "The agent stopped before it finished. The worktree was put back.",
		TechnicalDetail: detail,
		WorkspaceDirty:  !restored,
		ConflictFiles:   fileList(rep.ConflictFiles),
	}
	if s.traceLost {
		s.failure.UserMessage = "The write trace was lost during the run; the changes were left in place."
	} else if !restored {
		s.failure.UserMessage = "The agent stopped, and a file could not be put back."
	}
	s.state = StateFailed
	s.cancelling = false
	s.conflictGate = len(rep.ConflictFiles) > 0
	if s.task != nil {
		s.task.Writeback.Status = string(StateFailed)
		s.task.Writeback.Decision = DecisionFailed
		s.emitLocked("task.failed", map[string]any{
			"task_id":         s.task.ID,
			"baseline_id":     s.task.BaselineID,
			"restored":        restored,
			"reason":          err.Error(),
			"workspace_dirty": !restored,
			"conflict_files":  fileList(rep.ConflictFiles),
			"retry_blocked":   len(rep.ConflictFiles) > 0,
		})
	}
}

func (s *Session) finishCancelLocked() {
	exitSnap := s.snapshotExitLocked()
	if s.beforeRestore != nil {
		s.beforeRestore()
	}
	rep, err := baseline.RestoreKeeping(s.repo, s.base, exitSnap, s.runClashes)
	// Same rule as the failure path: a lost write trace means the restore
	// may not claim success.
	if s.traceLost && rep.Restored {
		rep.Restored = false
		rep.ConflictFiles = mergeFileLists(rep.ConflictFiles, rep.PreservedFiles)
	}
	restored := err == nil && rep.Restored
	s.cancelled = &Cancellation{
		WorkspaceDirty: !restored,
		TouchedFiles:   fileList(rep.TouchedFiles),
		ConflictFiles:  fileList(rep.ConflictFiles),
	}
	s.state = StateCancelled
	s.cancelling = false
	s.conflictGate = len(rep.ConflictFiles) > 0
	if s.task != nil {
		s.task.Writeback.Status = string(StateCancelled)
		s.task.Writeback.Decision = DecisionCancelled
		s.emitLocked("task.cancelled", map[string]any{
			"task_id":         s.task.ID,
			"baseline_id":     s.task.BaselineID,
			"restored":        restored,
			"workspace_dirty": !restored,
			"conflict_files":  fileList(rep.ConflictFiles),
			"retry_blocked":   len(rep.ConflictFiles) > 0,
		})
	}
}

func (s *Session) fail(root, taskID, baselineID string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failure = &Failure{
		UserMessage:     "The repository could not be opened.",
		TechnicalDetail: err.Error(),
		ConflictFiles:   []string{},
	}
	s.state = StateFailed
	s.emitLocked("task.failed", map[string]any{
		"task_id":     taskID,
		"baseline_id": baselineID,
		"restored":    false,
		"reason":      err.Error(),
		"path":        root,
	})
}

func (s *Session) emitLocked(name string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	s.events = append(s.events, Event{Name: name, Timestamp: s.clock(), Data: data})
	perfName := perfName(name)
	if perfName != "" {
		perf.MarkStart(perfName)
		perf.MarkEnd(perfName)
	}
}

func perfName(name string) string {
	switch name {
	case "repo.opened":
		return "perf.repo_open"
	case "task.diff_ready":
		return "perf.diff_ready"
	case "task.plan_ready":
		return "perf.agent_first_progress"
	case "task.step_updated":
		return "perf.agent_first_progress"
	default:
		return ""
	}
}

func planText(steps []string) string {
	var b strings.Builder
	for i, step := range steps {
		fmt.Fprintf(&b, "%d. %s\n", i+1, step)
	}
	return b.String()
}

// fileList copies names and never returns nil, so conflict_files and
// touched_files are JSON arrays even when empty.
func fileList(names []string) []string {
	out := make([]string, len(names))
	copy(out, names)
	return out
}

func summarize(files []string) string {
	if len(files) == 0 {
		return "no files changed"
	}
	return strings.Join(files, ", ")
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format("150405.000000")))
	}
	return hex.EncodeToString(b[:])
}

// ConfigureDraft freezes the context and verification shown for this task.
func (s *Session) ConfigureDraft(spec agent.Verification, instructions string, refs []ContextRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != StateTaskDraft {
		return ErrState
	}
	s.verification = spec
	s.instructions = instructions
	s.task.Source.ContextRefs = append([]ContextRef{}, refs...)
	return nil
}
func verificationStatus(code int, out string) TestStatus {
	if code != 0 {
		return TestFailed
	}
	if agent.NoTests(out) {
		return TestNone
	}
	return TestPassed
}

func applyGrants(req *agent.Request, refs []ContextRef) {
	for _, ref := range refs {
		if ref.Kind == "scope" {
			req.Scopes = append(req.Scopes, ref.ID)
		}
		if ref.Kind == "repair" {
			req.Repair = true
		}
		if ref.Kind == "path" {
			req.Allowed = append(req.Allowed, ref.ID)
		}
	}
}
