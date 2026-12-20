package provider

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDailyStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"type\":\"response.reasoning_summary_text.delta\",\"delta\":\"public\"}\n\n")
		for range 100 {
			fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"a\"}\n\n")
		}
		io.WriteString(w, "data: {\"type\":\"response.completed\"}\n\n")
	}))
	defer srv.Close()
	a := ConfiguredAgent{ProviderID: "ollama", ModelID: "local", Route: Route{Protocol: Responses, Base: srv.URL}}
	var frames []string
	res, err := Generate(t.Context(), a, "system", "user", false, func(x string) { frames = append(frames, x) })
	if err != nil || res.Summary != "public" || res.Text != strings.Repeat("a", 100) || len(frames) < 2 || len(frames) >= 100 || frames[0] != "a" || frames[len(frames)-1] != res.Text {
		t.Fatal(err, res, frames)
	}
}
func TestDailySummaryBoundary(t *testing.T) {
	var result CallResult
	text, _, err := decode([]byte(`{"output":[{"type":"reasoning","text":"private","summary":[{"type":"summary_text","text":"public"},{"type":"hidden","text":"private"}]},{"type":"message","content":[{"type":"output_text","text":"reply"}]}],"candidates":[{"content":{"parts":[{"thought":true,"text":"private"}]}}]}`), &result)
	if err != nil || text != "reply" || strings.TrimSpace(result.Summary) != "public" {
		t.Fatal(text, result, err)
	}
	for _, base := range []string{"https://api.openai.com/v1", "https://gateway.example/v1"} {
		_, b := request(Route{Base: base, Protocol: Responses, Reasoning: "high"}, "m", "s", "q", true, false)
		_, asks := b["reasoning"].(obj)["summary"]
		if asks != (base == "https://api.openai.com/v1") {
			t.Fatal("summary flag on incompatible gateway", base)
		}
	}
}
