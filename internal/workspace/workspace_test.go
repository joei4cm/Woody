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

func TestRecentTasksAcrossProjects(t *testing.T) {
	s, err := Open(t.TempDir() + "/ws.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range []TaskRecord{
		{ID: "east", ProjectID: "one", UpdatedAt: "2026-02-04T13:00:00+08:00"},
		{ID: "west", ProjectID: "two", UpdatedAt: "2026-02-04T08:00:00Z"},
		{ID: "legacy", ProjectID: "two", UpdatedAt: "unknown"},
	} {
		if err := s.RecordTask(rec); err != nil {
			t.Fatal(err)
		}
	}
	got := s.RecentTasks(2)
	if len(got) != 2 || got[0].ID != "west" || got[1].ID != "east" || len(s.RecentTasks(0)) != 0 {
		t.Fatalf("incorrect snapshot: %+v", got)
	}
	if s.Tasks("two")[0].ID != "west" {
		t.Fatal("mutated workspace order")
	}
}
