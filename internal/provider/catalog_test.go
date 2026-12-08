package provider

import (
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
