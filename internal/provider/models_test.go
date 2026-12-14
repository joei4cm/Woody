package provider

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestListModels(t *testing.T) {
	t.Setenv("TEST_API_KEY", "test-value")
	for _, tc := range []struct{ protocol, header, token string }{
		{Chat, "Authorization", "Bearer test-value"}, {Messages, "x-api-key", "test-value"}, {Gemini, "x-goog-api-key", "test-value"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.URL.Path != "/v1/models" || r.Header.Get(tc.header) != tc.token {
				t.Error("bad discovery request")
			}
			io.WriteString(w, `{"data":[{"id":"z"},{"id":"-option"},{"id":"z"}],"models":[{"name":"models/alpha"}]}`)
		}))
		a := ConfiguredAgent{Route: Route{Protocol: tc.protocol, Base: srv.URL + "/v1/", KeyEnv: "TEST_API_KEY"}}
		ids, err := ListModels(t.Context(), a)
		srv.Close()
		if err != nil || strings.Join(ids, ",") != "alpha,z" {
			t.Fatalf("%v %v", ids, err)
		}
	}
}
func TestListModelsNoRedirect(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Redirect(w, r, "/other", 302)
	}))
	defer srv.Close()
	if _, err := ListModels(t.Context(), ConfiguredAgent{Route: Route{Base: srv.URL}}); err == nil || calls.Load() != 1 {
		t.Fatalf("unexpected redirect: %v", err)
	}
}
