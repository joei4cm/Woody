package workspace

import "testing"

func TestCreateProjectAndWorkgroup(t *testing.T) {
	s, err := Open(t.TempDir() + "/ws.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.CreateProject("payments-api", KindGitRepo, "/tmp/payments-api")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "payments-api" {
		t.Fatalf("name %q", p.Name)
	}
	if _, err := s.CreateProject("claude", KindGitRepo, "/tmp/x"); err == nil {
		t.Fatal("expected forbidden name error")
	}
	w, err := s.CreateWorkgroup(p.ID, "登录与鉴权组", []string{"claude", "provider:reviewer", "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if len(w.MemberAgentIDs) != 2 {
		t.Fatalf("members %#v", w.MemberAgentIDs)
	}
	wgs := s.Workgroups(p.ID)
	if len(wgs) != 1 || wgs[0].Name != "登录与鉴权组" {
		t.Fatalf("workgroups %#v", wgs)
	}
}
