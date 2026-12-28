package link

import "woody/internal/workflow"

// NodeProgress describes an ordinal within the approved execution plan, not
// the editor's current graph. Never project job IDs, prompts or preview bytes.
type NodeProgress struct {
	Ordinal               int
	Tool, Provider, Stage string
	Value, Total          int
}

func (n NodeProgress) Valid(steps int) bool {
	if n.Ordinal < 1 || n.Ordinal > steps || steps > 2*workflow.MaxIdeas+1 {
		return false
	}
	if n.Tool == "join" {
		return n.Provider == "FFmpeg" && n.Stage == workflow.StageJoin && n.Value == 0 && n.Total == 0
	}
	if n.Tool != "shot" && n.Tool != "video" {
		return false
	}
	switch n.Provider {
	case "ComfyUI", "Higgsfield", "TapNow.ai", "TapNow.plus":
	default:
		return false
	}
	switch n.Stage {
	case workflow.StageSample:
		return n.Provider == "ComfyUI" && n.Total > 0 && n.Total <= 100000 && n.Value >= 0 && n.Value <= n.Total
	case workflow.StageSubmit, workflow.StageUpload, workflow.StageWait, workflow.StageGenerate, workflow.StageQueue, workflow.StageReceive:
		return n.Value == 0 && n.Total == 0
	}
	return false
}
