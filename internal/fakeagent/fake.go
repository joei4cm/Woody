// Package fakeagent is the scripted stand-in selected by WOODY_FAKE_AGENT.
//
//	happy      adds Sub and its test, then runs go test .
//	fail_agent writes a broken add.go and returns exit code 2, with no diff
//	fail_test  makes Add return a+b+1 so go test . fails, and leaves the edit
//
// LOCAL_NOTES.txt is never created or modified. WOODY_FAKE_PAUSE=1 makes the
// run write once and then wait until the context is cancelled.
package fakeagent

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"woody/internal/agent"
)

// Fake is the scripted agent.
type Fake struct{}

// New returns the scripted agent.
func New() *Fake { return &Fake{} }

func mode() (string, error) {
	switch m := os.Getenv("WOODY_FAKE_AGENT"); m {
	case "", "happy":
		return "happy", nil
	case "fail_agent", "fail_test":
		return m, nil
	default:
		return "", fmt.Errorf("unknown WOODY_FAKE_AGENT %q", m)
	}
}

// Plan returns the steps this mode will report. The names match the
// step_id values emitted while running.
func (f *Fake) Plan(ctx context.Context, _ agent.Request) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m, err := mode()
	if err != nil {
		return nil, err
	}
	switch m {
	case "fail_agent":
		return []string{"edit-add"}, nil
	case "fail_test":
		return []string{"edit-add", "go-test"}, nil
	default:
		return []string{"edit-add", "edit-test", "go-test"}, nil
	}
}

// SubprocessRun reports that this fake simulates a CLI run, attribution
// contract included: fixture and measurement flows must exercise the same
// write-ownership model a real local CLI gets.
func (f *Fake) SubprocessRun() bool { return true }

// Run edits the fixture the way the selected mode describes.
func (f *Fake) Run(ctx context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	m, err := mode()
	if err != nil {
		return agent.Result{}, err
	}
	notes := filepath.Join(req.Repo, "LOCAL_NOTES.txt")
	before, readErr := os.ReadFile(notes)
	missing := os.IsNotExist(readErr)
	if readErr != nil && !missing {
		return agent.Result{}, readErr
	}
	res, err := f.run(ctx, m, req, emit)
	if err != nil {
		return res, err
	}
	if guardErr := sameNotes(notes, before, missing); guardErr != nil {
		return agent.Result{ExitCode: 2, Reason: guardErr.Error()}, nil
	}
	return res, nil
}

func sameNotes(path string, before []byte, missing bool) error {
	after, err := os.ReadFile(path)
	if missing {
		if err == nil {
			return fmt.Errorf("fake agent created LOCAL_NOTES.txt")
		}
		return nil
	}
	if err != nil || !bytes.Equal(before, after) {
		return fmt.Errorf("fake agent changed LOCAL_NOTES.txt")
	}
	return nil
}

