// Package runner launches the local Claude Code CLI as one Agent.
//
// The command is headless: claude -p, with stream-json output, a fixed
// session id, and tools limited to reading and editing files. Every launch
// is appended to a trace. The trace records the agent name, the redacted
// command, the session id, event-type counts, the exit code and the
// duration. It never records a token, and it records the custom endpoint as
// configured rather than as a URL.
package runner

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"woody/internal/agent"
	"woody/internal/redact"
)

// Claude runs the claude binary.
type Claude struct {
	Binary string
	Trace  string
	Model  string
}

// New returns a runner for the claude binary on PATH.
func New(tracePath string) *Claude {
	return &Claude{Binary: "claude", Trace: tracePath}
}

// SubprocessRun reports that this agent runs a real child process, which
// is what lets the concurrent-edit protection use the step-boundary write
// model when no trace is available.
func (c *Claude) SubprocessRun() bool { return true }

// Plan returns the single step a local agent run reports.
func (c *Claude) Plan(ctx context.Context, _ agent.Request) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []string{"edit"}, nil
}

// Run starts one headless session and returns when it exits.
func (c *Claude) Run(ctx context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	if c.Binary == "" {
		c.Binary = "claude"
	}
	session := req.TaskID
	if len(session) != 36 {
		session = sessionUUID(req.TaskID)
	}
	prompt := req.Description
	if req.SystemPrompt != "" {
		prompt = req.SystemPrompt + "\n\n" + req.Description
	}
	args := []string{
		"-p", prompt,
		"--output-format", "stream-json",
		"--verbose",
		"--session-id", session,
		"--permission-mode", "acceptEdits",
		"--allowedTools", "Read,Edit,Write",
	}
	if c.Model != "" {
		args = append(args, "--model", c.Model)
	}
	start := time.Now()
	cmd, activate, finish, abandon, traced := straceCommand(ctx, c.Binary, args, req.Repo, req.TraceWrites)
	if !traced {
		cmd = exec.CommandContext(ctx, c.Binary, args...)
		cmd.Dir = req.Repo
		cmd.Env = os.Environ()
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		if abandon != nil {
			abandon()
		}
		return agent.Result{}, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		if abandon != nil {
			abandon()
		}
		return agent.Result{}, err
	}
	if err := cmd.Start(); err != nil {
		if abandon != nil {
			abandon()
		}
		if !traced {
			return agent.Result{}, err
		}
		// strace did not start. Run the agent directly and leave the write
		// trace off, so an unexplained second write stays a conflict.
		cmd = exec.CommandContext(ctx, c.Binary, args...)
		cmd.Dir = req.Repo
		cmd.Env = os.Environ()
		stdout, err = cmd.StdoutPipe()
		if err != nil {
			return agent.Result{}, err
		}
		stderr, err = cmd.StderrPipe()
		if err != nil {
			return agent.Result{}, err
		}
		if err := cmd.Start(); err != nil {
			return agent.Result{}, err
		}
		activate, finish = nil, nil
	} else if activate != nil {
		activate()
		if req.OnTraceActive != nil {
			req.OnTraceActive()
		}
	}
	counts := map[string]int{}
	errLines := make(chan string, 1)
	go func() {
		var b strings.Builder
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			b.WriteString(sc.Text())
			b.WriteByte('\n')
		}
		errLines <- b.String()
	}()
	var lastText string
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		var msg struct {
			Type    string `json:"type"`
			Subtype string `json:"subtype"`
			Result  string `json:"result"`
		}
		if json.Unmarshal([]byte(line), &msg) != nil {
			counts["unparsed"]++
			continue
		}
		key := msg.Type
		if msg.Subtype != "" {
			key = msg.Type + "." + msg.Subtype
		}
		counts[key]++
		if msg.Result != "" {
			lastText = msg.Result
		}
		// result ends the turn. It is not a new edit, so it must not open
		// another ownership boundary. Each assistant message does.
		if emit != nil && msg.Type == "assistant" {
			emit(agent.Step{StepID: "edit", StepName: "edit", Status: "started", SummaryLine: key})
		}
	}
	waitErr := cmd.Wait()
	if finish != nil {
		finish()
	}
	code := 0
	var exit *exec.ExitError
	if errors.As(waitErr, &exit) {
		code = exit.ExitCode()
	} else if waitErr != nil {
		code = 1
	}
	// strace writes its own failures to the same stderr the agent uses. A
	// dead trace means the write credits are incomplete: without this the
	// run would silently degrade to watch-only, an agent write nobody
	// credited would be preserved as if it were the user's, and revert
	// would report restored=true while the agent's bytes stayed on disk.
	// Treat it like watch overflow: attribution is untrusted, and the
	// session must not report a successful restore.
	stderrText := <-errLines
	if traced {
		if reason := straceFailure(stderrText); reason != "" && req.OnTraceLost != nil {
			req.OnTraceLost(reason)
		}
	}
	if emit != nil && code == 0 {
		emit(agent.Step{StepID: "edit", StepName: "edit", Status: "done", SummaryLine: "claude exited 0"})
		emit(agent.Step{StepID: "go-test", StepName: "go-test", Status: "started"})
	}
	rd := redactor()
	rec := trace{
		Agent:      "claude",
		Command:    rd.Args(append([]string{c.Binary}, args...)),
		SessionID:  session,
		EventCount: counts,
		ExitCode:   code,
		DurationMs: time.Since(start).Milliseconds(),
		Endpoint:   endpointNote(),
	}
	if err := appendTrace(c.Trace, rec); err != nil {
		return agent.Result{}, err
	}
	res := agent.Result{ExitCode: code, AgentOutput: rd.String(lastText)}
	if code == 0 && ctx.Err() == nil {
		testCode, tail, testErr := runTests(ctx, req.Repo)
		if testErr != nil {
			return agent.Result{}, testErr
		}
		res.TestCommand = "go test ."
		res.TestExit = &testCode
		res.OutputTail = tail
		if emit != nil {
			status := "done"
			if testCode != 0 {
				status = "failed"
			}
			emit(agent.Step{StepID: "go-test", StepName: "go-test", Status: status})
		}
	}
	if code != 0 {
		detail := rd.String(strings.TrimSpace(stderrText))
		res.Reason = fmt.Sprintf("claude exited %d", code)
		if detail != "" {
			res.Reason += ": " + detail
		}
		res.OutputTail = detail
	}
	return res, nil
}

