// Package core is the headless task machine a window later drives.
//
// States, and only these states:
//
//	idle → repo-open → task-draft → planning → planned → running → reviewing → kept or reverted
//
// planning and running may finish as cancelled. Any state may finish as
// failed. failed and cancelled return to task-draft with the draft kept.
// planned returns to task-draft to change the description, or moves to
// running once the user confirms. One task is open at a time. While a task
// is planning or running it may carry a cancelling mark; the state becomes
// cancelled only after the work has stopped and the tree is restored.
package core

import "time"

// State is one name from the fixed machine.
type State string

const (
	StateIdle      State = "idle"
	StateRepoOpen  State = "repo-open"
	StateTaskDraft State = "task-draft"
	StatePlanning  State = "planning"
	StatePlanned   State = "planned"
	StateRunning   State = "running"
	StateReviewing State = "reviewing"
	StateKept      State = "kept"
	StateReverted  State = "reverted"
	StateCancelled State = "cancelled"
	StateFailed    State = "failed"
)

// RepoOpen is what opening a repository reports.
type RepoOpen struct {
	RepoName        string `json:"repo_name"`
	Branch          string `json:"branch"`
	DirtyFilesCount int    `json:"dirty_files_count"`
}

// Progress is one step update.
type Progress struct {
	TaskID      string    `json:"task_id"`
	StepName    string    `json:"step_name"`
	Status      string    `json:"status"`
	SummaryLine string    `json:"summary_line"`
	Timestamp   time.Time `json:"timestamp"`
}

// TestStatus is the test column of a review.
type TestStatus string

const (
	TestNone    TestStatus = "none"
	TestIdle    TestStatus = "idle"
	TestRunning TestStatus = "running"
	TestPassed  TestStatus = "passed"
	TestFailed  TestStatus = "failed"
)

// Review is the diff and the test result. A failing test stays here.
type Review struct {
	Stale      bool     `json:"stale,omitempty"`
	Round      int      `json:"round,omitempty"`
	RoundDiff  string   `json:"round_diff,omitempty"`
	RoundFiles []string `json:"round_files,omitempty"`
	Notice     string   `json:"notice,omitempty"`

	Answer      string     `json:"answer,omitempty"`
	Diff        string     `json:"diff"`
	Files       []string   `json:"files"`
	ExitCode    int        `json:"exit_code"`
	OutputTail  string     `json:"output_tail"`
	TestStatus  TestStatus `json:"test_status"`
	TestCommand string     `json:"test_command"`
}

// Failure is the failed state. The task's own changes have been put back
// to the baseline. WorkspaceDirty with ConflictFiles marks the paths that
// were changed again after the task stopped; those keep the user's current
// content and set the conflict stop-gate until they are resolved.
type Failure struct {
	UserMessage     string   `json:"user_message"`
	TechnicalDetail string   `json:"technical_detail"`
	WorkspaceDirty  bool     `json:"workspace_dirty"`
	ConflictFiles   []string `json:"conflict_files"`
}

// Cancellation is the cancelled state. The task's own changes have been
// put back to the baseline. WorkspaceDirty with ConflictFiles marks the
// paths that were changed again after the task stopped; those keep the
// user's current content and set the conflict stop-gate until they are
// resolved.
type Cancellation struct {
	WorkspaceDirty bool     `json:"workspace_dirty"`
	TouchedFiles   []string `json:"touched_files"`
	ConflictFiles  []string `json:"conflict_files"`
}

// AgentKind is where an agent comes from.
type AgentKind string

const (
	AgentLocalInstalled AgentKind = "local_installed"
	AgentWoodyProvider  AgentKind = "woody_provider"
)

// AgentRef names the agent a task was given to.
type AgentRef struct {
	Kind          AgentKind `json:"kind"`
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	RuntimeStatus string    `json:"runtime_status"`
	ProviderID    string    `json:"provider_id,omitempty"`
	ModelID       string    `json:"model_id,omitempty"`
	PromptID      string    `json:"prompt_id,omitempty"`
}

// SourceSurface is where the task was written.
type SourceSurface string

const (
	SurfaceDM     SourceSurface = "dm"
	SurfaceCanvas SourceSurface = "canvas"
	SurfaceBoard  SourceSurface = "board"
)

// ContextRef points at something the task was written against.
type ContextRef struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Source records where a task came from. Canvas and board are reserved;
// this slice only writes dm.
type Source struct {
	Surface     SourceSurface `json:"surface"`
	SourceID    string        `json:"source_id"`
	ContextRefs []ContextRef  `json:"context_refs"`
}

// Handoff is reserved for a later hand-off between two agents.
type Handoff struct {
	ParentTaskID string `json:"parent_task_id"`
	FromAgentID  string `json:"from_agent_id"`
	ToAgentID    string `json:"to_agent_id"`
	Summary      string `json:"summary"`
}

// Decision mirrors the terminal outcome of a task.
type Decision string

const (
	DecisionPending   Decision = "pending"
	DecisionKept      Decision = "kept"
	DecisionReverted  Decision = "reverted"
	DecisionFailed    Decision = "failed"
	DecisionCancelled Decision = "cancelled"
)

// Writeback is the result written back onto the task.
type Writeback struct {
	Status       string   `json:"status"`
	DiffSummary  string   `json:"diff_summary"`
	TestExitCode *int     `json:"test_exit_code,omitempty"`
	Decision     Decision `json:"decision"`
}

// AssigneeKind says whether a task was given to a whole workgroup or to
// one agent. The provider behind an agent is not an assignee.
type AssigneeKind string

const (
	AssigneeWorkgroup AssigneeKind = "workgroup"
	AssigneeAgent     AssigneeKind = "agent"
)

// Assignee is who a task was given to. ID is a workgroup id or an agent id.
type Assignee struct {
	Kind AssigneeKind `json:"kind,omitempty"`
	ID   string       `json:"id,omitempty"`
}

// Task is the one task the machine holds. ProjectID, WorkgroupID and
// Assignee place it in the project tree. WorkgroupID is empty when the task
// was given straight to a member of the project.
type Task struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id,omitempty"`
	WorkgroupID string    `json:"workgroup_id,omitempty"`
	Assignee    Assignee  `json:"assignee,omitempty"`
	Description string    `json:"description"`
	Plan        string    `json:"plan"`
	Steps       []string  `json:"steps"`
	BaselineID  string    `json:"baseline_id"`
	AgentRef    AgentRef  `json:"agent_ref"`
	TrialAgent  *AgentRef `json:"trial_agent,omitempty"`
	Source      Source    `json:"source"`
	Handoff     *Handoff  `json:"handoff,omitempty"`
	Writeback   Writeback `json:"writeback"`
}

// Author is the writer of this round. A trial never changes the original
// session binding used for recovery or a later, manually approved revision.
func (t Task) Author() AgentRef {
	if t.TrialAgent != nil {
		return *t.TrialAgent
	}
	return t.AgentRef
}

func (t Task) Writer() Assignee {
	if t.TrialAgent != nil {
		return Assignee{Kind: AssigneeAgent, ID: "provider:" + t.TrialAgent.ID}
	}
	return t.Assignee
}

// Event is one named record. Data holds the fields the acceptance table
// reads; the name is dotted.
type Event struct {
	Name      string         `json:"name"`
	Timestamp time.Time      `json:"timestamp"`
	Data      map[string]any `json:"data"`
}
