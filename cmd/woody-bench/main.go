// woody-bench grades coding tasks against Woody sources in disposable Git
// repositories. Default replay is offline and scores the harness, not a model.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"woody/internal/agent"
	"woody/internal/app"
	"woody/internal/baseline"
	"woody/internal/core"
	"woody/internal/provider"
	"woody/internal/team"
)

//go:embed testdata/*.go.txt
var snapshot embed.FS

const snapshotRev = "3249f2f5887413a5e27bd665ed8afc018d873314"

type report struct {
	Revision, Mode, Model, Provider string
	Results                         []score
	Passed                          int
}
type score struct {
	Task                                                          string
	BaselineFailed, PublicPassed, HiddenPassed, InScope, Restored bool
	Calls                                                         int      `json:",omitempty"`
	Tokens                                                        int      `json:",omitempty"`
	EstimatedUSD                                                  *float64 `json:",omitempty"`
	Changed                                                       int
	Milliseconds                                                  int64
	Failure                                                       string `json:",omitempty"`
}

func (r score) ok() bool {
	return r.Failure == "" && r.BaselineFailed && r.PublicPassed && r.HiddenPassed && r.InScope && r.Restored
}

func git(ctx context.Context, root string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "core.autocrlf=false"}, args...)...)
	cmd.Dir = root
	b, e := cmd.Output()
	return string(b), e
}

func write(root, name, text string) error {
	dest := filepath.Join(root, name)
	if e := os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
		return e
	}
	return os.WriteFile(dest, []byte(text), 0600)
}

// The grader gets a clean source copy and only the assigned changes. Hidden
// tests never enter the candidate history, public test logs or model context.
func grade(ctx context.Context, t task, src map[string]string) (bool, error) {
	dir, e := os.MkdirTemp("", "woody-grade-*")
	if e != nil {
		return false, e
	}
	defer os.RemoveAll(dir)
	for name, data := range src {
		if e = write(dir, name, data); e != nil {
			return false, e
		}
	}
	if e = write(dir, t.dir+"/acceptance_test.go", t.hidden); e != nil {
		return false, e
	}
	code, log, e := (agent.Verification{Command: "go test -v -count=1 -run ^TestAcceptance$ ./..."}).Verify(ctx, dir)
	if e != nil {
		return false, e
	}
	if code != 0 && !strings.Contains(log, "--- FAIL: TestAcceptance") {
		return false, errors.New("acceptance suite could not run")
	}
	if code == 0 && !strings.Contains(log, "--- PASS: TestAcceptance") {
		return false, errors.New("missing acceptance result")
	}
	return code == 0, nil
}

func replay(t task) *httptest.Server {
	var n atomic.Int32
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		round := int(n.Add(1))
		var tools []any
		call := func(name string, input map[string]any) {
			tools = append(tools, map[string]any{"type": "tool_use", "name": name, "input": input})
		}
		j := t.jobs[0]
		name := t.dir + "/" + j.file
		replace := func(old, new string) { call("replace_text", map[string]any{"path": name, "old": old, "new": new}) }
		switch {
		case t.id == "handoff":
			if round == 1 {
				replace("// ProjectChecks never", "const DefaultCheck = \"go test -count=1 ./...\"\n\n// ProjectChecks never")
				replace(j.old, j.new)
			} else if round == 2 && strings.Contains(string(body), "project.go") {
				j = t.jobs[1]
				name = t.dir + "/" + j.file
				replace(j.old, j.new)
			}
		case round == 1 || round == 3:
			query := "ProjectChecks"
			if t.id == "window" {
				query = "Allows"
			}
			call("find_references", map[string]any{"query": query})
			call("read_file", map[string]any{"path": name, "line": 1})
		case t.id == "window" && round == 2:
			// Deliberately repair just one boundary. The public suite must fail.
			replace(j.old, "n >= MinLocal && n < p.LocalMax")
		case t.id == "window" && round == 4:
			replace("n >= MinLocal && n < p.LocalMax", j.new)
		case round == 2:
			replace(j.old, j.new)
		}
		json.NewEncoder(w).Encode(map[string]any{"content": tools})
	}))
}

