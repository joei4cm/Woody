// Package provider keeps a local copy of the models.dev catalog and the
// provider agents configured inside Woody.
//
// configured_key_bool is true only when a credential was found. It does not
// mean the endpoint answered. A real call is the only check of that.
package provider

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Model is one model in the catalog.
type Model struct {
	Context int    `json:"context,omitempty"`
	ID      string `json:"id"`
	Name    string `json:"name"`
}

// Entry is one provider in the catalog.
type Entry struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Env    []string `json:"env"`
	Models []Model  `json:"models"`
}

// Catalog is the cached directory.
type Catalog struct {
	FetchedAt time.Time        `json:"fetched_at"`
	Source    string           `json:"source"`
	Providers map[string]Entry `json:"providers"`
}

// LoadCatalog reads a catalog written by Cache. A missing file is an error;
// the caller falls back to Builtin.
func LoadCatalog(path string) (Catalog, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Catalog{}, err
	}
	var c Catalog
	if err := json.Unmarshal(data, &c); err != nil {
		return Catalog{}, err
	}
	if c.Providers == nil {
		c.Providers = map[string]Entry{}
	}
	return c, nil
}

// SaveCatalog writes c.
func SaveCatalog(path string, c Catalog) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// FromModelsDev converts the JSON published at models.dev into a Catalog.
// Unknown shapes are skipped rather than failing the whole file.
func FromModelsDev(raw []byte, now time.Time) (Catalog, error) {
	var body map[string]struct {
		ID     string   `json:"id"`
		Name   string   `json:"name"`
		Env    []string `json:"env"`
		Models map[string]struct {
			Limit struct {
				Context int `json:"context"`
			} `json:"limit"`
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return Catalog{}, err
	}
	c := Catalog{
		FetchedAt: now,
		Source:    "models.dev",
		Providers: map[string]Entry{},
	}
	for key, v := range body {
		id := v.ID
		if id == "" {
			id = key
		}
		entry := Entry{ID: id, Name: v.Name, Env: v.Env}
		names := make([]string, 0, len(v.Models))
		for name := range v.Models {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			m := v.Models[name]
			if m.ID == "" {
				m.ID = name
			}
			entry.Models = append(entry.Models, Model{ID: m.ID, Name: m.Name, Context: m.Limit.Context})
		}
		c.Providers[id] = entry
	}
	return c, nil
}

// Builtin provides editable examples when the catalog cache is absent.
func Builtin() Catalog {
	return Catalog{
		FetchedAt: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC),
		Source:    "builtin",
		Providers: map[string]Entry{
			"openai":   {ID: "openai", Name: "OpenAI", Env: []string{"OPENAI_API_KEY"}, Models: []Model{{ID: "gpt-5", Name: "GPT-5"}, {ID: "gpt-4.1", Name: "GPT-4.1"}}},
			"google":   {ID: "google", Name: "Google", Env: []string{"GEMINI_API_KEY"}, Models: []Model{{ID: "gemini-2.5-flash", Name: "Gemini 2.5 Flash"}}},
			"deepseek": {ID: "deepseek", Name: "DeepSeek", Env: []string{"DEEPSEEK_API_KEY"}, Models: []Model{{ID: "deepseek-chat", Name: "DeepSeek Chat"}}},
			"ollama":   {ID: "ollama", Name: "Ollama", Models: []Model{{ID: "qwen3-coder", Name: "Qwen3 Coder"}}},
			"anthropic": {
				ID:   "anthropic",
				Name: "Anthropic",
				Env:  []string{"ANTHROPIC_API_KEY"},
				Models: []Model{
					{ID: "claude-haiku-4-5", Name: "Claude Haiku 4.5"},
					{ID: "claude-sonnet-5", Name: "Claude Sonnet 5"},
					{ID: "claude-opus-5-5", Name: "Claude Opus 5.5"},
				},
			},
		},
	}
}