// straceFailure reports whether stderr shows the trace itself failing —
// strace prefixes its errors with "strace:", and a broken ptrace
// attachment surfaces as ptrace(...) errors that reach the agent's stderr
// (they never land in the -o file). The returned reason is a short fixed
// label; raw stderr is never propagated.
func straceFailure(stderr string) string {
	if strings.Contains(stderr, "ptrace(") {
		return "strace ptrace error"
	}
	if strings.Contains(stderr, "strace:") {
		return "strace error"
	}
	return ""
}

func runTests(ctx context.Context, repo string) (int, string, error) {
	cmd := exec.CommandContext(ctx, goBin(), "test", ".")
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	tail := strings.TrimSpace(string(out))
	if err == nil {
		return 0, tail, nil
	}
	if ctx.Err() != nil {
		return 0, tail, ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), tail, nil
	}
	return 1, tail, nil
}

func goBin() string {
	if p := os.Getenv("WOODY_GO"); p != "" {
		return p
	}
	if _, err := os.Stat("/snap/bin/go"); err == nil {
		return "/snap/bin/go"
	}
	return "go"
}

type trace struct {
	Agent      string         `json:"agent"`
	Command    []string       `json:"command"`
	SessionID  string         `json:"session_id"`
	EventCount map[string]int `json:"event_counts"`
	ExitCode   int            `json:"exit_code"`
	DurationMs int64          `json:"duration_ms"`
	Endpoint   string         `json:"endpoint"`
}

func appendTrace(path string, rec trace) error {
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	return err
}

func redactor() *redact.Redactor {
	secrets := []string{os.Getenv("ANTHROPIC_AUTH_TOKEN"), os.Getenv("ANTHROPIC_API_KEY")}
	return redact.New(secrets, os.Getenv("ANTHROPIC_BASE_URL"))
}

func endpointNote() string {
	if os.Getenv("ANTHROPIC_BASE_URL") != "" {
		return "自定义端点已配置"
	}
	return ""
}

// sessionUUID turns a short task id into a stable UUID-shaped session id.
func sessionUUID(id string) string {
	clean := strings.ReplaceAll(id, "-", "")
	for len(clean) < 32 {
		clean += "0"
	}
	clean = clean[:32]
	return clean[0:8] + "-" + clean[8:12] + "-" + clean[12:16] + "-" + clean[16:20] + "-" + clean[20:32]
}
