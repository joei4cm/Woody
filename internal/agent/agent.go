// Package agent is the replaceable worker behind a Woody task.
// A scripted fake, a local CLI, and a configured provider all implement Agent.
package agent

import "context"

// Request is what the core hands an agent.
// TraceWrites and OnTraceActive are optional. A subprocess agent that can
// count its own write syscalls calls OnTraceActive once, then TraceWrites
// for each successful write inside the repository. An in-process agent
// leaves both nil: two writes with no new step then stay a conflict, because
// nothing separates them from a user's write.
type Request struct {
	Repo          string
	TaskID        string
	Description   string
	SystemPrompt  string
	TraceWrites   func(path string)
	OnTraceActive func()
}

// Step is one progress event. StepID matches an id from Plan.
type Step struct {
	StepID      string
	StepName    string
	Status      string
	SummaryLine string
}

// Result is how a run ended. ExitCode is the agent's own status, not the
// test's. TestExit is set when the agent already ran the tests.
type Result struct {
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
