package provider

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestOllamaContextRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/show":
			io.WriteString(w, `{"model_info":{"general.architecture":"qwen3","qwen3.context_length":65536,"clip.context_length":512}}`)
		case "/api/chat":
			body, _ := io.ReadAll(r.Body)
			for _, want := range []string{`"num_ctx":16384`, `"num_predict":2048`, `"think":"high"`, `"temperature"`} {
				if strings.Contains(string(body), want) != (want != `"temperature"`) {
					t.Error(string(body))
				}
			}
			if strings.Contains(string(body), `"stream":true`) {
				io.WriteString(w, `{"message":{"content":"OK","thinking":"private"},"done":false}
{"done":true,"prompt_eval_count":70,"eval_count":2}
`)
			} else {
				io.WriteString(w, `{"message":{"content":"OK"},"done":true,"prompt_eval_count":70,"eval_count":2}`)
			}
		case "/api/ps":
			io.WriteString(w, `{"models":[{"name":"qwen3:latest","context_length":16384}]}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer srv.Close()
	a := ConfiguredAgent{ProviderID: "ollama", ModelID: "qwen3", Route: Route{Base: srv.URL + "/v1", Window: 16384, Context: 16384, MaxOutput: 2048, Reasoning: "high"}}
	if n := OllamaLimit(t.Context(), a); n != 65536 {
		t.Fatal(n)
	}
	for _, noStream := range []bool{false, true} {
		a.Route.NoStream = noStream
		res, err := Generate(t.Context(), a, "role", "question", false, func(string) {})
		if err != nil || res.Text != "OK" || res.Usage.Used != 72 || res.Usage.Window != 16384 {
			t.Fatal(res, err)
		}
	}
	a.Route.Base = "https://host.example/v1"
	if a.LocalOllama() || OllamaLimit(t.Context(), a) != 0 {
		t.Fatal("remote endpoint treated as local")
	}
}
