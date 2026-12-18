// Package mux loads host-installed multiplexer plugins. Repository content
// never participates in executable discovery or the trust decision.
package mux

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

//go:embed herdr.json
var builtin []byte

type Plugin struct {
	Available                  bool `json:"-"`
	Schema, ID, Name, Command  string
	Create, Result, Run, Close []string
	PanePattern                string
	Key                        string `json:"-"`
	matcher                    *regexp.Regexp
}

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)
var safePane = regexp.MustCompile(`^[A-Za-z0-9%:@_][A-Za-z0-9.%:@_-]{0,99}$`)
var invalid = errors.New("请重新选择插件")

func Directory() string {
	home, e := os.UserHomeDir()
	if e != nil || !filepath.IsAbs(home) {
		return ""
	}
	return filepath.Join(home, ".woody", "multiplexers")
}

func parse(data []byte, id string) (Plugin, error) {
	var p Plugin
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF || p.Schema != "woody.multiplexer/v1" || p.ID != id {
		return Plugin{}, invalid
	}
	if !identifier.MatchString(id) || !identifier.MatchString(p.Command) || p.Name == "" || len(p.Name) > 60 || strings.ContainsAny(p.Name, "\r\n\x00") {
		return Plugin{}, invalid
	}
	if len(p.Result) > 8 || len(p.PanePattern) > 128 || !strings.HasPrefix(p.PanePattern, "^") || !strings.HasSuffix(p.PanePattern, "$") {
		return Plugin{}, invalid
	}
	var e error
	p.matcher, e = regexp.Compile(p.PanePattern)
	if e != nil {
		return Plugin{}, invalid
	}
	for i, args := range [][]string{p.Create, p.Run, p.Close} {
		if len(args) == 0 || len(args) > 32 {
			return Plugin{}, invalid
		}
		slots := [][]string{{"{cwd}"}, {"{pane}", "{command}"}, {"{pane}"}}[i]
		for _, a := range args {
			if len(a) > 512 || strings.ContainsAny(a, "\x00\r\n") {
				return Plugin{}, invalid
			}
			if a == "{cwd}" || a == "{pane}" || a == "{command}" {
				if !slices.Contains(slots, a) {
					return Plugin{}, invalid
				}
				slots = slices.DeleteFunc(slots, func(k string) bool { return k == a })
			}
		}
		if len(slots) > 0 {
			return Plugin{}, invalid
		}
	}
	p.Key = fmt.Sprintf("%s@%x", p.ID, sha256.Sum256(data))
	return p, nil
}

func load(dir, id string) (Plugin, error) {
	if dir == "" || !identifier.MatchString(id) || id == "herdr" {
		return Plugin{}, invalid
	}
	path := filepath.Join(dir, id+".json")
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 16384 {
		return Plugin{}, invalid
	}
	data, e := os.ReadFile(path)
	if e != nil || len(data) > 16384 {
		return Plugin{}, invalid
	}
	return parse(data, id)
}

// Installed scans only the host plugin directory. No command runs here.
func Installed() ([]Plugin, []string) {
	first, err := parse(builtin, "herdr")
	if err != nil {
		panic(err)
	}
	_, err = exec.LookPath(first.Command)
	first.Available = err == nil
	first.Key = first.ID // preserve existing saved bindings
	out := []Plugin{first}
	var bad []string
	dir := Directory()
	if dir == "" {
		return out, nil
	}
	files, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		bad = append(bad, dir)
	}
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".json")
		if !ok {
			continue
		}
		if len(out)+len(bad) >= 64 {
			bad = append(bad, "…")
			break
		}
		p, e := load(dir, id)
		if e != nil {
			bad = append(bad, file.Name())
			continue
		}
		_, e = exec.LookPath(p.Command)
		p.Available = e == nil
		out = append(out, p)
	}
	return out, bad
}

func Resolve(key string) (Plugin, error) {
	if key == "herdr" {
		p, e := parse(builtin, key)
		p.Key = key
		return p, e
	}
	id, _, _ := strings.Cut(key, "@")
	p, e := load(Directory(), id)
	if e != nil || p.Key != key {
		return Plugin{}, invalid
	}
	return p, nil
}

func Label(key string) string {
	if key == "herdr" {
		return "Herdr"
	}
	id, _, _ := strings.Cut(key, "@")
	return id
}

func (p Plugin) pane(b []byte) string {
	value := strings.TrimSpace(string(b))
	if len(p.Result) > 0 {
		var node any
		if json.Unmarshal(b, &node) != nil {
			return ""
		}
		for _, k := range p.Result {
			m, _ := node.(map[string]any)
			node = m[k]
		}
		value, _ = node.(string)
	}
	if !safePane.MatchString(value) || !p.matcher.MatchString(value) {
		return ""
	}
	return value
}

func expand(args []string, dir, pane, command string) []string {
	out := slices.Clone(args)
	for i, v := range out {
		switch v {
		case "{cwd}":
			out[i] = dir
		case "{pane}":
			out[i] = pane
		case "{command}":
			out[i] = command
		}
	}
	return out
}

// Install is an explicit host action. Never overwrite a trusted binding.
func Install(data string) (Plugin, error) {
	var header struct{ ID string }
	if len(data) > 16384 || json.Unmarshal([]byte(data), &header) != nil || header.ID == "herdr" {
		return Plugin{}, invalid
	}
	p, e := parse([]byte(data), header.ID)
	if e != nil {
		return Plugin{}, e
	}
	dir := Directory()
	if dir == "" || os.MkdirAll(dir, 0700) != nil {
		return Plugin{}, invalid
	}
	path := filepath.Join(dir, p.ID+".json")
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return Plugin{}, invalid
	}
	_, e = f.WriteString(data)
	if f.Close() != nil || e != nil {
		return Plugin{}, invalid
	}
	return p, nil
}
