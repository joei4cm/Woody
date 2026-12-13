package provider

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCatalogRoundTripAndStore(t *testing.T) {
	raw := []byte(`{"anthropic":{"id":"anthropic","name":"Anthropic","env":["ANTHROPIC_API_KEY"],"models":{"claude-haiku-4-5":{"id":"claude-haiku-4-5","name":"Haiku"}}}}`)
	cat, err := FromModelsDev(raw, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Providers["anthropic"].Models) != 1 {
		t.Fatalf("%+v", cat.Providers)
	}
	path := filepath.Join(t.TempDir(), "catalog.json")
	if err := SaveCatalog(path, cat); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadCatalog(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Providers["anthropic"].Name != "Anthropic" {
		t.Fatalf("%+v", loaded)
	}

	store, err := Open(filepath.Join(t.TempDir(), "cfg", "agents.json"))
	if err != nil {
		t.Fatal(err)
	}
	agent := ConfiguredAgent{ID: "a", ProviderID: "anthropic", ModelID: "claude-haiku-4-5", ConfiguredKeyBool: true, PromptName: "default"}
	if err := store.Save(agent); err != nil {
		t.Fatal(err)
	}
	list, err := store.List()
	if err != nil || len(list) != 1 || !list[0].ConfiguredKeyBool {
		t.Fatalf("%v %+v", err, list)
	}
	if err := store.Delete("a"); err != nil {
		t.Fatal(err)
	}
	list, err = store.List()
	if err != nil || len(list) != 0 {
		t.Fatalf("%v %+v", err, list)
	}
}

// Personalized-member fields persist and old configs without them still
// load. Credentials stay boolean; the display name never has to exist.
func TestConfiguredAgentPersonalFieldsAndOldConfig(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "cfg", "agents.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := ConfiguredAgent{
		ID:          "b1c2d3e4f5a6b7c8",
		DisplayName: "Reviewer",
		Personality: "严谨、直接",
		Specialty:   "代码审查",
		Skills:      []string{"go", "review"},
		AvatarID:    "doodles/winking",
		ExecKind:    "provider",
		ProviderID:  "anthropic",
		ModelID:     "claude-haiku-4-5",
		Role:        "审查",
	}
	if err := store.Save(a); err != nil {
		t.Fatal(err)
	}
	list, err := store.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %+v", err, list)
	}
	got := list[0]
	if got.Name() != "Reviewer" || got.Personality != a.Personality || got.Specialty != a.Specialty ||
		len(got.Skills) != 2 || got.AvatarID != a.AvatarID || got.ExecKind != "provider" {
		t.Fatalf("personalized fields did not round-trip: %+v", got)
	}
	if got.Name() != got.DisplayName {
		t.Fatalf("Name() must prefer the display name")
	}

	// A config written before v5.1 has none of the new fields.
	old := []byte(`{"legacy1":{"id":"legacy1","provider_id":"anthropic","model_id":"claude-haiku-4-5","configured_key_bool":true,"prompt_name":"default"}}`)
	path2 := filepath.Join(t.TempDir(), "old", "agents.json")
	if err := writeFileAll(path2, old); err != nil {
		t.Fatal(err)
	}
	oldStore, err := Open(path2)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := oldStore.List()
	if err != nil || len(legacy) != 1 {
		t.Fatalf("%v %+v", err, legacy)
	}
	if legacy[0].ID != "legacy1" || legacy[0].Disabled || legacy[0].Name() != "legacy1" {
		t.Fatalf("old config did not load cleanly: %+v", legacy[0])
	}
}

func writeFileAll(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