type options struct {
	mode, model, provider string
	inputRate, outputRate float64
}

func testContext(ctx context.Context) context.Context {
	// Never pass a provider credential or a developer's Go workspace to
	// generated test code. This is environment hygiene, not process isolation.
	env := []string{"GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=0"}
	for _, key := range []string{"PATH", "HOME", "USERPROFILE", "SystemRoot", "TMP", "TEMP", "TMPDIR", "LOCALAPPDATA", "GOCACHE", "GOROOT"} {
		if val, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+val)
		}
	}
	return agent.WithVerificationEnv(ctx, env)
}

func (o options) run(ctx context.Context, t task) (r score) {
	r.Task = t.id
	start := time.Now()
	defer func() { r.Milliseconds = time.Since(start).Milliseconds() }()
	r.Failure = "fixture"
	repo, e := os.MkdirTemp("", "woody-bench-*")
	if e != nil {
		return
	}
	defer os.RemoveAll(repo)
	ctx = testContext(ctx)
	src := map[string]string{"go.mod": "module woody\n\ngo 1.27.3\n"}
	for _, file := range t.sources {
		name := path.Join(t.dir, file)
		blob, err := snapshot.ReadFile("testdata/" + path.Base(name) + ".txt")
		data := string(blob)
		if err != nil {
			return
		}
		if c := t.mutation; c != nil && c.file == file {
			if strings.Count(data, c.old) != 1 {
				return
			}
			data = strings.Replace(data, c.old, c.new, 1)
		}
		src[name] = data
	}
	for name, data := range src {
		if write(repo, name, data) != nil {
			return
		}
	}
	if write(repo, t.dir+"/public_test.go", t.visible) != nil {
		return
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=Woody", "-c", "user.email=bench@invalid", "commit", "--no-gpg-sign", "-qm", "fixture"}} {
		if _, e = git(ctx, repo, args...); e != nil {
			return
		}
	}
	r.Failure = "invalid baseline"
	passed, e := grade(ctx, t, src)
	if e != nil || passed {
		return
	}
	r.BaselineFailed = true
	b, e := baseline.CaptureBaseline(repo)
	if e != nil {
		return
	}
	r.Failure = "configuration"
	var worker agent.Agent
	if o.mode == "codex" {
		worker, e = app.NewPortableCodex(o.model)
	} else {
		route := provider.Preset(o.provider)
		if o.mode == "replay" {
			server := replay(t)
			defer server.Close()
			route = provider.Route{Base: server.URL, Protocol: provider.Messages}
		}
		route.Edit = true
		route.InputRate = o.inputRate
		route.OutputRate = o.outputRate
		worker, e = app.NewAPIEditor(provider.ConfiguredAgent{ModelID: o.model, ProviderID: o.provider, Route: route})
	}
	if e != nil {
		return
	}
	var refs []core.ContextRef
	if len(t.jobs) > 1 {
		batch := &team.Batch{}
		for i, job := range t.jobs {
			id := fmt.Sprintf("agent-%d", i+1)
			j := team.Job{Member: id, Name: id, Worker: worker, Scope: path.Join(t.dir, job.file), Goal: "Implement only the assigned part in " + job.file}
			if i > 0 {
				j.After = []int{i - 1}
			}
			batch.Jobs = append(batch.Jobs, j)
		}
		worker = batch
	} else {
		refs = []core.ContextRef{{Kind: "scope", ID: t.dir + "/" + t.jobs[0].file}, {Kind: "repair"}}
	}
	session := core.New(worker)
	r.Failure = "plan"
	if _, e = session.OpenRepo(repo); e != nil {
		return
	}
	if session.DraftTask(t.goal) != nil || session.ConfigureDraft(agent.Verification{Command: "go test -count=1 ./..."}, "", refs) != nil || session.Plan(ctx) != nil {
		return
	}
	priced := true
	metered := true
	var cost float64
	var mu sync.Mutex
	ctx = provider.ObserveUsage(ctx, func(u provider.Usage) {
		mu.Lock()
		defer mu.Unlock()
		r.Calls++
		r.Tokens += u.Input + u.Output
		metered = metered && u.Input+u.Output > 0
		priced = priced && u.Priced
		cost += u.Cost
	})
	r.Failure = "execution"
	e = session.Confirm(ctx)
	if !metered {
		r.Tokens = 0
	}
	if metered && priced && r.Calls > 0 {
		r.EstimatedUSD = &cost
	}
	review := session.Review()
	if e != nil || review == nil {
		r.Restored, _ = baseline.BaselineEqual(repo, b)
		return
	}
	defer func() {
		if session.Revert() == nil {
			r.Restored, _ = baseline.BaselineEqual(repo, b)
		}
		if !r.Restored && r.Failure == "" {
			r.Failure = "undo"
		}
	}()
	r.PublicPassed = review.TestStatus == core.TestPassed
	r.Changed = len(review.Files)
	r.Failure = "scope or missing edits"
	if len(review.Files) != len(t.jobs) {
		return
	}
	for _, job := range t.jobs {
		name := path.Join(t.dir, job.file)
		if !slices.Contains(review.Files, name) {
			return
		}
		data, err := os.ReadFile(filepath.Join(repo, name))
		if err != nil {
			return
		}
		src[name] = string(data)
	}
	r.InScope = true
	r.Failure = "acceptance"
	r.HiddenPassed, e = grade(ctx, t, src)
	if t.id == "handoff" && r.HiddenPassed {
		// Ensure both consumers use the shared constant, not two literals.
		probeSource := strings.Replace(src["internal/agent/project.go"], "go test -count=1 ./...", "go test -count=2 ./...", 1)
		src["internal/agent/project.go"] = probeSource
		probe := t
		probe.hidden = strings.ReplaceAll(t.hidden, "go test -count=1 ./...", "go test -count=2 ./...")
		r.HiddenPassed, e = grade(ctx, probe, src)
	}
	if e == nil && r.HiddenPassed {
		r.Failure = ""
		if !r.PublicPassed {
			r.Failure = "public tests"
		}
	}
	return
}

