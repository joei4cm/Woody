package provider

import (
	"testing"
	"time"
)

func TestWindowExactOrigin(t *testing.T) {
	a := ConfiguredAgent{ProviderID: "openai", ModelID: "gpt-5.2"}
	var c Catalog
	if c.Window(a) != 400000 {
		t.Fatal("missing built-in capacity")
	}
	c, err := FromModelsDev([]byte(`{"openai":{"models":{"gpt-5.2":{"limit":{"context":500000,"output":4096}}}}}`), time.Now())
	if err != nil || c.Window(a) != 500000 {
		t.Fatal(err, c.Window(a))
	}
	a.Route.Base = "https://gateway.example/v1"
	if c.Window(a) != 0 {
		t.Fatal("applied upstream capacity to a proxy")
	}
	a.Route.Base = ""
	a.ModelID += "-unknown"
	if c.Window(a) != 0 {
		t.Fatal("inferred unknown window")
	}
}

func TestWindowMeasurements(t *testing.T) {
	for _, tc := range []struct {
		data       []string
		used, size int
	}{
		{[]string{`{"message":{"usage":{"input_tokens":5,"cache_read_input_tokens":30,"cache_creation_input_tokens":15}}}`, `{"usage":{"output_tokens":4}}`, `{"usage":{"output_tokens":10}}`}, 60, 0},
		{[]string{`{"usageMetadata":{"promptTokenCount":130,"totalTokenCount":150}}`}, 150, 0},
		{[]string{`{"context_window":1000,"usage":{"prompt_tokens":90,"completion_tokens":20,"total_tokens":110,"prompt_tokens_details":{"cached_tokens":35}}}`}, 110, 1000},
		{[]string{`{"usage":{"output_tokens":12}}`}, 0, 0},
	} {
		var r CallResult
		for _, frame := range tc.data {
			if _, _, err := decode([]byte(frame), &r); err != nil {
				t.Fatal(err)
			}
		}
		if u := r.Usage; u.Window != tc.size || u.Reported != (tc.used > 0) || u.Reported && u.Used != tc.used {
			t.Fatal(tc, r.Usage)
		}
	}
}

func TestWindowSmallLocalDefault(t *testing.T) {
	a := ConfiguredAgent{ProviderID: "ollama", ModelID: "local", Route: Route{Context: 4096}}
	if a.Ready() != nil || a.Connection().MaxOutput >= 4096 {
		t.Fatal(a.Connection())
	}
	a.Route.MaxOutput = 4096
	if a.Ready() == nil {
		t.Fatal("explicit output limit would exhaust window")
	}
}
