package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func TestCalendar(t *testing.T) {
	text := "2028-02-29 09:00-10:00  同步,范围;A\\B" + strings.Repeat("日程", 32) + "\r\n- 2028-03-01 11:00-12:00 移交"
	events, line := Agenda(text)
	if line != 0 || len(events) != 2 {
		t.Fatal(line, events)
	}
	ics := string(Calendar(events, time.Date(2028, 2, 1, 0, 0, 0, 0, time.UTC)))
	for _, row := range strings.Split(ics, "\r\n") {
		if !utf8.ValidString(row) || len(row) > 75 {
			t.Fatal(row)
		}
	}
	if !strings.Contains(ics, "SUMMARY:同步\\,范围\\;A\\\\B") || !strings.Contains(ics, "DTSTART:20280229T090000\r\n") || strings.Count(ics, "BEGIN:VEVENT") != 2 {
		t.Fatal(ics)
	}
	for _, bad := range []string{"2028-02-30 10:00-11:00 time", "2028-01-01 10:00-09:00 time", "unknown", "2028-03-30 08:15-08:30 x\rATTENDEE:x", "2028-02-01 09:00-10:00"} {
		if out, n := Agenda(text + "\n" + bad); out != nil || n != 3 {
			t.Error("partial export", n, bad)
		}
	}
}

func TestFiles(t *testing.T) {
	path := t.TempDir()
	root, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	name, err := Save(root, ".md", []byte("# demo"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(root, name)
	if err != nil || string(b) != "# demo" {
		t.Fatal(err, name)
	}
	if _, err := Save(root, ".job", b); err == nil {
		t.Fatal("ticket injection")
	}
	if _, err := Read(root, "../"+name); err == nil {
		t.Fatal("traversal")
	}
	other := filename(".md")
	if os.Symlink(filepath.Join(path, name), filepath.Join(path, other)) == nil {
		if _, err := Read(root, other); err == nil {
			t.Fatal("followed symlink")
		}
	}
	names, err := Recent(root)
	if err != nil || !slices.Equal(names, []string{name}) {
		t.Error(names, err)
	}
}

func TestRenderAndResume(t *testing.T) {
	var imageData bytes.Buffer
	png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 16, 9)))
	videoData := []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00isommp42\x00\x00\x00\x09mdatX\x00\x00\x00\x09moovY")
	if completeMP4(videoData[:24]) || completeMP4(videoData[:len(videoData)-1]) {
		t.Fatal("accepted incomplete MP4")
	}
	var posts atomic.Int32
	var sentFrame atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models/checkpoints":
			io.WriteString(w, `["sample.safetensors","../untrusted.safetensors","other.ckpt"]`)
		case "/upload/image":
			file, h, err := r.FormFile("image")
			if err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			defer file.Close()
			b, _ := io.ReadAll(file)
			if bytes.Contains(b, []byte("metadata")) {
				t.Error("leaked trailing data")
			}
			sentFrame.Store(h.Filename)
			json.NewEncoder(w).Encode(object{"name": h.Filename, "type": "input"})
		case "/prompt":
			if r.Method != "POST" {
				t.Error("not a submission")
			}
			posts.Add(1)
			var body struct {
				Prompt map[string]struct {
					Class  string `json:"class_type"`
					Inputs object
				}
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				t.Error("bad graph")
				w.WriteHeader(400)
				return
			}
			nodes := body.Prompt
			id := "still"
			if nodes["9"].Class == "SaveVideo" {
				id = "movie"
				if nodes["2"].Inputs["image"] != sentFrame.Load() || nodes["3"].Inputs["video_frames"] != float64(14) || nodes["7"].Class != "CreateVideo" {
					t.Error("video graph", nodes)
				}
			} else if nodes["2"].Inputs["text"] != "sea" || nodes["9"].Class != "SaveImage" {
				t.Error("image graph")
			}
			json.NewEncoder(w).Encode(object{"prompt_id": id})
		case "/history/still", "/history/movie":
			id, ext := "still", "png"
			if r.URL.Path == "/history/movie" {
				id, ext = "movie", "mp4"
			}
			fmt.Fprintf(w, `{"%s":{"status":{"status_str":"success","completed":true},"outputs":{"9":{"images":[{"type":"output","filename":"woody_1_.%s"}]}}}}`, id, ext)
		case "/view":
			if r.URL.Query().Get("filename") == "woody_1_.png" {
				w.Write(imageData.Bytes())
			} else {
				w.Write(videoData)
			}
		default:
			t.Error("unexpected request", r.URL)
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	e := Local()
	e.base = server.URL
	ctx := t.Context()
	models, err := e.Models(ctx)
	if err != nil || !slices.Equal(models, []string{"sample.safetensors"}) {
		t.Fatal(models, err)
	}
	path := t.TempDir()
	var frame []byte
	for _, prompt := range []string{"sea", ""} {
		model := models[0]
		if frame != nil {
			model = "svd.safetensors"
		}
		j, err := e.Submit(ctx, model, prompt, frame)
		if err != nil {
			t.Fatal(err)
		}
		dir, _ := os.OpenRoot(path)
		ticket, err := Remember(dir, j)
		if err != nil {
			t.Fatal(err)
		}
		dir.Close()
		dir, _ = os.OpenRoot(path)
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := e.Collect(cancelled, dir, ticket); err == nil {
			t.Error("ignored cancellation")
		}
		name, err := e.Collect(ctx, dir, ticket)
		if err != nil {
			t.Fatal(err)
		}
		b, err := Read(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		if prompt != "" {
			if !bytes.Equal(b, imageData.Bytes()) {
				t.Fatal("image mismatch")
			}
			frame = append(b, []byte("metadata")...)
		} else if !bytes.Equal(b, videoData) {
			t.Fatal("wrong bytes")
		}
		if _, err = Read(dir, ticket); err == nil {
			t.Error("completed ticket remains")
		}
		dir.Close()
	}
	if posts.Load() != 2 {
		t.Fatal("duplicate job", posts.Load())
	}
}

func TestUntrustedResult(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/history/redirect":
			http.Redirect(w, r, "/unsafe", 302)
		case "/history/queued":
			io.WriteString(w, "{}")
		case "/history/bad":
			io.WriteString(w, `{"bad":{"status":{"completed":true},"outputs":{"9":{"images":[{"type":"output","filename":"woody_../../evil.png"}]}}}}`)
		case "/history/failure":
			io.WriteString(w, `{"failure":{"status":{"status_str":"error"}}}`)
		default:
			t.Error("unexpected path", r.URL.Path)
		}
	}))
	defer server.Close()
	e := Local()
	e.base = server.URL
	for _, id := range []string{"redirect", "../traversal", "bad", "failure"} {
		if _, err := e.Result(t.Context(), Job{ID: id}); err == nil {
			t.Error(id)
		}
	}
	if b, err := e.Result(t.Context(), Job{ID: "queued"}); b != nil || err != nil {
		t.Fatal(err)
	}
	if _, err := Frame([]byte("not a PNG")); err == nil {
		t.Fatal("bad image")
	}
}
