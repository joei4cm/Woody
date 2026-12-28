package workflow

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"image"
	_ "image/jpeg"
	"strings"
	"time"

	"golang.org/x/net/websocket"
)

// Live updates are advisory. Only a matching /history receipt can finish
// the job. A dedicated socket is discarded at every node boundary.
type Progress struct {
	Ordinal      int
	Stage        string
	ID           string
	Value, Total int
	Preview      []byte
}

func (e Engine) Live(update func(Progress)) Engine { e.update = update; return e }
func (e *Engine) openStream(ctx context.Context) *websocket.Conn {
	if e.update == nil {
		return nil
	}
	id := rand.Text()
	config, err := websocket.NewConfig("ws"+strings.TrimPrefix(e.base, "http")+"/ws?clientId="+id, e.base)
	if err != nil {
		return nil
	}
	dial, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ws, err := config.DialContext(dial)
	if err != nil {
		return nil
	}
	ws.MaxPayloadBytes = 2 << 20
	e.clientID = id
	return ws
}

type previewStream struct {
	id           string
	owned        bool
	value, total int
	last         time.Time
}

func (s *previewStream) accept(b []byte) (Progress, bool) {
	var msg struct {
		Type string
		Data struct {
			ID         string `json:"prompt_id"`
			Value, Max int
		}
	}
	if len(b) == 0 {
		return Progress{}, false
	}
	if b[0] == '{' {
		if json.Unmarshal(b, &msg) != nil {
			s.owned = false
			return Progress{}, false
		}
		if msg.Type == "status" {
			return Progress{}, false
		}
		s.owned = msg.Data.ID == s.id && s.id != ""
		if !s.owned {
			return Progress{}, false
		}
		if msg.Type == "execution_start" {
			return Progress{ID: s.id, Stage: StageGenerate}, true
		}
		if msg.Type != "progress" {
			if msg.Type == "execution_error" || msg.Type == "execution_success" || msg.Type == "execution_interrupted" {
				s.owned = false
			}
			return Progress{}, false
		}
		if msg.Data.Value < 0 || msg.Data.Max < 1 || msg.Data.Max > 100000 || msg.Data.Value > msg.Data.Max {
			return Progress{}, false
		}
		s.value, s.total = msg.Data.Value, msg.Data.Max
		return Progress{ID: s.id, Value: s.value, Total: s.total}, true
	}
	// The standard preview frame contains an event code and image format.
	// Never display bytes before an event confirms this exact prompt.
	if !s.owned || len(b) < 9 || len(b) > 2<<20 || time.Since(s.last) < 250*time.Millisecond {
		return Progress{}, false
	}
	kind := binary.BigEndian.Uint32(b)
	param := binary.BigEndian.Uint32(b[4:])
	if kind == 1 {
		if param != 1 && param != 2 {
			return Progress{}, false
		}
	} else if kind == 4 {
		if param > 8192 || int(param)+8 >= len(b) {
			return Progress{}, false
		}
		var meta struct {
			ID string `json:"prompt_id"`
		}
		if json.Unmarshal(b[8:8+param], &meta) != nil || meta.ID != s.id {
			return Progress{}, false
		}
		b = b[param:]
	} else {
		return Progress{}, false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b[8:]))
	if err != nil || format != "jpeg" && format != "png" || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 || cfg.Width*cfg.Height > 2<<20 {
		return Progress{}, false
	}
	s.last = time.Now()
	return Progress{ID: s.id, Value: s.value, Total: s.total, Preview: bytes.Clone(b[8:])}, true
}

func (e Engine) listen(ctx context.Context, ws *websocket.Conn, id string) func() {
	done := make(chan struct{})
	go func() {
		defer close(done)
		s := previewStream{id: id}
		for ctx.Err() == nil {
			var b []byte
			if websocket.Message.Receive(ws, &b) != nil {
				return
			}
			if p, ok := s.accept(b); ok {
				e.update(p)
			}
		}
	}()
	return func() { ws.SetDeadline(time.Now()); <-done }
}

// Show aggregate load without exposing prompts, output paths, websocket
// clients or controls over other applications' jobs.
type GPUStats struct {
	Running, Waiting int
	Free, Total      int64
}

func (e Engine) Stats(ctx context.Context) (GPUStats, error) {
	var stats GPUStats
	data, err := e.request(ctx, "/queue", "", nil, 4<<20)
	if err != nil {
		return stats, err
	}
	var q struct {
		Pending []json.RawMessage `json:"queue_pending"`
		Running []json.RawMessage `json:"queue_running"`
	}
	if json.Unmarshal(data, &q) != nil || q.Pending == nil || q.Running == nil {
		return stats, ErrOutput
	}
	stats.Running, stats.Waiting = len(q.Running), len(q.Pending)
	data, err = e.request(ctx, "/system_stats", "", nil, 256<<10)
	var host struct {
		Devices []struct {
			Free  int64 `json:"vram_free"`
			Total int64 `json:"vram_total"`
		}
	}
	if err == nil && json.Unmarshal(data, &host) == nil {
		for _, d := range host.Devices {
			if d.Free >= 0 && d.Free <= d.Total && d.Total > stats.Total {
				stats.Free, stats.Total = d.Free, d.Total
			}
		}
	}
	return stats, nil
}