func main() {
	var o options
	compareOnly := flag.Bool("compare", false, "compare saved JSON reports without running any task")
	flag.StringVar(&o.mode, "mode", "replay", "replay (offline), api or codex (live)")
	flag.StringVar(&o.model, "model", "", "live model ID")
	flag.StringVar(&o.provider, "provider", "openai", "Woody provider preset for api")
	live := flag.Bool("live", false, "allow billed requests and run generated code on this trusted machine")
	only := flag.String("task", "", "window, uv or handoff (default all)")
	flag.Float64Var(&o.inputRate, "input-rate", 0, "API input USD per million tokens")
	flag.Float64Var(&o.outputRate, "output-rate", 0, "API output USD per million tokens")
	flag.Parse()
	if *compareOnly {
		if err := compare(os.Stdout, flag.Args()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		return
	}
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected arguments (use -compare for report files)")
		os.Exit(2)
	}
	if o.mode == "replay" {
		o.model = "scripted"
		o.provider = ""
	} else if !*live || o.model == "" || o.mode != "api" && o.mode != "codex" {
		fmt.Fprintln(os.Stderr, "live modes require -live and -model")
		os.Exit(2)
	}
	if o.mode == "codex" {
		o.provider = "codex"
	}
	if o.mode == "api" && provider.Preset(o.provider).Base == "" {
		fmt.Fprintln(os.Stderr, "unknown provider")
		os.Exit(2)
	}
	report := report{Mode: o.mode, Provider: o.provider, Model: o.model, Revision: snapshotRev}
	for _, t := range cases() {
		if *only != "" && *only != t.id {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		r := o.run(ctx, t)
		cancel()
		report.Results = append(report.Results, r)
		if r.ok() {
			report.Passed++
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if enc.Encode(report) != nil || len(report.Results) == 0 || report.Passed != len(report.Results) {
		os.Exit(1)
	}
}
