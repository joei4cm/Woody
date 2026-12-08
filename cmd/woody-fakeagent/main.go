// Command woody-fakeagent is the scripted agent as its own process.
//
// It reads the repository path as its only argument and takes its mode from
// WOODY_FAKE_AGENT (happy, fail_agent, fail_test). Progress is one JSON
// object per line on stdout. The process exits 0 after a finished run, and
// exits 2 when the agent itself fails, which is the fail_agent path.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"woody/internal/agent"
	"woody/internal/fakeagent"
)

func main() {
	if len(os.Args) != 2 {
		fatalf("usage: woody-fakeagent <repo>")
	}
	fake := fakeagent.New()
	req := agent.Request{Repo: os.Args[1]}
	steps, err := fake.Plan(context.Background(), req)
	if err != nil {
		fatalf("%s", err)
	}
	write(map[string]any{"type": "plan", "steps": steps})
	res, err := fake.Run(context.Background(), req, func(step agent.Step) {
		write(map[string]any{
			"type":         "step",
			"step_id":      step.StepID,
			"status":       step.Status,
			"summary_line": step.SummaryLine,
		})
	})
	if err != nil {
		fatalf("%s", err)
	}
	body := map[string]any{
		"type":         "result",
		"exit_code":    res.ExitCode,
		"test_command": res.TestCommand,
		"output_tail":  res.OutputTail,
		"reason":       res.Reason,
	}
	if res.TestExit != nil {
		body["test_exit"] = *res.TestExit
	}
	write(body)
	os.Exit(res.ExitCode)
}

func write(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		fatalf("%s", err)
	}
	fmt.Println(string(data))
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "woody-fakeagent: "+format+"\n", args...)
	os.Exit(2)
}
