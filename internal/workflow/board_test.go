package workflow

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"
)

const (
	xtModel    = "subfolder/svd_xt_1_1.safetensors"
	stillModel = "sd_xl_base_1.0.safetensors"
	wanI2V     = "wan2.1_i2v_480p_14B_fp16.safetensors"
	wanT2V     = "wan2.1_t2v_1.3B_fp16.safetensors"
)

func TestBoardLibrary(t *testing.T) {
	for _, vision := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			files := map[string][]string{
				"/models/checkpoints":      {stillModel, "svd.safetensors", xtModel, "../svd_xt.safetensors", "svd-test.safetensors", wanI2V},
				"/models/diffusion_models": {wanT2V, wanI2V, "wan2.2_ti2v_5B_fp16.safetensors"},
				"/models/text_encoders":    {wanText}, "/models/vae": {wanVAE},
			}
			if vision {
				files["/models/clip_vision"] = []string{wanVision}
			}
			json.NewEncoder(w).Encode(files[r.URL.Path])
		}))
		e := Local()
		e.base = server.URL
		lib, err := e.Library(t.Context())
		server.Close()
		if err != nil || !slices.Equal(ModelsFor(lib.Models, false), []string{stillModel}) || !slices.Contains(lib.Models, wanT2V) {
			t.Fatal(lib, err)
		}
		images := ModelsFor(lib.Models, true)
		if slices.Contains(images, wanI2V) != vision || slices.Contains(images, wanT2V) || !slices.Contains(images, xtModel) || slices.Contains(lib.Missing, wanVision) == vision {
			t.Fatal(lib)
		}
	}
}

func TestBoardSubmission(t *testing.T) {
	var frame bytes.Buffer
	if err := png.Encode(&frame, image.NewRGBA(image.Rect(0, 0, 32, 32))); err != nil {
		t.Fatal(err)
	}
	type block struct {
		Class  string `json:"class_type"`
		Inputs object
	}
	for _, tc := range []struct {
		model, prompt, kind string
		frames              int
		upload              bool
	}{
		{xtModel, "", "SVD_img2vid_Conditioning", 25, true},
		{wanT2V, "clouds", "EmptyHunyuanLatentVideo", 33, false},
		{wanI2V, "dolly", "WanImageToVideo", 33, true},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/upload/image":
					if !tc.upload {
						t.Error("unexpected upload")
					}
					f, h, err := r.FormFile("image")
					if err != nil {
						t.Error(err)
						return
					}
					f.Close()
					json.NewEncoder(w).Encode(object{"name": h.Filename, "type": "input"})
				case "/prompt":
					var body struct{ Prompt map[string]block }
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
						return
					}
					g := body.Prompt
					if g["3"].Class != tc.kind || g["9"].Class != "SaveVideo" {
						t.Error(g)
					}
					if tc.model == xtModel {
						if g["3"].Inputs["video_frames"] != float64(tc.frames) || g["1"].Inputs["ckpt_name"] != tc.model {
							t.Error(g)
						}
					} else if g["3"].Inputs["length"] != float64(tc.frames) || g["1"].Inputs["unet_name"] != tc.model || g["13"].Inputs["text"] != tc.prompt || g["7"].Inputs["fps"] != float64(16) || (g["16"].Class == "CLIPVisionEncode") != tc.upload {
						t.Error(g)
					}
					json.NewEncoder(w).Encode(object{"prompt_id": "job"})
				default:
					t.Error(r.URL)
				}
			}))
			defer server.Close()
			e := Local()
			e.base = server.URL
			var b []byte
			if tc.upload {
				b = frame.Bytes()
			}
			job, err := e.Submit(t.Context(), tc.model, tc.prompt, b)
			if err != nil || !job.Video {
				t.Fatal(job, err)
			}
		})
	}
}

type boardMedia struct{ calls []string }

func (e *boardMedia) Submit(_ context.Context, model, prompt string, b []byte) (Job, error) {
	e.calls = append(e.calls, model+"|"+prompt+"|"+string(b))
	return Job{ID: prompt + "id", Video: model != stillModel}, nil
}
func (e *boardMedia) Result(_ context.Context, j Job) ([]byte, error) {
	if j.Video {
		return []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00isommp42\x00\x00\x00\x09mdatX\x00\x00\x00\x09moovY"), nil
	}
	return []byte(j.ID), nil
}

func TestBoardRouting(t *testing.T) {
	p := Proposal{[]Idea{{"shot", "forest"}, {"shot", "lake"}}}
	b := Board{Clips: []Clip{{Source: 1, Model: xtModel, Prompt: ""}, {Source: -1, Model: wanT2V, Prompt: "wind"}, {Source: 0, Model: wanI2V, Prompt: "pan"}}}
	r, err := b.Compile(p, stillModel)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	r.ID, r.Trigger, r.State, r.Due, r.Created = rand.Text(), "now", Running, time.Now(), time.Now()
	media := &boardMedia{}
	if err := Run(t.Context(), dir, &r, media, func(r Routine) error { return (Journal{Tasks: []Routine{r}}).Save(dir) }); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(media.calls, []string{stillModel + "|forest|", stillModel + "|lake|", xtModel + "||lakeid", wanT2V + "|wind|", wanI2V + "|pan|forestid"}) {
		t.Fatal(media.calls)
	}
	j, err := LoadJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	draft, board := j.Tasks[0].Draft()
	if !reflect.DeepEqual(p, draft) || !reflect.DeepEqual(b, board) {
		t.Fatal(board)
	}
	b.Cut = []int{2, 0}
	joined, err := b.Compile(p, stillModel)
	if err != nil || !slices.Equal(joined.Steps[5].Inputs, []int{4, 2}) {
		t.Fatal(joined, err)
	}
	j.Tasks[0].Steps[2].Inputs[0] = 3
	if j.valid() {
		t.Fatal("cycle accepted")
	}
	for _, bad := range []Board{
		{Clips: []Clip{{Source: 0, Model: stillModel, Prompt: ""}}}, {Clips: []Clip{{Source: -1, Model: xtModel, Prompt: ""}}}, {Clips: []Clip{{Source: 0, Model: wanT2V, Prompt: "x"}}}, {Clips: []Clip{{Source: -1, Model: wanT2V, Prompt: ""}}},
		{Clips: b.Clips, Cut: []int{0, 0}}, {Clips: b.Clips, Cut: []int{0, 3}},
	} {
		if _, err := bad.Compile(p, stillModel); err == nil {
			t.Fatal("bad ports", bad)
		}
	}
}
