package conductor

import (
	"slices"
	"strings"
	"testing"

	"woody/internal/deps"
)

func workers() []Agent {
	return []Agent{{ID: "dev", Writer: true, Reader: true, Matches: Match("backend")}, {ID: "qa", Writer: true, Reader: true, Matches: Match("qa")}, {ID: "read", Reader: true}}
}
func TestConductorBarriers(t *testing.T) {
	crew := workers()
	for _, goal := range []string{"@a.go work; @b.go edit → @c.go check", "@a.go work\n@b.go edit → @c.go check"} {
		p := Propose(goal, crew, Options{})
		if len(p.Waves) != 3 || len(p.Waves[0]) != 2 || !slices.Equal(p.Steps[2].After, []int{0, 1}) || p.Steps[3].Role != deps.Review || p.Steps[3].Agent.ID != "read" || !slices.Equal(p.Steps[3].After, []int{0, 1, 2}) {
			t.Fatal(p)
		}
		if p.Steps[0].Agent.ID == p.Steps[1].Agent.ID {
			t.Fatal("overbooked")
		}
		if len(Propose(goal, crew, Options{Serial: true}).Waves) != 4 {
			t.Fatal("serial ignored")
		}
		if len(Propose(goal, crew[:1], Options{}).Waves) != 4 {
			t.Fatal("single writer overbooked")
		}
	}
	for _, goal := range []string{"@a_test.go tests;@a.go work", "@a.go edit;@a.go tests", "@src work;@src/a.go tests", "实现接口，再补测试", "Build API, then add tests", "A\nB"} {
		p := Propose(goal, crew, Options{SkipReview: true})
		if len(p.Waves) != 2 || len(p.Steps) != 2 || !slices.Equal(p.Steps[1].After, []int{0}) || p.Steps[0].Scope == "a_test.go" {
			t.Fatal(goal, p)
		}
	}
}
func TestConductorRejectsAmbiguity(t *testing.T) {
	for _, goal := range []string{"", "x →", "@../a x", "@a/../b x", "@.git/config x", "@/tmp/a x", "@a x @b y", "@x.go a;unbounded", "@x.go", "@x.go a，然后@file.go b", "@id_rsa x", "@keys.pem x", "@file.env x", "@a\\b x", "@a:b x", strings.Repeat("a;", 7)} {
		p := Propose(goal, workers(), Options{})
		if p.Problem == "" || len(p.Steps) != 0 {
			t.Fatal(goal, p)
		}
	}
	if Propose("x", workers()[2:], Options{}).Problem != NoWriter {
		t.Fatal("reader can write")
	}
	if Propose(strings.Repeat("a;", 6), workers(), Options{}).Problem != TooMany {
		t.Fatal("silent truncation")
	}
	if len(Propose(strings.Repeat("a;", 6), workers(), Options{SkipReview: true}).Steps) != 6 {
		t.Fatal("size limit")
	}
}
func TestConductorHistory(t *testing.T) {
	crew := workers()
	crew[1].Kept[Code] = 3
	crew[2].Kept[Code] = 40
	goal := "Build latest API"
	p := Propose(goal, crew, Options{})
	if p.Steps[0].Agent.ID != "qa" || p.Steps[0].Evidence != 3 {
		t.Fatal(p)
	}
	if s := Propose(goal, crew, Options{IgnoreHistory: true}).Steps[0]; s.Agent.ID != "dev" || s.Evidence != 0 {
		t.Fatal(s)
	}
}
