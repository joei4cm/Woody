package workflow

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestLiveUpdatesMatchReceipt(t *testing.T) {
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 64, 64)))
	frame := append([]byte{0, 0, 0, 1, 0, 0, 0, 2}, buf.Bytes()...)
	var events []Progress
	done := make(chan struct{})
	id := make(chan string, 1)
	mux := http.NewServeMux()
	mux.Handle("/ws", websocket.Handler(func(conn *websocket.Conn) {
		id <- conn.Request().URL.Query().Get("clientId")
		for _, msg := range []string{
			`{"type":"progress","data":{"value":6,"max":20,"prompt_id":"another"}}`,
			`{"type":"progress","data":{"value":7,"max":20,"prompt_id":"own"}}`,
		} {
			websocket.Message.Send(conn, msg)
			websocket.Message.Send(conn, frame)
		}
		select {
		case <-done:
		case <-time.After(6 * time.Second):
		}
	}))
	mux.HandleFunc("/prompt", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID string `json:"client_id"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.ID == "" || req.ID != <-id {
			t.Error("not a private stream")
		}
		w.Write([]byte(`{"prompt_id":"own"}`))
	})
	mux.HandleFunc("/history/own", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("no live preview")
		}
		w.Write([]byte(`{"own":{"status":{"completed":true},"outputs":{"9":{"images":[{"filename":"woody_01.png","type":"output"}]}}}}`))
	})
	mux.HandleFunc("/view", func(w http.ResponseWriter, r *http.Request) { w.Write(buf.Bytes()) })
	mux.HandleFunc("/queue", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"queue_running":[[1,"private"]],"queue_pending":[[],[]]}`))
	})
	mux.HandleFunc("/system_stats", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"devices":[{"vram_free":300,"vram_total":700}]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	e := Local().Live(func(p Progress) {
		events = append(events, p)
		if len(p.Preview) > 0 {
			select {
			case <-done:
			default:
				close(done)
			}
		}
	})
	e.base = srv.URL
	stats, err := e.Stats(t.Context())
	if err != nil || stats.Running != 1 || stats.Waiting != 2 || stats.Free != 300 {
		t.Fatal(stats, err)
	}
	r, err := (Board{}).Compile(Proposal{Steps: []Idea{{Tool: "shot", Text: "trees"}}}, stillModel)
	if err != nil {
		t.Fatal(err)
	}
	r.Begin()
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err = Run(t.Context(), dir, &r, e, func(Routine) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[1].Value != 7 || !bytes.Equal(events[2].Preview, buf.Bytes()) || r.Steps[0].Output == "" {
		t.Fatal("incorrect events", len(events))
	}
}

func TestGuideGraphAndStorage(t *testing.T) {
	var m Mask
	m.Paint(64, 64, 12, 9, false)
	raw := m.Encode()
	m.Paint(64, 64, 6, 3, true)
	if m.At(64, 64) || !m.At(74, 64) {
		t.Fatal("erase")
	}
	s := Sampling{LoRA: "forest.safetensors", LoRAWeight: .5, Control: "edges.safetensors", ControlWeight: .8, Mask: raw, Denoise: .6, Edges: true}
	b, err := s.API(stillModel, "pond", "1:1")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"LoraLoader", "ControlNetLoader", "ControlNetApplyAdvanced", "Canny", "SetLatentNoiseMask", "ImageCompositeMasked"} {
		if !strings.Contains(string(b), key) {
			t.Fatal(key)
		}
	}
	if s.Valid(xtModel, "") || s.Valid(wanT2V, "") {
		t.Fatal("video incompatible")
	}
	bad := s
	bad.LoRA = "../secret.safetensors"
	if bad.Valid(stillModel, "") {
		t.Fatal("unsafe path")
	}
	bad = s
	bad.Mask = "abcd"
	if bad.Valid(stillModel, "") {
		t.Fatal("corrupt mask")
	}
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+3] = 200, 255
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	normalized, err := GuidedFrame(buf.Bytes(), "1:1", raw)
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(normalized))
	if err != nil {
		t.Fatal(err)
	}
	if pixel := out.At(384, 384).(color.NRGBA); pixel.A != 0 || pixel.R != 200 {
		t.Fatal(pixel)
	}
	if _, _, _, alpha := out.At(0, 0).RGBA(); alpha == 0 {
		t.Fatal("outside changed")
	}
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	ref, err := ImportReference(dir, buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	r, _ := (Board{}).Compile(Proposal{Steps: []Idea{{Tool: "shot", Text: "trees"}}}, stillModel)
	r.Steps[0].Sampling = s
	r.Steps[0].Reference = ref
	tpl, err := r.Template()
	if err != nil || strings.Contains(tpl, ref.Name) {
		t.Fatal("template disclosed file", err)
	}
	dir.WriteFile(ref.Name, []byte("changed"), 0600)
	if _, err = ref.Read(dir); err == nil {
		t.Fatal("tampered input")
	}
}
