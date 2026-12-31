package provider

import (
	"context"
	"errors"
	"os"
	"strings"
)

// ProbeCall is an ephemeral, text-only API client. It cannot select a member,
// run a CLI, add tools, attach images or include previous messages.
type ProbeCall func(ctx context.Context, system, input string) (CallResult, error)

// PrepareProbe freezes the resolved API origin and credentials once, before
// either arm starts. Keep the returned closure in memory for this trial only.
func PrepareProbe(a ConfiguredAgent, maxOutput int) (ProbeCall, error) {
	bad := errors.New("请检查接入设置")
	if a.Disabled || a.ExecKind != "" && a.ExecKind != "provider" ||
		a.ExecCLI != "" || a.CLIArgs != "" || a.Transport != "" || !ValidModel(a.ModelID) || maxOutput < 1 {
		return nil, bad
	}
	r := a.Connection()
	if r.Engine != "" || r.Validate() != nil || r.Window != 0 && (!a.LocalOllama() || r.Window != r.Context) {
		return nil, bad
	}
	token := os.Getenv(r.KeyEnv)
	if r.KeyEnv != "" && strings.TrimSpace(token) == "" {
		return nil, bad
	}
	r.MaxOutput = min(maxOutput, r.MaxOutput)
	r.NoStream = true
	r.Edit = false
	frozen := ConfiguredAgent{ProviderID: a.ProviderID, ModelID: a.ModelID, Route: r}
	return func(ctx context.Context, system, input string) (CallResult, error) {
		// The credential may have rotated since confirmation. Current
		// environment redaction alone would miss the old value.
		if len(token) >= 4 && (strings.Contains(input, token) || strings.Contains(system, token)) {
			return CallResult{}, bad
		}
		return generateRequest(ctx, frozen, system, input, false, nil, false, nil, &token)
	}, nil
}

const probeResponseBytes = 128 << 10
