package workflow

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
)

// Only these finite observations may cross a grant boundary or be shown to
// a reviewing agent. Never retain exception text, URLs, prompts or receipts.
type FaultCode string

const (
	FaultLoRA        FaultCode = "lora"
	FaultMemory      FaultCode = "gpu-memory"
	FaultModel       FaultCode = "model"
	FaultExtension   FaultCode = "extension"
	FaultQueue       FaultCode = "queue"
	FaultLocal       FaultCode = "local-connection"
	FaultAuth        FaultCode = "credentials"
	FaultQuota       FaultCode = "quota-or-rate"
	FaultTools       FaultCode = "mcp-capabilities"
	FaultCloud       FaultCode = "provider"
	FaultMedia       FaultCode = "media"
	FaultFrame       FaultCode = "input"
	FaultAudio       FaultCode = "audio"
	FaultEditor      FaultCode = "editor"
	FaultStorage     FaultCode = "storage"
	FaultPlan        FaultCode = "graph"
	FaultInterrupted FaultCode = "interrupted"
	FaultDelivery    FaultCode = "delivery"
)

type Finding struct {
	Node     int // one-based, zero for a failure outside a node
	Code     FaultCode
	Provider string
	Receipt  bool
}
type Incident struct {
	ID       string
	Findings [2]Finding
}

func (f Finding) Valid(steps int) bool {
	if f.Node < 0 || f.Node > steps {
		return false
	}
	switch f.Provider {
	case "ComfyUI", "Higgsfield", "TapNow.ai", "TapNow.plus", "FFmpeg", "Woody":
	default:
		return false
	}
	switch f.Code {
	case FaultLoRA, FaultMemory, FaultModel, FaultExtension, FaultQueue, FaultLocal, FaultAuth, FaultQuota, FaultTools, FaultCloud, FaultMedia, FaultFrame, FaultAudio, FaultEditor, FaultStorage, FaultPlan, FaultInterrupted, FaultDelivery:
		return true
	}
	return false
}
func (inc Incident) Valid(steps int) bool {
	if len(inc.ID) != 26 || !idPattern.MatchString(inc.ID) || !inc.Findings[0].Valid(steps) {
		return false
	}
	b := inc.Findings[1]
	return b == (Finding{}) || b.Valid(steps) && b.Node != inc.Findings[0].Node
}

var (
	errLoRA       = errors.New("unavailable LoRA")
	errMemory     = errors.New("gpu memory exhausted")
	errCheckpoint = errors.New("unknown model or weight")
	errExtension  = errors.New("node unavailable")
	errFrame      = errors.New("input unavailable")
)

// Read just structured error types. Searching the whole payload for e.g.
// "out of memory" can accidentally match the user's own prompt.
func graphRejection(data []byte) error {
	type issue struct{ Type string }
	var problem struct {
		Error issue
		Nodes map[string]struct{ Errors []issue } `json:"node_errors"`
	}
	if json.Unmarshal(data, &problem) != nil {
		return ErrJob
	}
	if problem.Error.Type == "invalid_prompt" || problem.Error.Type == "missing_node_type" {
		return errors.Join(ErrJob, errExtension)
	}
	for id, node := range problem.Nodes {
		for _, e := range node.Errors {
			if e.Type == "value_not_in_list" {
				// Local graph node 20 is the optional LoRA loader. Only
				// isolate it when no other node was rejected.
				if id == "20" && len(problem.Nodes) == 1 {
					return errors.Join(ErrJob, errLoRA)
				}
				return errors.Join(ErrJob, errCheckpoint)
			}
		}
	}
	return ErrJob
}
func queueFailure(messages json.RawMessage) error {
	var events [][]json.RawMessage
	if json.Unmarshal(messages, &events) != nil {
		return errRejected
	}
	for _, msg := range events {
		var kind string
		var info struct {
			Type    string `json:"exception_type"`
			Message string `json:"exception_message"`
		}
		if len(msg) != 2 || json.Unmarshal(msg[0], &kind) != nil || kind != "execution_error" || json.Unmarshal(msg[1], &info) != nil {
			continue
		}
		switch {
		case strings.HasSuffix(info.Type, "OutOfMemoryError") || strings.Contains(strings.ToLower(info.Message), "cuda out of memory"):
			return errors.Join(errRejected, errMemory)
		case strings.HasSuffix(info.Type, "FileNotFoundError"):
			return errors.Join(errRejected, errCheckpoint)
		case strings.HasSuffix(info.Type, "ModuleNotFoundError"):
			return errors.Join(errRejected, errExtension)
		}
	}
	return errRejected
}
func diagnose(err error) FaultCode {
	switch {
	case errors.Is(err, errLoRA):
		return FaultLoRA
	case errors.Is(err, errMemory):
		return FaultMemory
	case errors.Is(err, errCheckpoint):
		return FaultModel
	case errors.Is(err, errExtension):
		return FaultExtension
	case errors.Is(err, errFrame):
		return FaultFrame
	case errors.Is(err, ErrAudioTrack):
		return FaultAudio
	case errors.Is(err, ErrStore):
		return FaultStorage
	case errors.Is(err, ErrCloudAuth):
		return FaultAuth
	case errors.Is(err, ErrCloudQuota):
		return FaultQuota
	case errors.Is(err, ErrCloudTools):
		return FaultTools
	case errors.Is(err, ErrCloud):
		return FaultCloud
	case errors.Is(err, ErrLocal):
		return FaultLocal
	case errors.Is(err, ErrJob):
		return FaultQueue
	case errors.Is(err, ErrOutput):
		return FaultMedia
	case errors.Is(err, ErrEditor):
		return FaultEditor
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return FaultInterrupted
	default:
		return FaultPlan
	}
}

// Pair workers call this only after both have joined. Keep the error tied to
// the failing branch even when the other worker finished or also failed.
func (r *Routine) recordFault(i int, err error) {
	if err == nil || errors.Is(err, ErrBudget) {
		return
	}
	f := Finding{Code: diagnose(err), Provider: "Woody"}
	if i >= 0 && i < len(r.Steps) {
		n := r.Steps[i]
		f.Node, f.Receipt = i+1, n.Pending != nil
		switch n.Tool {
		case "video", "shot":
			model := n.Model
			if n.Tool == "shot" {
				model = r.Image
			} else if !r.Wired {
				model = r.Video
			}
			f.Provider = CloudProvider(model)
			if f.Provider == "" {
				f.Provider = "ComfyUI"
			}
		case "join":
			f.Provider = "FFmpeg"
		}
	} else if i == len(r.Steps) && r.Trigger == "device" && f.Code != FaultStorage {
		f.Code = FaultDelivery
	}
	if r.Incident.ID == "" {
		r.Incident.ID = rand.Text()
		r.Incident.Findings[0] = f
	} else if r.Incident.Findings[0].Node != f.Node {
		r.Incident.Findings[1] = f
	}
}
func (r *Routine) Diagnose(err error) {
	if err == nil || r.Incident.ID != "" || errors.Is(err, ErrBudget) {
		return
	}
	i := r.Cursor()
	if errors.Is(err, ErrAudioTrack) {
		for j, n := range r.Steps {
			if n.Tool == "join" && n.Output == "" {
				i = j
				break
			}
		}
	}
	if errors.Is(err, ErrCloudAuth) {
		for j, n := range r.Steps {
			if n.Output == "" && (IsCloud(n.Model) || n.Tool == "shot" && IsCloud(r.Image)) {
				i = j
				break
			}
		}
	}
	r.recordFault(i, err)
}
