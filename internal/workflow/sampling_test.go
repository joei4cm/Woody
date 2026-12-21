package workflow

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestSettingsMatchQueue(t *testing.T) {
	for _, model := range []string{"sd_xl.safetensors", "wan2.1_t2v_1.3B_fp16.safetensors"} {
		s := Sampling{Seed: 1729, Steps: 28, CFG: 4.5, Sampler: "euler", Scheduler: "simple", Negative: "grain"}
		b, err := s.API(model, "forest", "9:16")
		if err != nil {
			t.Fatal(err)
		}
		var expected object
		if json.Unmarshal(b, &expected) != nil {
			t.Fatal("export")
		}
		k := expected["5"].(object)["inputs"].(object)
		if k["seed"] != float64(1729) || k["steps"] != float64(28) || k["cfg"] != 4.5 || k["sampler_name"] != "euler" || k["scheduler"] != "simple" {
			t.Fatal(k)
		}
		if !strings.Contains(string(b), "grain") {
			t.Fatal("negative prompt lost")
		}
		id := "4"
		if VideoProfile(model).Wan {
			id = "3"
		}
		dims := expected[id].(object)["inputs"].(object)
		if dims["height"].(float64) <= dims["width"].(float64) {
			t.Fatal("not portrait")
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct{ Prompt object }
			if r.URL.Path != "/prompt" || json.NewDecoder(r.Body).Decode(&req) != nil || !reflect.DeepEqual(req.Prompt, expected) {
				t.Error("queue differs from export")
			}
			w.Write([]byte(`{"prompt_id":"run-1"}`))
		}))
		defer srv.Close()
		e := Local()
		e.base = srv.URL
		if _, err = e.SubmitSample(t.Context(), model, "forest", nil, s, "9:16"); err != nil {
			t.Fatal(err)
		}
	}
	s := Sampling{Motion: 224, Seed: 10}
	b, err := s.API("svd.safetensors", "", "1:1")
	if err != nil || !strings.Contains(string(b), `"motion_bucket_id": 224`) || !strings.Contains(string(b), "woody-frame.png") {
		t.Fatal(err)
	}
	for _, bad := range []Sampling{{Steps: 81}, {Negative: "no"}, {Seed: -1}, {Sampler: "cmd"}, {Motion: 256}, {CFG: 100}} {
		if bad.Valid("svd.safetensors", "") {
			t.Fatal(bad)
		}
	}
}
func TestSettingsPortable(t *testing.T) {
	r, err := (Board{Clips: []Clip{{Source: 0, Model: "svd.safetensors"}}}).Compile(Proposal{Steps: []Idea{{Tool: "shot", Text: "mist"}}}, "sdxl.safetensors")
	if err != nil {
		t.Fatal(err)
	}
	r.Aspect = "9:16"
	r.Project, r.Recipient, r.Trigger = "secret", "secret", "device"
	r.Steps[0].Sampling = Sampling{Negative: "blur", Steps: 12, Seed: 18}
	r.Steps[1].Pending = &Job{ID: "secret"}
	raw, err := r.Template()
	if err != nil || strings.Contains(raw, "secret") {
		t.Fatal(err)
	}
	restored, err := ParseTemplate(raw)
	if err != nil || restored.Aspect != r.Aspect || restored.Steps[0].Sampling != r.Steps[0].Sampling || restored.Steps[1].Inputs[0] != 0 || restored.Trigger != "" {
		t.Fatal(err)
	}
	for _, bad := range []string{raw + "{}", strings.Replace(raw, `"Steps": 12`, `"Steps": -5`, 1), strings.Replace(raw, "{", `{"Trigger":"now",`, 1), strings.Replace(raw, "svd.safetensors", "../svd.safetensors", 1)} {
		if _, err := ParseTemplate(bad); err == nil {
			t.Fatal(bad)
		}
	}
}
