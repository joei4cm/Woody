package provider

import (
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// These are context limits, never output limits. Exact provider/model pairs
// from anomalyco/models.dev@55021560532731edd8704bf85ab87042de0b272f.
// Provider limit.context overrides that of its referenced base_model.
//
//go:embed windows.json
var windowsJSON []byte

var windows map[string]map[string]int

func init() {
	if err := json.Unmarshal(windowsJSON, &windows); err != nil {
		panic(err)
	}
}

// A gateway can serve a different model or a shorter context under the
// same ID. Only use public catalog data on the corresponding public origin.
func (a ConfiguredAgent) CatalogKey() (string, string) {
	id := a.ProviderID
	if id == "" {
		id = "anthropic"
	}
	if id == "gemini" {
		id = "google"
	}
	p := Preset(id)
	if p.Base == "" || a.Connection().Base != p.Base || id == "ollama" || id == "lmstudio" {
		return "", ""
	}
	model := a.ModelID
	if id == "google" {
		model = strings.TrimPrefix(model, "models/")
	}
	return id, model
}

func (cat Catalog) Window(a ConfiguredAgent) int {
	id, model := a.CatalogKey()
	if id == "" || model == "" {
		return 0
	}
	for _, entry := range cat.Providers[id].Models {
		if entry.ID == model && entry.Context > 0 {
			return entry.Context
		}
	}
	return windows[id][model]
}

// Ollama's configured runtime length may be smaller than model metadata.
// Only query its local, standard endpoint after the user actually ran it.
func localWindow(ctx context.Context, a ConfiguredAgent) int {
	if a.ProviderID != "ollama" || a.Connection().Base != Preset("ollama").Base {
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, 600*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:11434/api/ps", nil)
	if err != nil {
		return 0
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	var running struct {
		Models []struct {
			Name, Model string
			Context     int `json:"context_length"`
		}
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&running) != nil {
		return 0
	}
	for _, row := range running.Models {
		for _, name := range []string{row.Name, row.Model} {
			if name != "" && strings.TrimSuffix(name, ":latest") == strings.TrimSuffix(a.ModelID, ":latest") && row.Context > 0 {
				return row.Context
			}
		}
	}
	return 0
}
