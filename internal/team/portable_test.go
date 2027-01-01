package team

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"woody/internal/agent"
	"woody/internal/core"
	"woody/internal/runner"
)

func TestPortableChild(t *testing.T) {
	if os.Getenv("WOODY_TEST_PORTABLE") != "yes" {
		return
	}
	if e := os.Mkdir("pkg", 0755); e != nil {
		t.Fatal(e)
	}
	for name, body := range map[string]string{"source": "updated", "pkg/new.go": "package main"} {
		if e := os.WriteFile(name, []byte(body), 0644); e != nil {
			t.Fatal(e)
		}
	}
}

func TestPortableRoundTrip(t *testing.T) {
	t.Setenv("WOODY_TEST_PORTABLE", "yes")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, conflict := range []bool{false, true} {
		path := repo(t)
		write := func(root, name, body string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0644); err != nil {
				t.Fatal(err)
			}
		}
		read := func(root, name string) string {
			t.Helper()
			data, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
		write(path, "source", "dirty")
		write(path, ".env", "private")
		a := Portable{Private: func(name string) bool { return strings.HasPrefix(name, ".") }, Agent: worker(func(q agent.Request) error {
			if !q.Disposable || q.Origin != path || q.Repo == path || read(q.Repo, "source") != "dirty" {
				t.Fatal("unisolated")
			}
			if _, e := os.Stat(filepath.Join(q.Repo, ".env")); !os.IsNotExist(e) {
				t.Fatal("private file copied")
			}
			out, e := runner.RunCLI(t.Context(), q, exe, []string{"-test.run=^TestPortableChild$"})
			if e != nil {
				t.Fatal(out, e)
			}
			if conflict {
				write(path, "source", "concurrent")
			}
			return nil
		})}
		s := core.New(a)
		must := func(e error) {
			if e != nil {
				t.Fatal(e)
			}
		}
		_, e := s.OpenRepo(path)
		must(e)
		must(s.DraftTask("edit"))
		must(s.ConfigureDraft(agent.Verification{Command: "git status --short"}, "", nil))
		must(s.Plan(t.Context()))
		must(s.Confirm(t.Context()))
		if conflict {
			if s.Failure() == nil || read(path, "source") != "concurrent" {
				t.Fatal("user edit lost")
			}
		} else {
			if s.Review() == nil || s.Review().TestStatus != core.TestPassed || read(path, "source") != "updated" || read(path, "pkg/new.go") != "package main" {
				t.Fatalf("missing review %+v", s.Failure())
			}
			must(s.Revert())
			if got := read(path, "source"); got != "dirty" || s.Failure() != nil {
				t.Fatalf("dirty version not restored: got %q, failure=%+v, preserved=%v", got, s.Failure(), s.RevertPreservedFiles())
			}
		}
		if _, e := os.Stat(filepath.Join(path, "pkg/new.go")); !os.IsNotExist(e) {
			t.Fatal("leaked new file")
		}
	}
}
func TestReviewCoverage(t *testing.T) {
	path := repo(t)
	for _, name := range []string{"aaa", "zzz", "private"} {
		data := name + "\n"
		if name == "aaa" {
			data = strings.Repeat("一段代码\n", 13000)
		}
		if e := os.WriteFile(filepath.Join(path, name), []byte(data), 0644); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := git(t.Context(), path, nil, "add", "."); e != nil {
		t.Fatal(e)
	}
	r, err := ReviewPages(t.Context(), path, func(name string) bool { return name == "private" })
	if err != nil || len(r.Pages) != 8 || r.Complete != 1 || r.Partial != 1 || r.Missing != 1 || !strings.Contains(r.Pages[0], "+zzz") {
		t.Fatalf("%v %s", err, r.Summary())
	}
	for _, p := range r.Pages {
		if !utf8.ValidString(p) || len(p) > pageLimit || strings.Contains(p, "private") {
			t.Fatal("unsafe page")
		}
	}
}