func (f *Fake) run(ctx context.Context, m string, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	add := filepath.Join(req.Repo, "add.go")
	test := filepath.Join(req.Repo, "add_test.go")
	switch m {
	case "fail_agent":
		step(emit, "edit-add", "started", "writing a broken add.go")
		if err := os.WriteFile(add, []byte("package tiny\n\nfunc Add(a, b int) int { return a +\n"), 0o644); err != nil {
			return agent.Result{}, err
		}
		if err := pause(ctx); err != nil {
			return agent.Result{}, err
		}
		return agent.Result{ExitCode: 2, Reason: "agent exited 2"}, nil
	case "fail_test":
		step(emit, "edit-add", "started", "changing Add so its test fails")
		if err := breakAdd(add); err != nil {
			return agent.Result{}, err
		}
		step(emit, "edit-add", "done", "Add now returns a + b + 1")
		if err := pause(ctx); err != nil {
			return agent.Result{}, err
		}
		step(emit, "go-test", "started", "go test .")
		code, tail, err := runTests(ctx, req.Repo)
		if err != nil {
			return agent.Result{}, err
		}
		status := "done"
		if code != 0 {
			status = "failed"
		}
		step(emit, "go-test", status, fmt.Sprintf("go test . exited %d", code))
		return agent.Result{TestCommand: "go test .", TestExit: &code, OutputTail: tail}, nil
	default:
		step(emit, "edit-add", "started", "adding Sub to add.go")
		if err := appendSub(add); err != nil {
			return agent.Result{}, err
		}
		step(emit, "edit-add", "done", "added func Sub")
		if err := pause(ctx); err != nil {
			return agent.Result{}, err
		}
		step(emit, "edit-test", "started", "adding TestSub")
		if err := appendSubTest(test); err != nil {
			return agent.Result{}, err
		}
		step(emit, "edit-test", "done", "added TestSub")
		step(emit, "go-test", "started", "go test .")
		code, tail, err := runTests(ctx, req.Repo)
		if err != nil {
			return agent.Result{}, err
		}
		status := "done"
		if code != 0 {
			status = "failed"
		}
		step(emit, "go-test", status, fmt.Sprintf("go test . exited %d", code))
		return agent.Result{TestCommand: "go test .", TestExit: &code, OutputTail: tail}, nil
	}
}

func step(emit func(agent.Step), id, status, summary string) {
	if emit == nil {
		return
	}
	emit(agent.Step{StepID: id, StepName: id, Status: status, SummaryLine: summary})
}

func pause(ctx context.Context) error {
	if os.Getenv("WOODY_FAKE_PAUSE") != "1" {
		return nil
	}
	<-ctx.Done()
	return ctx.Err()
}

func appendSub(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if strings.Contains(string(b), "func Sub(") {
		return nil
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	b = append(b, []byte("\nfunc Sub(a, b int) int { return a - b }\n")...)
	return os.WriteFile(path, b, 0o644)
}

func appendSubTest(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if strings.Contains(string(b), "func TestSub(") {
		return nil
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	b = append(b, []byte("\nfunc TestSub(t *testing.T) {\n\tif Sub(3, 1) != 2 {\n\t\tt.Fatal(\"Sub(3, 1)\")\n\t}\n}\n")...)
	return os.WriteFile(path, b, 0o644)
}

func breakAdd(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	s := string(b)
	old := "func Add(a, b int) int { return a + b }"
	next := "func Add(a, b int) int { return a + b + 1 }"
	if !strings.Contains(s, old) {
		return fmt.Errorf("add.go has no Add function to break")
	}
	return os.WriteFile(path, []byte(strings.Replace(s, old, next, 1)), 0o644)
}

// GoBin is the toolchain used to run the fixture tests. WOODY_GO overrides
// it; otherwise /snap/bin/go is preferred over whatever `go` is first on PATH.
func GoBin() string {
	if p := os.Getenv("WOODY_GO"); p != "" {
		return p
	}
	if _, err := os.Stat("/snap/bin/go"); err == nil {
		return "/snap/bin/go"
	}
	return "go"
}

func runTests(ctx context.Context, repo string) (int, string, error) {
	cmd := exec.CommandContext(ctx, GoBin(), "test", ".")
	cmd.Dir = repo
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	tail := tailLines(string(out), 40)
	if err == nil {
		return 0, tail, nil
	}
	if ctx.Err() != nil {
		return 0, tail, ctx.Err()
	}
	var exit *exec.ExitError
	if errorsAs(err, &exit) {
		return exit.ExitCode(), tail, nil
	}
	return 1, tail, nil
}

func tailLines(s string, n int) string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// errorsAs is a local alias so the file's imports stay obvious.
func errorsAs(err error, target **exec.ExitError) bool {
	if err == nil {
		return false
	}
	ex, ok := err.(*exec.ExitError)
	if !ok {
		return false
	}
	*target = ex
	return true
}
