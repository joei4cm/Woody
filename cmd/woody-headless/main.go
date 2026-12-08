// Command woody-headless drives one task without a window.
//
//	woody-headless open <repo>
//	woody-headless run <repo> <description>
//	woody-headless run <repo> <description> --keep
//	woody-headless run <repo> <description> --revert
//
// The agent is the scripted fake unless --agent claude is given. Events are
// printed as one JSON object per line. WOODY_PERF=1 writes woody-perf.json.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"woody/internal/agent"
	"woody/internal/baseline"
	"woody/internal/core"
	"woody/internal/discover"
	"woody/internal/fakeagent"
	"woody/internal/perf"
	"woody/internal/provider"
	"woody/internal/runner"
)

func main() {
	defer func() {
		if os.Getenv("WOODY_PERF") == "1" {
			_ = perf.Flush("")
		}
	}()
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "open":
		if len(os.Args) != 3 {
			usage()
		}
		open(os.Args[2])
	case "run":
		run(os.Args[2:])
	case "discover":
		listAgents()
	case "providers":
		listProviders()
	default:
		usage()
	}
}

func open(repo string) {
	perf.MarkStart("repo.open")
	s := core.New(fakeagent.New())
	info, err := s.OpenRepo(repo)
	perf.MarkEnd("repo.open")
	if err != nil {
		fatal(err)
	}
	printEvents(s)
	fmt.Printf("repo %s branch %s dirty %d\n", info.RepoName, info.Branch, info.DirtyFilesCount)
}

func run(args []string) {
	var keep, revert, useClaude bool
	var positionals []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--keep":
			keep = true
		case a == "--revert":
			revert = true
		case a == "--agent":
			i++
			if i >= len(args) || args[i] != "claude" {
				fatalf("--agent needs claude")
			}
			useClaude = true
		case a == "--agent=claude":
			useClaude = true
		default:
			if strings.HasPrefix(a, "--") {
				fatalf("unknown flag %s", a)
			}
			positionals = append(positionals, a)
		}
	}
	if len(positionals) != 2 {
		usage()
	}
	repo, description := positionals[0], positionals[1]
	var worker agent.Agent = fakeagent.New()
	ref := core.AgentRef{Kind: core.AgentLocalInstalled, ID: "fake", Name: "scripted fake", RuntimeStatus: string(discover.Ready)}
	if useClaude {
		worker = runner.New("woody-trace.jsonl")
		ref = core.AgentRef{Kind: core.AgentLocalInstalled, ID: "claude", Name: "Claude Code", RuntimeStatus: string(discover.InstalledUnverified)}
	}
	s := core.New(worker)
	s.SetAgent(worker, ref)
	if _, err := s.OpenRepo(repo); err != nil {
		fatal(err)
	}
	if err := s.DraftTask(description); err != nil {
		fatal(err)
	}
	ctx := context.Background()
	perf.MarkStart("agent.first_progress")
	if err := s.Plan(ctx); err != nil {
		fatal(err)
	}
	if state, _ := s.State(); state != core.StatePlanned {
		printEvents(s)
		fmt.Println("state", state)
		return
	}
	if err := s.Confirm(ctx); err != nil {
		fatal(err)
	}
	state, _ := s.State()
	if state == core.StateReviewing {
		if keep {
			if err := s.Keep(); err != nil {
				fatal(err)
			}
		}
		if revert {
			if err := s.Revert(); err != nil {
				fatal(err)
			}
		}
	}
	printEvents(s)
	state, _ = s.State()
	fmt.Println("state", state)
	if state == core.StateReverted || state == core.StateFailed || state == core.StateCancelled {
		eq, report := baseline.BaselineEqual(repo, s.Baseline())
		fmt.Println("baseline_equal", eq)
		if !eq {
			fmt.Println(report)
		}
	}
	printGate(s)
}

// printGate reports the restore outcome and whether the conflict stop-gate
// blocks a new task.
func printGate(s *core.Session) {
	switch state, _ := s.State(); state {
	case core.StateFailed:
		f := s.Failure()
		if f == nil {
			return
		}
		fmt.Println("workspace_dirty", f.WorkspaceDirty)
		for _, c := range f.ConflictFiles {
			fmt.Println("conflict_file", c)
		}
	case core.StateCancelled:
		c := s.Cancellation()
		if c == nil {
			return
		}
		fmt.Println("workspace_dirty", c.WorkspaceDirty)
		for _, f := range c.ConflictFiles {
			fmt.Println("conflict_file", f)
		}
	default:
		return
	}
	if s.ConflictGate() {
		fmt.Println("retry_blocked true")
	}
}

func listAgents() {
	for _, a := range discover.Discover(context.Background()) {
		data, _ := json.Marshal(a)
		fmt.Println(string(data))
	}
}

func listProviders() {
	cat := provider.Builtin()
	if path := os.Getenv("WOODY_CATALOG"); path != "" {
		if loaded, err := provider.LoadCatalog(path); err == nil {
			cat = loaded
		}
	}
	ids := make([]string, 0, len(cat.Providers))
	for id := range cat.Providers {
		ids = append(ids, id)
	}
	fmt.Printf("catalog source %s providers %d credential_found %v endpoint_configured %v\n",
		cat.Source, len(ids), provider.CredentialFound(), provider.EndpointConfigured())
	fmt.Println("configured_key_bool means a credential was found, not that the endpoint answered")
}

func printEvents(s *core.Session) {
	for _, ev := range s.Events() {
		data, err := json.Marshal(struct {
			Name string         `json:"name"`
			Data map[string]any `json:"data"`
		}{ev.Name, ev.Data})
		if err != nil {
			fatal(err)
		}
		fmt.Println(string(data))
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: woody-headless open <repo> | run <repo> <description> [--keep|--revert] [--agent claude] | discover | providers")
	os.Exit(2)
}

func fatal(err error) { fatalf("%s", err) }

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "woody-headless: "+format+"\n", args...)
	os.Exit(1)
}
