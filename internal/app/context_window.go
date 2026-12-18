package app

import (
	"context"
	"time"

	"woody/internal/link"
	"woody/internal/modelopts"
	"woody/internal/provider"
)

// A sample belongs to the exact transport and model that produced it.
// Only numeric measurements are projected to paired clients.
type contextSample struct {
	source, model string
	window        int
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
	if cli == "codex" {
		window.Size = m.controls(a, cli).Standard
	}
	if a.Route.Window > 0 {
		window.Size = a.Route.Window
	}
	s := m.thread().sample
	if s.window == a.Route.Window && s.source == modelSource(a, cli) && s.model == contextModel(a, cli) {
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
	if a.Route.Window > 0 {
		a.Route.Context = a.Route.Window
	}
	return a
}

func (m *Model) rememberProfiles(a provider.ConfiguredAgent, cli string, profiles map[string]modelopts.Controls) {
	if m.modelProfiles == nil {
		m.modelProfiles = make(map[string]map[string]modelopts.Controls)
	}
	key := modelSource(a, cli)
	if cli == "" || m.modelProfiles[key] == nil {
		m.modelProfiles[key] = profiles
		return
	}
	for k, p := range profiles {
		m.modelProfiles[key][k] = p
	}
}

func (m *Model) controls(a provider.ConfiguredAgent, cli string) modelopts.Controls {
	if cli == "codex" {
		return m.codexModels[a.CLIModel]
	}
	profile, known := m.modelProfiles[modelSource(a, cli)][contextModel(a, cli)]
	if cli != "" {
		if known {
			return profile
		}
		return modelopts.CLI(cli)
	}
	var base modelopts.Controls
	if a.Route.Engine == "pi" {
		base = modelopts.CLI("pi")
	} else if id, model := a.CatalogKey(); id == "openai" {
		base = modelopts.OpenAI(model)
	} else if a.LocalOllama() {
		base.LocalMax = m.localLimits[localKey(a)].limit
	}
	if known {
		base.NoTools = profile.NoTools
		if profile.Efforts != "" {
			if a.Route.Engine == "pi" {
				var common []string
				for _, level := range profile.Levels() {
					if base.Supports(level) {
						common = append(common, level)
					}
				}
				base.Efforts = modelopts.Efforts(common)
			} else {
				base.Efforts = profile.Efforts
			}
		}
	}
	return base
}

type localProbe struct {
	limit int
	retry time.Time
}

func localKey(a provider.ConfiguredAgent) string { return modelSource(a, "") + "\x00" + a.ModelID }

// Probe only loopback Ollama, on selection rather than on every frame.
func (m *Model) inspectLocal(a provider.ConfiguredAgent, cli string) {
	if cli != "" || !a.LocalOllama() || !provider.ValidModel(a.ModelID) {
		return
	}
	if m.localLimits == nil {
		m.localLimits = map[string]localProbe{}
	}
	k := localKey(a)
	if time.Now().Before(m.localLimits[k].retry) {
		return
	}
	p := m.localLimits[k]
	p.retry = time.Now().Add(time.Minute)
	m.localLimits[k] = p
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		n := provider.OllamaLimit(ctx, a)
		m.mu.Lock()
		m.localLimits[k] = localProbe{limit: n, retry: time.Now().Add(time.Minute)}
		m.mu.Unlock()
		m.poke()
	}()
}
