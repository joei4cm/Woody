// Package computer handles a single, locally reviewed foreground window.
// It has no background listener, browser credentials or remote control endpoint.
package computer

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed window.py
var bridge string

var (
	ErrUnavailable = errors.New("computer use unavailable")
	ErrChanged     = errors.New("window changed")
	ErrAction      = errors.New("invalid desktop action")
)

type Frame struct {
	JPEG          []byte
	Width, Height int
	Stamp         string
	At            time.Time
}

type Action struct {
	Kind   string `json:"kind"`
	X      *int   `json:"x,omitempty"`
	Y      *int   `json:"y,omitempty"`
	Text   string `json:"text,omitempty"`
	Reason string `json:"reason"`
}

func (a Action) valid(f Frame) bool {
	if strings.TrimSpace(a.Reason) == "" || len(a.Reason) > 480 || strings.IndexFunc(a.Reason, unicode.IsControl) >= 0 {
		return false
	}
	switch a.Kind {
	case "done":
		return a.X == nil && a.Y == nil && a.Text == ""
	case "click", "up", "down":
		return a.Text == "" && a.X != nil && a.Y != nil && *a.X >= 0 && *a.X < f.Width && *a.Y >= 0 && *a.Y < f.Height
	case "type":
		// No line breaks, control characters, shortcuts or implicit submission.
		return a.X == nil && a.Y == nil && len(a.Text) > 0 && len(a.Text) <= 160 && strings.IndexFunc(a.Text, func(r rune) bool { return r < ' ' || r > '~' }) < 0
	}
	return false
}

func Parse(raw string, f Frame) (Action, error) {
	if len(raw) > 2048 || !utf8.ValidString(raw) {
		return Action{}, ErrAction
	}
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```json\n") && strings.HasSuffix(raw, "```") {
		raw = strings.TrimSuffix(strings.TrimPrefix(raw, "```json\n"), "```")
	}
	var a Action
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&a) != nil || d.Decode(new(any)) != io.EOF || !a.valid(f) {
		return Action{}, ErrAction
	}
	return a, nil
}

type Driver interface {
	Capture(context.Context) (Frame, error)
	Apply(context.Context, Frame, Action) (Frame, error)
}
type Native struct{}

func (Native) Capture(ctx context.Context) (Frame, error) { return run(ctx, Frame{}, nil) }
func (Native) Apply(ctx context.Context, f Frame, a Action) (Frame, error) {
	if !a.valid(f) || a.Kind == "done" {
		return Frame{}, ErrAction
	}
	if f.Stamp == "" || time.Since(f.At) > 2*time.Minute {
		return Frame{}, ErrChanged
	}
	return run(ctx, f, &a)
}

func run(ctx context.Context, f Frame, a *Action) (Frame, error) {
	if runtime.GOOS == "linux" && os.Getenv("XDG_SESSION_TYPE") == "wayland" {
		return Frame{}, ErrUnavailable
	}
	exe := "python3"
	if runtime.GOOS == "windows" {
		exe = "python.exe"
	}
	path, err := exec.LookPath(exe)
	if err != nil || !filepath.IsAbs(path) {
		return Frame{}, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	// The helper receives no project directory, credentials or user code.
	cmd := exec.CommandContext(ctx, path, "-I", "-c", bridge)
	cmd.Dir = filepath.Dir(path)
	cmd.Env = []string{}
	for _, k := range []string{"HOME", "DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR", "SystemRoot", "WINDIR", "LOCALAPPDATA", "USERPROFILE", "TEMP", "TMP", "LANG"} {
		if v := os.Getenv(k); v != "" {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.WaitDelay = time.Second
	req, _ := json.Marshal(struct {
		Stamp  string
		Action *Action
	}{f.Stamp, a})
	cmd.Stdin = bytes.NewReader(req)
	data, err := cmd.Output()
	if err != nil {
		if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 3 {
			return Frame{}, ErrChanged
		}
		return Frame{}, ErrUnavailable
	}
	key, b, ok := bytes.Cut(data, []byte{'\n'})
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if !ok || len(key) != 64 || err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 1440 || cfg.Height > 1440 || len(b) > 4<<20 {
		return Frame{}, ErrUnavailable
	}
	return Frame{b, cfg.Width, cfg.Height, string(key), time.Now()}, nil
}
