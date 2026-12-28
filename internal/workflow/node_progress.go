package workflow

import "context"

// Stage names are an allowlist, never provider text. They are advisory and
// deliberately outside Step and the recovery journal.
const (
	StageUpload   = "upload"
	StageSubmit   = "submit"
	StageWait     = "wait"
	StageQueue    = "queue"
	StageGenerate = "generate"
	StageSample   = "sample"
	StageReceive  = "receive"
	StageJoin     = "join"
)

// Track includes lifecycle events in addition to Live's sampler updates.
// A run may call update concurrently for independent trials.
func (e Engine) Track(update func(Progress)) Engine {
	e.track = true
	return e.Live(update)
}

// Each trial owns a copy of Engine. Bind the step before dispatch, even
// when there is no remote receipt yet (upload, synchronous MCP or export).
func (e Engine) forNode(ctx context.Context, ordinal int) Engine {
	if !e.track || e.update == nil {
		return e
	}
	update := e.update
	e.update = func(p Progress) {
		if ctx.Err() == nil {
			p.Ordinal = ordinal
			update(p)
		}
	}
	e.cloud.onStage = e.stage
	return e
}

func (e Engine) stage(stage string) {
	if e.track && e.update != nil {
		e.update(Progress{Stage: stage})
	}
}

func (c Cloud) stage(stage string) {
	if c.onStage != nil {
		c.onStage(stage)
	}
}

func (c Cloud) waiting(status string) {
	switch status {
	case "queued":
		c.stage(StageQueue)
	case "in_progress", "processing", "running", "generating":
		c.stage(StageGenerate)
	default:
		c.stage(StageWait)
	}
}
