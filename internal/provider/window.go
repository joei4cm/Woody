package provider

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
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

func WindowModels(a ConfiguredAgent) []string {
	source, _ := a.CatalogKey()
	var ids []string
	for id := range windows[source] {
		ids = append(ids, id)
	}
	return ids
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
// Read the loaded size after a successful response.
func localWindow(ctx context.Context, a ConfiguredAgent) int {
	if !a.LocalOllama() {
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, 600*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(a.Connection().Base, "/v1")+"/api/ps", nil)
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

func (a ConfiguredAgent) LocalOllama() bool {
	if a.ProviderID != "ollama" {
		return false
	}
	r := a.Connection()
	u, err := url.Parse(r.Base)
	return r.Protocol == Chat && err == nil && u.Path == "/v1" && u.User == nil && u.RawQuery == "" && u.Fragment == "" &&
		(u.Scheme == "http" || u.Scheme == "https") && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())
}

// A local Ollama server may itself proxy a cloud model. Only local weights
// with a declared architecture and context length get the range control.
func OllamaLimit(ctx context.Context, a ConfiguredAgent) int {
	if !a.LocalOllama() || !ValidModel(a.ModelID) || strings.HasSuffix(a.ModelID, ":cloud") {
		return 0
	}
	data, _ := json.Marshal(obj{"model": a.ModelID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(a.Connection().Base, "/v1")+"/api/show", bytes.NewReader(data))
	if err != nil {
		return 0
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	var info struct {
		Model  map[string]json.RawMessage `json:"model_info"`
		Remote string                     `json:"remote_model"`
		Host   string                     `json:"remote_host"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&info) != nil || info.Remote != "" || info.Host != "" {
		return 0
	}
	var arch string
	var n int
	if json.Unmarshal(info.Model["general.architecture"], &arch) != nil || arch == "" || json.Unmarshal(info.Model[arch+".context_length"], &n) != nil || n < 1024 {
		return 0
	}
	return min(n, 4000000)
}
