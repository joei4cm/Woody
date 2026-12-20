package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"woody/internal/agent"
	"woody/internal/core"
	"woody/internal/link"
)

func TestRemoteEvidence(t *testing.T) {
	for _, mode := range []string{"log", "keep", "retest"} {
		t.Run(mode, func(t *testing.T) {
			m := workspaceModel(t)
			m.SelectAgent("fake")
			s := m.session
			m.verify = agent.Verification{Command: "go test ./..."}
			if mode == "log" {
				// A successful Go test prints a controlled synthetic log with an absolute path.
				src := "package " + strings.Fields(string(mustReadEvidence(t, m.repoPath, "add.go")))[1] + "\nimport (\"testing\";\"os\";\"strings\")\nfunc TestOutput(t *testing.T){p,_:=os.Getwd();t.Log(p,strings.Repeat(\"a\",5500),\"END-MARKER\")}"
				if err := os.WriteFile(filepath.Join(m.repoPath, "output_test.go"), []byte(src), 0644); err != nil {
					t.Fatal(err)
				}
				m.verify.Command = "go test -v ./..."
			}
			for _, err := range []error{s.DraftTask("implement Sub"), s.ConfigureDraft(m.verify, "", nil), s.Plan(t.Context()), s.Confirm(t.Context()), s.RerunTests(nil)} {
				if err != nil {
					t.Fatal(err)
				}
			}
			if m.sessionState() != core.StateReviewing || s.Review().TestStatus != core.TestPassed {
				t.Fatal(s.Review().TestStatus)
			}
			c := grantWork(t, m, true)
			a := fetchWork(t, c)
			if mode == "log" {
				out := a.Work.Review.Output
				if !strings.Contains(s.Review().OutputTail, "END-MARKER") || strings.Contains(out, "END-MARKER") || !strings.Contains(out, "<project>") {
					t.Fatal("bad fixture")
				}
				operate(t, c, link.Operation{Kind: "revise", Mode: "log", Text: "verify", Confirmed: true})
				desc := s.Task().Description
				if !strings.Contains(desc, fmt.Sprintf("%q", out)) || strings.Contains(desc, "END-MARKER") || strings.Contains(desc, m.repoPath) {
					t.Fatal("sent unpreviewed output")
				}
				return
			}
			const external = "package invalid\nthis is not valid Go\n"
			if err := os.WriteFile(filepath.Join(m.repoPath, "add.go"), []byte(external), 0644); err != nil {
				t.Fatal(err)
			}
			op := link.Operation{Kind: mode, Revision: a.Work.Revision, Confirmed: true}
			if err := c.Send(t.Context(), link.Command{Op: &op}); err == nil {
				t.Fatal("accepted stale review")
			}
			b := fetchWork(t, c)
			if b.Work.Revision == a.Work.Revision || b.Tests == "passed" || m.sessionState() != core.StateReviewing || string(mustReadEvidence(t, m.repoPath, "add.go")) != external {
				t.Fatal("stale test evidence or lost edits")
			}
		})
	}
}
func mustReadEvidence(t *testing.T, root, name string) []byte {
	t.Helper()
	b, e := os.ReadFile(filepath.Join(root, name))
	if e != nil {
		t.Fatal(e)
	}
	return b
}
