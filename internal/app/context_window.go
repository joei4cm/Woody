package app

import (
	"woody/internal/link"
	"woody/internal/provider"
)

// A sample belongs to the exact transport and model that produced it.
// Only numeric measurements are projected to paired clients.
type contextSample struct {
	source, model string
	usage         provider.Usage
}

func contextModel(a provider.ConfiguredAgent, cli string) string {
	if cli != "" {
		return a.CLIModel
	}
	return a.ModelID
}

func (m *Model) modelLimit(a provider.ConfiguredAgent) int {
	if n := m.modelLimits[modelSource(a, "")][a.ModelID]; n > 0 {
		return n
	}
	return m.catalog.Window(a)
}

func (m *Model) chatWindow(a provider.ConfiguredAgent, cli string) link.ContextUsage {
	var window link.ContextUsage
	if cli == "" {
		window.Size = m.modelLimit(a)
	}
	s := m.thread().sample
	if s.source == modelSource(a, cli) && s.model == contextModel(a, cli) {
		if s.usage.Window > 0 {
			window.Size = s.usage.Window
		}
		window.Used, window.Reported = s.usage.Used, s.usage.Reported
	}
	return window
}

// The API preflight fallback is deliberately never presented as model metadata.
func (m *Model) withWindow(a provider.ConfiguredAgent, cli string) provider.ConfiguredAgent {
	a.Route.Context = m.chatWindow(a, cli).Size
	return a
}
