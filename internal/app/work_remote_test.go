package app

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/provider"
)

func grantWork(t *testing.T, m *Model, full bool) link.Client {
	t.Helper()
	m.mu.Lock()
	m.startSharing()
	h := m.sharing.host
	if full {
		h.InviteFull()
	} else {
		h.Invite(false)
	}
	code := h.Code
	m.mu.Unlock()
	c, err := link.Pair(t.Context(), h.Address, code, "pad")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.CloseSharing)
	return c
}

func fetchWork(t *testing.T, c link.Client) link.Snapshot {
	t.Helper()
	v, err := c.Fetch(t.Context())
	if err != nil || v.Work == nil || v.Work.Revision == "" {
		t.Fatalf("missing workspace: %v %+v", err, v)
	}
	return v
}

func operate(t *testing.T, c link.Client, o link.Operation) {
	t.Helper()
	o.Revision = fetchWork(t, c).Work.Revision
	if err := c.Send(t.Context(), link.Command{Op: &o}); err != nil {
		t.Fatalf("%s: %v", o.Kind, err)
	}
}

func TestRemoteConversationAndAccess(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	m.thread().turns = []turn{{"private-question", "private-answer", false, ""}}
	full := grantWork(t, m, true)
	reader := grantWork(t, m, false)
	s := fetchWork(t, full)
	if !s.Work.CanChat || !s.Work.CanWrite || len(s.Work.Messages) != 2 {
		t.Fatalf("bad chat %+v", s.Work)
	}
	r, err := reader.Fetch(t.Context())
	if err != nil || r.Work != nil || r.Control {
		t.Fatal("workbench exposed to read-only device")
	}
	cmd := link.Command{Op: &link.Operation{Revision: s.Work.Revision, Kind: "send", Text: "outline", Mode: "plan"}}
	if err := reader.Send(t.Context(), cmd); !errors.Is(err, link.ErrAccess) {
		t.Fatal("reader modified chat")
	}
	if err := full.Send(t.Context(), cmd); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
	if err := full.Send(t.Context(), cmd); err == nil {
		t.Fatal("replayed send")
	}
	w := fetchWork(t, full).Work
	if len(w.Messages) != 4 || !w.Messages[3].Proposal {
		t.Fatalf("no plan %+v", w.Messages)
	}
	operate(t, full, link.Operation{Kind: "aside", Target: "fake", Text: "why", Quote: w.Messages[3].Text})
	waitFor(t, func() bool { return fetchWork(t, full).Work.Aside != "" })
	if len(fetchWork(t, full).Work.Messages) != 4 {
		t.Fatal("aside leaked into private thread")
	}
	m.mu.Lock()
	m.draft = "unsent"
	m.mu.Unlock()
	s = fetchWork(t, full)
	cmd.Op.Revision = s.Work.Revision
	b, _ := json.Marshal(s)
	if strings.Contains(string(b), "unsent") || full.Send(t.Context(), cmd) == nil {
		t.Fatal("unsent local draft read or overwritten")
	}
}

func TestRemoteReview(t *testing.T) {
	for _, decision := range []string{"keep", "revert", "revise", "partial"} {
		t.Run(decision, func(t *testing.T) {
			m := workspaceModel(t)
			m.SelectAgent("fake")
			c := grantWork(t, m, true)
			reader := grantWork(t, m, false)
			operate(t, c, link.Operation{Kind: "send", Mode: "execute", Text: "implement Sub"})
			waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
			if decision == "keep" {
				operate(t, c, link.Operation{Kind: "redraft", Confirmed: true})
				operate(t, c, link.Operation{Kind: "send", Mode: "execute", Text: "implement Sub again"})
				waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
			}
			if err := c.Send(t.Context(), link.Command{Action: link.Confirm, Version: fetchWork(t, c).Version}); err != nil {
				t.Fatal(err)
			}
			waitFor(t, func() bool { return m.sessionState() == core.StateReviewing })
			v := fetchWork(t, c)
			if v.Work.Review == nil || len(v.Work.Review.Files) == 0 {
				t.Fatal("missing changes")
			}
			op := link.Operation{Kind: decision, Revision: v.Work.Revision, Text: "fix tests", Mode: "keep", Target: v.Work.Review.Files[0], Hunk: -1}
			if err := c.Send(t.Context(), link.Command{Op: &op}); err == nil {
				t.Fatal("missing confirmation accepted")
			}
			op.Confirmed = true
			if err := reader.Send(t.Context(), link.Command{Op: &op}); !errors.Is(err, link.ErrAccess) {
				t.Fatal("reader decided review")
			}
			if err := c.Send(t.Context(), link.Command{Op: &op}); err != nil {
				t.Fatal(err)
			}
			if err := c.Send(t.Context(), link.Command{Op: &op}); err == nil {
				t.Fatal("stale review accepted")
			}
			if result := map[string]core.State{"keep": core.StateKept, "revert": core.StateReverted, "revise": core.StatePlanned}[decision]; result != "" && m.sessionState() != result {
				t.Fatal(m.sessionState())
			}
			if decision == "revert" {
				b, _ := os.ReadFile(filepath.Join(m.repoPath, "add.go"))
				if strings.Contains(string(b), "func Sub") {
					t.Fatal("change not restored")
				}
			}
		})
	}
}

