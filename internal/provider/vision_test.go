package provider

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVisionRoutes(t *testing.T) {
	for protocol, field := range map[string]string{Chat: "image_url", Messages: "base64", Gemini: "inline_data", Responses: "input_image", "ollama": "images"} {
		t.Run(protocol, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if protocol == "ollama" && r.URL.Path == "/api/ps" {
					io.WriteString(w, `{"models":[]}`)
					return
				}
				b, _ := io.ReadAll(r.Body)
				body := string(b)
				if !strings.Contains(body, field) || !strings.Contains(body, "QUJD") || !strings.Contains(body, "goal") || strings.Contains(body, `"tools"`) || strings.Contains(body, `"stream":true`) {
					t.Error(body)
				}
				if protocol == "ollama" {
					io.WriteString(w, `{"message":{"content":"OK"},"done":true}`)
					return
				}
				io.WriteString(w, `{"choices":[{"message":{"content":"OK"}}]}`)
			}))
			defer srv.Close()
			a := ConfiguredAgent{ModelID: "vision", Route: Route{Protocol: protocol, Base: srv.URL + "/v1"}}
			if protocol == "ollama" {
				a.ProviderID = "ollama"
				a.Route.Protocol = Chat
				a.Route.Window = 16384
				a.Route.Context = 16384
			}
			res, err := Vision(t.Context(), a, "system", "goal", []byte("ABC"))
			if err != nil || res.Text != "OK" {
				t.Fatal(res, err)
			}
			a.ExecKind = "cli"
			if _, err := Vision(t.Context(), a, "system", "goal", []byte("ABC")); err == nil {
				t.Fatal("CLI received frame")
			}
		})
	}
}
