package app

import (
	"errors"
	"os/exec"

	"woody/internal/agent"
	"woody/internal/provider"
	"woody/internal/team"
)

// NewAPIEditor exposes the same scoped worker to headless evaluations.
// The caller still owns plan confirmation and the trusted workspace.
func NewAPIEditor(cfg provider.ConfiguredAgent) (agent.Agent, error) {
	if cfg.Transport != "" || cfg.Route.Engine != "" || !cfg.Route.Edit {
		return nil, errors.New("expected a native file-tool route")
	}
	if err := cfg.Ready(); err != nil {
		return nil, err
	}
	return &providerAgent{cfg: cfg}, nil
}

// NewPortableCodex uses a temporary copy even on hosts with syscall tracking.
func NewPortableCodex(model string) (agent.Agent, error) {
	bin, e := exec.LookPath("codex")
	if e != nil {
		return nil, e
	}
	a := &cliAgent{id: "codex", bin: bin}
	if model != "" {
		a.options = []string{"--model", model}
	}
	return team.Portable{Agent: a, Private: privateCodePath}, nil
}