func TestRemoteMembersAndTeam(t *testing.T) {
	m := collaborationModel(t)
	for _, a := range m.own {
		if err := m.store.Save(a); err != nil {
			t.Fatal(err)
		}
	}
	c := grantWork(t, m, true)
	w := fetchWork(t, c).Work
	profile := link.Member{Name: "New Pal", Model: "test", Role: "QA"}
	operate(t, c, link.Operation{Kind: "member", Mode: "provider:qa", Profile: &profile, Confirmed: true})
	s := fetchWork(t, c)
	data, _ := json.Marshal(s)
	if len(s.Work.Members) != len(w.Members)+1 || strings.Contains(string(data), m.agents[0].BinaryPath) {
		t.Fatal("profile not added or executable path exposed")
	}
	operate(t, c, link.Operation{Kind: "room", Target: w.Group})
	if !fetchWork(t, c).Work.InRoom {
		t.Fatal("room not selected")
	}
	operate(t, c, link.Operation{Kind: "team", Text: "test", Parts: []link.Part{{Kind: "实现", Member: "provider:dev", Goal: "implement"}, {Kind: "实现", Member: "provider:qa", Goal: "test", After: []int{0}}}})
	waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
	if len(fetchWork(t, c).Steps) < 2 {
		t.Fatal("team skipped")
	}
}

func TestRemoteAgentSecrets(t *testing.T) {
	m := workspaceModel(t)
	t.Setenv("EXAMPLE_API_KEY", "sensitive-value")
	m.own = []provider.ConfiguredAgent{{ID: "private", Route: provider.Route{Base: "https://hidden.example", KeyEnv: "EXAMPLE_API_KEY"}, SystemPrompt: "sensitive-value"}}
	s := fetchWork(t, grantWork(t, m, true))
	data, _ := json.Marshal(s)
	for _, secret := range []string{"sensitive-value", "hidden.example", "EXAMPLE_API_KEY"} {
		if strings.Contains(string(data), secret) {
			t.Fatal("configuration leaked")
		}
	}
}

func TestRemoteDiscussionAndSkill(t *testing.T) {
	m := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"content":[{"text":"group answer"}]}`)
	})
	c := grantWork(t, m, true)
	operate(t, c, link.Operation{Kind: "room", Target: m.currentWorkgroupID})
	operate(t, c, link.Operation{Kind: "discuss", Mode: "ideas", Text: "compare ideas"})
	waitFor(t, func() bool { return !fetchWork(t, c).Work.Waiting })
	v := fetchWork(t, c)
	if len(v.Work.Messages) != 4 {
		t.Fatalf("expected two ideas and synthesis %+v", v.Work.Messages)
	}
	path := filepath.Join(m.repoPath, ".agents", "skills", "review")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte("check tests"), 0600); err != nil {
		t.Fatal(err)
	}
	operate(t, c, link.Operation{Kind: "scan"})
	if ext := fetchWork(t, c).Work.Extensions; len(ext) == 0 || ext[0].Content != "check tests" {
		t.Fatalf("missing skill %+v", ext)
	}
}

func TestRemoteProviderPresets(t *testing.T) {
	m := workspaceModel(t)
	c := grantWork(t, m, true)
	p := link.Member{Name: "Review", Model: "example", Role: "read", Prompt: "Review Go"}
	op := link.Operation{Kind: "member", Profile: &p, Mode: "preset:openai", Confirmed: true}
	operate(t, c, op)
	s := fetchWork(t, c)
	member := s.Work.Members[len(s.Work.Members)-1]
	if !member.Managed || member.Model != "example" || member.Source != "openai" || member.Prompt != p.Prompt {
		t.Fatalf("bad preset %+v", member)
	}
	op.Target = member.ID
	op.Mode = member.ID
	p.Name = "QA"
	operate(t, c, op)
	s = fetchWork(t, c)
	if s.Work.Members[len(s.Work.Members)-1].Name != "QA" {
		t.Fatal("edit failed")
	}
	operate(t, c, link.Operation{Kind: "delete", Target: member.ID, Confirmed: true})
	if len(fetchWork(t, c).Work.Members) != len(s.Work.Members)-1 {
		t.Fatal("member not deleted")
	}
}

func TestRemoteAppearance(t *testing.T) {
	m := workspaceModel(t)
	m.appearance.Scene = "ocean"
	pinned := AvatarIDs()[0]
	m.own = []provider.ConfiguredAgent{{ID: "dev", AvatarID: pinned}, {ID: "other", AvatarID: "file:///private/profile.svg"}}
	w := fetchWork(t, grantWork(t, m, true)).Work
	if w.Scene != "ocean" {
		t.Fatal("missing host scene")
	}
	got := map[string]string{}
	for _, member := range w.Members {
		got[member.ID] = member.AvatarID
	}
	if got["provider:dev"] != pinned || got["provider:other"] != "" {
		t.Fatal("must only transmit bundled avatar IDs", got)
	}
}

func TestRemoteMemberSourceIsolation(t *testing.T) {
	m := workspaceModel(t)
	a := provider.ConfiguredAgent{ID: "local", DisplayName: "Local", ExecKind: "cli", ExecCLI: "opencode", CLIArgs: "--debug", Approval: "scope"}
	if err := m.store.Save(a); err != nil {
		t.Fatal(err)
	}
	m.reloadOwn()
	profile := link.Member{Name: "Fresh", ToolPolicy: "scope", Edit: true}
	if err := m.editWorkMember(link.Operation{Kind: "member", Mode: "provider:local", Profile: &profile, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	if len(m.own) != 2 {
		t.Fatal("copy missing")
	}
	for _, v := range m.own {
		if v.ID == a.ID {
			if v.CLIArgs != a.CLIArgs || v.Approval != a.Approval {
				t.Fatal("original policy changed")
			}
		} else if v.CLIArgs != "" || v.Approval != "" || v.ExecCLI != "opencode" {
			t.Fatal("copied permission or arguments")
		}
	}
}
