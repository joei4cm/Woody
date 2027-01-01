package arena

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"
)

//go:embed agent_bridge.py
var agentBridge string

var autonomousBridge = strings.SplitN(harnessBridge, "if __name__ ==", 2)[0] + "\n" + agentBridge

// The model proposes a single canonical action. A native client must actually
// request that action before the host performs it. Neither side grants access
// to additional tools or to the provider connection.
type ToolEdit struct {
	Path string `json:"path"`
	Old  string `json:"old"`
	New  string `json:"new"`
}
type ToolAction struct {
	Tool  string     `json:"tool"`
	Query string     `json:"query,omitempty"`
	Path  string     `json:"path,omitempty"`
	Edits []ToolEdit `json:"edits,omitempty"`
}
type Decide func(context.Context, string) (ToolAction, error)
type Perform func(context.Context, ToolAction) (observation string, done bool, err error)

func (drv Driver) RunAgent(ctx context.Context, model, prompt string, decide Decide, perform Perform) error {
	if !drv.Supports(model) || len(prompt) == 0 || len(prompt) > 32000 || !utf8.ValidString(prompt) || decide == nil || perform == nil {
		return errHarness
	}
	return drv.session(ctx, true, func(ctx context.Context, in io.Writer, out io.Reader) error {
		return drv.agentExchange(ctx, model, prompt, decide, perform, in, out)
	})
}

func (drv Driver) agentExchange(ctx context.Context, model, prompt string, decide Decide, perform Perform, in io.Writer, out io.Reader) error {
	enc := json.NewEncoder(in)
	enc.SetEscapeHTML(false)
	if ctx.Err() != nil || enc.Encode(map[string]string{"harness": drv.ID, "model": model, "prompt": prompt}) != nil {
		return errHarness
	}
	scan := bufio.NewScanner(out)
	scan.Buffer(nil, 256<<10)
	for range AgentTurns {
		var req struct{ System, Prompt string }
		if !readFrame(scan, &req) || req.Prompt != prompt || strings.TrimSpace(req.System) == "" || len(req.System) > 4096 || strings.ContainsRune(req.System, 0) || ctx.Err() != nil {
			return errHarness
		}
		act, err := decide(ctx, req.System)
		if err != nil {
			return err
		}
		var request struct {
			Action ToolAction `json:"action"`
		}
		if ctx.Err() != nil || enc.Encode(map[string]ToolAction{"action": act}) != nil || !readFrame(scan, &request) || !reflect.DeepEqual(act, request.Action) || ctx.Err() != nil {
			return errHarness
		}
		observation, done, err := perform(ctx, act)
		if err != nil {
			return err
		}
		if ctx.Err() != nil || len(observation) > 32000 || !utf8.ValidString(observation) || enc.Encode(map[string]any{"observation": observation, "done": done}) != nil {
			return errHarness
		}
		if done {
			var final struct{ Result string }
			if !readFrame(scan, &final) || final.Result != "done" || scan.Scan() || scan.Err() != nil {
				return errHarness
			}
			return ctx.Err()
		}
	}
	return errHarness
}
