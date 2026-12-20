// Package agent is the replaceable worker behind a Woody task.
// A scripted fake, a local CLI, and a configured provider all implement Agent.
package agent

import "context"

// Request is what the core hands an agent.
// TraceWrites and OnTraceActive are optional. A subprocess agent that can
// count its own write syscalls calls OnTraceActive once, then TraceWrites
// for each successful write inside the repository. If the trace itself
// fails or dies mid-run, it calls OnTraceLost instead: attribution can no
// longer be trusted, and the run must not report a successful restore.
// An in-process agent leaves all three nil: without a trace and without
// process semantics, writes are never attributed (see SubprocessAgent).
type Request struct {
	ReviewEvidence string // Host-validated findings for this revision only. Never a grant.

	Scopes        []string // Explicit per-task coding access, separate from attachment previews.
	Repair        bool
	Disposable    bool   // Set only for an isolated, host-created worktree.
	Origin        string // Original project identity for permission presentation.
	OnPublished   func(string, []byte, bool)
	Handoff       string   // Only bounded, explicitly transferable dependency notes.
	Allowed       []string // Existing file references approved for provider tools.
	RunID         string   // Unique per execution, even across revisions of the same task.
	Verification  Verification
	Repo          string
	TaskID        string
	Description   string
	SystemPrompt  string // approved context and reference data
	Role          string
	Assignment    string
	Revision      bool
	BaselineID    string
	TraceWrites   func(path string)
	OnTraceActive func()
	OnTraceLost   func(reason string)
}

// Step is one progress event. StepID matches an id from Plan.
type Step struct {
	// Observation is display-only metadata. Unlike an execution step it
	// cannot start a write attribution boundary.
	Observation bool `json:"-"`

	StepID      string
	StepName    string
	Status      string
	SummaryLine string
}

// Result is how a run ended. ExitCode is the agent's own status, not the
// test's. TestExit is set when the agent already ran the tests.
type Result struct {
	CallIssue   CallIssue
	ExitCode    int
	Reason      string
	TestCommand string
	TestExit    *int
	OutputTail  string
	AgentOutput string
}

// Agent plans, then runs after the user confirms.
type Agent interface {
	Plan(ctx context.Context, req Request) (steps []string, err error)
	Run(ctx context.Context, req Request, emit func(Step)) (Result, error)
}

// SubprocessAgent is implemented by agents whose Run is backed by a real
// child process (a local CLI), or by a scripted fake that simulates one so
// the same code paths stay exercised. Only such runs may use the
// step-boundary write model on platforms without a trace: a process
// boundary is what makes a disk write plausibly the agent's. An agent that
// does not implement this interface runs with sampling only — nothing is
// attributed, keep shows the diff, and revert keeps every byte on disk —
// because without a process there is nothing that separates an in-process
// write from the user's edit, and claiming it can wipe user data.
type SubprocessAgent interface {
	SubprocessRun() bool
}

func (q Request) Published(name string, data []byte, exists bool) {
	if q.OnPublished != nil {
		q.OnPublished(name, data, exists)
	}
	if q.TraceWrites != nil {
		q.TraceWrites(name)
	}
}