// ConfiguredAgent is one provider agent Woody manages. The key itself is
// never stored; ConfiguredKeyBool only says a credential was found.
type ConfiguredAgent struct {
	Transport         string            `json:"transport,omitempty"`
	Approval          string            `json:"approval,omitempty"`
	Route             Route             `json:"route,omitempty"`
	CLIPath           string            `json:"cli_path,omitempty"`
	CLIModel          string            `json:"cli_model,omitempty"`
	Effort            string            `json:"effort,omitempty"`
	CLIArgs           string            `json:"cli_args,omitempty"`
	ID                string            `json:"id"`
	DisplayName       string            `json:"display_name,omitempty"`
	Personality       string            `json:"personality,omitempty"`
	Specialty         string            `json:"specialty,omitempty"`
	Skills            []string          `json:"skills,omitempty"`
	AvatarID          string            `json:"avatar_id,omitempty"`
	ExecKind          string            `json:"exec_kind,omitempty"` // "provider" or "cli"
	ExecCLI           string            `json:"exec_cli,omitempty"`  // local CLI id when ExecKind=="cli"
	ProviderID        string            `json:"provider_id"`
	ModelID           string            `json:"model_id"`
	ConfiguredKeyBool bool              `json:"configured_key_bool"`
	PromptID          string            `json:"prompt_id"`
	PromptName        string            `json:"prompt_name"`
	SystemPrompt      string            `json:"system_prompt"`
	Role              string            `json:"role,omitempty"`
	AvatarAccent      string            `json:"avatar_accent,omitempty"`
	Modalities        []string          `json:"modalities,omitempty"`
	ModelBindings     map[string]string `json:"model_bindings,omitempty"`
	Disabled          bool              `json:"disabled,omitempty"`
}

// Name returns the user-facing name, falling back to the stable id.
func (a ConfiguredAgent) Name() string {
	if strings.TrimSpace(a.DisplayName) != "" {
		return strings.TrimSpace(a.DisplayName)
	}
	return a.ID
}

// Store is the local JSON file of configured agents. There is no remote.
type Store struct {
	path string
}

// Open opens the store at path, creating an empty file when it is absent.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			return nil, err
		}
	}
	return &Store{path: path}, nil
}

// List returns the configured agents, sorted by id.
func (s *Store) List() ([]ConfiguredAgent, error) {
	m, err := s.read()
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]ConfiguredAgent, 0, len(ids))
	for _, id := range ids {
		out = append(out, m[id])
	}
	return out, nil
}

// Save inserts or replaces one agent. An empty id is refused.
func (s *Store) Save(a ConfiguredAgent) error {
	if a.Route.KeyEnv != "" && !keyName.MatchString(a.Route.KeyEnv) {
		return errors.New("请输入环境变量名，不要填写密钥值")
	}
	if a.Route.Base != "" {
		if err := a.Connection().Validate(); err != nil {
			return err
		}
	}
	if a.ID == "" {
		return fmt.Errorf("provider agent id is empty")
	}
	m, err := s.read()
	if err != nil {
		return err
	}
	m[a.ID] = a
	return s.write(m)
}

// Delete removes one agent. Deleting an unknown id is not an error.
func (s *Store) Delete(id string) error {
	m, err := s.read()
	if err != nil {
		return err
	}
	delete(m, id)
	return s.write(m)
}

func (s *Store) read() (map[string]ConfiguredAgent, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil, err
	}
	m := map[string]ConfiguredAgent{}
	if len(data) == 0 {
		return m, nil
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *Store) write(m map[string]ConfiguredAgent) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, append(data, '\n'), 0o600)
}

// CredentialFound reports whether an Anthropic-compatible credential is
// present in the environment. True means found, not reachable.
func CredentialFound() bool {
	return os.Getenv("ANTHROPIC_AUTH_TOKEN") != "" || os.Getenv("ANTHROPIC_API_KEY") != ""
}

// EndpointConfigured reports whether a custom base URL is set. The value is
// not returned.
func EndpointConfigured() bool { return os.Getenv("ANTHROPIC_BASE_URL") != "" }
